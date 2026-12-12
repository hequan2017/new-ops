package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// ---------- 检索调用日志 ----------

// CreateSearchLog 落库统一检索调用日志（成败均留痕；旁路写，失败由 service 记日志不阻断）
func (Repo) CreateSearchLog(db *gorm.DB, log *model.LlmopsSearchLog) error {
	return db.Create(log).Error
}

// SearchLogPage 检索日志分页（id 倒序；offset/limit 由 service 按分页归一计算后传入；
// count 与 find 同链执行）
func (Repo) SearchLogPage(db *gorm.DB, offset, limit int) ([]model.LlmopsSearchLog, int64, error) {
	q := db.Model(&model.LlmopsSearchLog{})
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.LlmopsSearchLog
	err := q.Order("id desc").Offset(offset).Limit(limit).Find(&list).Error
	return list, total, err
}
