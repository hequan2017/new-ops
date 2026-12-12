package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// ---------- 知识库 CRUD ----------

// KnowledgeList 知识库全量（id 升序）
func (Repo) KnowledgeList(db *gorm.DB) ([]model.LlmopsKnowledge, error) {
	var list []model.LlmopsKnowledge
	err := db.Order("id").Find(&list).Error
	return list, err
}

// CountKnowledgeByName 同名知识库计数（excludeID>0 时排除自身，重名判断用）
func (Repo) CountKnowledgeByName(db *gorm.DB, name string, excludeID uint) (int64, error) {
	var count int64
	q := db.Model(&model.LlmopsKnowledge{}).Where("name = ?", name)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	err := q.Count(&count).Error
	return count, err
}

// FindKnowledgeByID 按主键查知识库（含软删除过滤，未命中返回 gorm.ErrRecordNotFound）
func (Repo) FindKnowledgeByID(db *gorm.DB, id uint) (*model.LlmopsKnowledge, error) {
	var kb model.LlmopsKnowledge
	err := db.First(&kb, id).Error
	return &kb, err
}

// UpdateKnowledgeColumns 更新知识库指定列（cols 列白名单由 service 构造；按载入行的主键定位）
func (Repo) UpdateKnowledgeColumns(db *gorm.DB, kb *model.LlmopsKnowledge, cols map[string]any) error {
	return db.Model(kb).Updates(cols).Error
}

// CreateKnowledge 落库知识库
func (Repo) CreateKnowledge(db *gorm.DB, kb *model.LlmopsKnowledge) error {
	return db.Create(kb).Error
}

// DeleteKnowledge 删除知识库（软删除）
func (Repo) DeleteKnowledge(db *gorm.DB, kb *model.LlmopsKnowledge) error {
	return db.Delete(kb).Error
}

// ---------- 知识库文档 ----------

// CreateKnowledgeDoc 落库知识库文档（原文留档）
func (Repo) CreateKnowledgeDoc(db *gorm.DB, doc *model.LlmopsKnowledgeDoc) error {
	return db.Create(doc).Error
}

// KnowledgeDocPage 库内文档分页（不含正文大字段，指定列投影；kb_id 过滤；id 倒序；
// count 与 find 同链执行，offset/limit 由 service 按分页归一计算后传入）
func (Repo) KnowledgeDocPage(db *gorm.DB, kbId uint, offset, limit int) ([]model.LlmopsKnowledgeDoc, int64, error) {
	q := db.Model(&model.LlmopsKnowledgeDoc{}).Select("id, created_at, updated_at, deleted_at, kb_id, asset_id, title, status, chunk_count").
		Where("kb_id = ?", kbId)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.LlmopsKnowledgeDoc
	err := q.Order("id desc").Offset(offset).Limit(limit).Find(&list).Error
	return list, total, err
}

// DeleteKnowledgeDocByID 按主键删除库内文档（软删除；返回影响行数供存在性判断）
func (Repo) DeleteKnowledgeDocByID(db *gorm.DB, id uint) (int64, error) {
	res := db.Delete(&model.LlmopsKnowledgeDoc{}, id)
	return res.RowsAffected, res.Error
}

// DeleteKnowledgeDocsByKbId 级联删除库内全部文档（软删除；删库事务体内用）
func (Repo) DeleteKnowledgeDocsByKbId(db *gorm.DB, kbId uint) error {
	return db.Where("kb_id = ?", kbId).Delete(&model.LlmopsKnowledgeDoc{}).Error
}

// UpdateKnowledgeDocColumns 更新文档指定列（cols 列白名单由 service 构造；索引回填 chunkCount/status 用）
func (Repo) UpdateKnowledgeDocColumns(db *gorm.DB, docId uint, cols map[string]any) error {
	return db.Model(&model.LlmopsKnowledgeDoc{}).Where("id = ?", docId).Updates(cols).Error
}
