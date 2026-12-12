// Package service llmops：文档采集 DB 路径单测（内存库注入）：
// 上传解析落库（text→parsed / 二进制→draft）、正文提取、采集入库存储错误 2205 与查询 2279。
package service

import (
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestImportDocDB 上传采集落库：文本直读与二进制仅编目 + 事件流水
func TestImportDocDB(t *testing.T) {
	base, _ := newLlmopsTestBase(t, &model.LlmopsDataAsset{}, &model.LlmopsAssetEvent{})
	s := &LlmopsServiceStruct{base}

	// 文本文件 → status=parsed，正文落 rawText，collect+parse 两条事件
	asset, err := s.ImportDoc(multipartFile(t, "说明.txt", "正文内容"), " 自定义名 ", " 标签A ")
	if err != nil {
		t.Fatalf("导入: %v", err)
	}
	if asset.Status != "parsed" || asset.RawText != "正文内容" || asset.Name != "自定义名" || asset.Tags != "标签A" {
		t.Fatalf("编目口径不符: %+v", asset)
	}
	_, total, err := s.GetAssetEvents(asset.ID, 1, 10)
	if err != nil || total != 2 {
		t.Fatalf("应留 collect+parse 两条事件: err=%v total=%d", err, total)
	}

	// 二进制类型 → status=draft，无正文
	bin, err := s.ImportDoc(multipartFile(t, "报告.pdf", "%PDF-1.4 fake"), "", "")
	if err != nil {
		t.Fatalf("导入二进制: %v", err)
	}
	if bin.Status != "draft" || bin.RawText != "" {
		t.Fatalf("二进制应仅编目: %+v", bin)
	}

	// 正文提取：已解析 / 未解析 / 不存在
	if content, err := s.GetAssetDocContent(asset.ID); err != nil || content != "正文内容" {
		t.Fatalf("正文提取: err=%v content=%q", err, content)
	}
	_, err = s.GetAssetDocContent(bin.ID)
	if err == nil || errx.CodeOf(err) != ErrCodeImportEmpty || !strings.Contains(err.Error(), "draft") {
		t.Fatalf("未解析应报 2204: %v", err)
	}
	_, err = s.GetAssetDocContent(999)
	if err == nil || errx.CodeOf(err) != ErrCodeAssetNotFound {
		t.Fatalf("缺失应报 2200: %v", err)
	}
}

// TestImportDocStoreErrorDB 采集入库存储错误：域码 2205（既有契约）而非 2279
func TestImportDocStoreErrorDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsDataAsset{}, &model.LlmopsAssetEvent{})
	s := &LlmopsServiceStruct{base}

	if err := db.Migrator().DropTable(&model.LlmopsDataAsset{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	_, err := s.ImportDoc(multipartFile(t, "a.txt", "内容"), "", "")
	wantLlmopsCode(t, "表删后采集入库", err, ErrCodeImportFailed)

	// 正文提取走查询路径 → 2279
	_, err = s.GetAssetDocContent(1)
	wantLlmopsCode(t, "表删后正文提取", err, ErrCodeLlmopsStore)
}
