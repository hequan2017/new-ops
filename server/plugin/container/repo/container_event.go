package repo

import (
	"time"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/container/model"
)

// ---------- 容器事件（service/container_events.go；巡检循环区间拉取落库） ----------

// CreateEventLogs 批量落库一轮拉取的事件
func (Repo) CreateEventLogs(db *gorm.DB, batch []model.DockerEventLog) error {
	return db.Create(&batch).Error
}

// DeleteEventLogsBefore 删除 occurred_at 早于 cutoff 的事件一批（留存清理；过期不存在影响 0 行）
func (Repo) DeleteEventLogsBefore(db *gorm.DB, cutoff time.Time) error {
	return db.Where("occurred_at < ?", cutoff).Delete(&model.DockerEventLog{}).Error
}

// EventLogList 事件列表（endpointID>0 按接入点过滤，action 非空按动作过滤；
// occurred_at 倒序，上限 200 条；无数据返回空切片）
func (Repo) EventLogList(db *gorm.DB, endpointID uint, action string) ([]model.DockerEventLog, error) {
	q := db.Model(&model.DockerEventLog{})
	if endpointID > 0 {
		q = q.Where("endpoint_id = ?", endpointID)
	}
	if action != "" {
		q = q.Where("action = ?", action)
	}
	var list []model.DockerEventLog
	err := q.Order("occurred_at DESC").Limit(200).Find(&list).Error
	return list, err
}
