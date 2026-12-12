// Package service eduadmin：食堂优化 DB 路径单测（data.OpenMemory 内存库：
// 消费记录校验落库/同星期均值预测/峰值档口餐段/列表日期过滤倒序/存储码 2841）
package service

import (
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestEduCanteenDB 食堂优化主流程（内存库）
func TestEduCanteenDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduMealRecord{})

	// 校验 → 2820
	if _, err := s.SaveEduMealRecord(&model.EduMealRecord{Date: "2026/11/02", Stall: "面档", MealTime: "午餐"}); errx.CodeOf(err) != ErrCodeEduMealParam {
		t.Fatalf("日期格式应 2820，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveEduMealRecord(&model.EduMealRecord{Date: "2026-11-02", Stall: " ", MealTime: "午餐"}); errx.CodeOf(err) != ErrCodeEduMealParam {
		t.Fatalf("档口缺失应 2820，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveEduMealRecord(&model.EduMealRecord{Date: "2026-11-02", Stall: "面档", MealTime: "夜宵"}); errx.CodeOf(err) != ErrCodeEduMealParam {
		t.Fatalf("餐段非法应 2820，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveEduMealRecord(&model.EduMealRecord{Date: "2026-11-02", Stall: "面档", MealTime: "午餐", Count: -1}); errx.CodeOf(err) != ErrCodeEduMealParam {
		t.Fatalf("负数人次应 2820，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 保存落库 + 同星期（周一）多日造数
	if _, err := s.SaveEduMealRecord(&model.EduMealRecord{Date: "2026-11-02", Stall: "面档", MealTime: "午餐", Count: 100, Amount: 300}); err != nil {
		t.Fatalf("保存消费记录: %v", err)
	}
	for _, r := range []model.EduMealRecord{
		{Date: "2026-11-02", Stall: "卤味档", MealTime: "午餐", Count: 50},
		{Date: "2026-11-09", Stall: "面档", MealTime: "午餐", Count: 120},
		{Date: "2026-11-09", Stall: "卤味档", MealTime: "早餐", Count: 30},
		{Date: "2026-11-10", Stall: "面档", MealTime: "晚餐", Count: 200}, // 周二
	} {
		if err := db.Create(&r).Error; err != nil {
			t.Fatalf("造消费记录: %v", err)
		}
	}

	// 预测周一（2026-11-16）：日总量 150+150 → 均值 150
	fc, err := s.ForecastEduMeals("2026-11-16")
	if err != nil {
		t.Fatalf("预测: %v", err)
	}
	if fc.Weekday != "周一" || fc.ForecastCnt != 150 {
		t.Fatalf("周一均值应 150: %+v", fc)
	}
	if fc.TopStall != "面档" || fc.TopMealTime != "午餐" {
		t.Fatalf("峰值档口/餐段不符: %+v", fc)
	}
	joined := strings.Join(fc.Suggestions, "|")
	if !strings.Contains(joined, "预计用餐 150 人次") || !strings.Contains(joined, "【午餐】为用餐高峰") || !strings.Contains(joined, "【卤味档】消费垫底") {
		t.Fatalf("建议不符: %s", joined)
	}

	// 无数据 → 2820
	s2, _ := newEduTestService(t, &model.EduMealRecord{})
	if _, err := s2.ForecastEduMeals("2026-11-16"); errx.CodeOf(err) != ErrCodeEduMealParam {
		t.Fatalf("空库预测应 2820，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 列表：日期过滤 + 倒序
	if list, err := s.GetEduMealRecords("2026-11-02"); err != nil || len(list) != 2 {
		t.Fatalf("按日过滤应 2 条: err=%v n=%d", err, len(list))
	}
	list, err := s.GetEduMealRecords("")
	if err != nil || len(list) != 5 || list[0].Date != "2026-11-10" {
		t.Fatalf("全量列表应 5 条且日期倒序: err=%v list=%+v", err, list)
	}

	// 存储码 2841：表缺失 → 保存/列表失败
	s3, _ := newEduTestService(t)
	if _, err := s3.SaveEduMealRecord(&model.EduMealRecord{Date: "2026-11-02", Stall: "面档", MealTime: "午餐", Count: 1}); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("缺表保存应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s3.GetEduMealRecords(""); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("缺表列表应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
