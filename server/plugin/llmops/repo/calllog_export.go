package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// ---------- 模型调用日志（导出） ----------

// ModelCallLogExportList 调用日志导出全量（modelId>0 过滤模型，ok 非 nil 过滤结果；
// id 倒序，上限 10000 行）
func (Repo) ModelCallLogExportList(db *gorm.DB, modelId uint, ok *bool) ([]model.LlmopsModelCallLog, error) {
	q := db.Model(&model.LlmopsModelCallLog{})
	if modelId > 0 {
		q = q.Where("model_id = ?", modelId)
	}
	if ok != nil {
		q = q.Where("ok = ?", *ok)
	}
	var rows []model.LlmopsModelCallLog
	err := q.Order("id desc").Limit(10000).Find(&rows).Error
	return rows, err
}
