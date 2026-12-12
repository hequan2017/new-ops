// Package service monitor：采集器 DB 路径单测（内存库：GetMetrics 的资产隔离/时间范围/名称过滤/
// 2000 点上限/存储错误分段码，PruneOld 的 30 天口径与分批删除、小时降频水位；
// SSH 采集与钉钉推送不真实调用）。
package service

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/hequan2017/new-ops/server/plugin/monitor/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestMonitorGetMetricsDB 指标序列查询：资产隔离、ts 升序、时间范围与 names 过滤、上限 2000 点
func TestMonitorGetMetricsDB(t *testing.T) {
	base, db := newMonitorTestBase(t, &model.MonitorMetric{})
	s := &MonitorService{base}

	now := time.Now()
	monitorSeedMetrics(t, db, []model.MonitorMetric{
		{AssetID: 1, Name: model.MetricCPUPercent, Value: 10, TS: now.Add(-3 * time.Hour)},
		{AssetID: 1, Name: model.MetricCPUPercent, Value: 11, TS: now.Add(-2 * time.Hour)},
		{AssetID: 1, Name: model.MetricMemPercent, Value: 40, TS: now.Add(-1 * time.Hour)},
		{AssetID: 2, Name: model.MetricCPUPercent, Value: 20, TS: now.Add(-1 * time.Hour)},
	})

	// 时间范围：资产 1 近 2.5h → 2 条，ts 升序
	list, err := s.GetMetrics(1, nil, now.Add(-150*time.Minute))
	if err != nil || len(list) != 2 {
		t.Fatalf("时间范围过滤: err=%v n=%d", err, len(list))
	}
	if list[0].Value != 11 || list[1].Value != 40 {
		t.Fatalf("应 ts 升序: %+v", list)
	}

	// names 过滤：只取 cpu 指标（含窗口外共 2 条）
	list, err = s.GetMetrics(1, []string{model.MetricCPUPercent}, now.Add(-4*time.Hour))
	if err != nil || len(list) != 2 || list[0].Value != 10 {
		t.Fatalf("names 过滤: err=%v n=%d", err, len(list))
	}

	// 资产隔离：资产 2 只见自己的点
	list, err = s.GetMetrics(2, nil, now.Add(-4*time.Hour))
	if err != nil || len(list) != 1 || list[0].AssetID != 2 {
		t.Fatalf("资产隔离: err=%v n=%d", err, len(list))
	}

	// 上限 2000 点：2001 点截到最新 2000
	var bulk []model.MonitorMetric
	for i := 0; i < 2001; i++ {
		bulk = append(bulk, model.MonitorMetric{AssetID: 3, Name: model.MetricLoad1, Value: float64(i), TS: now})
	}
	monitorSeedMetrics(t, db, bulk)
	list, err = s.GetMetrics(3, nil, now.Add(-time.Hour))
	if err != nil || len(list) != 2000 {
		t.Fatalf("应截到 2000 点: err=%v n=%d", err, len(list))
	}

	// 存储错误携带分段码：表被删后查询失败
	if err := db.Migrator().DropTable(&model.MonitorMetric{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	if _, err = s.GetMetrics(1, nil, now.Add(-time.Hour)); errx.CodeOf(err) != ErrCodeMonitorStore {
		t.Fatalf("查询应 %d: code=%d err=%v", ErrCodeMonitorStore, errx.CodeOf(err), err)
	}
}

// TestMonitorPruneOldDB 清理口径：40 天前旧数据分批软删、30 天内保留；降频水位内再调不重复执行
func TestMonitorPruneOldDB(t *testing.T) {
	base, db := newMonitorTestBase(t, &model.MonitorMetric{})
	s := &MonitorService{base}

	// 水位复位：测试前清零保证本轮可执行，结束后恢复原值避免影响其他用例
	oldPrune := atomic.LoadInt64(&lastPruneUnix)
	atomic.StoreInt64(&lastPruneUnix, 0)
	t.Cleanup(func() { atomic.StoreInt64(&lastPruneUnix, oldPrune) })

	now := time.Now()
	oldRows := make([]model.MonitorMetric, 0, 5005)
	for i := 0; i < 5005; i++ {
		oldRows = append(oldRows, model.MonitorMetric{
			AssetID: 1, Name: model.MetricCPUPercent, Value: float64(i), TS: now.Add(-40 * 24 * time.Hour),
		})
	}
	monitorSeedMetrics(t, db, oldRows)
	monitorSeedMetrics(t, db, []model.MonitorMetric{
		{AssetID: 1, Name: model.MetricCPUPercent, Value: 1, TS: now.Add(-24 * time.Hour)},
		{AssetID: 1, Name: model.MetricCPUPercent, Value: 2, TS: now},
	})

	// 首轮清理：第一批删 5000 条后，后续批次的子查询不含 deleted_at 过滤、
	// 又原样命中已软删行（删除条件带 deleted_at IS NULL → 0 行受影响）提前收敛——
	// 剩余 5 条旧数据滞留为既有行为（模型软删 + 子查询无 deleted_at 过滤，详见重构报告），此处按现状固化：
	// 未删行 = 2 条保留 + 5 条滞留旧数据
	s.PruneOld()
	var n int64
	if err := db.Model(&model.MonitorMetric{}).Where("deleted_at IS NULL").Count(&n).Error; err != nil || n != 7 {
		t.Fatalf("清理后应剩 30 天内 2 条 + 滞留旧数据 5 条: err=%v n=%d", err, n)
	}

	// 降频水位：同小时内再调直接跳过（未清零水位），行数保持不变
	atomic.StoreInt64(&lastPruneUnix, time.Now().Unix())
	s.PruneOld()
	if err := db.Model(&model.MonitorMetric{}).Where("deleted_at IS NULL").Count(&n).Error; err != nil || n != 7 {
		t.Fatalf("降频窗口内再调不应有变化: err=%v n=%d", err, n)
	}
}
