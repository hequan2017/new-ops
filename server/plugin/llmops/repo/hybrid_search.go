package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// ---------- 图谱路召回（混合检索多路之一） ----------

// GraphNodesByNameLike 图谱路起点定位：库内节点名模糊匹配（LIKE 模式由 service 经 EscapeLike 构造；limit 截断）
func (Repo) GraphNodesByNameLike(db *gorm.DB, kbId uint, like string, limit int) ([]model.LlmopsGraphNode, error) {
	var nodes []model.LlmopsGraphNode
	err := db.Where("kb_id = ? AND name LIKE ?", kbId, like).
		Limit(limit).Find(&nodes).Error
	return nodes, err
}
