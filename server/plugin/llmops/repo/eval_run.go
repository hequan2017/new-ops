// 模型评估数据访问：评估任务 CRUD、分页、重名计数、明细重写。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// FindEvalRun 按主键取单个评估任务
func (Repo) FindEvalRun(db *gorm.DB, runId uint) (model.LlmopsEvalRun, error) {
	var run model.LlmopsEvalRun
	err := db.First(&run, runId).Error
	return run, err
}

// UpdateEvalRunColumns 更新评估任务指定列（状态机流转与保存共用；以 run 主键定位）
func (Repo) UpdateEvalRunColumns(db *gorm.DB, run *model.LlmopsEvalRun, cols map[string]any) error {
	return db.Model(run).Updates(cols).Error
}

// EvalRunPage 评估任务分页（同一链上先 Count 再 Order/Offset/Limit Find）
func (Repo) EvalRunPage(db *gorm.DB, page, pageSize int) ([]model.LlmopsEvalRun, int64, error) {
	q := db.Model(&model.LlmopsEvalRun{})
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.LlmopsEvalRun
	err := q.Order("id desc").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}

// CountEvalRunByName 按名称计数评估任务（重名检查；excludeId>0 时排除该 ID）
func (Repo) CountEvalRunByName(db *gorm.DB, name string, excludeId uint) (int64, error) {
	q := db.Model(&model.LlmopsEvalRun{}).Where("name = ?", name)
	if excludeId > 0 {
		q = q.Where("id <> ?", excludeId)
	}
	var count int64
	err := q.Count(&count).Error
	return count, err
}

// CreateEvalRun 新建评估任务
func (Repo) CreateEvalRun(db *gorm.DB, run *model.LlmopsEvalRun) error {
	return db.Create(run).Error
}

// DeleteEvalResultsByRunId 删除评估任务全部旧明细（重跑前清空）
func (Repo) DeleteEvalResultsByRunId(db *gorm.DB, runId uint) error {
	return db.Where("run_id = ?", runId).Delete(&model.LlmopsEvalResult{}).Error
}

// CreateEvalResults 批量写入评估明细（每批 100 条）
func (Repo) CreateEvalResults(db *gorm.DB, results []model.LlmopsEvalResult) error {
	return db.CreateInBatches(results, 100).Error
}

// EvalResultList 评估明细（样本序号正序）
func (Repo) EvalResultList(db *gorm.DB, runId uint) ([]model.LlmopsEvalResult, error) {
	var list []model.LlmopsEvalResult
	err := db.Where("run_id = ?", runId).Order("idx").Find(&list).Error
	return list, err
}
