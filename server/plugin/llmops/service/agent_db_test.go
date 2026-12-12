// Package service llmops：智能体管理 DB 路径单测（内存库注入：CRUD 落库字段、重名/校验错误码、
// 版本快照自增与回写、删除软删口径、存储故障统一 2279、错误契约「[码]」前缀）。
package service

import (
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestAgentSaveDB 保存智能体：校验码/重名/落库字段/更新排除自身/存储故障
func TestAgentSaveDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsAgent{})
	s := &LlmopsServiceStruct{serviceBase: base}

	// 名称缺失/模式非法 → 2265
	_, err := s.SaveAgent(&AgentIn{Name: "  ", Mode: "qa"})
	if err == nil || !strings.HasPrefix(err.Error(), "[2265]") {
		t.Fatalf("空名称应 [2265]，实际 %v", err)
	}
	_, err = s.SaveAgent(&AgentIn{Name: "a", Mode: "nope"})
	if err == nil || !strings.HasPrefix(err.Error(), "[2265]") {
		t.Fatalf("非法模式应 [2265]，实际 %v", err)
	}
	// 配置非 JSON 对象 → 2267
	_, err = s.SaveAgent(&AgentIn{Name: "a", Mode: "qa", ConfigJSON: "[1]"})
	if err == nil || errx.CodeOf(err) != ErrCodeAgentConfig || !strings.HasPrefix(err.Error(), "[2267]") {
		t.Fatalf("配置非法应 [2267]，实际 %v", err)
	}

	// 创建成功：默认状态 draft、maxTurns 夹取、字段落库
	ag, err := s.SaveAgent(&AgentIn{Name: "bot", Mode: "qa", SysPrompt: "sys", ModelId: 3, KnowledgeIds: "1,2", MaxTurns: 99, ConfigJSON: `{"k":1}`})
	if err != nil {
		t.Fatalf("创建智能体: %v", err)
	}
	if ag.ID == 0 || ag.Status != "draft" || ag.MaxTurns != 20 {
		t.Fatalf("创建回填/默认值不符: %+v", ag)
	}
	var row model.LlmopsAgent
	if err := db.First(&row, ag.ID).Error; err != nil {
		t.Fatalf("回读: %v", err)
	}
	if row.Name != "bot" || row.SysPrompt != "sys" || row.ModelId != 3 || row.KnowledgeIds != "1,2" || row.ConfigJSON != `{"k":1}` {
		t.Fatalf("落库字段不符: %+v", row)
	}

	// 重名 → 2266（新建与更新两个分支）
	_, err = s.SaveAgent(&AgentIn{Name: "bot", Mode: "qa"})
	if err == nil || !strings.HasPrefix(err.Error(), "[2266]") {
		t.Fatalf("重名应 [2266]，实际 %v", err)
	}

	// 更新：同名排除自身可行，其他字段回写
	up, err := s.SaveAgent(&AgentIn{ID: ag.ID, Name: "bot", Mode: "interactive", Desc: "d2", SysPrompt: "sys2", ModelId: 4, MaxTurns: 0})
	if err != nil {
		t.Fatalf("更新智能体: %v", err)
	}
	if up.Mode != "interactive" || up.Desc != "d2" || up.MaxTurns != 5 {
		t.Fatalf("更新结果不符（maxTurns 0 应夹取 5）: %+v", up)
	}

	// 更新不存在 ID → 2264
	_, err = s.SaveAgent(&AgentIn{ID: 999, Name: "ghost", Mode: "qa"})
	if err == nil || !strings.HasPrefix(err.Error(), "[2264]") {
		t.Fatalf("更新不存在应 [2264]，实际 %v", err)
	}

	// 存储故障：表被删后重名计数失败 → 2279（原丢弃的 Count 错误已收紧为显式返回）
	if err := db.Migrator().DropTable(&model.LlmopsAgent{}); err != nil {
		t.Fatalf("DropTable: %v", err)
	}
	_, err = s.SaveAgent(&AgentIn{Name: "x", Mode: "qa"})
	wantLlmopsCode(t, "表被删后创建智能体", err, ErrCodeLlmopsStore)
}

