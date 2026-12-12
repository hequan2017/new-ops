// Package service llmops：图谱 / 检索 DB 路径单测（内存库注入：图谱节点与边的增删查、库类型守卫、
// 库内重名、删节点级联删边、问答对与摘要检索的库类型守卫、各读写路径存储故障统一 2279）。
// 向量 / 全文索引的嵌入与 BM25 打分、多跳推理为纯逻辑或需外部嵌入服务，不在此覆盖。
package service

import (
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestGraphStoreDB 图谱：校验码、库类型守卫、节点增改查、边创建与同库约束、删节点级联删边、存储故障
func TestGraphStoreDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsKnowledge{}, &model.LlmopsGraphNode{}, &model.LlmopsGraphEdge{})
	s := &LlmopsServiceStruct{serviceBase: base}
	gkb, err := s.SaveKnowledge(&KnowledgeIn{Name: "g", Type: "graph"})
	if err != nil {
		t.Fatalf("建图谱库: %v", err)
	}
	fkb, err := s.SaveKnowledge(&KnowledgeIn{Name: "f", Type: "fulltext"})
	if err != nil {
		t.Fatalf("建全文库: %v", err)
	}

	// 节点名校验 / 库不存在 / 非 graph 类型库
	if err := s.SaveGraphNode(&model.LlmopsGraphNode{KbId: gkb.ID, Name: " "}); errx.CodeOf(err) != ErrCodeGpNodeMiss {
		t.Fatalf("空节点名应 %d: %v", ErrCodeGpNodeMiss, err)
	}
	if err := s.SaveGraphNode(&model.LlmopsGraphNode{KbId: 999, Name: "a"}); errx.CodeOf(err) != ErrCodeKbNotFound {
		t.Fatalf("库不存在应 %d: %v", ErrCodeKbNotFound, err)
	}
	if err := s.SaveGraphNode(&model.LlmopsGraphNode{KbId: fkb.ID, Name: "a"}); errx.CodeOf(err) != ErrCodeGpKbTypeBad {
		t.Fatalf("非图谱库应 %d: %v", ErrCodeGpKbTypeBad, err)
	}

	// 创建两个节点并落库；库内重名拦截（原丢弃的重名计数收紧后生效）
	a := &model.LlmopsGraphNode{KbId: gkb.ID, Name: "白泽", Type: "实体", Props: `{"k":"v"}`}
	b := &model.LlmopsGraphNode{KbId: gkb.ID, Name: "平台", Type: "概念"}
	for _, n := range []*model.LlmopsGraphNode{a, b} {
		if err := s.SaveGraphNode(n); err != nil || n.ID == 0 {
			t.Fatalf("创建节点 %s: err=%v", n.Name, err)
		}
	}
	var row model.LlmopsGraphNode
	if err := db.First(&row, a.ID).Error; err != nil || row.KbId != gkb.ID || row.Props != `{"k":"v"}` {
		t.Fatalf("节点落库: err=%v row=%+v", err, row)
	}
	if err := s.SaveGraphNode(&model.LlmopsGraphNode{KbId: gkb.ID, Name: "白泽"}); errx.CodeOf(err) != ErrCodeGpNodeDup {
		t.Fatalf("库内重名应 %d: %v", ErrCodeGpNodeDup, err)
	}
	// 更新：改名与属性，同库同名排除自身
	a.Name, a.Props = "白泽平台", `{"k":"v2"}`
	if err := s.SaveGraphNode(a); err != nil {
		t.Fatalf("更新节点: %v", err)
	}
	nodes, err := s.GetGraphNodes(gkb.ID)
	if err != nil || len(nodes) != 2 {
		t.Fatalf("节点列表: err=%v n=%d", err, len(nodes))
	}

	// 边：参数必填 / 起终点不存在 / 起终点须同库 / 创建与列表
	if err := s.SaveGraphEdge(&model.LlmopsGraphEdge{FromNodeId: a.ID, ToNodeId: b.ID}); errx.CodeOf(err) != ErrCodeGpEdgeMiss {
		t.Fatalf("缺关系名应 %d: %v", ErrCodeGpEdgeMiss, err)
	}
	if err := s.SaveGraphEdge(&model.LlmopsGraphEdge{FromNodeId: a.ID, ToNodeId: 999, Relation: "属于"}); errx.CodeOf(err) != ErrCodeGpNodeMiss {
		t.Fatalf("终点不存在应 %d: %v", ErrCodeGpNodeMiss, err)
	}
	other, err := s.SaveKnowledge(&KnowledgeIn{Name: "g2", Type: "graph"})
	if err != nil {
		t.Fatalf("建第二个图谱库: %v", err)
	}
	c := &model.LlmopsGraphNode{KbId: other.ID, Name: "外部"}
	if err := s.SaveGraphNode(c); err != nil {
		t.Fatalf("创建外部节点: %v", err)
	}
	if err := s.SaveGraphEdge(&model.LlmopsGraphEdge{FromNodeId: a.ID, ToNodeId: c.ID, Relation: "属于"}); errx.CodeOf(err) != ErrCodeGpEdgeMiss {
		t.Fatalf("跨库边应拒绝 %d: %v", ErrCodeGpEdgeMiss, err)
	}
	if err := s.SaveGraphEdge(&model.LlmopsGraphEdge{FromNodeId: a.ID, ToNodeId: b.ID, Relation: "属于", Weight: 2}); err != nil {
		t.Fatalf("创建边: %v", err)
	}
	edges, err := s.GetGraphEdges(gkb.ID)
	if err != nil || len(edges) != 1 || edges[0].KbId != gkb.ID || edges[0].Relation != "属于" || edges[0].Weight != 2 {
		t.Fatalf("边列表: err=%v edges=%+v", err, edges)
	}

	// 删节点：事务内先删关联边再删节点；再删已不存在的节点 → 节点不存在码
	if err := s.DeleteGraphNode(a.ID); err != nil {
		t.Fatalf("删节点: %v", err)
	}
	if edges, err = s.GetGraphEdges(gkb.ID); err != nil || len(edges) != 0 {
		t.Fatalf("删节点应级联删边: err=%v edges=%+v", err, edges)
	}
	if nodes, err = s.GetGraphNodes(gkb.ID); err != nil || len(nodes) != 1 || nodes[0].ID != b.ID {
		t.Fatalf("删节点后列表: err=%v nodes=%+v", err, nodes)
	}
	if err := s.DeleteGraphNode(a.ID); errx.CodeOf(err) != ErrCodeGpNodeMiss {
		t.Fatalf("重复删节点应 %d: %v", ErrCodeGpNodeMiss, err)
	}

	// 存储故障 → 2279：节点列表、建节点（重名计数为原丢弃错误，收紧后显式返回）、边列表
	if err := db.Migrator().DropTable(&model.LlmopsGraphNode{}); err != nil {
		t.Fatalf("删节点表: %v", err)
	}
	_, err = s.GetGraphNodes(gkb.ID)
	wantLlmopsCode(t, "节点列表应 2279", err, ErrCodeLlmopsStore)
	err = s.SaveGraphNode(&model.LlmopsGraphNode{KbId: gkb.ID, Name: "新节点"})
	wantLlmopsCode(t, "建节点（重名计数失败）应 2279", err, ErrCodeLlmopsStore)
	if err := db.Migrator().DropTable(&model.LlmopsGraphEdge{}); err != nil {
		t.Fatalf("删边表: %v", err)
	}
	_, err = s.GetGraphEdges(gkb.ID)
	wantLlmopsCode(t, "边列表应 2279", err, ErrCodeLlmopsStore)
}

