package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// ---------- 数据集引用计数（训练任务 / 评估任务） ----------

// CountTrainJobByDataset 引用该数据集的训练任务计数
func (Repo) CountTrainJobByDataset(db *gorm.DB, datasetId uint) (int64, error) {
	var n int64
	err := db.Model(&model.LlmopsTrainJob{}).Where("dataset_id = ?", datasetId).Count(&n).Error
	return n, err
}

// CountEvalRunByDataset 引用该数据集的评估任务计数
func (Repo) CountEvalRunByDataset(db *gorm.DB, datasetId uint) (int64, error) {
	var n int64
	err := db.Model(&model.LlmopsEvalRun{}).Where("dataset_id = ?", datasetId).Count(&n).Error
	return n, err
}
