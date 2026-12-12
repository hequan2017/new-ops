// 智能体评测数据访问：评测任务 CRUD、重名计数、明细重写。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// FindAgentEval 按主键取单个评测任务
func (Repo) FindAgentEval(db *gorm.DB, evalId uint) (model.LlmopsAgentEval, error) {
	var ev model.LlmopsAgentEval
	err := db.First(&ev, evalId).Error
	return ev, err
}

// UpdateAgentEvalColumns 更新评测任务指定列（状态机流转与保存共用；以 ev 主键定位）
func (Repo) UpdateAgentEvalColumns(db *gorm.DB, ev *model.LlmopsAgentEval, cols map[string]any) error {
	return db.Model(ev).Updates(cols).Error
}

// AgentEvalList 评测任务全量列表（id 倒序）
func (Repo) AgentEvalList(db *gorm.DB) ([]model.LlmopsAgentEval, error) {
	var list []model.LlmopsAgentEval
	err := db.Order("id desc").Find(&list).Error
	return list, err
}

// CountAgentEvalByName 按名称计数评测任务（重名检查；excludeId>0 时排除该 ID）
func (Repo) CountAgentEvalByName(db *gorm.DB, name string, excludeId uint) (int64, error) {
	q := db.Model(&model.LlmopsAgentEval{}).Where("name = ?", name)
	if excludeId > 0 {
		q = q.Where("id <> ?", excludeId)
	}
	var count int64
	err := q.Count(&count).Error
	return count, err
}

// CreateAgentEval 新建评测任务
func (Repo) CreateAgentEval(db *gorm.DB, ev *model.LlmopsAgentEval) error {
	return db.Create(ev).Error
}

// DeleteAgentEvalResultsByEvalId 删除评测任务全部旧明细（重跑前清空）
func (Repo) DeleteAgentEvalResultsByEvalId(db *gorm.DB, evalId uint) error {
	return db.Where("eval_id = ?", evalId).Delete(&model.LlmopsAgentEvalResult{}).Error
}

// CreateAgentEvalResults 批量写入评测明细（每批 100 条）
func (Repo) CreateAgentEvalResults(db *gorm.DB, results []model.LlmopsAgentEvalResult) error {
	return db.CreateInBatches(results, 100).Error
}

// AgentEvalResultList 评测明细（样本序号正序）
func (Repo) AgentEvalResultList(db *gorm.DB, evalId uint) ([]model.LlmopsAgentEvalResult, error) {
	var list []model.LlmopsAgentEvalResult
	err := db.Where("eval_id = ?", evalId).Order("idx").Find(&list).Error
	return list, err
}
