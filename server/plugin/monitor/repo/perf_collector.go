package repo

import (
	"time"

	"gorm.io/gorm"

	assetModel "github.com/hequan2017/new-ops/server/plugin/asset/model"
	"github.com/hequan2017/new-ops/server/plugin/monitor/model"
)

// ---------- 采集目标与落库 ----------

// MonitorAgentOnlineAssetIDs 心跳晚于 since 的在线 agent 资产 ID 集合
// （直查 agent 表名避免 monitor→agent import 环；无在线 agent 返回空切片）
func (Repo) MonitorAgentOnlineAssetIDs(db *gorm.DB, since time.Time) ([]uint, error) {
	var agentAssetIDs []uint
	err := db.Table("agent_instances").
		Where("last_heartbeat > ?", since).
		Pluck("asset_id", &agentAssetIDs).Error
	return agentAssetIDs, err
}

// MonitorCollectHostList 待采集主机：绑定 SSH 凭据、非报废，且排除给定资产 ID
// （excludeIDs 为空则不排除；无数据返回空切片）
func (Repo) MonitorCollectHostList(db *gorm.DB, excludeIDs []uint) ([]*assetModel.AssetHost, error) {
	q := db.Where("credential_id IS NOT NULL AND status != ?", assetModel.AssetStatusRetired)
	if len(excludeIDs) > 0 {
		q = q.Where("id NOT IN ?", excludeIDs)
	}
	var hosts []*assetModel.AssetHost
	err := q.Find(&hosts).Error
	return hosts, err
}

// CreateMonitorMetrics 批量落库一轮采样指标点
func (Repo) CreateMonitorMetrics(db *gorm.DB, rows []model.MonitorMetric) error {
	return db.Create(&rows).Error
}

// ---------- 指标查询与清理 ----------

// MonitorMetricList 主机指标序列（asset_id + ts 起点过滤，names 可选 IN 过滤，
// ts 升序，上限 2000 点；无数据返回空切片）
func (Repo) MonitorMetricList(db *gorm.DB, assetID uint, names []string, since time.Time) ([]model.MonitorMetric, error) {
	q := db.Model(&model.MonitorMetric{}).
		Where("asset_id = ? AND ts >= ?", assetID, since)
	if len(names) > 0 {
		q = q.Where("name IN ?", names)
	}
	var list []model.MonitorMetric
	err := q.Order("ts ASC").Limit(2000).Find(&list).Error
	return list, err
}

// DeleteMonitorMetricsBefore 软删除 ts 早于 cutoff 的指标一批（按主键子查询定位，单批 5000；
// 子查询不含 deleted_at 过滤，返回本批受影响行数与错误）
func (Repo) DeleteMonitorMetricsBefore(db *gorm.DB, cutoff time.Time) (int64, error) {
	res := db.Where("id IN (SELECT id FROM monitor_metrics WHERE ts < ? LIMIT 5000)", cutoff).
		Delete(&model.MonitorMetric{})
	return res.RowsAffected, res.Error
}
