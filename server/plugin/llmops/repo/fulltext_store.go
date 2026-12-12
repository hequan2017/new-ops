package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// ---------- 全文库分块 ----------

// DeleteFulltextChunksByDocId 删除文档既有全文分块（重建索引先清旧块）
func (Repo) DeleteFulltextChunksByDocId(db *gorm.DB, docId uint) error {
	return db.Where("doc_id = ?", docId).Delete(&model.LlmopsFulltextChunk{}).Error
}

// CreateFulltextChunks 批量落库全文分块（CreateInBatches 200 一批）
func (Repo) CreateFulltextChunks(db *gorm.DB, rows []model.LlmopsFulltextChunk) error {
	return db.CreateInBatches(rows, 200).Error
}

// FulltextChunksByKb 检索候选块：库内全部分块（BM25 打分在 service 内存统计）
func (Repo) FulltextChunksByKb(db *gorm.DB, kbId uint) ([]model.LlmopsFulltextChunk, error) {
	var chunks []model.LlmopsFulltextChunk
	err := db.Where("kb_id = ?", kbId).Find(&chunks).Error
	return chunks, err
}
