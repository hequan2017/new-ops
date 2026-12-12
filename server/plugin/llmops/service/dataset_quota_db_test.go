// Package service llmops：数据集 / 配额 / 看板 DB 路径单测（内存库注入：数据集校验码与重名、默认值回填、
// 用途过滤、引用计数、删除；配额设置与扣减——事务内业务码原样上抛、配额用尽码；看板缺表；
// 各写路径的存储故障统一 2279）。数据集内容导入/导出与训练联动不在此覆盖。
package service

import (
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestDatasetCrudDB 数据集：校验码、默认值回填、重名、用途过滤、引用计数、删除、存储故障
func TestDatasetCrudDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsDataset{}, &model.LlmopsTrainJob{}, &model.LlmopsEvalRun{})
	s := &LlmopsServiceStruct{serviceBase: base}

	// 名称必填且用途须在白名单 → 2299；格式须为 jsonl/csv
	if _, err := s.SaveDataset(&model.LlmopsDataset{Name: " ", Purpose: "sft"}); errx.CodeOf(err) != ErrCodeDatasetBad {
		t.Fatalf("空名称应 2299: %v", err)
	}
	if _, err := s.SaveDataset(&model.LlmopsDataset{Name: "d", Purpose: "nope"}); errx.CodeOf(err) != ErrCodeDatasetBad {
		t.Fatalf("用途非法应 2299: %v", err)
	}
	if _, err := s.SaveDataset(&model.LlmopsDataset{Name: "d", Purpose: "sft", Format: "xml"}); errx.CodeOf(err) != ErrCodeDatasetBad {
		t.Fatalf("格式非法应 2299: %v", err)
	}

	// 创建：格式与版本缺省回填，字段落库
	d, err := s.SaveDataset(&model.LlmopsDataset{Name: "sft-1", Purpose: "sft", Content: "{}\n"})
	if err != nil || d.ID == 0 || d.Format != "jsonl" || d.Version != "v1" {
		t.Fatalf("创建数据集: err=%v d=%+v", err, d)
	}
	var row model.LlmopsDataset
	if err := db.First(&row, d.ID).Error; err != nil || row.Name != "sft-1" || row.Purpose != "sft" {
		t.Fatalf("数据集落库: err=%v row=%+v", err, row)
	}

	// 重名 → 2299（原有新无的计数错误丢弃后改为显式返回，重名拦截恢复生效）
	_, err = s.SaveDataset(&model.LlmopsDataset{Name: "sft-1", Purpose: "eval"})
	if errx.CodeOf(err) != ErrCodeDatasetBad || !strings.Contains(err.Error(), "数据集名已存在") {
		t.Fatalf("重名应 2299: %v", err)
	}

	// 列表：用途过滤；非法用途 → 2299
	if list, err := s.GetDatasets("eval"); err != nil || len(list) != 0 {
		t.Fatalf("eval 用途应无数据: err=%v n=%d", err, len(list))
	}
	if list, err := s.GetDatasets(""); err != nil || len(list) != 1 || list[0].ID != d.ID {
		t.Fatalf("全量列表应 1 条: err=%v n=%d", err, len(list))
	}
	if _, err := s.GetDatasets("bad"); errx.CodeOf(err) != ErrCodeDatasetBad {
		t.Fatalf("非法用途应 2299: %v", err)
	}

	// 引用计数：训练任务 1、评估任务 1（另一数据集的不计入）
	seed := []any{
		&model.LlmopsTrainJob{Name: "t1", Type: "sft_lora", DatasetId: d.ID, BaseModel: "m"},
		&model.LlmopsTrainJob{Name: "t2", Type: "sft_lora", DatasetId: d.ID + 100, BaseModel: "m"},
		&model.LlmopsEvalRun{Name: "e1", ModelId: 1, DatasetId: d.ID, SamplesJSON: "[]", MetricJSON: "{}"},
	}
	for _, r := range seed {
		if err := db.Create(r).Error; err != nil {
			t.Fatalf("造引用: %v", err)
		}
	}
	refs, err := s.GetDatasetRefs(d.ID)
	if err != nil || refs.TrainJobs != 1 || refs.EvalRuns != 1 {
		t.Fatalf("引用计数不符: err=%v refs=%+v", err, refs)
	}

	// 删除后再删 → 2299
	if err := s.DeleteDataset(d.ID); err != nil {
		t.Fatalf("删除: %v", err)
	}
	if err := s.DeleteDataset(d.ID); errx.CodeOf(err) != ErrCodeDatasetBad {
		t.Fatalf("重复删除应 2299: %v", err)
	}

	// 存储故障 → 2279（列表；新建的重名计数为原丢弃错误，收紧后显式返回）
	if err := db.Migrator().DropTable(&model.LlmopsDataset{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	_, err = s.GetDatasets("")
	wantLlmopsCode(t, "列表应 2279", err, ErrCodeLlmopsStore)
	_, err = s.SaveDataset(&model.LlmopsDataset{Name: "x", Purpose: "sft"})
	wantLlmopsCode(t, "新建（重名计数失败）应 2279", err, ErrCodeLlmopsStore)
}

// TestQuotaDB 配额：参数校验、设置（新建/更新同键同行）、扣减与配额用尽、缺省档、存储故障
func TestQuotaDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsQuota{})
	s := &LlmopsServiceStruct{serviceBase: base}

	// 维度白名单 / 键必填 / 上限非法 → 2263
	if _, err := s.SetQuota("team", "k", 1, 1); errx.CodeOf(err) != ErrCodeQuota {
		t.Fatalf("维度非法应 2263: %v", err)
	}
	if _, err := s.SetQuota("user", " ", 1, 1); errx.CodeOf(err) != ErrCodeQuota {
		t.Fatalf("键必填应 2263: %v", err)
	}
	if _, err := s.SetQuota("user", "u1", -2, 1); errx.CodeOf(err) != ErrCodeQuota {
		t.Fatalf("上限非法应 2263: %v", err)
	}

	// 新建 → 更新：同键复用同一行
	q, err := s.SetQuota("user", "u1", 10, 5)
	if err != nil || q.ID == 0 || q.DailyTokenLimit != 10 || q.DailyCallLimit != 5 {
		t.Fatalf("新建配额: err=%v q=%+v", err, q)
	}
	q, err = s.SetQuota("user", "u1", 20, 5)
	if err != nil || q.ID == 0 || q.DailyTokenLimit != 20 {
		t.Fatalf("更新配额: err=%v q=%+v", err, q)
	}
	var n int64
	db.Model(&model.LlmopsQuota{}).Where("scope = ? AND scope_key = ?", "user", "u1").Count(&n)
	if n != 1 {
		t.Fatalf("同键应只有一行，实际 %d", n)
	}

	// 扣减：用量累加并落库；达到上限后再扣 → 2263（事务内业务码原样上抛，不被存储码覆盖）
	q, err = s.ConsumeQuota("user", "u1", 20, 2)
	if err != nil || q.UsedTokens != 20 || q.UsedCalls != 2 {
		t.Fatalf("扣减: err=%v q=%+v", err, q)
	}
	var row model.LlmopsQuota
	if err := db.First(&row, q.ID).Error; err != nil || row.UsedTokens != 20 || row.UsedCalls != 2 {
		t.Fatalf("用量应落库: err=%v row=%+v", err, row)
	}
	_, err = s.ConsumeQuota("user", "u1", 1, 0)
	if errx.CodeOf(err) != ErrCodeQuota || !strings.Contains(err.Error(), "Token 日配额已用尽") {
		t.Fatalf("配额用尽应 2263: %v", err)
	}

	// 未设配额的键：扣减时建缺省档（1000000 / 1000）
	q, err = s.ConsumeQuota("agent", "a1", 3, 1)
	if err != nil || q.ID == 0 || q.DailyTokenLimit != 1000000 || q.UsedTokens != 3 {
		t.Fatalf("缺省档: err=%v q=%+v", err, q)
	}
	if _, err := s.ConsumeQuota("team", "x", 1, 1); errx.CodeOf(err) != ErrCodeQuota {
		t.Fatalf("扣减维度非法应 2263: %v", err)
	}

	// 存储故障 → 2279：设置 / 扣减（事务内裸存储错误统一携带存储码）/ 列表
	if err := db.Migrator().DropTable(&model.LlmopsQuota{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	_, err = s.SetQuota("user", "u1", 1, 1)
	wantLlmopsCode(t, "设置配额应 2279", err, ErrCodeLlmopsStore)
	_, err = s.ConsumeQuota("user", "u1", 1, 1)
	wantLlmopsCode(t, "扣减配额应 2279", err, ErrCodeLlmopsStore)
	_, err = s.GetQuotas("user")
	wantLlmopsCode(t, "配额列表应 2279", err, ErrCodeLlmopsStore)
}

// TestDashboardStoreErrorDB 看板：被统计的表缺失时返回存储码（跨插件表名计数为尽力而为，不在此断言）
func TestDashboardStoreErrorDB(t *testing.T) {
	base, _ := newLlmopsTestBase(t)
	s := &LlmopsServiceStruct{serviceBase: base}
	_, err := s.GetDashboard()
	wantLlmopsCode(t, "看板缺表应 2279", err, ErrCodeLlmopsStore)
}
