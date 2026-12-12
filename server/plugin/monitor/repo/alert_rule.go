package repo

import (
	"time"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/monitor/model"
)

// ---------- 告警规则 CRUD ----------

// CreateMonitorAlertRule 落库告警规则
func (Repo) CreateMonitorAlertRule(db *gorm.DB, r *model.MonitorAlertRule) error {
	return db.Create(r).Error
}

// UpdateMonitorAlertRuleColumns 更新规则指定列（cols 列白名单由 service 构造；规则不存在影响 0 行）
func (Repo) UpdateMonitorAlertRuleColumns(db *gorm.DB, id uint, cols map[string]any) error {
	return db.Model(&model.MonitorAlertRule{}).Where("id = ?", id).Updates(cols).Error
}

// DeleteMonitorAlertRule 按主键删除告警规则（模型含 DeletedAt，软删除；规则不存在影响 0 行）
func (Repo) DeleteMonitorAlertRule(db *gorm.DB, id uint) error {
	return db.Delete(&model.MonitorAlertRule{}, id).Error
}

// MonitorAlertRuleList 告警规则全量（id 倒序，上限 500 条；无数据返回空切片）
func (Repo) MonitorAlertRuleList(db *gorm.DB) ([]model.MonitorAlertRule, error) {
	var list []model.MonitorAlertRule
	err := db.Order("id DESC").Limit(500).Find(&list).Error
	return list, err
}

// ---------- 告警事件查询 ----------

// MonitorAlertEventPage 告警事件分页（fired_at 时间范围过滤，start/end 为 nil 不加过滤；
// id 倒序，paginate 为调用方传入的分页 scope，其默认值改写发生在查询执行期；
// count 或 find 失败原样返回错误，list/total 为零值）
func (Repo) MonitorAlertEventPage(db *gorm.DB, start, end *time.Time, paginate func(*gorm.DB) *gorm.DB) ([]model.MonitorAlertEvent, int64, error) {
	q := db.Model(&model.MonitorAlertEvent{})
	if start != nil {
		q = q.Where("fired_at >= ?", *start)
	}
	if end != nil {
		q = q.Where("fired_at <= ?", *end)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.MonitorAlertEvent
	if err := q.Scopes(paginate).Order("id DESC").Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// MonitorAlertEventExportList 导出事件全量（与分页同一 fired_at 过滤口径，start/end 为 nil 不加过滤；
// fired_at 倒序，上限 10000 行；无数据返回空切片）
func (Repo) MonitorAlertEventExportList(db *gorm.DB, start, end *time.Time) ([]model.MonitorAlertEvent, error) {
	q := db.Model(&model.MonitorAlertEvent{})
	if start != nil {
		q = q.Where("fired_at >= ?", *start)
	}
	if end != nil {
		q = q.Where("fired_at <= ?", *end)
	}
	var list []model.MonitorAlertEvent
	err := q.Order("fired_at DESC").Limit(10000).Find(&list).Error
	return list, err
}
