// Package service llmops 知识库域 DB 路径单测（data.OpenMemory 内存库注入）：
// 知识库 CRUD/重名/类型白名单、删除级联软删文档、文档入库与分页列表、删除文档存在性判断、
// 存储故障统一 2279 码、收紧后的重名计数错误路径。
// 资产正文入库路径（assetId>0）依赖他域 GetAssetDocContent（仍直连 GVA_DB），内存库注入下不可达，不测。
package service

import (
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestKnowledgeSaveListUpdateDelete_DB 知识库保存/重名/更新/列表/删除级联
func TestKnowledgeSaveListUpdateDelete_DB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsKnowledge{}, &model.LlmopsKnowledgeDoc{})
	s := &LlmopsServiceStruct{serviceBase: base}

	// 新建：默认 status 补 active，落库字段一致
	kb, err := s.SaveKnowledge(&KnowledgeIn{Name: "运维知识库", Type: "vector", Desc: "d1", EmbedModelId: 3})
	if err != nil {
		t.Fatalf("新建: %v", err)
	}
	if kb.ID == 0 || kb.Status != "active" || kb.Type != "vector" || kb.EmbedModelId != 3 {
		t.Fatalf("新建落库字段不符: %+v", kb)
	}
	var row model.LlmopsKnowledge
	if err := db.First(&row, kb.ID).Error; err != nil || row.Name != "运维知识库" {
		t.Fatalf("应落库: err=%v row=%+v", err, row)
	}

	// 类型白名单与空名：2239，消息以 [2239] 开头
	if _, err := s.SaveKnowledge(&KnowledgeIn{Name: "x", Type: "kg"}); errx.CodeOf(err) != ErrCodeKbTypeBad ||
		!strings.HasPrefix(err.Error(), "[2239]") {
		t.Fatalf("非法类型应 2239: code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveKnowledge(nil); errx.CodeOf(err) != ErrCodeKbTypeBad {
		t.Fatalf("nil 入参应 2239: %v", err)
	}

	// 同名（排除自身之外）重名 → 2239
	if _, err := s.SaveKnowledge(&KnowledgeIn{Name: "运维知识库", Type: "qa"}); errx.CodeOf(err) != ErrCodeKbTypeBad ||
		!strings.Contains(err.Error(), "知识库名已存在") {
		t.Fatalf("重名应 2239: %v", err)
	}

	// 更新（ID>0 排除自身后重名放行）：字段更新生效
	up, err := s.SaveKnowledge(&KnowledgeIn{ID: kb.ID, Name: "运维知识库", Type: "fulltext", Desc: "d2", Status: "disabled"})
	if err != nil || up.ID != kb.ID || up.Type != "fulltext" || up.Desc != "d2" || up.Status != "disabled" {
		t.Fatalf("更新: err=%v kb=%+v", err, up)
	}
	// 更新不存在的库 → 2238（任何读库错误报不存在的既有粗口径，保持原样）
	if _, err := s.SaveKnowledge(&KnowledgeIn{ID: 999, Name: "ghost", Type: "qa"}); errx.CodeOf(err) != ErrCodeKbNotFound {
		t.Fatalf("更新不存在库应 2238: %v", err)
	}

	// 列表 id 升序
	if _, err := s.SaveKnowledge(&KnowledgeIn{Name: "问答库", Type: "qa"}); err != nil {
		t.Fatalf("建第二个库: %v", err)
	}
	list, err := s.GetKnowledges()
	if err != nil || len(list) != 2 || list[0].ID > list[1].ID {
		t.Fatalf("列表: err=%v list=%+v", err, list)
	}

	// 删除级联软删文档
	doc := &model.LlmopsKnowledgeDoc{KbId: kb.ID, Title: "t", Content: "c", Status: "ready"}
	if err := db.Create(doc).Error; err != nil {
		t.Fatalf("造文档: %v", err)
	}
	if err := s.DeleteKnowledge(kb.ID); err != nil {
		t.Fatalf("删除: %v", err)
	}
	var docCnt, kbCnt int64
	db.Unscoped().Model(&model.LlmopsKnowledgeDoc{}).Where("kb_id = ?", kb.ID).Count(&docCnt)
	db.Unscoped().Model(&model.LlmopsKnowledge{}).Where("id = ?", kb.ID).Count(&kbCnt)
	if docCnt == 0 || kbCnt == 0 {
		t.Fatal("应为软删除（未清物理行）")
	}
	if err := db.First(&model.LlmopsKnowledgeDoc{}, doc.ID).Error; err == nil {
		t.Fatal("级联软删后文档不应可见")
	}

	// 删除不存在的库 → 2238
	if err := s.DeleteKnowledge(999); errx.CodeOf(err) != ErrCodeKbNotFound || !strings.HasPrefix(err.Error(), "[2238]") {
		t.Fatalf("删不存在库应 2238: code=%d err=%v", errx.CodeOf(err), err)
	}
}

