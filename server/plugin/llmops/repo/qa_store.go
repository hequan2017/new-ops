package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// ---------- 问答对库检索 ----------

// QaPairsForKbDocs 问答检索候选对：库内文档(AssetId>0)关联的问答对（id 升序；
// 子查询与主查询同会话，原样保持 asset_id IN (子查询) 形态）
func (Repo) QaPairsForKbDocs(db *gorm.DB, kbId uint) ([]model.LlmopsQaPair, error) {
	var pairs []model.LlmopsQaPair
	err := db.Where("asset_id IN (?)",
		db.Model(&model.LlmopsKnowledgeDoc{}).Select("asset_id").Where("kb_id = ? AND asset_id > 0", kbId),
	).Order("id").Find(&pairs).Error
	return pairs, err
}
