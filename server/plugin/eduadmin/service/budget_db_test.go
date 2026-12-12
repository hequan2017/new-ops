// Package service eduadmin：智能预算 DB 路径单测（data.OpenMemory 内存库注入：
// 预算新建/同年同部门幂等改额、年度过滤列表、部门同比趋势、最近年度分配建议；缺表自然触发存储码 2841）
package service

import (
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// eduBudgetAmountByDept 从建议列表按部门取金额
func eduBudgetAmountByDept(list []deptAmount, dept string) float64 {
	for _, d := range list {
		if d.Dept == dept {
			return d.Amount
		}
	}
	return -1
}

// TestEduBudgetDB 智能预算主流程（内存库）
func TestEduBudgetDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduBudget{})

	// 参数缺失 2812：部门/年度越界/同比与建议入参
	if _, err := s.SaveEduBudget(&model.EduBudget{Year: 2025, Amount: 100}); errx.CodeOf(err) != ErrCodeEduBudgetParam {
		t.Fatalf("部门缺失应 2812，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveEduBudget(&model.EduBudget{Dept: "计算机学院", Amount: 100}); errx.CodeOf(err) != ErrCodeEduBudgetParam {
		t.Fatalf("年度缺失应 2812，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveEduBudget(&model.EduBudget{Dept: "x", Year: 1999, Amount: 1}); errx.CodeOf(err) != ErrCodeEduBudgetParam {
		t.Fatalf("年度越界应 2812，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.AnalyzeEduBudget(" "); errx.CodeOf(err) != ErrCodeEduBudgetParam {
		t.Fatalf("部门空白应 2812，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SuggestEduBudget(0); errx.CodeOf(err) != ErrCodeEduBudgetParam {
		t.Fatalf("总预算非正应 2812，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 空库：无历史 2812（MAX(year) 扫描失败与空表同判——保持原控制流）
	if _, err := s.SuggestEduBudget(1000); errx.CodeOf(err) != ErrCodeEduBudgetParam {
		t.Fatalf("空库建议应 2812，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 新建落库
	if _, err := s.SaveEduBudget(&model.EduBudget{Dept: "计算机学院", Year: 2023, Amount: 80}); err != nil {
		t.Fatalf("造 2023 预算: %v", err)
	}
	b2 := &model.EduBudget{Dept: "计算机学院", Year: 2024, Amount: 100}
	if _, err := s.SaveEduBudget(b2); err != nil {
		t.Fatalf("造 2024 预算: %v", err)
	}
	if _, err := s.SaveEduBudget(&model.EduBudget{Dept: "外国语学院", Year: 2024, Amount: 50}); err != nil {
		t.Fatalf("造外语 2024 预算: %v", err)
	}

	// 同年同部门幂等改额（复用既有行，行数不变）
	again := &model.EduBudget{Dept: "计算机学院", Year: 2024, Amount: 110}
	if got, err := s.SaveEduBudget(again); err != nil || got.ID != b2.ID {
		t.Fatalf("同年同部门应复用既有行: err=%v got=%+v", err, got)
	}
	var row model.EduBudget
	if err := db.First(&row, b2.ID).Error; err != nil || row.Amount != 110 {
		t.Fatalf("改额应落库: err=%v row=%+v", err, row)
	}

	// 列表：年过滤 + 年/部门升序（sqlite 按字节序，外 < 计）
	if list, err := s.GetEduBudgets(0); err != nil || len(list) != 3 ||
		list[0].Year != 2023 || list[1].Dept != "外国语学院" || list[2].Dept != "计算机学院" {
		t.Fatalf("全量列表应按年/部门升序: err=%v list=%+v", err, list)
	}
	if list, err := s.GetEduBudgets(2024); err != nil || len(list) != 2 {
		t.Fatalf("2024 年应 2 条: err=%v n=%d", err, len(list))
	}
	if list, err := s.GetEduBudgets(2030); err != nil || len(list) != 0 {
		t.Fatalf("无数据年度应空: err=%v n=%d", err, len(list))
	}

	// 同比分析：2024（110，幂等改额后）相对 2023（80）增长 0.375→0.38
	trend, err := s.AnalyzeEduBudget("计算机学院")
	if err != nil || len(trend) != 2 {
		t.Fatalf("同比应 2 个年度: err=%v trend=%+v", err, trend)
	}
	if trend[1].Growth != 0.38 {
		t.Fatalf("2024 同比应 0.38: %+v", trend[1])
	}
	if _, err := s.AnalyzeEduBudget("不存在部门"); errx.CodeOf(err) != ErrCodeEduBudgetParam {
		t.Fatalf("无数据部门应 2812，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 分配建议：最近年度 2024（计算机 110 / 外语 50）按占比缩放至 1000
	out, err := s.SuggestEduBudget(1000)
	if err != nil || len(out) != 2 {
		t.Fatalf("建议应 2 部门: err=%v out=%+v", err, out)
	}
	if got := eduBudgetAmountByDept(out, "计算机学院"); got != 690 {
		t.Fatalf("计算机学院应 690: %+v", out)
	}
	if got := eduBudgetAmountByDept(out, "外国语学院"); got != 310 {
		t.Fatalf("外国语学院应 310: %+v", out)
	}

	// 最近年度金额全为 0 → 2812（最近年度无可分配预算）
	if err := db.Create(&model.EduBudget{Year: 2099, Dept: "筹备处", Amount: 0}).Error; err != nil {
		t.Fatalf("造零预算: %v", err)
	}
	if _, err := s.SuggestEduBudget(1000); errx.CodeOf(err) != ErrCodeEduBudgetParam {
		t.Fatalf("零预算年度应 2812，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 存储码 2841：未迁移 edu_budget 表，查找失败走新建后落库失败自然触发
	s2, _ := newEduTestService(t)
	if _, err := s2.SaveEduBudget(&model.EduBudget{Dept: "x", Year: 2025, Amount: 1}); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("缺表保存应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
