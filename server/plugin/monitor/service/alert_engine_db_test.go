// Package service monitor：告警引擎 DB 路径单测（内存库：规则列表读取、采样点读取、
// 触发落库/静默去重/恢复落库、停用规则不评估；端口探活与钉钉推送不真实调用）。
package service

import (
	"testing"
	"time"

	"gorm.io/gorm"

	assetModel "github.com/hequan2017/new-ops/server/plugin/asset/model"
	"github.com/hequan2017/new-ops/server/plugin/monitor/model"
)

// monitorSeedMetrics 批量造采样点（分块规避单语句参数上限；造数辅助，供引擎与采集器用例共用）
func monitorSeedMetrics(t *testing.T, db *gorm.DB, rows []model.MonitorMetric) {
	t.Helper()
	for i := 0; i < len(rows); i += 500 {
		end := i + 500
		if end > len(rows) {
			end = len(rows)
		}
		if err := db.Create(rows[i:end]).Error; err != nil {
			t.Fatalf("造采样点: %v", err)
		}
	}
}

// TestMonitorEvalMetricRuleDB 指标规则评估全链路（内存库）：
// 采样不足不触发 → 连续超阈值触发落库（摘要含资产名拼装）→ 静默窗口去重 → 回落恢复 →
// 恢复后（窗口内）再次超阈值允许新触发
func TestMonitorEvalMetricRuleDB(t *testing.T) {
	base, db := newMonitorTestBase(t,
		&model.MonitorAlertRule{}, &model.MonitorAlertEvent{}, &model.MonitorMetric{}, &assetModel.AssetHost{})
	s := &MonitorService{base}

	now := time.Now()
	// 资产（供告警摘要拼装）与启用的指标规则
	h := &assetModel.AssetHost{Hostname: "host-1", IP: "10.0.0.1"}
	if err := db.Create(h).Error; err != nil {
		t.Fatalf("造资产: %v", err)
	}
	rule := &model.MonitorAlertRule{
		AssetID: h.ID, Type: model.RuleTypeMetric, MetricName: model.MetricCPUPercent,
		Operator: model.OpGT, Threshold: 80, Duration: 3, SilenceMin: 30, Enabled: true,
	}
	if err := db.Create(rule).Error; err != nil {
		t.Fatalf("造规则: %v", err)
	}

	// 采样不足（2/3）→ 不触发
	monitorSeedMetrics(t, db, []model.MonitorMetric{
		{AssetID: h.ID, Name: model.MetricCPUPercent, Value: 90, TS: now.Add(-2 * time.Minute)},
		{AssetID: h.ID, Name: model.MetricCPUPercent, Value: 91, TS: now.Add(-1 * time.Minute)},
	})
	s.evalMetricRule(rule)
	var n int64
	if err := db.Model(&model.MonitorAlertEvent{}).Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("采样不足不应触发: err=%v n=%d", err, n)
	}

	// 第 3 点到位 → 连续 3 点超阈值触发，事件带资产名/IP 拼装摘要
	monitorSeedMetrics(t, db, []model.MonitorMetric{
		{AssetID: h.ID, Name: model.MetricCPUPercent, Value: 95, TS: now},
	})
	s.evalMetricRule(rule)
	var evs []model.MonitorAlertEvent
	if err := db.Order("id").Find(&evs).Error; err != nil {
		t.Fatalf("查事件: %v", err)
	}
	if len(evs) != 1 {
		t.Fatalf("应触发 1 条事件: n=%d", len(evs))
	}
	if evs[0].RuleID != rule.ID || evs[0].AssetID != h.ID || evs[0].Value != 95 {
		t.Fatalf("事件字段不符: %+v", evs[0])
	}
	if want := "[白泽告警] host-1(10.0.0.1) cpu_percent > 80.00（当前 95.00，连续 3 次）"; evs[0].Summary != want {
		t.Fatalf("摘要应含资产名拼装: got %q want %q", evs[0].Summary, want)
	}
	if evs[0].ResolvedAt != nil || evs[0].Notified {
		t.Fatalf("新事件应为未恢复未通知: %+v", evs[0])
	}

	// 再评估 → 静默窗口内已有未恢复事件，不重复触发
	s.evalMetricRule(rule)
	if err := db.Model(&model.MonitorAlertEvent{}).Count(&n).Error; err != nil || n != 1 {
		t.Fatalf("静默窗口内不应重复触发: err=%v n=%d", err, n)
	}

	// 阈值回落（最新 3 点含不满足点）→ 恢复事件（resolved_at 回写）
	monitorSeedMetrics(t, db, []model.MonitorMetric{
		{AssetID: h.ID, Name: model.MetricCPUPercent, Value: 50, TS: now.Add(time.Minute)},
	})
	s.evalMetricRule(rule)
	var ev model.MonitorAlertEvent
	if err := db.First(&ev, evs[0].ID).Error; err != nil || ev.ResolvedAt == nil {
		t.Fatalf("回落应恢复事件: err=%v ev=%+v", err, ev)
	}

	// 恢复后（仍在静默窗口内）再次连续超阈值 → 去重只看未恢复，应允许新触发
	monitorSeedMetrics(t, db, []model.MonitorMetric{
		{AssetID: h.ID, Name: model.MetricCPUPercent, Value: 96, TS: now.Add(3 * time.Minute)},
		{AssetID: h.ID, Name: model.MetricCPUPercent, Value: 97, TS: now.Add(4 * time.Minute)},
		{AssetID: h.ID, Name: model.MetricCPUPercent, Value: 98, TS: now.Add(5 * time.Minute)},
	})
	s.evalMetricRule(rule)
	if err := db.Model(&model.MonitorAlertEvent{}).Count(&n).Error; err != nil || n != 2 {
		t.Fatalf("恢复后再次超阈值应新触发: err=%v n=%d", err, n)
	}
}

