// Package service llmops：编目治理 DB 路径单测（内存库注入）：
// 分类保存（父存在性/环检测/白名单）、树排序、删除守卫（子分类/资产引用/影响行数）、
// 资产挂分类与事件流水、事件分页；原丢弃的重名/引用计数错误收紧为 2279。
package service

import (
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestCategorySaveAndTreeDB 分类保存与树：创建/更新/父缺失/环检测/排序
func TestCategorySaveAndTreeDB(t *testing.T) {
	base, _ := newLlmopsTestBase(t, &model.LlmopsCategory{})
	s := &LlmopsServiceStruct{base}

	// 名称必填
	if err := s.SaveCategory(&model.LlmopsCategory{Name: "  "}); err == nil || errx.CodeOf(err) != ErrCodeCatNotFound {
		t.Fatalf("空名应报 2218: %v", err)
	}

	// 建根 + 子（父不存在 → 2218）
	root := &model.LlmopsCategory{Name: "语料", Sort: 2}
	if err := s.SaveCategory(root); err != nil {
		t.Fatalf("建根: %v", err)
	}
	if err := s.SaveCategory(&model.LlmopsCategory{Name: "子类", ParentId: 999}); err == nil || errx.CodeOf(err) != ErrCodeCatNotFound {
		t.Fatalf("父缺失应报 2218: %v", err)
	}
	child := &model.LlmopsCategory{Name: "文本", ParentId: root.ID, Sort: 1}
	if err := s.SaveCategory(child); err != nil {
		t.Fatalf("建子: %v", err)
	}

	// 更新（改名列白名单）
	child.Name = "文本语料"
	if err := s.SaveCategory(child); err != nil {
		t.Fatalf("更新: %v", err)
	}

	// 环检测：root 的父指向其子孙 → 2220
	cycle := &model.LlmopsCategory{Name: "语料"}
	cycle.ID = root.ID
	cycle.ParentId = child.ID
	if err := s.SaveCategory(cycle); err == nil || errx.CodeOf(err) != ErrCodeCatCycle {
		t.Fatalf("环应报 2220: %v", err)
	}

	// 树：按 sort asc, id asc 排根（新建一个 sort=1 的根排在语料前）
	if err := s.SaveCategory(&model.LlmopsCategory{Name: " ahead", Sort: 1}); err != nil {
		t.Fatalf("建排序根: %v", err)
	}
	tree, err := s.GetCategoryTree()
	if err != nil {
		t.Fatalf("树: %v", err)
	}
	if len(tree) != 2 || tree[0].Name != " ahead" || tree[1].Name != "语料" {
		t.Fatalf("根应按 sort 升序: %+v", tree)
	}
	if len(tree[1].Children) != 1 || tree[1].Children[0].Name != "文本语料" {
		t.Fatalf("子节点应挂载: %+v", tree[1].Children)
	}
}

// TestCategoryDeleteGuardsDB 删除守卫：子分类/资产引用/不存在/存储错误收紧
func TestCategoryDeleteGuardsDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsCategory{}, &model.LlmopsDataAsset{})
	s := &LlmopsServiceStruct{base}

	root := &model.LlmopsCategory{Name: "根"}
	if err := db.Create(root).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}
	occupied := &model.LlmopsCategory{Name: "在用"}
	if err := db.Create(occupied).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}
	if err := db.Create(&model.LlmopsDataAsset{Name: "a", CategoryId: occupied.ID}).Error; err != nil {
		t.Fatalf("造资产: %v", err)
	}

	// 资产引用 → 2221，消息带计数
	err := s.DeleteCategory(occupied.ID)
	if err == nil || errx.CodeOf(err) != ErrCodeCatInUse || !strings.Contains(err.Error(), "1 个资产") {
		t.Fatalf("在用分类应报 2221: %v", err)
	}

	// 子分类 → 2219
	leaf := &model.LlmopsCategory{Name: "叶", ParentId: root.ID}
	if err := db.Create(leaf).Error; err != nil {
		t.Fatalf("造子: %v", err)
	}
	if err := s.DeleteCategory(root.ID); err == nil || errx.CodeOf(err) != ErrCodeCatHasChild {
		t.Fatalf("有子应报 2219: %v", err)
	}

	// 不存在 → 2218（影响行数 0）
	if err := s.DeleteCategory(12345); err == nil || errx.CodeOf(err) != ErrCodeCatNotFound {
		t.Fatalf("缺失应报 2218: %v", err)
	}

	// 正常删除
	if err := s.DeleteCategory(leaf.ID); err != nil {
		t.Fatalf("删除叶: %v", err)
	}

	// 存储故障 → 2279（原丢弃的计数错误收紧为显式返回）
	if err := db.Migrator().DropTable(&model.LlmopsCategory{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	err = s.DeleteCategory(occupied.ID)
	wantLlmopsCode(t, "表删后删除分类", err, ErrCodeLlmopsStore)
}

// TestAssignAssetCategoryDB 资产挂分类/打标签 + 事件流水 + 事件分页
func TestAssignAssetCategoryDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsCategory{}, &model.LlmopsDataAsset{}, &model.LlmopsAssetEvent{})
	s := &LlmopsServiceStruct{base}

	cat := &model.LlmopsCategory{Name: "分类A"}
	if err := db.Create(cat).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}
	asset := &model.LlmopsDataAsset{Name: "资产", Tags: ""}
	if err := db.Create(asset).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}

	// 资产缺失 / 分类缺失
	err := s.AssignAssetCategory(999, cat.ID, "")
	if err == nil || errx.CodeOf(err) != ErrCodeAssetNotFound {
		t.Fatalf("资产缺失应 2200: %v", err)
	}
	err = s.AssignAssetCategory(asset.ID, 999, "")
	if err == nil || errx.CodeOf(err) != ErrCodeCatNotFound {
		t.Fatalf("分类缺失应 2218: %v", err)
	}

	// 挂分类（catalog 事件）
	if err := s.AssignAssetCategory(asset.ID, cat.ID, " tag1 "); err != nil {
		t.Fatalf("挂分类: %v", err)
	}
	var row model.LlmopsDataAsset
	if err := db.First(&row, asset.ID).Error; err != nil || row.CategoryId != cat.ID || row.Tags != "tag1" {
		t.Fatalf("挂分类应落库: err=%v row=%+v", err, row)
	}

	// 事件流水：catalog 一条
	events, total, err := s.GetAssetEvents(asset.ID, 1, 10)
	if err != nil || total != 1 || len(events) != 1 || events[0].Action != "catalog" {
		t.Fatalf("事件应 1 条 catalog: err=%v total=%d %+v", err, total, events)
	}

	// 仅打标签（tag 事件， categoryId=0 亦写入）
	if err := s.AssignAssetCategory(asset.ID, 0, "tag2"); err != nil {
		t.Fatalf("打标签: %v", err)
	}
	_, total, err = s.GetAssetEvents(asset.ID, 1, 10)
	if err != nil || total != 2 {
		t.Fatalf("事件应累计 2 条: err=%v total=%d", err, total)
	}

	// 分页裁剪
	if _, total, err = s.GetAssetEvents(asset.ID, 2, 1); err != nil || total != 2 {
		t.Fatalf("事件分页 total 口径: err=%v total=%d", err, total)
	}

	// 存储故障 → 2279
	if err := db.Migrator().DropTable(&model.LlmopsAssetEvent{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	_, _, err = s.GetAssetEvents(asset.ID, 1, 10)
	wantLlmopsCode(t, "表删后事件分页", err, ErrCodeLlmopsStore)
}

// TestCategoryTreeStoreErrorDB 树查询存储错误 2279
func TestCategoryTreeStoreErrorDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsCategory{})
	s := &LlmopsServiceStruct{base}
	if err := db.Migrator().DropTable(&model.LlmopsCategory{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	_, err := s.GetCategoryTree()
	wantLlmopsCode(t, "表删后树查询", err, ErrCodeLlmopsStore)
	// 父分类读取粗分支保持：任何读库错误都报「父分类不存在」
	err = s.SaveCategory(&model.LlmopsCategory{Name: "x", ParentId: 1})
	if err == nil || errx.CodeOf(err) != ErrCodeCatNotFound {
		t.Fatalf("表删后父校验粗分支应 2218: %v", err)
	}
}
