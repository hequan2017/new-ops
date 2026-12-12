// Package service monitor：告警规则与事件 DB 路径单测（data.OpenMemory 内存库注入）：
// 规则增删改查（id 倒序 / Limit 500 / 软删除）、事件分页（时间范围过滤 + 分页 scope 执行期默认值）、
// 导出（fired_at 倒序 / Limit 10000）、存储错误统一分段码。
package service

import (
	"testing"
	"time"

	"github.com/hequan2017/new-ops/server/model/common/request"
	"github.com/hequan2017/new-ops/server/plugin/monitor/model"
)

// monitorSeedAlertRule 落一条指标规则（造数辅助）
func monitorSeedAlertRule(t *testing.T, s *MonitorService, assetID uint) *model.MonitorAlertRule {
	t.Helper()
	r := &model.MonitorAlertRule{
		AssetID: assetID, Type: model.RuleTypeMetric, MetricName: model.MetricCPUPercent,
		Operator: model.OpGT, Threshold: 80, Duration: 3, SilenceMin: 30, Enabled: true,
	}
	if err := s.CreateAlertRule(r); err != nil {
		t.Fatalf("创建规则: %v", err)
	}
	return r
}

// TestMonitorAlertRuleDB 告警规则增删改查主流程（内存库）
func TestMonitorAlertRuleDB(t *testing.T) {
	base, db := newMonitorTestBase(t, &model.MonitorAlertRule{})
	s := &MonitorService{base}

	// 三条规则落库，列表 id 倒序
	monitorSeedAlertRule(t, s, 1)
	monitorSeedAlertRule(t, s, 2)
	third := monitorSeedAlertRule(t, s, 3)
	list, err := s.ListAlertRules()
	if err != nil || len(list) != 3 {
		t.Fatalf("列表应 3 条: err=%v n=%d", err, len(list))
	}
	if list[0].ID != third.ID {
		t.Fatalf("列表应 id 倒序: first=%d want=%d", list[0].ID, third.ID)
	}

	// 更新白名单列
	third.Threshold = 95
	third.Enabled = false
	third.Notes = "改过"
	if err := s.UpdateAlertRule(third); err != nil {
		t.Fatalf("更新规则: %v", err)
	}
	var row model.MonitorAlertRule
	if err := db.First(&row, third.ID).Error; err != nil || row.Threshold != 95 || row.Enabled || row.Notes != "改过" {
		t.Fatalf("更新应落库: err=%v row=%+v", err, row)
	}

	// 删除（模型含 DeletedAt，软删除后列表不可见）
	if err := s.DeleteAlertRule(third.ID); err != nil {
		t.Fatalf("删除规则: %v", err)
	}
	if list, err = s.ListAlertRules(); err != nil || len(list) != 2 {
		t.Fatalf("删除后列表应 2 条: err=%v n=%d", err, len(list))
	}

	// 存储错误携带分段码：表被删后写入失败
	if err := db.Migrator().DropTable(&model.MonitorAlertRule{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	err = s.CreateAlertRule(&model.MonitorAlertRule{
		AssetID: 1, Type: model.RuleTypeMetric, MetricName: model.MetricCPUPercent, Operator: model.OpGT,
	})
	if err == nil {
		t.Fatal("表被删后创建应报错")
	}
	wantMonitorCode(t, "表被删后创建规则", err, ErrCodeMonitorStore)
}

// TestMonitorAlertRuleListLimit500 规则列表上限 500 条（id 倒序截断）
func TestMonitorAlertRuleListLimit500(t *testing.T) {
	base, db := newMonitorTestBase(t, &model.MonitorAlertRule{})
	s := &MonitorService{base}

	var lastID uint
	for i := 0; i < 501; i++ {
		r := &model.MonitorAlertRule{AssetID: uint(i + 1)}
		if err := db.Create(r).Error; err != nil {
			t.Fatalf("造数: %v", err)
		}
		lastID = r.ID
	}
	list, err := s.ListAlertRules()
	if err != nil || len(list) != 500 {
		t.Fatalf("列表应截到 500 条: err=%v n=%d", err, len(list))
	}
	if list[0].ID != lastID {
		t.Fatalf("截断后首条应为最新 id: got=%d want=%d", list[0].ID, lastID)
	}
}

// TestMonitorAlertEventPageDB 事件分页：不过滤全量 / id 倒序 / 页裁剪 / 时间范围过滤 /
// 分页 scope 默认值在执行期回写请求结构 / 存储错误分段码
func TestMonitorAlertEventPageDB(t *testing.T) {
	base, db := newMonitorTestBase(t, &model.MonitorAlertEvent{})
	s := &MonitorService{base}

	now := time.Now()
	evs := []model.MonitorAlertEvent{
		{RuleID: 1, AssetID: 1, Summary: "a", FiredAt: now.Add(-20 * 24 * time.Hour), Value: 90},
		{RuleID: 1, AssetID: 1, Summary: "b", FiredAt: now.Add(-10 * 24 * time.Hour), Value: 91},
		{RuleID: 2, AssetID: 2, Summary: "c", FiredAt: now.Add(-40 * 24 * time.Hour), Value: 92},
		{RuleID: 2, AssetID: 2, Summary: "d", FiredAt: now, Value: 93},
	}
	if err := db.Create(&evs).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}

	// 全量第 1 页（页大小 3），id 倒序
	pg := request.PageInfo{Page: 1, PageSize: 3}
	list, total, err := s.PageAlertEvents(nil, nil, pg.Paginate())
	if err != nil || total != 4 || len(list) != 3 {
		t.Fatalf("第 1 页应 3 条 total=4: err=%v total=%d n=%d", err, total, len(list))
	}
	if list[0].Summary != "d" || list[2].Summary != "b" {
		t.Fatalf("应 id 倒序: %+v", list)
	}

	// 第 2 页 → 剩 1 条
	pg2 := request.PageInfo{Page: 2, PageSize: 3}
	list, total, err = s.PageAlertEvents(nil, nil, pg2.Paginate())
	if err != nil || total != 4 || len(list) != 1 || list[0].Summary != "a" {
		t.Fatalf("第 2 页应剩 1 条: err=%v total=%d list=%+v", err, total, list)
	}

	// 时间范围过滤（按 fired_at）：仅近 15 天 → b 与 d
	start := now.Add(-15 * 24 * time.Hour)
	end := now.Add(time.Second)
	pg3 := request.PageInfo{Page: 1, PageSize: 10}
	list, total, err = s.PageAlertEvents(&start, &end, pg3.Paginate())
	if err != nil || total != 2 || len(list) != 2 {
		t.Fatalf("时间范围过滤应 2 条: err=%v total=%d n=%d", err, total, len(list))
	}

	// api 层依赖 scope 执行期改写：page/pageSize 缺省回读为 1/10（PageResult 组装口径）
	pg4 := request.PageInfo{}
	if _, total, err = s.PageAlertEvents(nil, nil, pg4.Paginate()); err != nil || total != 4 {
		t.Fatalf("缺省分页应全量: err=%v total=%d", err, total)
	}
	if pg4.Page != 1 || pg4.PageSize != 10 {
		t.Fatalf("scope 应已把缺省改写为 1/10: %+v", pg4)
	}

	// 存储错误携带分段码
	if err := db.Migrator().DropTable(&model.MonitorAlertEvent{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	pg5 := request.PageInfo{Page: 1, PageSize: 10}
	_, _, err = s.PageAlertEvents(nil, nil, pg5.Paginate())
	if err == nil {
		t.Fatal("表被删后分页应报错")
	}
	wantMonitorCode(t, "表被删后事件分页", err, ErrCodeMonitorStore)
}

// TestMonitorAlertEventExportDB 事件导出：fired_at 倒序、时间范围过滤、上限 10000 行
func TestMonitorAlertEventExportDB(t *testing.T) {
	base, db := newMonitorTestBase(t, &model.MonitorAlertEvent{})
	s := &MonitorService{base}

	now := time.Now()
	evs := []model.MonitorAlertEvent{
		{RuleID: 1, AssetID: 1, Summary: "old", FiredAt: now.Add(-48 * time.Hour)},
		{RuleID: 1, AssetID: 1, Summary: "new", FiredAt: now},
		{RuleID: 2, AssetID: 2, Summary: "mid", FiredAt: now.Add(-24 * time.Hour)},
	}
	if err := db.Create(&evs).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}

	// fired_at 倒序
	list, err := s.ListAlertEventsForExport(nil, nil)
	if err != nil || len(list) != 3 || list[0].Summary != "new" || list[2].Summary != "old" {
		t.Fatalf("导出应 fired_at 倒序: err=%v %+v", err, list)
	}

	// 时间范围：仅近 30h → new 与 mid
	start := now.Add(-30 * time.Hour)
	list, err = s.ListAlertEventsForExport(&start, nil)
	if err != nil || len(list) != 2 || list[0].Summary != "new" {
		t.Fatalf("范围过滤应 2 条: err=%v n=%d", err, len(list))
	}

	// 上限 10000 行：造至 10008 条，无过滤导出截到 10000
	for i := 0; i < 10005; i += 1000 {
		n := 1000
		if i+n > 10005 {
			n = 10005 - i
		}
		bulk := make([]model.MonitorAlertEvent, n)
		for j := range bulk {
			bulk[j] = model.MonitorAlertEvent{RuleID: 9, AssetID: 9, Summary: "bulk", FiredAt: now}
		}
		if err := db.Create(&bulk).Error; err != nil {
			t.Fatalf("批量造数: %v", err)
		}
	}
	list, err = s.ListAlertEventsForExport(nil, nil)
	if err != nil || len(list) != 10000 {
		t.Fatalf("导出应截到 10000 行: err=%v n=%d", err, len(list))
	}
}
