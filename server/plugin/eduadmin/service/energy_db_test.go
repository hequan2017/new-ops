// Package service eduadmin：能耗优化 DB 路径单测（data.OpenMemory 内存库：
// 记录校验落库/楼栋×时段聚合与同比异常/节能建议/列表过滤倒序/存储码 2841）
package service

import (
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestEduEnergyDB 能耗优化主流程（内存库）
func TestEduEnergyDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduEnergyRecord{})

	// 校验 → 2819
	if _, err := s.SaveEduEnergyRecord(&model.EduEnergyRecord{Building: " ", Year: 2026, Month: 6, Period: "白天"}); errx.CodeOf(err) != ErrCodeEduEnergyParam {
		t.Fatalf("楼栋缺失应 2819，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveEduEnergyRecord(&model.EduEnergyRecord{Building: "A栋", Year: 2026, Month: 13, Period: "白天"}); errx.CodeOf(err) != ErrCodeEduEnergyParam {
		t.Fatalf("月份非法应 2819，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveEduEnergyRecord(&model.EduEnergyRecord{Building: "A栋", Year: 2026, Month: 6, Period: "午夜"}); errx.CodeOf(err) != ErrCodeEduEnergyParam {
		t.Fatalf("时段非法应 2819，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveEduEnergyRecord(&model.EduEnergyRecord{Building: "A栋", Year: 2026, Month: 6, Period: "白天", Kwh: -1}); errx.CodeOf(err) != ErrCodeEduEnergyParam {
		t.Fatalf("负电量应 2819，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 保存落库 + 当年/去年同月造数
	if _, err := s.SaveEduEnergyRecord(&model.EduEnergyRecord{Building: "A栋", Year: 2026, Month: 6, Period: "白天", Kwh: 800}); err != nil {
		t.Fatalf("保存能耗记录: %v", err)
	}
	for _, r := range []model.EduEnergyRecord{
		{Building: "A栋", Year: 2026, Month: 6, Period: "夜间", Kwh: 200},
		{Building: "B栋", Year: 2026, Month: 6, Period: "白天", Kwh: 500},
		{Building: "A栋", Year: 2025, Month: 6, Period: "白天", Kwh: 1000},
		{Building: "B栋", Year: 2025, Month: 6, Period: "白天", Kwh: 400},
	} {
		if err := db.Create(&r).Error; err != nil {
			t.Fatalf("造能耗记录: %v", err)
		}
	}

	// 聚合：A 栋 1000（夜间 0.2，同比 0 平稳）；B 栋 500 vs 400 → +25% 异常；总耗能降序
	usages, suggestions, err := s.AnalyzeEduEnergy(2026, 6)
	if err != nil || len(usages) != 2 {
		t.Fatalf("分析应得 2 楼栋: err=%v usages=%+v", err, usages)
	}
	if usages[0].Building != "A栋" || usages[0].TotalKwh != 1000 || usages[0].NightRate != 0.2 || usages[0].Abnormal {
		t.Fatalf("A 栋应平稳且夜间占比 0.2: %+v", usages[0])
	}
	if usages[1].Building != "B栋" || !usages[1].Abnormal || usages[1].YoYGrowth != 0.25 {
		t.Fatalf("B 栋应 +25%% 异常: %+v", usages[1])
	}
	joined := strings.Join(suggestions, "|")
	if !strings.Contains(joined, "B栋】同比上涨 25%") || !strings.Contains(joined, "A栋】为当前最大耗能楼栋") {
		t.Fatalf("建议不符: %s", joined)
	}

	// 无数据月 / 非法年月 → 2819
	if _, _, err := s.AnalyzeEduEnergy(2026, 7); errx.CodeOf(err) != ErrCodeEduEnergyParam {
		t.Fatalf("无数据月应 2819，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, _, err := s.AnalyzeEduEnergy(2026, 13); errx.CodeOf(err) != ErrCodeEduEnergyParam {
		t.Fatalf("非法月份应 2819，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 列表：楼栋过滤 + 年月倒序
	if list, err := s.GetEduEnergyRecords("A栋"); err != nil || len(list) != 3 {
		t.Fatalf("A 栋应 3 条: err=%v n=%d", err, len(list))
	}
	list, err := s.GetEduEnergyRecords("")
	if err != nil || len(list) != 5 || list[0].Year != 2026 {
		t.Fatalf("全量列表应 5 条且年月倒序: err=%v list=%+v", err, list)
	}

	// 存储码 2841：表缺失 → 保存/列表失败
	s2, _ := newEduTestService(t)
	if _, err := s2.SaveEduEnergyRecord(&model.EduEnergyRecord{Building: "A栋", Year: 2026, Month: 6, Period: "白天"}); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("缺表保存应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s2.GetEduEnergyRecords(""); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("缺表列表应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