// TestMonitorEvalAllRulesDB 全量评估：停用规则不参与（enabled 过滤原样），仅启用规则触发
func TestMonitorEvalAllRulesDB(t *testing.T) {
	base, db := newMonitorTestBase(t,
		&model.MonitorAlertRule{}, &model.MonitorAlertEvent{}, &model.MonitorMetric{}, &assetModel.AssetHost{})
	s := &MonitorService{base}

	now := time.Now()
	on := &model.MonitorAlertRule{
		AssetID: 1, Type: model.RuleTypeMetric, MetricName: model.MetricCPUPercent,
		Operator: model.OpGT, Threshold: 80, Duration: 3, Enabled: true,
	}
	off := &model.MonitorAlertRule{
		AssetID: 2, Type: model.RuleTypeMetric, MetricName: model.MetricCPUPercent,
		Operator: model.OpGT, Threshold: 80, Duration: 3, Enabled: false,
	}
	if err := db.Create(on).Error; err != nil {
		t.Fatalf("造启用规则: %v", err)
	}
	if err := db.Create(off).Error; err != nil {
		t.Fatalf("造停用规则: %v", err)
	}
	// 模型 Enabled 带 default:true，gorm Create 跳过零值会把 false 落成 true——造数须显式回写
	if err := db.Model(off).Update("enabled", false).Error; err != nil {
		t.Fatalf("停用规则回写: %v", err)
	}
	// 两资产数据一致（资产 2 无对应资产行，摘要走「资产#ID」兜底，同样不影响触发）
	monitorSeedMetrics(t, db, []model.MonitorMetric{
		{AssetID: 1, Name: model.MetricCPUPercent, Value: 90, TS: now.Add(-2 * time.Minute)},
		{AssetID: 1, Name: model.MetricCPUPercent, Value: 91, TS: now.Add(-1 * time.Minute)},
		{AssetID: 1, Name: model.MetricCPUPercent, Value: 92, TS: now},
		{AssetID: 2, Name: model.MetricCPUPercent, Value: 95, TS: now.Add(-2 * time.Minute)},
		{AssetID: 2, Name: model.MetricCPUPercent, Value: 96, TS: now.Add(-1 * time.Minute)},
		{AssetID: 2, Name: model.MetricCPUPercent, Value: 97, TS: now},
	})
	s.EvalAllRules()

	var evs []model.MonitorAlertEvent
	if err := db.Find(&evs).Error; err != nil {
		t.Fatalf("查事件: %v", err)
	}
	if len(evs) != 1 || evs[0].RuleID != on.ID {
		t.Fatalf("仅启用规则应触发 1 条: %+v", evs)
	}
}
