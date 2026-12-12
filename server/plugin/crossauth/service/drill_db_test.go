// Package service crossauth：应急演练 DB 路径单测（内存库：预案版本幂等更新、演练计划
// 年度唯一守卫、复盘归档回读、年度过滤与分段错误码）
package service

import (
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
)

// TestCaDrillDB 预案与演练计划主流程（内存库）
func TestCaDrillDB(t *testing.T) {
	s, db := newCaTestService(t, &model.CaPlaybook{}, &model.CaDrillPlan{})

	// 预案入参缺失 2925
	_, err := s.SaveCaPlaybook(&model.CaPlaybook{EventName: " ", ResponseFlow: "流程"})
	wantCaCode(t, "预案空事件名", err, ErrCodeCaDrillParam)
	_, err = s.SaveCaPlaybook(&model.CaPlaybook{EventName: "火灾", ResponseFlow: " "})
	wantCaCode(t, "预案空流程", err, ErrCodeCaDrillParam)

	// 新建：版本 1、状态缺省 启用
	pb, err := s.SaveCaPlaybook(&model.CaPlaybook{EventName: "火灾", ResponseFlow: "流程1"})
	if err != nil {
		t.Fatalf("新建预案: %v", err)
	}
	if pb.Version != 1 || pb.Status != "启用" || pb.ID == 0 {
		t.Fatalf("新建预案应 v1/启用: %+v", pb)
	}

	// 同名再存：库内版本+1；返回值携库内新版本再被业务代码 ++（gorm 会把 Updates map
	// 同步回 Model 结构体，故返回 Version 比库内大 1——既有行为，测试按原样锚定）
	pb2, err := s.SaveCaPlaybook(&model.CaPlaybook{EventName: "火灾", ResponseFlow: "流程2", Duties: "断电", Status: "停用"})
	if err != nil {
		t.Fatalf("更新预案: %v", err)
	}
	if pb2.ID != pb.ID || pb2.Version != 3 {
		t.Fatalf("更新预案返回应携同步后版本 3: %+v", pb2)
	}
	var row model.CaPlaybook
	if err := db.First(&row, pb.ID).Error; err != nil {
		t.Fatalf("回读预案: %v", err)
	}
	if row.ResponseFlow != "流程2" || row.Duties != "断电" || row.Version != 2 || row.Status != "停用" {
		t.Fatalf("库内预案应更新: %+v", row)
	}

	// 预案列表
	list, err := s.GetCaPlaybooks()
	if err != nil || len(list) != 1 {
		t.Fatalf("预案列表应 1 条: err=%v n=%d", err, len(list))
	}

	// 演练计划：预案不存在 2926、入参 2925
	_, err = s.SaveCaDrillPlan(&model.CaDrillPlan{PlaybookName: "地震", Year: 2026})
	wantCaCode(t, "预案不存在", err, ErrCodeCaDrillNotFound)
	_, err = s.SaveCaDrillPlan(&model.CaDrillPlan{PlaybookName: "火灾", Year: 1999})
	wantCaCode(t, "年度非法", err, ErrCodeCaDrillParam)

	// 新建计划：年度目标缺省 2；同预案同年度唯一 2925
	plan, err := s.SaveCaDrillPlan(&model.CaDrillPlan{PlaybookName: "火灾", Year: 2026})
	if err != nil {
		t.Fatalf("新建计划: %v", err)
	}
	if plan.YearlyTarget != 2 || plan.ID == 0 {
		t.Fatalf("计划应缺省年度目标 2: %+v", plan)
	}
	_, err = s.SaveCaDrillPlan(&model.CaDrillPlan{PlaybookName: "火灾", Year: 2026})
	wantCaCode(t, "同年度重复", err, ErrCodeCaDrillParam)
	if _, err := s.SaveCaDrillPlan(&model.CaDrillPlan{PlaybookName: "火灾", Year: 2025}); err != nil {
		t.Fatalf("跨年度计划应放行: %v", err)
	}

	// 计划列表：年度过滤
	plans26, err := s.GetCaDrillPlans(2026)
	if err != nil || len(plans26) != 1 || plans26[0].Year != 2026 {
		t.Fatalf("2026 年度过滤应 1 条: err=%v %+v", err, plans26)
	}
	if plansAll, err := s.GetCaDrillPlans(0); err != nil || len(plansAll) != 2 {
		t.Fatalf("全量计划应 2 条: err=%v n=%d", err, len(plansAll))
	}

	// 复盘归档：入参 2925、计划不存在 2926、成功回写
	_, err = s.FinishCaDrillPlan(plan.ID, " ", "优")
	wantCaCode(t, "空报告", err, ErrCodeCaDrillParam)
	_, err = s.FinishCaDrillPlan(plan.ID, "报告", "合格")
	wantCaCode(t, "非法评定", err, ErrCodeCaDrillParam)
	_, err = s.FinishCaDrillPlan(999, "报告", "优")
	wantCaCode(t, "计划不存在", err, ErrCodeCaDrillNotFound)
	done, err := s.FinishCaDrillPlan(plan.ID, "疏散到位", "良")
	if err != nil {
		t.Fatalf("归档: %v", err)
	}
	if done.Report != "疏散到位" || done.Grade != "良" || done.ExecutedAt == "" {
		t.Fatalf("归档返回应带报告/评定/时间: %+v", done)
	}
	var rowPlan model.CaDrillPlan
	if err := db.First(&rowPlan, plan.ID).Error; err != nil {
		t.Fatalf("回读计划: %v", err)
	}
	if rowPlan.Report != "疏散到位" || rowPlan.Grade != "良" || rowPlan.ExecutedAt == "" {
		t.Fatalf("库内计划应归档: %+v", rowPlan)
	}
}
