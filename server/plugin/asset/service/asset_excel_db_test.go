// Package service asset：Excel 导入 DB 路径单测（data.OpenMemory 内存库注入：
// ImportAssetHosts 的表格解析守卫、空行跳过、校验失败行明细与预取查询。
// 成功行/更新行走 CreateAssetHost/UpdateAssetHost 的会话，不在本内存库夹具覆盖范围）
package service

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/asset/model"
	"github.com/xuri/excelize/v2"
)

// assetExcelReader 用 excelize 在内存生成导入用表格（rows 每行与列位一一对应）
func assetExcelReader(t *testing.T, rows [][]any) io.Reader {
	t.Helper()
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	for r, row := range rows {
		for c, v := range row {
			cell, err := excelize.CoordinatesToCellName(c+1, r+1)
			if err != nil {
				t.Fatalf("坐标生成失败: %v", err)
			}
			if err := f.SetCellValue(sheet, cell, v); err != nil {
				t.Fatalf("写单元格失败: %v", err)
			}
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatalf("生成表格失败: %v", err)
	}
	return bytes.NewReader(buf.Bytes())
}

// assetExcelHeader 表头行（与 hostExportHeaders 列序一致）
func assetExcelHeader() []any {
	out := make([]any, len(hostExportHeaders))
	for i, h := range hostExportHeaders {
		out[i] = h
	}
	return out
}

// TestAssetExcelImportGuardDB 表格解析守卫：空表与缺必需表头在读取阶段即报错，不触库
func TestAssetExcelImportGuardDB(t *testing.T) {
	base, _ := newAssetTestBase(t, &model.AssetHost{})
	s := &AssetHostService{base}

	// 仅表头一行 → 表格为空或缺少数据行
	if _, err := s.ImportAssetHosts(assetExcelReader(t, [][]any{assetExcelHeader()}), "tester"); err == nil ||
		!strings.Contains(err.Error(), "表格为空或缺少数据行") {
		t.Fatalf("空表应报错: err=%v", err)
	}

	// 缺少必需表头「内网IP」
	badHeader := assetExcelHeader()
	badHeader[1] = "IP"
	rows := [][]any{badHeader, {"web01", "10.0.0.9"}}
	if _, err := s.ImportAssetHosts(assetExcelReader(t, rows), "tester"); err == nil ||
		!strings.Contains(err.Error(), "缺少必需表头列: 内网IP") {
		t.Fatalf("缺必需表头应报错: err=%v", err)
	}
}

// TestAssetExcelImportFailedRowsDB 校验失败行进 Failed 明细（含行号与原因）、全空行静默跳过、
// 预取已存在主机的查询走注入库；全程不落库、不改既有行
func TestAssetExcelImportFailedRowsDB(t *testing.T) {
	base, db := newAssetTestBase(t, &model.AssetHost{})
	s := &AssetHostService{base}

	// 预置一行既有资产，验证导入失败的行不会改动它，且预取查询能跑通
	if err := db.Create(&model.AssetHost{Hostname: "db01", IP: "10.0.0.7"}).Error; err != nil {
		t.Fatalf("造数失败: %v", err)
	}

	rows := [][]any{
		assetExcelHeader(),
		{"web01", "999.9.9.9", "", "", "", "", "", "", "", "", "", "运行中", ""}, // 第2行：IP 非法
		{"", "10.0.0.8", "", "", "", "", "", "", "", "", "", "", ""},          // 第3行：主机名为空
		{"", "", "", "", "", "", "", "", "", "", "", "", ""},                  // 第4行：全空行，静默跳过
		{"", "10.0.0.7", "", "", "", "", "", "", "", "", "", "", ""},          // 第5行：主机名为空（IP 与既有行相同，仍走校验拦截）
	}
	res, err := s.ImportAssetHosts(assetExcelReader(t, rows), "tester")
	if err != nil {
		t.Fatalf("存在失败行时导入整体不报错: %v", err)
	}
	if res.Created != 0 || res.Updated != 0 {
		t.Fatalf("校验失败行不应计数: created=%d updated=%d", res.Created, res.Updated)
	}
	if len(res.Failed) != 3 {
		t.Fatalf("应 3 条失败明细: %+v", res.Failed)
	}
	if !strings.Contains(res.Failed[0], "第2行") || !strings.Contains(res.Failed[0], "内网IP格式不合法") {
		t.Fatalf("第2行明细不符: %q", res.Failed[0])
	}
	if !strings.Contains(res.Failed[1], "第3行") || !strings.Contains(res.Failed[1], "主机名不能为空") {
		t.Fatalf("第3行明细不符: %q", res.Failed[1])
	}
	if !strings.Contains(res.Failed[2], "第5行") || !strings.Contains(res.Failed[2], "主机名不能为空") {
		t.Fatalf("第5行明细不符: %q", res.Failed[2])
	}

	var count int64
	db.Model(&model.AssetHost{}).Count(&count)
	if count != 1 {
		t.Fatalf("校验失败行不应落库: %d", count)
	}
	var host model.AssetHost
	if err := db.Where("ip = ?", "10.0.0.7").First(&host).Error; err != nil || host.Hostname != "db01" {
		t.Fatalf("既有行不应被改动: err=%v host=%+v", err, host)
	}
}
