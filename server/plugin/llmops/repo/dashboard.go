package repo

import (
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// ---------- 看板聚合统计 ----------

// CountModelRows 任意 model 计数（key 为 model 结构指针；本插件各域直接计数用）
func (Repo) CountModelRows(db *gorm.DB, model any) (int64, error) {
	var n int64
	err := db.Model(model).Count(&n).Error
	return n, err
}

// CountModelRowsSince 任意 model 按时间计数（created_at > since；近 24h 调用量统计用）
func (Repo) CountModelRowsSince(db *gorm.DB, model any, since time.Time) (int64, error) {
	var n int64
	err := db.Model(model).Where("created_at > ?", since).Count(&n).Error
	return n, err
}

// CountTableUnscoped 表名计数（deleted_at IS NULL 口径；跨插件防 import 环）
func (Repo) CountTableUnscoped(db *gorm.DB, table string) (int64, error) {
	var n int64
	err := db.Table(table).Where("deleted_at IS NULL").Count(&n).Error
	return n, err
}

// CountTableSince 表名按时间计数（created_at > since；智能体调用日志近 24h 统计用）
func (Repo) CountTableSince(db *gorm.DB, table string, since time.Time) (int64, error) {
	var n int64
	err := db.Table(table).Where("created_at > ?", since).Count(&n).Error
	return n, err
}

// CountSubmittedAnswerSheets 已提交答卷计数（exam_answer_sheet，跨插件表名计数）
func (Repo) CountSubmittedAnswerSheets(db *gorm.DB) (int64, error) {
	var n int64
	err := db.Table("exam_answer_sheet").Where("status = 'submitted' AND deleted_at IS NULL").Count(&n).Error
	return n, err
}

// ModelCallLogDayCounts 模型调用按日聚合（近 N 日趋势原始行，缺口补零在 service；
// 行形状与 service 层 buildTrend 的匿名入参一致）
func (Repo) ModelCallLogDayCounts(db *gorm.DB, since time.Time) ([]struct {
	Day string
	Cnt int64
}, error) {
	var rows []struct {
		Day string
		Cnt int64
	}
	err := db.Model(&model.LlmopsModelCallLog{}).
		Select(fmt.Sprintf("DATE(created_at) as day, COUNT(*) as cnt")).
		Where("created_at > ?", since).
		Group("DATE(created_at)").Find(&rows).Error
	return rows, err
}
