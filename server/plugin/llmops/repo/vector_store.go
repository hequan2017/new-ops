package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// ---------- 向量库分块 ----------

// DeleteVectorChunksByDocId 删除文档既有向量分块（重建索引先清旧块）
func (Repo) DeleteVectorChunksByDocId(db *gorm.DB, docId uint) error {
	return db.Where("doc_id = ?", docId).Delete(&model.LlmopsVectorChunk{}).Error
}

// CreateVectorChunks 批量落库向量分块（CreateInBatches 200 一批）
func (Repo) CreateVectorChunks(db *gorm.DB, rows []model.LlmopsVectorChunk) error {
	return db.CreateInBatches(rows, 200).Error
}

// VectorChunksByKbAndSource 检索候选块：库内同 Source 分块（跨向量空间不可比）
func (Repo) VectorChunksByKbAndSource(db *gorm.DB, kbId uint, source string) ([]model.LlmopsVectorChunk, error) {
	var chunks []model.LlmopsVectorChunk
	err := db.Where("kb_id = ? AND source = ?", kbId, source).Find(&chunks).Error
	return chunks, err
}