// TestKnowledgeIngestDocs_DB 内联文本入库、文档分页列表（不含正文大字段）、删除文档存在性
func TestKnowledgeIngestDocs_DB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsKnowledge{}, &model.LlmopsKnowledgeDoc{})
	s := &LlmopsServiceStruct{serviceBase: base}
	kb, err := s.SaveKnowledge(&KnowledgeIn{Name: "文档库", Type: "fulltext"})
	if err != nil {
		t.Fatalf("建库: %v", err)
	}

	// 不存在的库 → 2238
	if _, err := s.IngestDocument(999, 0, "", "x"); errx.CodeOf(err) != ErrCodeKbNotFound {
		t.Fatalf("入库不存在库应 2238: %v", err)
	}
	// 空内容 → 2241
	if _, err := s.IngestDocument(kb.ID, 0, "", "   "); errx.CodeOf(err) != ErrCodeKbEmpty {
		t.Fatalf("空内容应 2241: %v", err)
	}

	// 正常入库：空标题补「未命名文档」，字段一致
	doc, err := s.IngestDocument(kb.ID, 0, "  ", "白泽平台正文内容")
	if err != nil || doc.ID == 0 || doc.Title != "未命名文档" || doc.Status != "ready" || doc.Content != "白泽平台正文内容" {
		t.Fatalf("入库: err=%v doc=%+v", err, doc)
	}
	var row model.LlmopsKnowledgeDoc
	if err := db.First(&row, doc.ID).Error; err != nil || row.KbId != kb.ID || row.Title != "未命名文档" || row.Status != "ready" {
		t.Fatalf("文档落库: err=%v row=%+v", err, row)
	}
	for i := 2; i <= 4; i++ {
		if _, err := s.IngestDocument(kb.ID, 0, "标题", "正文内容"); err != nil {
			t.Fatalf("批量入库: %v", err)
		}
	}

	// 分页列表：不含 content 列；分页归一与 id 倒序
	list, total, err := s.GetKnowledgeDocs(kb.ID, 2, 2)
	if err != nil || total != 4 || len(list) != 2 {
		t.Fatalf("分页: err=%v total=%d len=%d", err, total, len(list))
	}
	if list[0].ID <= list[1].ID {
		t.Fatalf("应 id 倒序: %+v", list)
	}
	for _, d := range list {
		if d.Content != "" {
			t.Fatalf("列表不应含正文大字段: %+v", d)
		}
	}
	// 分页归一：page=0/pageSize=0 → 第 1 页 20 条
	list2, total2, err := s.GetKnowledgeDocs(kb.ID, 0, 0)
	if err != nil || total2 != 4 || len(list2) != 4 || list2[0].ID <= list2[3].ID || list2[3].ID != list[1].ID {
		t.Fatalf("分页归一（应为第 1 页 20 条、id 倒序）: err=%v total=%d len=%d ids=%v", err, total2, len(list2), []uint{list2[0].ID, list2[3].ID})
	}

	// 删除文档：影响 0 行 → 2240
	if err := s.DeleteKnowledgeDoc(doc.ID); err != nil {
		t.Fatalf("删文档: %v", err)
	}
	if err := s.DeleteKnowledgeDoc(doc.ID); errx.CodeOf(err) != ErrCodeKbDocMiss || !strings.HasPrefix(err.Error(), "[2240]") {
		t.Fatalf("重复删文档应 2240: code=%d err=%v", errx.CodeOf(err), err)
	}
}

