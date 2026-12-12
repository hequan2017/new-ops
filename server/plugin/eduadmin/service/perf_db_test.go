// Package service eduadmin：绩效考评 DB 路径单测（data.OpenMemory 内存库注入：
// 绩效数据保存校验/多条均值聚合报告/同年同人幂等覆盖/列表过滤分页/存储码 2841）
package service

import (
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/global"
	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// eduPerfRow 造绩效数据行模板
func eduPerfRow(name, staffType string, year, hours int, tScore, rScore, sScore float64) *model.EduPerfRecord {
	return &model.EduPerfRecord{
		StaffName: name, StaffType: staffType, Year: year,
		TeachingHours: float64(hours), TeachingScore: tScore, ResearchScore: rScore, ServiceScore: sScore,
	}
}

// eduPerfReportRow 重读绩效报告
func eduPerfReportRow(t *testing.T, db *gorm.DB, id uint) model.EduPerfReport {
	t.Helper()
	var report model.EduPerfReport
	if err := db.First(&report, id).Error; err != nil {
		t.Fatalf("重读绩效报告: %v", err)
	}
	return report
}

// TestEduPerfDB 绩效考评主流程（内存库）
func TestEduPerfDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduPerfRecord{}, &model.EduPerfReport{})

	// 保存校验：姓名空白 → 2809；类型白名单外 → 2809
	if _, err := s.SaveEduPerfRecord(eduPerfRow("  ", "教师", 2025, 160, 90, 80, 70)); errx.CodeOf(err) != ErrCodeEduPerfParam {
		t.Fatalf("姓名空白应 2809，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveEduPerfRecord(eduPerfRow("王教授", "外聘", 2025, 160, 90, 80, 70)); errx.CodeOf(err) != ErrCodeEduPerfParam {
		t.Fatalf("类型白名单外应 2809，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 新建落库；更新不存在的 ID → 2810；正常更新列落库
	rec, err := s.SaveEduPerfRecord(eduPerfRow("王教授", "教师", 2025, 160, 90, 80, 70))
	if err != nil || rec.ID == 0 {
		t.Fatalf("新建绩效数据: err=%v rec=%+v", err, rec)
	}
	if _, err := s.SaveEduPerfRecord(&model.EduPerfRecord{
		GVA_MODEL: global.GVA_MODEL{ID: 9999}, StaffName: "王教授", StaffType: "教师", Year: 2025,
	}); errx.CodeOf(err) != ErrCodeEduPerfNotFound {
		t.Fatalf("更新不存在绩效数据应 2810，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	rec.TeachingHours = 80
	if _, err := s.SaveEduPerfRecord(rec); err != nil {
		t.Fatalf("更新绩效数据: %v", err)
	}
	var row model.EduPerfRecord
	if err := db.First(&row, rec.ID).Error; err != nil || row.TeachingHours != 80 {
		t.Fatalf("更新列应落库: err=%v row=%+v", err, row)
	}
	rec.TeachingHours = 160
	if _, err := s.SaveEduPerfRecord(rec); err != nil {
		t.Fatalf("还原绩效数据: %v", err)
	}

	// 报告生成：姓名空白/年度越界 → 2809；无数据 → 2810
	if _, err := s.GeneratePerfReport(" ", 2025); errx.CodeOf(err) != ErrCodeEduPerfParam {
		t.Fatalf("姓名空白应 2809，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.GeneratePerfReport("王教授", 2999); errx.CodeOf(err) != ErrCodeEduPerfParam {
		t.Fatalf("年度越界应 2809，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.GeneratePerfReport("李讲师", 2025); errx.CodeOf(err) != ErrCodeEduPerfNotFound {
		t.Fatalf("无数据应 2810，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 单条生成：0.5*90*1+0.3*80+0.2*70 = 83 → 良好；报告落库
	report, err := s.GeneratePerfReport("王教授", 2025)
	if err != nil || report.ID == 0 || report.TotalScore != 83 || report.Grade != "良好" {
		t.Fatalf("报告应 83 分良好: err=%v report=%+v", err, report)
	}
	saved := eduPerfReportRow(t, db, report.ID)
	if saved.TotalScore != 83 || !strings.Contains(saved.ReportText, "等级 良好") {
		t.Fatalf("报告应落库: %+v", saved)
	}

	// 多条记录取均值聚合：追加 80 学时同分记录 → 折算 0.75 → 0.5*90*0.75+24+14 = 71.75
	if _, err := s.SaveEduPerfRecord(eduPerfRow("王教授", "教师", 2025, 80, 90, 80, 70)); err != nil {
		t.Fatalf("追加绩效数据: %v", err)
	}
	again, err := s.GeneratePerfReport("王教授", 2025)
	if err != nil || again.ID != report.ID {
		t.Fatalf("同年同人应幂等覆盖同一行: err=%v report=%+v", err, again)
	}
	if saved = eduPerfReportRow(t, db, report.ID); saved.TotalScore != 71.75 {
		t.Fatalf("覆盖后库内应 71.75: %+v", saved)
	}

	// 列表：姓名模糊+年度过滤、倒序、分页钳位
	records, total, err := s.GetEduPerfRecords("王教授", 2025, 1, 1)
	if err != nil || total != 2 || len(records) != 1 {
		t.Fatalf("绩效数据应 2 总数/1 每页: err=%v total=%d", err, total)
	}
	if records[0].ID <= 0 {
		t.Fatalf("列表应 id 倒序: %+v", records)
	}
	if _, total, err = s.GetEduPerfRecords("", 2024, 0, 999); err != nil || total != 0 {
		t.Fatalf("年度过滤应 0 条: err=%v total=%d", err, total)
	}
	reports, total, err := s.GetEduPerfReports("", 2025, 1, 20)
	if err != nil || total != 1 || len(reports) != 1 {
		t.Fatalf("报告列表应 1 条: err=%v total=%d", err, total)
	}

	// 存储码 2841：报告表未迁移 → 查报告走新建路径仍落库失败
	s2, _ := newEduTestService(t, &model.EduPerfRecord{})
	if _, err := s2.SaveEduPerfRecord(eduPerfRow("赵讲师", "教师", 2025, 160, 90, 80, 70)); err != nil {
		t.Fatalf("s2 造绩效数据: %v", err)
	}
	if _, err := s2.GeneratePerfReport("赵讲师", 2025); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("报告表缺失应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
