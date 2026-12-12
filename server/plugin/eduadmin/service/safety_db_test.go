// Package service eduadmin：校园安防-环境监测 DB 路径单测（data.OpenMemory 内存库注入：
// 类型/监测点/采集时间校验 2823、读数落库、中/高自动告警与建议文案、列表过滤分页、存储码 2841 透出）
package service

import (
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestEduSafetyDB 校园安防-环境监测主流程（内存库）
func TestEduSafetyDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduEnvReading{}, &model.EduEnvAlert{})

	// 入参校验 → 2823：类型白名单外 / 监测点或指标缺失 / 采集时间缺失
	if _, err := s.SaveEduEnvReading(&model.EduEnvReading{Type: "噪音", Location: "教学楼", Metric: "分贝", RecordedAt: "2026-01-01 08:00"}); errx.CodeOf(err) != ErrCodeEduEnvParam {
		t.Fatalf("类型白名单外应 2823，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveEduEnvReading(&model.EduEnvReading{Type: "空气", Location: " ", Metric: "PM2.5", RecordedAt: "2026-01-01 08:00"}); errx.CodeOf(err) != ErrCodeEduEnvParam {
		t.Fatalf("监测点缺失应 2823，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveEduEnvReading(&model.EduEnvReading{Type: "空气", Location: "教学楼", Metric: "", RecordedAt: "2026-01-01 08:00"}); errx.CodeOf(err) != ErrCodeEduEnvParam {
		t.Fatalf("指标缺失应 2823，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveEduEnvReading(&model.EduEnvReading{Type: "水质", Location: "第二水房", Metric: "浊度", RecordedAt: ""}); errx.CodeOf(err) != ErrCodeEduEnvParam {
		t.Fatalf("采集时间缺失应 2823，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 正常读数（低于 0.8×阈值）→ 只落读数，不产生告警
	normal := &model.EduEnvReading{Type: "空气", Location: "教学楼", Metric: "PM2.5", Value: 10, Threshold: 100, RecordedAt: "2026-01-01 08:00"}
	if _, err := s.SaveEduEnvReading(normal); err != nil || normal.ID == 0 {
		t.Fatalf("登记正常读数: err=%v id=%d", err, normal.ID)
	}
	// 中档（0.8×阈值≤值≤阈值）→ 自动告警 + 空气建议模板
	mid := &model.EduEnvReading{Type: "空气", Location: "实验楼", Metric: "CO2", Value: 85, Threshold: 100, RecordedAt: "2026-01-01 09:00"}
	if _, err := s.SaveEduEnvReading(mid); err != nil {
		t.Fatalf("登记中档读数: %v", err)
	}
	// 高档（超阈值）→ 自动告警，ReadingId 关联读数，建议含【空气-高】
	high := &model.EduEnvReading{Type: "空气", Location: "图书馆", Metric: "PM2.5", Value: 120, Threshold: 100, RecordedAt: "2026-01-01 10:00"}
	if _, err := s.SaveEduEnvReading(high); err != nil {
		t.Fatalf("登记高档读数: %v", err)
	}
	var alertRows []model.EduEnvAlert
	if err := db.Order("id ASC").Find(&alertRows).Error; err != nil || len(alertRows) != 2 {
		t.Fatalf("应自动落 2 条告警: err=%v n=%d", err, len(alertRows))
	}
	if alertRows[0].Level != "中" || alertRows[0].ReadingId != mid.ID || !strings.Contains(alertRows[0].Advice, "【空气-中】") {
		t.Fatalf("中档告警口径不符: %+v", alertRows[0])
	}
	if alertRows[1].Level != "高" || alertRows[1].ReadingId != high.ID || alertRows[1].Value != 120 || !strings.Contains(alertRows[1].Advice, "【空气-高】") {
		t.Fatalf("高档告警口径不符: %+v", alertRows[1])
	}
	// 水质高档建议模板
	water := &model.EduEnvReading{Type: "水质", Location: "第二水房", Metric: "浊度", Value: 5, Threshold: 1, RecordedAt: "2026-01-01 11:00"}
	if _, err := s.SaveEduEnvReading(water); err != nil {
		t.Fatalf("登记水质读数: %v", err)
	}
	var waterAlert model.EduEnvAlert
	if err := db.Where("type = ?", "水质").First(&waterAlert).Error; err != nil || !strings.Contains(waterAlert.Advice, "【水质-高】") {
		t.Fatalf("水质告警建议口径不符: err=%v row=%+v", err, waterAlert)
	}

	// 读数列表：类型白名单外 → 2823；类型过滤 + 分页归一 + 倒序
	if _, _, err := s.GetEduEnvReadings("噪音", 1, 20); errx.CodeOf(err) != ErrCodeEduEnvParam {
		t.Fatalf("列表类型白名单外应 2823，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	list, total, err := s.GetEduEnvReadings("空气", 0, 999)
	if err != nil || total != 3 || len(list) != 3 || list[0].ID < list[2].ID {
		t.Fatalf("空气读数应 3 条且倒序: err=%v total=%d", err, total)
	}
	if list, total, err = s.GetEduEnvReadings("", 1, 2); err != nil || total != 4 || len(list) != 2 {
		t.Fatalf("全域 pageSize=2 应 total=4 取 2 条: err=%v total=%d n=%d", err, total, len(list))
	}

	// 告警列表：倒序近 500 条
	alerts, err := s.GetEduEnvAlerts()
	if err != nil || len(alerts) != 3 || alerts[0].Type != "水质" {
		t.Fatalf("告警列表应 3 条且倒序: err=%v n=%d", err, len(alerts))
	}

	// 存储码 2841 自然触发：不迁移表
	s2, _ := newEduTestService(t)
	if _, err := s2.GetEduEnvAlerts(); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("查表失败应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s2.SaveEduEnvReading(&model.EduEnvReading{Type: "空气", Location: "x", Metric: "y", RecordedAt: "z"}); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("落表失败应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
