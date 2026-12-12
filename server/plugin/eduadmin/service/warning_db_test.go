// Package service eduadmin：办学预警 DB 路径单测（data.OpenMemory 内存库：
// 空库拒绝/指标校验/阈值双向扫描分级/幂等再扫/同名同年更新/列表过滤/存储码 2841）
package service

import (
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestEduWarningDB 办学预警主流程（内存库）
func TestEduWarningDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduRunIndex{}, &model.EduRunAlert{})

	// 空库扫描 → 2826
	if _, _, err := s.ScanEduRunWarning(); errx.CodeOf(err) != ErrCodeEduRunParam {
		t.Fatalf("空库扫描应 2826，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 指标校验 → 2826
	if _, err := s.SaveEduRunIndex(&model.EduRunIndex{Name: "  ", Year: 2026, Threshold: 0.9}); errx.CodeOf(err) != ErrCodeEduRunParam {
		t.Fatalf("指标名缺失应 2826，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveEduRunIndex(&model.EduRunIndex{Name: "就业率", Year: 2026, Threshold: 0}); errx.CodeOf(err) != ErrCodeEduRunParam {
		t.Fatalf("阈值缺失应 2826，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 造指标：高（0.7/0.9）、中（0.86/0.95）、达标（0.95/0.9）
	for _, idx := range []model.EduRunIndex{
		{Name: "就业率", Year: 2026, Value: 0.7, Threshold: 0.9, HigherBetter: true},
		{Name: "招生完成率", Year: 2026, Value: 0.86, Threshold: 0.95, HigherBetter: true},
		{Name: "经费到位率", Year: 2026, Value: 0.95, Threshold: 0.9, HigherBetter: true},
	} {
		if _, err := s.SaveEduRunIndex(&idx); err != nil {
			t.Fatalf("存指标 %s: %v", idx.Name, err)
		}
	}
	// 阈值未配置（≤0）→ 扫描不触发（入库侧校验拒绝，故直接落库造数）
	noThreshold := &model.EduRunIndex{Name: "无阈值指标", Year: 2026, Value: 0.1, Threshold: 0, HigherBetter: true}
	if err := db.Create(noThreshold).Error; err != nil {
		t.Fatalf("造无阈值指标: %v", err)
	}

	// 扫描 → 2 条预警（高/中）+ 报告
	alerts, report, err := s.ScanEduRunWarning()
	if err != nil || len(alerts) != 2 {
		t.Fatalf("扫描应得 2 条预警: err=%v alerts=%+v", err, alerts)
	}
	if alerts[0].IndexName != "就业率" || alerts[0].Level != "高" {
		t.Fatalf("就业率应高级预警: %+v", alerts[0])
	}
	if alerts[1].IndexName != "招生完成率" || alerts[1].Level != "中" {
		t.Fatalf("招生完成率应中级预警: %+v", alerts[1])
	}
	if !strings.Contains(report, "2 项") || !strings.Contains(report, "订单班") || !strings.Contains(report, "生源基地") {
		t.Fatalf("报告模板不符: %s", report)
	}

	// 幂等：再扫 → 0 新增
	if alerts2, _, err := s.ScanEduRunWarning(); err != nil || len(alerts2) != 0 {
		t.Fatalf("再扫应幂等 0 新增: err=%v alerts=%+v", err, alerts2)
	}
	var alertRows int64
	db.Model(&model.EduRunAlert{}).Count(&alertRows)
	if alertRows != 2 {
		t.Fatalf("预警应只落库 2 行: %d", alertRows)
	}

	// 同名同年保存 → 幂等更新（仅更新列落库）
	if _, err := s.SaveEduRunIndex(&model.EduRunIndex{Name: "就业率", Year: 2026, Value: 0.88, Threshold: 0.9, HigherBetter: false}); err != nil {
		t.Fatalf("同名同年再存: %v", err)
	}
	var idxRow model.EduRunIndex
	if err := db.Where("name = ? AND year = ?", "就业率", 2026).First(&idxRow).Error; err != nil || idxRow.Value != 0.88 || idxRow.HigherBetter {
		t.Fatalf("指标应幂等更新: err=%v row=%+v", err, idxRow)
	}

	// 列表：年度过滤 / 预警倒序
	if list, err := s.GetEduRunIndexes(2026); err != nil || len(list) != 4 {
		t.Fatalf("2026 指标应 4 条: err=%v n=%d", err, len(list))
	}
	if list, err := s.GetEduRunIndexes(2025); err != nil || len(list) != 0 {
		t.Fatalf("2025 指标应 0 条: err=%v n=%d", err, len(list))
	}
	if list, err := s.GetEduRunAlerts(2026); err != nil || len(list) != 2 || list[0].ID < list[1].ID {
		t.Fatalf("预警列表应 2 条且倒序: err=%v list=%+v", err, list)
	}

	// 存储码 2841：预警表缺失 → 查重按未存在 → 落库预警失败
	s2, db2 := newEduTestService(t, &model.EduRunIndex{})
	trigger := &model.EduRunIndex{Name: "就业率", Year: 2026, Value: 0.5, Threshold: 0.9, HigherBetter: true}
	if err := db2.Create(trigger).Error; err != nil {
		t.Fatalf("造触发指标: %v", err)
	}
	_, _, err = s2.ScanEduRunWarning()
	wantEduCode(t, "缺 edu_run_alert 表的落库", err, ErrCodeEduStore)

	// 存储码 2841：指标表缺失 → 扫描/新建失败
	s3, _ := newEduTestService(t)
	if _, _, err := s3.ScanEduRunWarning(); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("缺 edu_run_index 表扫描应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s3.SaveEduRunIndex(&model.EduRunIndex{Name: "就业率", Year: 2026, Value: 0.5, Threshold: 0.9}); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("缺表新建指标应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
