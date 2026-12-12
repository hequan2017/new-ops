package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// ---------- 文档摘要任务 ----------

// FindKnowledgeDocInKb 库内查知识文档（id 与 kb_id 双条件，摘要任务前置校验）
func (Repo) FindKnowledgeDocInKb(db *gorm.DB, kbId, docId uint) (*model.LlmopsKnowledgeDoc, error) {
	var doc model.LlmopsKnowledgeDoc
	err := db.Where("id = ? AND kb_id = ?", docId, kbId).First(&doc).Error
	return &doc, err
}

// FindDocSummaryByID 按主键查摘要任务（含软删除过滤，未命中返回 gorm.ErrRecordNotFound）
func (Repo) FindDocSummaryByID(db *gorm.DB, id uint) (*model.LlmopsDocSummary, error) {
	var task model.LlmopsDocSummary
	err := db.First(&task, id).Error
	return &task, err
}

// FindDocSummaryInKb 库内查文档摘要任务（kb_id 与 doc_id 双条件，未命中返回 gorm.ErrRecordNotFound）
func (Repo) FindDocSummaryInKb(db *gorm.DB, kbId, docId uint) (*model.LlmopsDocSummary, error) {
	var task model.LlmopsDocSummary
	err := db.Where("kb_id = ? AND doc_id = ?", kbId, docId).First(&task).Error
	return &task, err
}

// DeleteDocSummariesByDocId 删除文档既有摘要任务（同文档重复生成覆盖旧任务）
func (Repo) DeleteDocSummariesByDocId(db *gorm.DB, docId uint) error {
	return db.Where("doc_id = ?", docId).Delete(&model.LlmopsDocSummary{}).Error
}

// CreateDocSummary 落库摘要任务
func (Repo) CreateDocSummary(db *gorm.DB, task *model.LlmopsDocSummary) error {
	return db.Create(task).Error
}

// UpdateDocSummaryByID 按主键更新摘要任务指定列（cols 列白名单由 service 构造）
func (Repo) UpdateDocSummaryByID(db *gorm.DB, taskId uint, cols map[string]any) error {
	return db.Model(&model.LlmopsDocSummary{}).Where("id = ?", taskId).Updates(cols).Error
}

// UpdateDocSummaryStatus 更新摘要任务单列状态（按载入行的主键定位）
func (Repo) UpdateDocSummaryStatus(db *gorm.DB, task *model.LlmopsDocSummary, status string) error {
	return db.Model(task).Update("status", status).Error
}

// UpdateDocSummaryRow 更新摘要任务指定列（按载入行的主键定位）
func (Repo) UpdateDocSummaryRow(db *gorm.DB, task *model.LlmopsDocSummary, cols map[string]any) error {
	return db.Model(task).Updates(cols).Error
}

// DoneDocSummariesByKb 库内已完成摘要（摘要检索仅命中 done 任务）
func (Repo) DoneDocSummariesByKb(db *gorm.DB, kbId uint) ([]model.LlmopsDocSummary, error) {
	var tasks []model.LlmopsDocSummary
	err := db.Where("kb_id = ? AND status = 'done'", kbId).Find(&tasks).Error
	return tasks, err
}
