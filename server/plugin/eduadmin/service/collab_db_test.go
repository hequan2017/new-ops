// Package service eduadmin：跨校协同 DB 路径单测（data.OpenMemory 内存库注入：
// 共享资源落库校验、调度规则与容量状态流转、联合预算聚合与统筹建议、最佳实践列表；
// 缺表自然触发存储码 2841）
package service

import (
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestEduCollabDB 跨校协同主流程（内存库）
func TestEduCollabDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduShareResource{}, &model.EduJointBudget{}, &model.EduBestPractice{})

	// 参数校验 2828：资源名/归属校/类别/状态
	if _, err := s.SaveEduShareResource(&model.EduShareResource{ResourceName: " ", OwnerSchool: "甲校", Category: "课程"}); errx.CodeOf(err) != ErrCodeEduShareParam {
		t.Fatalf("资源名空白应 2828，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveEduShareResource(&model.EduShareResource{ResourceName: "x", OwnerSchool: " ", Category: "课程"}); errx.CodeOf(err) != ErrCodeEduShareParam {
		t.Fatalf("归属校空白应 2828，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveEduShareResource(&model.EduShareResource{ResourceName: "x", OwnerSchool: "甲校", Category: "实验室"}); errx.CodeOf(err) != ErrCodeEduShareParam {
		t.Fatalf("类别白名单外应 2828，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveEduShareResource(&model.EduShareResource{ResourceName: "x", OwnerSchool: "甲校", Category: "课程", Status: "封存"}); errx.CodeOf(err) != ErrCodeEduShareParam {
		t.Fatalf("状态白名单外应 2828，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 新建落库（默认状态可共享）
	res1 := &model.EduShareResource{ResourceName: "高光谱仪", Category: "设备", OwnerSchool: "甲校", Capacity: 2}
	if out, err := s.SaveEduShareResource(res1); err != nil || out.ID == 0 {
		t.Fatalf("造资源: err=%v out=%+v", err, out)
	}
	var row model.EduShareResource
	if err := db.First(&row, res1.ID).Error; err != nil || row.Status != "可共享" || row.Capacity != 2 {
		t.Fatalf("资源应落库: err=%v row=%+v", err, row)
	}

	// 调度：资源不存在 2829 / 归属校自用 2828 / 申请校空白 2828
	if _, err := s.ScheduleEduShareResource(999, "乙校"); errx.CodeOf(err) != ErrCodeEduShareNotFound {
		t.Fatalf("调度不存在资源应 2829，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.ScheduleEduShareResource(res1.ID, "甲校"); errx.CodeOf(err) != ErrCodeEduShareParam {
		t.Fatalf("归属校自用应 2828，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.ScheduleEduShareResource(res1.ID, " "); errx.CodeOf(err) != ErrCodeEduShareParam {
		t.Fatalf("申请校空白应 2828，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 调度成功：容量 2→1 仍可共享；1→0 转占用；占用后再调度 2828
	out, err := s.ScheduleEduShareResource(res1.ID, "乙校")
	if err != nil || out.Capacity != 1 || out.Status != "可共享" {
		t.Fatalf("首次调度应 2→1 可共享: err=%v out=%+v", err, out)
	}
	out, err = s.ScheduleEduShareResource(res1.ID, "乙校")
	if err != nil || out.Capacity != 0 || out.Status != "占用" {
		t.Fatalf("二次调度应 1→0 转占用: err=%v out=%+v", err, out)
	}
	if _, err := s.ScheduleEduShareResource(res1.ID, "乙校"); errx.CodeOf(err) != ErrCodeEduShareParam {
		t.Fatalf("占用后再调度应 2828，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if err := db.First(&row, res1.ID).Error; err != nil || row.Capacity != 0 || row.Status != "占用" {
		t.Fatalf("状态流转应落库: err=%v row=%+v", err, row)
	}

	// 资源列表（类别过滤）
	if _, err := s.SaveEduShareResource(&model.EduShareResource{ResourceName: "云课程", Category: "课程", OwnerSchool: "乙校", Capacity: 5}); err != nil {
		t.Fatalf("造课程资源: %v", err)
	}
	if list, err := s.GetEduShareResources("设备"); err != nil || len(list) != 1 {
		t.Fatalf("设备类别应 1 条: err=%v n=%d", err, len(list))
	}
	if list, err := s.GetEduShareResources(""); err != nil || len(list) != 2 {
		t.Fatalf("不过滤应 2 条: err=%v n=%d", err, len(list))
	}

	// 联合预算：年度校验 2828 / 无数据 2829 / 聚合与统筹建议
	if _, err := s.AnalyzeEduJointBudget(1999); errx.CodeOf(err) != ErrCodeEduShareParam {
		t.Fatalf("年度缺失应 2828，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.AnalyzeEduJointBudget(2025); errx.CodeOf(err) != ErrCodeEduShareNotFound {
		t.Fatalf("无数据年度应 2829，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	for _, jb := range []*model.EduJointBudget{
		{School: "甲校", Year: 2025, Amount: 600},
		{School: "乙校", Year: 2025, Amount: 300},
		{School: "丙校", Year: 2025, Amount: 100},
	} {
		if err := db.Create(jb).Error; err != nil {
			t.Fatalf("造联合预算 %s: %v", jb.School, err)
		}
	}
	report, err := s.AnalyzeEduJointBudget(2025)
	if err != nil {
		t.Fatalf("联合预算分析: %v", err)
	}
	if report.Total != 1000 || report.SchoolTotals["甲校"] != 600 || report.SchoolTotals["丙校"] != 100 {
		t.Fatalf("聚合口径不符: %+v", report)
	}
	if report.Proposal["甲校"] != 600 || report.Proposal["乙校"] != 300 || report.Proposal["丙校"] != 100 {
		t.Fatalf("统筹建议应保持原占比: %+v", report.Proposal)
	}
	if !strings.Contains(report.Summary, "统筹建议") {
		t.Fatalf("摘要不符: %s", report.Summary)
	}

	// 最佳实践列表（类别过滤）
	for _, bp := range []*model.EduBestPractice{
		{Title: "跨校联合备课指南", Category: "培训材料", Content: "备课流程"},
		{Title: "实验室共享运维最佳实践", Category: "最佳实践", Content: "运维要点"},
	} {
		if err := db.Create(bp).Error; err != nil {
			t.Fatalf("造最佳实践 %s: %v", bp.Title, err)
		}
	}
	if list, err := s.GetEduBestPractices("培训材料"); err != nil || len(list) != 1 {
		t.Fatalf("培训材料应 1 条: err=%v n=%d", err, len(list))
	}
	if list, err := s.GetEduBestPractices(""); err != nil || len(list) != 2 {
		t.Fatalf("不过滤应 2 条: err=%v n=%d", err, len(list))
	}

	// 存储码 2841：未迁移 edu_share_resource 表，落库失败自然触发
	s2, _ := newEduTestService(t)
	if _, err := s2.SaveEduShareResource(&model.EduShareResource{ResourceName: "x", OwnerSchool: "甲校", Category: "课程"}); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("缺表保存应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