// TestRetrievalStoreErrorDB 检索路径：库类型守卫与表级故障的存储码
func TestRetrievalStoreErrorDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsKnowledge{}, &model.LlmopsKnowledgeDoc{}, &model.LlmopsQaPair{},
		&model.LlmopsVectorChunk{}, &model.LlmopsFulltextChunk{}, &model.LlmopsDocSummary{})
	s := &LlmopsServiceStruct{serviceBase: base}
	vector, err := s.SaveKnowledge(&KnowledgeIn{Name: "v", Type: "vector"})
	if err != nil {
		t.Fatalf("建向量库: %v", err)
	}
	if _, err := s.SearchQa(vector.ID, "问题", 5, 0); errx.CodeOf(err) != ErrCodeQaKbTypeBad {
		t.Fatalf("非问答库检索应 %d: %v", ErrCodeQaKbTypeBad, err)
	}
	if _, err := s.SearchQa(999, "问题", 5, 0); errx.CodeOf(err) != ErrCodeKbNotFound {
		t.Fatalf("库不存在应 %d: %v", ErrCodeKbNotFound, err)
	}

	// 被检索的表缺失：各检索路径统一 2279
	qa, err := s.SaveKnowledge(&KnowledgeIn{Name: "q", Type: "qa"})
	if err != nil {
		t.Fatalf("建问答库: %v", err)
	}
	if err := db.Migrator().DropTable(&model.LlmopsQaPair{}); err != nil {
		t.Fatalf("删问答对表: %v", err)
	}
	_, err = s.SearchQa(qa.ID, "问题", 5, 0)
	wantLlmopsCode(t, "问答检索应 2279", err, ErrCodeLlmopsStore)
	if err := db.Migrator().DropTable(&model.LlmopsDocSummary{}); err != nil {
		t.Fatalf("删摘要表: %v", err)
	}
	_, err = s.SearchSummaries(qa.ID, "问题", 5)
	wantLlmopsCode(t, "摘要检索应 2279", err, ErrCodeLlmopsStore)
	if err := db.Migrator().DropTable(&model.LlmopsVectorChunk{}); err != nil {
		t.Fatalf("删向量块表: %v", err)
	}
	if _, _, err := s.SearchVector(vector.ID, "问题", 5); errx.CodeOf(err) != ErrCodeLlmopsStore || !strings.HasPrefix(err.Error(), "查询向量分块失败") {
		t.Fatalf("向量检索应 2279: %v", err)
	}
	if err := db.Migrator().DropTable(&model.LlmopsFulltextChunk{}); err != nil {
		t.Fatalf("删全文块表: %v", err)
	}
	fulltext, err := s.SaveKnowledge(&KnowledgeIn{Name: "ft", Type: "fulltext"})
	if err != nil {
		t.Fatalf("建全文库: %v", err)
	}
	_, err = s.SearchFulltext(fulltext.ID, "问题", 5)
	wantLlmopsCode(t, "全文检索应 2279", err, ErrCodeLlmopsStore)
}
