// Package service llmops：敏感词 / 评估任务 / 智能体记忆 / MCP 工具 DB 路径单测（内存库注入：校验码、
// 默认值回填、重名拦截（原丢弃的重名计数收紧后生效）、列表与分页、删除存在性；各写路径存储故障统一 2279）。
// 评估执行段（需模型网关）、MCP 工具调用与令牌鉴权不在此覆盖。
package service

import (
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestSensitiveWordDB 敏感词：空词校验、动作缺省、重名、更新停用、删除存在性、存储故障
func TestSensitiveWordDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsSensitiveWord{})
	s := &LlmopsServiceStruct{serviceBase: base}

	if _, err := s.SaveSensitiveWord(&model.LlmopsSensitiveWord{Word: " "}); errx.CodeOf(err) != ErrCodeIntervene {
		t.Fatalf("空词应 %d: %v", ErrCodeIntervene, err)
	}
	// 创建：动作缺省 block；replace 动作保留替换词
	w, err := s.SaveSensitiveWord(&model.LlmopsSensitiveWord{Word: "违禁"})
	if err != nil || w.ID == 0 || w.Action != "block" {
		t.Fatalf("创建敏感词: err=%v w=%+v", err, w)
	}
	r, err := s.SaveSensitiveWord(&model.LlmopsSensitiveWord{Word: "旧称", Action: "replace", Replacement: "新称"})
	if err != nil || r.Action != "replace" || r.Replacement != "新称" {
		t.Fatalf("创建替换词: err=%v r=%+v", err, r)
	}
	var row model.LlmopsSensitiveWord
	if err := db.First(&row, w.ID).Error; err != nil || row.Word != "违禁" || row.Action != "block" || !row.Enabled {
		t.Fatalf("敏感词落库: err=%v row=%+v", err, row)
	}
	// 重名 → 拦截码（原被丢弃的重名计数，收紧后拦截恢复生效）
	if _, err := s.SaveSensitiveWord(&model.LlmopsSensitiveWord{Word: "违禁"}); errx.CodeOf(err) != ErrCodeIntervene || !strings.Contains(err.Error(), "敏感词已存在") {
		t.Fatalf("重名应拦截: %v", err)
	}
	// 更新：停用；改名不撞自身
	w.Enabled, w.Word = false, "违禁词"
	if _, err := s.SaveSensitiveWord(w); err != nil {
		t.Fatalf("更新敏感词: %v", err)
	}
	list, err := s.ListSensitiveWords()
	if err != nil || len(list) != 2 {
		t.Fatalf("列表: err=%v n=%d", err, len(list))
	}
	if err := db.First(&row, w.ID).Error; err != nil || row.Word != "违禁词" || row.Enabled {
		t.Fatalf("更新应落库: err=%v row=%+v", err, row)
	}
	// 删除；重复删除 → 拦截码
	if err := s.DeleteSensitiveWord(w.ID); err != nil {
		t.Fatalf("删除: %v", err)
	}
	if err := s.DeleteSensitiveWord(w.ID); errx.CodeOf(err) != ErrCodeIntervene {
		t.Fatalf("重复删除应 %d: %v", ErrCodeIntervene, err)
	}
	// 存储故障 → 2279
	if err := db.Migrator().DropTable(&model.LlmopsSensitiveWord{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	_, err = s.SaveSensitiveWord(&model.LlmopsSensitiveWord{Word: "x"})
	wantLlmopsCode(t, "新建（重名计数失败）应 2279", err, ErrCodeLlmopsStore)
	_, err = s.ListSensitiveWords()
	wantLlmopsCode(t, "列表应 2279", err, ErrCodeLlmopsStore)
}

// TestEvalRunCrudDB 评估任务：名称与模型必填、指标与样本校验码、重名、列表分页、存储故障
func TestEvalRunCrudDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsEvalRun{}, &model.LlmopsEvalResult{})
	s := &LlmopsServiceStruct{serviceBase: base}
	samples := `[{"question":"1+1","expected":"2"}]`

	// 名称与被测模型必填 → 2259
	if _, err := s.SaveEvalRun(&model.LlmopsEvalRun{Name: " ", ModelId: 1}); errx.CodeOf(err) != ErrCodeEvalNotFound {
		t.Fatalf("空名称应 %d: %v", ErrCodeEvalNotFound, err)
	}
	if _, err := s.SaveEvalRun(&model.LlmopsEvalRun{Name: "e", SamplesJSON: samples}); errx.CodeOf(err) != ErrCodeEvalNotFound {
		t.Fatalf("缺模型应 %d: %v", ErrCodeEvalNotFound, err)
	}
	// 指标类型非法 → 2260；样本为空 → 2261
	if _, err := s.SaveEvalRun(&model.LlmopsEvalRun{Name: "e", ModelId: 1, SamplesJSON: samples, MetricJSON: `{"type":"nope"}`}); errx.CodeOf(err) != ErrCodeEvalMetric {
		t.Fatalf("指标非法应 %d: %v", ErrCodeEvalMetric, err)
	}
	if _, err := s.SaveEvalRun(&model.LlmopsEvalRun{Name: "e", ModelId: 1, SamplesJSON: " "}); errx.CodeOf(err) != ErrCodeEvalSample {
		t.Fatalf("样本为空应 %d: %v", ErrCodeEvalSample, err)
	}

	// 创建：状态置 pending；指标缺省 contains
	run, err := s.SaveEvalRun(&model.LlmopsEvalRun{Name: "冒烟评估", ModelId: 3, SamplesJSON: samples})
	if err != nil || run.ID == 0 || run.Status != "pending" {
		t.Fatalf("创建评估任务: err=%v run=%+v", err, run)
	}
	var row model.LlmopsEvalRun
	if err := db.First(&row, run.ID).Error; err != nil || row.Name != "冒烟评估" || row.ModelId != 3 {
		t.Fatalf("评估任务落库: err=%v row=%+v", err, row)
	}
	if _, err := s.SaveEvalRun(&model.LlmopsEvalRun{Name: "冒烟评估", ModelId: 4, SamplesJSON: samples}); errx.CodeOf(err) != ErrCodeEvalNotFound || !strings.Contains(err.Error(), "评估名已存在") {
		t.Fatalf("重名应拦截: %v", err)
	}
	// 更新：改模型；状态回置 pending
	run.ModelId = 5
	if _, err := s.SaveEvalRun(run); err != nil {
		t.Fatalf("更新评估任务: %v", err)
	}
	if err := db.First(&row, run.ID).Error; err != nil || row.ModelId != 5 {
		t.Fatalf("更新应落库: err=%v row=%+v", err, row)
	}
	// 列表：分页归一（pageSize 超上限回 10）
	for i := 0; i < 12; i++ {
		if _, err := s.SaveEvalRun(&model.LlmopsEvalRun{Name: "批评估-" + string(rune('a'+i)), ModelId: 1, SamplesJSON: samples}); err != nil {
			t.Fatalf("批量造数: %v", err)
		}
	}
	list, total, err := s.GetEvalRuns(1, 0)
	if err != nil || total != 13 || len(list) != 10 {
		t.Fatalf("列表分页: err=%v total=%d n=%d", err, total, len(list))
	}
	// 执行：任务不存在 → 2259（不触发模型调用）
	if _, err := s.RunEval(999); errx.CodeOf(err) != ErrCodeEvalNotFound {
		t.Fatalf("执行不存在的任务应 %d: %v", ErrCodeEvalNotFound, err)
	}

	// 存储故障 → 2279：列表；新建（重名计数为原丢弃错误）；执行时查任务
	if err := db.Migrator().DropTable(&model.LlmopsEvalRun{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	_, _, err = s.GetEvalRuns(1, 10)
	wantLlmopsCode(t, "列表应 2279", err, ErrCodeLlmopsStore)
	_, err = s.SaveEvalRun(&model.LlmopsEvalRun{Name: "x", ModelId: 1, SamplesJSON: samples})
	wantLlmopsCode(t, "新建（重名计数失败）应 2279", err, ErrCodeLlmopsStore)
	if _, err := s.RunEval(run.ID); errx.CodeOf(err) != ErrCodeEvalNotFound || !strings.HasPrefix(err.Error(), "[2259]") {
		t.Fatalf("查库失败的既有粗分支保持：仍报任务不存在 2259，实际 %v", err)
	}
}

// TestAgentMemoryDB 智能体记忆：空内容校验、来源缺省、按智能体与用户过滤、条数上限归一、删除存在性、存储故障
func TestAgentMemoryDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsAgentMemory{})
	s := &LlmopsServiceStruct{serviceBase: base}

	if _, err := s.SaveMemory(1, "u1", "  ", "manual"); errx.CodeOf(err) != ErrCodeMemoryMiss {
		t.Fatalf("空内容应 %d: %v", ErrCodeMemoryMiss, err)
	}
	// 保存：来源缺省 manual；不同用户隔离
	m1, err := s.SaveMemory(1, "u1", "偏好暗色主题", "auto")
	if err != nil || m1.ID == 0 || m1.Source != "auto" || m1.Weight != 1 {
		t.Fatalf("保存记忆: err=%v m=%+v", err, m1)
	}
	m2, err := s.SaveMemory(1, "u1", "常用 Python", "unknown")
	if err != nil || m2.Source != "manual" {
		t.Fatalf("来源缺省: err=%v m=%+v", err, m2)
	}
	if _, err := s.SaveMemory(1, "u2", "其他用户", "manual"); err != nil {
		t.Fatalf("保存他人记忆: %v", err)
	}
	if _, err := s.SaveMemory(2, "u1", "其他智能体", "manual"); err != nil {
		t.Fatalf("保存他库记忆: %v", err)
	}
	list, err := s.ListMemories(1, "u1", 0)
	if err != nil || len(list) != 2 {
		t.Fatalf("记忆列表应按智能体与用户过滤为 2 条: err=%v n=%d", err, len(list))
	}
	if got := map[uint]bool{list[0].ID: true, list[1].ID: true}; !got[m1.ID] || !got[m2.ID] {
		t.Fatalf("记忆列表成员不符: %+v", list)
	}
	// 条数上限：limit 归一后至多 1 条
	if list, err = s.ListMemories(1, "u1", 1); err != nil || len(list) != 1 {
		t.Fatalf("limit=1 应 1 条: err=%v n=%d", err, len(list))
	}
	// 删除；重复删除 → 2272
	if err := s.DeleteMemory(m1.ID); err != nil {
		t.Fatalf("删除记忆: %v", err)
	}
	if err := s.DeleteMemory(m1.ID); errx.CodeOf(err) != ErrCodeMemoryMiss {
		t.Fatalf("重复删除应 %d: %v", ErrCodeMemoryMiss, err)
	}
	// 存储故障 → 2279
	if err := db.Migrator().DropTable(&model.LlmopsAgentMemory{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	_, err = s.SaveMemory(1, "u1", "x", "manual")
	wantLlmopsCode(t, "保存记忆应 2279", err, ErrCodeLlmopsStore)
	_, err = s.ListMemories(1, "u1", 10)
	wantLlmopsCode(t, "记忆列表应 2279", err, ErrCodeLlmopsStore)
}

// TestMcpToolCrudDB MCP 工具：方法与参数模板校验、创建与重名、列表、删除存在性、存储故障
func TestMcpToolCrudDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsMcpTool{})
	s := &LlmopsServiceStruct{serviceBase: base}

	if _, err := s.SaveMcpTool(&model.LlmopsMcpTool{Name: "t", Endpoint: "https://api.example.com/x", Method: "PUT"}, ""); errx.CodeOf(err) != ErrCodeMcpBad {
		t.Fatalf("方法非法应 %d: %v", ErrCodeMcpBad, err)
	}
	if _, err := s.SaveMcpTool(&model.LlmopsMcpTool{Name: "t", Endpoint: "https://api.example.com/x", Method: "GET", ArgsSchema: "[1]"}, ""); errx.CodeOf(err) != ErrCodeMcpBad {
		t.Fatalf("参数模板非法应 %d: %v", ErrCodeMcpBad, err)
	}
	tool, err := s.SaveMcpTool(&model.LlmopsMcpTool{Name: "查天气", Endpoint: "https://api.example.com/weather", Method: "GET", ArgsSchema: `{"city":"城市"}`, Desc: "d"}, "")
	if err != nil || tool.ID == 0 {
		t.Fatalf("创建工具: err=%v tool=%+v", err, tool)
	}
	var row model.LlmopsMcpTool
	if err := db.First(&row, tool.ID).Error; err != nil || row.Name != "查天气" || row.Method != "GET" || row.Status != "enabled" {
		t.Fatalf("工具落库: err=%v row=%+v", err, row)
	}
	if _, err := s.SaveMcpTool(&model.LlmopsMcpTool{Name: "查天气", Endpoint: "https://api.example.com/y", Method: "POST"}, ""); errx.CodeOf(err) != ErrCodeMcpBad || !strings.Contains(err.Error(), "工具名已存在") {
		t.Fatalf("重名应拦截: %v", err)
	}
	list, err := s.GetMcpTools()
	if err != nil || len(list) != 1 || list[0].ID != tool.ID {
		t.Fatalf("工具列表: err=%v n=%d", err, len(list))
	}
	if err := s.DeleteMcpTool(tool.ID); err != nil {
		t.Fatalf("删除工具: %v", err)
	}
	if err := s.DeleteMcpTool(tool.ID); errx.CodeOf(err) != ErrCodeMcpNotFound {
		t.Fatalf("重复删除应 %d: %v", ErrCodeMcpNotFound, err)
	}
	// 存储故障 → 2279
	if err := db.Migrator().DropTable(&model.LlmopsMcpTool{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	_, err = s.SaveMcpTool(&model.LlmopsMcpTool{Name: "x", Endpoint: "https://api.example.com/x", Method: "GET"}, "")
	wantLlmopsCode(t, "新建（重名计数失败）应 2279", err, ErrCodeLlmopsStore)
	_, err = s.GetMcpTools()
	wantLlmopsCode(t, "列表应 2279", err, ErrCodeLlmopsStore)
}
