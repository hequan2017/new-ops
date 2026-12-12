package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// ---------- 问答对采集落库 ----------

// CreateQaPairs 批量落库问答对明细（CreateInBatches 500 一批）
func (Repo) CreateQaPairs(db *gorm.DB, pairs []model.LlmopsQaPair) error {
	return db.CreateInBatches(pairs, 500).Error
}
