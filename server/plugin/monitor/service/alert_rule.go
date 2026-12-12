// Package service monitor：告警规则与事件读写（原 api 层直写库下沉）
// 参数绑定与本地校验（validateRule/parseEventRange）留在 api 层，本层只做落库编排与错误包装。

package service

import (
	"time"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/monitor/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// CreateAlertRule 创建告警规则
func (s *MonitorService) CreateAlertRule(r *model.MonitorAlertRule) error {
	if err := s.repo.CreateMonitorAlertRule(s.dbh(), r); err != nil {
		return errx.Wrap(ErrCodeMonitorStore, "创建告警规则失败", err)
	}
	return nil
}

// UpdateAlertRule 更新告警规则（白名单列更新，主键取自传入行；规则不存在影响 0 行仍报成功，
// 与原 api 层口径一致）
func (s *MonitorService) UpdateAlertRule(r *model.MonitorAlertRule) error {
	if err := s.repo.UpdateMonitorAlertRuleColumns(s.dbh(), r.ID, map[string]any{
		"asset_id": r.AssetID, "type": r.Type, "metric_name": r.MetricName,
		"operator": r.Operator, "threshold": r.Threshold, "port": r.Port,
		"duration": r.Duration, "silence_min": r.SilenceMin,
		"webhook_url": r.WebhookURL, "enabled": r.Enabled, "notes": r.Notes,
	}); err != nil {
		return errx.Wrap(ErrCodeMonitorStore, "更新告警规则失败", err)
	}
	return nil
}

// DeleteAlertRule 删除告警规则（模型含 DeletedAt，软删除；规则不存在影响 0 行仍报成功，
// 与原 api 层口径一致）
func (s *MonitorService) DeleteAlertRule(id uint) error {
	if err := s.repo.DeleteMonitorAlertRule(s.dbh(), id); err != nil {
		return errx.Wrap(ErrCodeMonitorStore, "删除告警规则失败", err)
	}
	return nil
}

// ListAlertRules 告警规则全量（id 倒序，上限 500 条；webhook 脱敏在 api 层按登录态处理）
func (s *MonitorService) ListAlertRules() ([]model.MonitorAlertRule, error) {
	list, err := s.repo.MonitorAlertRuleList(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeMonitorStore, "查询告警规则失败", err)
	}
	return list, nil
}

// PageAlertEvents 告警事件分页（start/end 为已解析的时间范围，nil 不加过滤；id 倒序。
// paginate 为 api 层分页 scope：其默认值改写发生在查询执行期，页码页大小由调用方回读请求结构）
func (s *MonitorService) PageAlertEvents(start, end *time.Time, paginate func(*gorm.DB) *gorm.DB) ([]model.MonitorAlertEvent, int64, error) {
	list, total, err := s.repo.MonitorAlertEventPage(s.dbh(), start, end, paginate)
	if err != nil {
		return nil, 0, errx.Wrap(ErrCodeMonitorStore, "查询告警事件失败", err)
	}
	return list, total, nil
}

// ListAlertEventsForExport 导出事件全量（与分页同一 fired_at 时间过滤口径，fired_at 倒序，上限 10000 行）
func (s *MonitorService) ListAlertEventsForExport(start, end *time.Time) ([]model.MonitorAlertEvent, error) {
	list, err := s.repo.MonitorAlertEventExportList(s.dbh(), start, end)
	if err != nil {
		return nil, errx.Wrap(ErrCodeMonitorStore, "导出告警事件失败", err)
	}
	return list, nil
}
