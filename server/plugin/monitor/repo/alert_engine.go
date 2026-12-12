package repo

import (
	"time"

	"gorm.io/gorm"

	assetModel "github.com/hequan2017/new-ops/server/plugin/asset/model"
	"github.com/hequan2017/new-ops/server/plugin/monitor/model"
)

// ---------- 规则评估取数 ----------

// MonitorAlertRuleEnabledList 已启用告警规则全量（无数据返回空切片）
func (Repo) MonitorAlertRuleEnabledList(db *gorm.DB) ([]model.MonitorAlertRule, error) {
	var rules []model.MonitorAlertRule
	err := db.Where("enabled = ?", true).Find(&rules).Error
	return rules, err
}

// MonitorMetricRecentList 资产单指标最近 limit 个采样点（ts 倒序；采样不足返回不足 limit 的切片）
func (Repo) MonitorMetricRecentList(db *gorm.DB, assetID uint, name string, limit int) ([]model.MonitorMetric, error) {
	var pts []model.MonitorMetric
	err := db.Where("asset_id = ? AND name = ?", assetID, name).
		Order("ts DESC").Limit(limit).Find(&pts).Error
	return pts, err
}

// ---------- 告警事件触发/恢复 ----------

// FindMonitorAlertEventUnresolvedAfter 规则 since 之后最近一条未恢复事件（id 倒序取一；
// 无记录返回 gorm.ErrRecordNotFound，其余错误原样返回）
func (Repo) FindMonitorAlertEventUnresolvedAfter(db *gorm.DB, ruleID uint, since time.Time) (*model.MonitorAlertEvent, error) {
	var recent model.MonitorAlertEvent
	err := db.Where("rule_id = ? AND fired_at > ? AND resolved_at IS NULL", ruleID, since).
		Order("id DESC").First(&recent).Error
	return &recent, err
}

// CreateMonitorAlertEvent 落库告警事件
func (Repo) CreateMonitorAlertEvent(db *gorm.DB, ev *model.MonitorAlertEvent) error {
	return db.Create(ev).Error
}

// UpdateMonitorAlertEventNotified 推送成功后回写事件 notified 标记（事件不存在影响 0 行）
func (Repo) UpdateMonitorAlertEventNotified(db *gorm.DB, ev *model.MonitorAlertEvent) error {
	return db.Model(ev).Update("notified", true).Error
}

// UpdateMonitorAlertEventResolvedByRule 关闭规则全部未恢复事件（写 resolved_at；
// 无未恢复事件影响 0 行）
func (Repo) UpdateMonitorAlertEventResolvedByRule(db *gorm.DB, ruleID uint, now time.Time) error {
	return db.Model(&model.MonitorAlertEvent{}).
		Where("rule_id = ? AND resolved_at IS NULL", ruleID).
		Update("resolved_at", &now).Error
}

// ---------- 规则关联资产取数 ----------

// FindMonitorRuleAssetNameIP 取资产 hostname 与 ip 两列（告警摘要拼装用；记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindMonitorRuleAssetNameIP(db *gorm.DB, assetID uint) (*assetModel.AssetHost, error) {
	var h assetModel.AssetHost
	err := db.Select("hostname", "ip").First(&h, assetID).Error
	return &h, err
}

// FindMonitorRuleAssetIP 取资产 ip 列（端口探活目标；记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindMonitorRuleAssetIP(db *gorm.DB, assetID uint) (*assetModel.AssetHost, error) {
	var h assetModel.AssetHost
	err := db.Select("ip").First(&h, assetID).Error
	return &h, err
}
