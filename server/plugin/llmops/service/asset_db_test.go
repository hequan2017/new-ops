// Package service llmops：数据资产域 DB 路径单测（内存库注入）：
// 列表多路过滤/分页/排序、详情与软删除、回收站恢复与彻底清除（问答对级联清理）、
// 错误契约（业务码消息以「[码]」开头；存储错误 2279；「读库失败一律不存在」粗分支保持原样）。
package service

import (
	"bytes"
	"mime/multipart"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// assetSeedRow 落一条资产并回填 ID（造数辅助）
func assetSeedRow(t *testing.T, db *gorm.DB, a *model.LlmopsDataAsset) *model.LlmopsDataAsset {
	t.Helper()
	if err := db.Create(a).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}
	return a
}

// multipartFile 构造真实上传文件头（走 multipart 解析，供 ImportDoc 读取内容）
func multipartFile(t *testing.T, filename, content string) *multipart.FileHeader {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	if _, err := part.Write([]byte(content)); err != nil {
		t.Fatalf("写文件内容: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	form, err := multipart.NewReader(&buf, mw.Boundary()).ReadForm(1 << 20)
	if err != nil {
		t.Fatalf("ReadForm: %v", err)
	}
	return form.File["file"][0]
}

// TestAssetListPageFilterDB 资产列表：过滤/排序/分页口径 + 白名单校验错误码
func TestAssetListPageFilterDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsDataAsset{})
	s := &LlmopsServiceStruct{base}

	assetSeedRow(t, db, &model.LlmopsDataAsset{Name: "alpha doc", DataType: "doc", Status: "parsed", Tags: "nlp,中文", CategoryId: 3})
	assetSeedRow(t, db, &model.LlmopsDataAsset{Name: "beta page", DataType: "webpage", Status: "draft", Tags: "爬取"})
	assetSeedRow(t, db, &model.LlmopsDataAsset{Name: "gamma doc", DataType: "doc", Status: "draft", CategoryId: 3})

	// 全量：id 倒序
	list, total, err := s.GetAssetList(1, 10, "", "", "", "", 0, "", "")
	if err != nil || total != 3 {
		t.Fatalf("全量应 3 条: err=%v total=%d", err, total)
	}
	if list[0].Name != "gamma doc" || list[2].Name != "alpha doc" {
		t.Fatalf("应 id 倒序: %+v", list)
	}

	// 类型过滤
	if _, total, err = s.GetAssetList(1, 10, "doc", "", "", "", 0, "", ""); err != nil || total != 2 {
		t.Fatalf("doc 过滤应 2 条: err=%v total=%d", err, total)
	}
	// 状态 + 分类组合过滤
	list, total, err = s.GetAssetList(1, 10, "doc", "parsed", "", "", 3, "", "")
	if err != nil || total != 1 || list[0].Name != "alpha doc" {
		t.Fatalf("组合过滤应 1 条 alpha: err=%v total=%d %+v", err, total, list)
	}
	// 关键字（LIKE 子串）
	if _, total, err = s.GetAssetList(1, 10, "", "", "alpha", "", 0, "", ""); err != nil || total != 1 {
		t.Fatalf("关键字过滤应 1 条: err=%v total=%d", err, total)
	}
	// 标签
	if _, total, err = s.GetAssetList(1, 10, "", "", "", "中文", 0, "", ""); err != nil || total != 1 {
		t.Fatalf("标签过滤应 1 条: err=%v total=%d", err, total)
	}
	// 时间范围：未来起点应无数据
	if _, total, err = s.GetAssetList(1, 10, "", "", "", "", 0, "2099-01-01", ""); err != nil || total != 0 {
		t.Fatalf("未来时间应 0 条: err=%v total=%d", err, total)
	}

	// 分页：第 2 页每页 2 条 → 剩 1 条
	list, total, err = s.GetAssetList(2, 2, "", "", "", "", 0, "", "")
	if err != nil || total != 3 || len(list) != 1 {
		t.Fatalf("分页口径不符: err=%v total=%d n=%d", err, total, len(list))
	}

	// 白名单校验错误（错误码入 Code 字段且消息以「[码]」开头）
	_, _, err = s.GetAssetList(1, 10, "file", "", "", "", 0, "", "")
	if err == nil || errx.CodeOf(err) != ErrCodeAssetTypeBad || !strings.HasPrefix(err.Error(), "[2201]") {
		t.Fatalf("非法类型应报 2201: %v", err)
	}
	_, _, err = s.GetAssetList(1, 10, "", "deleted", "", "", 0, "", "")
	if err == nil || errx.CodeOf(err) != ErrCodeAssetTypeBad {
		t.Fatalf("非法状态应报 2201: %v", err)
	}
	// 时间格式错误透传 2226
	_, _, err = s.GetAssetList(1, 10, "", "", "", "", 0, "November 1", "")
	if err == nil || errx.CodeOf(err) != ErrCodeTimeRange {
		t.Fatalf("非法时间应报 2226: %v", err)
	}
}