// TestKnowledgeStoreError_DB 表级故障：各读写路径统一携带 2279 存储码
func TestKnowledgeStoreError_DB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsKnowledge{}, &model.LlmopsKnowledgeDoc{})
	s := &LlmopsServiceStruct{serviceBase: base}

	// 知识库表故障：列表/新建（重名计数收紧路径）
	if err := db.Migrator().DropTable(&model.LlmopsKnowledge{}); err != nil {
		t.Fatalf("drop: %v", err)
	}
	_, err := s.GetKnowledges()
	wantLlmopsCode(t, "列表", err, ErrCodeLlmopsStore)
	_, err = s.SaveKnowledge(&KnowledgeIn{Name: "x", Type: "qa"})
	wantLlmopsCode(t, "新建(重名计数故障)", err, ErrCodeLlmopsStore) // 原先被丢弃的 Count 错误，收紧后显式返回
	if !strings.HasPrefix(err.Error(), "查询知识库重名失败: ") {
		t.Fatalf("存储错误消息应为「动作: 原因」: %v", err)
	}

	// 文档表故障：入库/列表/删除文档走 2279
	base2, db2 := newLlmopsTestBase(t, &model.LlmopsKnowledge{}, &model.LlmopsKnowledgeDoc{})
	s2 := &LlmopsServiceStruct{serviceBase: base2}
	kb, err := s2.SaveKnowledge(&KnowledgeIn{Name: "文档库", Type: "qa"})
	if err != nil {
		t.Fatalf("建库: %v", err)
	}
	if err := db2.Migrator().DropTable(&model.LlmopsKnowledgeDoc{}); err != nil {
		t.Fatalf("drop doc: %v", err)
	}
	_, err = s2.IngestDocument(kb.ID, 0, "t", "c")
	wantLlmopsCode(t, "入库", err, ErrCodeLlmopsStore)
	_, _, err = s2.GetKnowledgeDocs(kb.ID, 1, 10)
	wantLlmopsCode(t, "文档列表", err, ErrCodeLlmopsStore)
	err = s2.DeleteKnowledgeDoc(1)
	wantLlmopsCode(t, "删文档", err, ErrCodeLlmopsStore)

	// 删库级联：库表完好、文档表故障 → 事务回滚并以 2279 返回
	base3, db3 := newLlmopsTestBase(t, &model.LlmopsKnowledge{}, &model.LlmopsKnowledgeDoc{})
	s3 := &LlmopsServiceStruct{serviceBase: base3}
	kb3, err := s3.SaveKnowledge(&KnowledgeIn{Name: "级联库", Type: "qa"})
	if err != nil {
		t.Fatalf("建库: %v", err)
	}
	if err := db3.Migrator().DropTable(&model.LlmopsKnowledgeDoc{}); err != nil {
		t.Fatalf("drop doc: %v", err)
	}
	err = s3.DeleteKnowledge(kb3.ID)
	wantLlmopsCode(t, "删库级联", err, ErrCodeLlmopsStore)
	var cnt int64
	if err := db3.Unscoped().Model(&model.LlmopsKnowledge{}).Where("id = ?", kb3.ID).Count(&cnt).Error; err != nil || cnt == 0 {
		t.Fatalf("事务应回滚保留知识库行: err=%v cnt=%d", err, cnt)
	}
}