// TestAgentStagePublishDB 阶段流转与发布快照
func TestAgentStagePublishDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsAgent{}, &model.LlmopsAgentVersion{})
	s := &LlmopsServiceStruct{serviceBase: base}
	ag, err := s.SaveAgent(&AgentIn{Name: "st", Mode: "qa", SysPrompt: "p1"})
	if err != nil {
		t.Fatalf("创建: %v", err)
	}

	// 非法阶段 → 2268；不存在 → 2264
	if _, err = s.SetAgentStage(ag.ID, "nope"); err == nil || !strings.HasPrefix(err.Error(), "[2268]") {
		t.Fatalf("非法阶段应 [2268]，实际 %v", err)
	}
	if _, err = s.SetAgentStage(999, "published"); err == nil || !strings.HasPrefix(err.Error(), "[2264]") {
		t.Fatalf("不存在应 [2264]，实际 %v", err)
	}
	got, err := s.SetAgentStage(ag.ID, "debug")
	if err != nil || got.Status != "debug" {
		t.Fatalf("阶段流转: %v %+v", err, got)
	}

	// 发布两次：版本号自增 1、2，快照含配置
	v1, err := s.PublishAgent(ag.ID, "首发")
	if err != nil || v1.Version != 1 {
		t.Fatalf("首发版本: %v %+v", err, v1)
	}
	if _, err = s.SaveAgent(&AgentIn{ID: ag.ID, Name: "st", Mode: "qa", SysPrompt: "p2"}); err != nil {
		t.Fatalf("改配置: %v", err)
	}
	v2, err := s.PublishAgent(ag.ID, "二发")
	if err != nil || v2.Version != 2 || !strings.Contains(v2.Snapshot, `"sysPrompt":"p2"`) {
		t.Fatalf("二发版本/快照: %v %+v", err, v2)
	}
	var row model.LlmopsAgent
	if err := db.First(&row, ag.ID).Error; err != nil || row.Status != "published" {
		t.Fatalf("发布后状态: %v %+v", err, row)
	}
	// 版本列表倒序
	vers, err := s.GetAgentVersions(ag.ID)
	if err != nil || len(vers) != 2 || vers[0].Version != 2 || vers[1].Version != 1 {
		t.Fatalf("版本列表: %v %+v", err, vers)
	}
	// 发布不存在智能体 → 2264
	if _, err = s.PublishAgent(999, ""); err == nil || !strings.HasPrefix(err.Error(), "[2264]") {
		t.Fatalf("发布不存在应 [2264]，实际 %v", err)
	}

	// 存储故障：版本表被删 → 查最新版本号失败 → 2279（原丢弃的 Scan 错误已收紧为显式返回）
	if err := db.Migrator().DropTable(&model.LlmopsAgentVersion{}); err != nil {
		t.Fatalf("DropTable: %v", err)
	}
	_, err = s.PublishAgent(ag.ID, "third")
	wantLlmopsCode(t, "版本表被删后发布", err, ErrCodeLlmopsStore)
	_, err = s.GetAgentVersions(ag.ID)
	wantLlmopsCode(t, "版本表被删后版本列表", err, ErrCodeLlmopsStore)
}

// TestAgentListDeleteDB 列表排序与软删除口径
func TestAgentListDeleteDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsAgent{})
	s := &LlmopsServiceStruct{serviceBase: base}

	// 空列表返回空切片
	list, err := s.GetAgents()
	if err != nil || len(list) != 0 {
		t.Fatalf("空列表: %v %+v", err, list)
	}
	a1, _ := s.SaveAgent(&AgentIn{Name: "l1", Mode: "qa"})
	a2, _ := s.SaveAgent(&AgentIn{Name: "l2", Mode: "qa"})
	list, err = s.GetAgents()
	if err != nil || len(list) != 2 || list[0].ID != a2.ID || list[1].ID != a1.ID {
		t.Fatalf("列表应 id 倒序: %v %+v", err, list)
	}

	// 删除不存在 → 2264；成功后列表不含
	if err = s.DeleteAgent(999); err == nil || !strings.HasPrefix(err.Error(), "[2264]") {
		t.Fatalf("删除不存在应 [2264]，实际 %v", err)
	}
	if err = s.DeleteAgent(a1.ID); err != nil {
		t.Fatalf("删除: %v", err)
	}
	list, _ = s.GetAgents()
	if len(list) != 1 || list[0].ID != a2.ID {
		t.Fatalf("删除后列表: %+v", list)
	}

	// 存储故障 → 2279
	if err := db.Migrator().DropTable(&model.LlmopsAgent{}); err != nil {
		t.Fatalf("DropTable: %v", err)
	}
	_, err = s.GetAgents()
	wantLlmopsCode(t, "表被删后列表", err, ErrCodeLlmopsStore)
	err = s.DeleteAgent(a2.ID)
	wantLlmopsCode(t, "表被删后删除", err, ErrCodeLlmopsStore)
}