// TestAssetDetailAndSoftDeleteDB 详情/软删除/回收站恢复与彻底清除（含问答对级联清理）
func TestAssetDetailAndSoftDeleteDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsDataAsset{}, &model.LlmopsQaPair{}, &model.LlmopsAssetEvent{})
	s := &LlmopsServiceStruct{base}

	a := assetSeedRow(t, db, &model.LlmopsDataAsset{Name: "待删资产", DataType: "doc", Status: "parsed"})
	if err := db.Create(&model.LlmopsQaPair{AssetId: a.ID, Question: "q", Answer: "ans"}).Error; err != nil {
		t.Fatalf("造问答对: %v", err)
	}

	// 详情
	got, err := s.GetAsset(a.ID)
	if err != nil || got.Name != "待删资产" {
		t.Fatalf("详情应取回: err=%v %+v", err, got)
	}
	// 不存在 → 2200 且消息以「[2200]」开头
	_, err = s.GetAsset(999)
	if err == nil || errx.CodeOf(err) != ErrCodeAssetNotFound || !strings.HasPrefix(err.Error(), "[2200]") {
		t.Fatalf("缺失详情应报 2200: %v", err)
	}

	// 软删除：详情不可见，回收站可见
	if err := s.DeleteAsset(a.ID); err != nil {
		t.Fatalf("软删除: %v", err)
	}
	if _, err = s.GetAsset(a.ID); err == nil || errx.CodeOf(err) != ErrCodeAssetNotFound {
		t.Fatalf("软删后详情应 2200: %v", err)
	}
	list, total, err := s.GetRecycleBin(1, 10)
	if err != nil || total != 1 || len(list) != 1 || list[0].ID != a.ID {
		t.Fatalf("回收站应 1 条: err=%v total=%d %+v", err, total, list)
	}

	// 恢复：详情重新可见
	if err := s.RestoreAsset(a.ID); err != nil {
		t.Fatalf("恢复: %v", err)
	}
	if got, err = s.GetAsset(a.ID); err != nil || got.Name != "待删资产" {
		t.Fatalf("恢复后详情应可见: err=%v %+v", err, got)
	}

	// 再次软删后彻底清除：硬删 + 问答对级联清理
	if err := s.DeleteAsset(a.ID); err != nil {
		t.Fatalf("二次软删除: %v", err)
	}
	if err := s.PurgeAsset(a.ID); err != nil {
		t.Fatalf("彻底清除: %v", err)
	}
	var cnt int64
	db.Unscoped().Model(&model.LlmopsDataAsset{}).Where("id = ?", a.ID).Count(&cnt)
	if cnt != 0 {
		t.Fatalf("硬删后行应不存在: %d", cnt)
	}
	var qaCnt int64
	db.Model(&model.LlmopsQaPair{}).Where("asset_id = ?", a.ID).Count(&qaCnt)
	if qaCnt != 0 {
		t.Fatalf("问答对应级联清理: %d", qaCnt)
	}

	// 回收站中不存在 → 恢复/清除均报 2200
	if err := s.RestoreAsset(a.ID); err == nil || errx.CodeOf(err) != ErrCodeAssetNotFound {
		t.Fatalf("恢复缺失应 2200: %v", err)
	}
	if err := s.PurgeAsset(a.ID); err == nil || errx.CodeOf(err) != ErrCodeAssetNotFound {
		t.Fatalf("清除缺失应 2200: %v", err)
	}
}

// TestAssetStoreErrorCodesDB 存储故障统一携带 2279；「任何读库错误都报不存在」的粗分支保持原样（2200）
func TestAssetStoreErrorCodesDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsDataAsset{}, &model.LlmopsQaPair{}, &model.LlmopsAssetEvent{})
	s := &LlmopsServiceStruct{base}

	if err := db.Migrator().DropTable(&model.LlmopsDataAsset{}); err != nil {
		t.Fatalf("删表: %v", err)
	}

	// 存储路径 → 2279
	_, _, err := s.GetAssetList(1, 10, "", "", "", "", 0, "", "")
	wantLlmopsCode(t, "表删后列表", err, ErrCodeLlmopsStore)
	_, err = s.GetAsset(1)
	wantLlmopsCode(t, "表删后详情", err, ErrCodeLlmopsStore)
	_, _, err = s.GetRecycleBin(1, 10)
	wantLlmopsCode(t, "表删后回收站", err, ErrCodeLlmopsStore)

	// 既有粗分支（读库失败一律按不存在）：保持原口径 2200，本次不改
	err = s.DeleteAsset(1)
	wantLlmopsCode(t, "表删后删除(粗分支)", err, ErrCodeAssetNotFound)
	err = s.RestoreAsset(1)
	wantLlmopsCode(t, "表删后恢复(粗分支)", err, ErrCodeAssetNotFound)
	err = s.PurgeAsset(1)
	wantLlmopsCode(t, "表删后清除(粗分支)", err, ErrCodeAssetNotFound)
}
