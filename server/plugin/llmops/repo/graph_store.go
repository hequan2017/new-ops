package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// ---------- 图谱节点 ----------

// CountGraphNodeByName 库内同名节点计数（excludeID>0 时排除自身，重名判断用）
func (Repo) CountGraphNodeByName(db *gorm.DB, kbId uint, name string, excludeID uint) (int64, error) {
	var count int64
	q := db.Model(&model.LlmopsGraphNode{}).Where("kb_id = ? AND name = ?", kbId, name)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	err := q.Count(&count).Error
	return count, err
}

// FindGraphNodeByID 按主键查节点（含软删除过滤，未命中返回 gorm.ErrRecordNotFound）
func (Repo) FindGraphNodeByID(db *gorm.DB, id uint) (*model.LlmopsGraphNode, error) {
	var n model.LlmopsGraphNode
	err := db.First(&n, id).Error
	return &n, err
}

// FindGraphNodeInKb 库内查节点（id 与 kb_id 双条件，多跳起点定位）
func (Repo) FindGraphNodeInKb(db *gorm.DB, kbId, id uint) (*model.LlmopsGraphNode, error) {
	var start model.LlmopsGraphNode
	err := db.Where("id = ? AND kb_id = ?", id, kbId).First(&start).Error
	return &start, err
}

// GraphNodesByKb 库内节点全量（id 升序；BFS 前置装载与名称回填共用）
func (Repo) GraphNodesByKb(db *gorm.DB, kbId uint) ([]model.LlmopsGraphNode, error) {
	var list []model.LlmopsGraphNode
	err := db.Where("kb_id = ?", kbId).Order("id").Find(&list).Error
	return list, err
}

// UpdateGraphNodeColumns 更新节点指定列（cols 列白名单由 service 构造；按载入行的主键定位）
func (Repo) UpdateGraphNodeColumns(db *gorm.DB, n *model.LlmopsGraphNode, cols map[string]any) error {
	return db.Model(n).Updates(cols).Error
}

// CreateGraphNode 落库图谱节点
func (Repo) CreateGraphNode(db *gorm.DB, n *model.LlmopsGraphNode) error {
	return db.Create(n).Error
}

// DeleteGraphNode 删除节点（软删除）
func (Repo) DeleteGraphNode(db *gorm.DB, n *model.LlmopsGraphNode) error {
	return db.Delete(n).Error
}

// ---------- 图谱边 ----------

// GraphEdgesByKb 库内有向边全量（BFS 邻接表装载用）
func (Repo) GraphEdgesByKb(db *gorm.DB, kbId uint) ([]model.LlmopsGraphEdge, error) {
	var list []model.LlmopsGraphEdge
	err := db.Where("kb_id = ?", kbId).Find(&list).Error
	return list, err
}

// CreateGraphEdge 落库图谱边
func (Repo) CreateGraphEdge(db *gorm.DB, e *model.LlmopsGraphEdge) error {
	return db.Create(e).Error
}

// DeleteGraphEdgesByNode 删除节点关联的全部边（起点或终点命中即删；删节点事务体内级联用）
func (Repo) DeleteGraphEdgesByNode(db *gorm.DB, nodeId uint) error {
	return db.Where("from_node_id = ? OR to_node_id = ?", nodeId, nodeId).Delete(&model.LlmopsGraphEdge{}).Error
}

// DeleteGraphEdgeByID 按主键删除边（软删除；返回影响行数供存在性判断）
func (Repo) DeleteGraphEdgeByID(db *gorm.DB, id uint) (int64, error) {
	res := db.Delete(&model.LlmopsGraphEdge{}, id)
	return res.RowsAffected, res.Error
}
