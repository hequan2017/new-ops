package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// ---------- 知识库文档（重复检测用） ----------

// FindKnowledgeDocByID 按主键取知识库文档（不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindKnowledgeDocByID(db *gorm.DB, id uint) (*model.LlmopsKnowledgeDoc, error) {
	var doc model.LlmopsKnowledgeDoc
	err := db.First(&doc, id).Error
	if err != nil {
		return nil, err
	}
	return &doc, nil
}

// KnowledgeDocListByKb 同库文档列表（排除指定文档自身；重复检测候选集）
func (Repo) KnowledgeDocListByKb(db *gorm.DB, kbId, excludeDocId uint) ([]model.LlmopsKnowledgeDoc, error) {
	var docs []model.LlmopsKnowledgeDoc
	err := db.Where("kb_id = ? AND id <> ?", kbId, excludeDocId).Find(&docs).Error
	return docs, err
}
