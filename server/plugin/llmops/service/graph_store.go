// Package service llmops：知识图谱库（要求(2) 四库之一）——节点/边管理 + BFS 多跳推理
// 口径：有向图；路径为 simple path（环内不重复节点）；路径数上限 100 防爆炸； hops 夹取 1-5。
package service

import (
	"strings"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（llmops 段续用）
const (
	ErrCodeGpKbTypeBad  = 2246
	ErrCodeGpNodeMiss   = 2247
	ErrCodeGpNodeDup    = 2248
	ErrCodeGpEdgeMiss   = 2249
	graphMaxHops        = 5
	graphMaxPaths       = 100
)

// PathStep 推理路径步骤
type PathStep struct {
	FromId   uint   `json:"fromId"`
	FromName string `json:"fromName"`
	Relation string `json:"relation"`
	ToId     uint   `json:"toId"`
	ToName   string `json:"toName"`
}

// GraphEdgeRef BFS 内存引用
type GraphEdgeRef struct {
	To       uint
	Relation string
}

// SaveGraphNode 新建/更新节点（库内同名去重）
func (s *LlmopsServiceStruct) SaveGraphNode(n *model.LlmopsGraphNode) error {
	if n == nil || strings.TrimSpace(n.Name) == "" {
		return codeErr(ErrCodeGpNodeMiss, "节点名不能为空")
	}
	kb, err := s.repo.FindKnowledgeByID(s.dbh(), n.KbId)
	if err != nil {
		return codeErr(ErrCodeKbNotFound, "知识库不存在")
	}
	if kb.Type != "graph" {
		return codeErrf(ErrCodeGpKbTypeBad, "仅 graph 类型知识库支持图谱节点（当前 %s）", kb.Type)
	}
	count, err := s.repo.CountGraphNodeByName(s.dbh(), n.KbId, n.Name, n.ID)
	if err != nil {
		return errx.Wrap(ErrCodeLlmopsStore, "查询图谱节点重名失败", err)
	}
	if count > 0 {
		return codeErr(ErrCodeGpNodeDup, "库内节点名已存在")
	}
	if n.ID > 0 {
		if err := s.repo.UpdateGraphNodeColumns(s.dbh(), n, map[string]any{"name": n.Name, "type": n.Type, "props": n.Props}); err != nil {
			return errx.Wrap(ErrCodeLlmopsStore, "更新图谱节点失败", err)
		}
		return nil
	}
	if err := s.repo.CreateGraphNode(s.dbh(), n); err != nil {
		return errx.Wrap(ErrCodeLlmopsStore, "创建图谱节点失败", err)
	}
	return nil
}

// GetGraphNodes 库内节点列表
func (s *LlmopsServiceStruct) GetGraphNodes(kbId uint) ([]model.LlmopsGraphNode, error) {
	list, err := s.repo.GraphNodesByKb(s.dbh(), kbId)
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "查询图谱节点失败", err)
	}
	return list, nil
}

// DeleteGraphNode 删除节点（级联删关联边）
func (s *LlmopsServiceStruct) DeleteGraphNode(id uint) error {
	err := s.dbh().Transaction(func(tx *gorm.DB) error {
		n, err := s.repo.FindGraphNodeByID(tx, id)
		if err != nil {
			return codeErr(ErrCodeGpNodeMiss, "节点不存在")
		}
		if err := s.repo.DeleteGraphEdgesByNode(tx, id); err != nil {
			return errx.Wrap(ErrCodeLlmopsStore, "删除图谱关联边失败", err)
		}
		if err := s.repo.DeleteGraphNode(tx, n); err != nil {
			return errx.Wrap(ErrCodeLlmopsStore, "删除图谱节点失败", err)
		}
		return nil
	})
	if err != nil {
		// 事务内已带码的错误保持原码上抛；开启 / 提交阶段的裸错误补存储码
		if errx.CodeOf(err) != 0 {
			return err
		}
		return errx.Wrap(ErrCodeLlmopsStore, "删除图谱节点失败", err)
	}
	return nil
}

// SaveGraphEdge 新建边（起终点须存在且同库）
func (s *LlmopsServiceStruct) SaveGraphEdge(e *model.LlmopsGraphEdge) error {
	if e == nil || strings.TrimSpace(e.Relation) == "" || e.FromNodeId == 0 || e.ToNodeId == 0 {
		return codeErr(ErrCodeGpEdgeMiss, "关系名与起终点必填")
	}
	from, err := s.repo.FindGraphNodeByID(s.dbh(), e.FromNodeId)
	if err != nil {
		return codeErr(ErrCodeGpNodeMiss, "起点节点不存在")
	}
	to, err := s.repo.FindGraphNodeByID(s.dbh(), e.ToNodeId)
	if err != nil {
		return codeErr(ErrCodeGpNodeMiss, "终点节点不存在")
	}
	if from.KbId != to.KbId {
		return codeErr(ErrCodeGpEdgeMiss, "起终点须同库")
	}
	e.KbId = from.KbId
	if err := s.repo.CreateGraphEdge(s.dbh(), e); err != nil {
		return errx.Wrap(ErrCodeLlmopsStore, "创建图谱边失败", err)
	}
	return nil
}

// GetGraphEdges 库内边列表
func (s *LlmopsServiceStruct) GetGraphEdges(kbId uint) ([]model.LlmopsGraphEdge, error) {
	list, err := s.repo.GraphEdgesByKb(s.dbh(), kbId)
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "查询图谱边失败", err)
	}
	return list, nil
}

// DeleteGraphEdge 删除边
func (s *LlmopsServiceStruct) DeleteGraphEdge(id uint) error {
	rows, err := s.repo.DeleteGraphEdgeByID(s.dbh(), id)
	if err != nil {
		return errx.Wrap(ErrCodeLlmopsStore, "删除图谱边失败", err)
	}
	if rows == 0 {
		return codeErr(ErrCodeGpEdgeMiss, "边不存在")
	}
	return nil
}

// BfsPaths 多跳路径枚举（纯函数，测试锚点）：simple path + hops 上限 + 路径数截断
func BfsPaths(adj map[uint][]GraphEdgeRef, start uint, maxHops int) [][]PathStep {
	if maxHops <= 0 {
		maxHops = 1
	}
	if maxHops > graphMaxHops {
		maxHops = graphMaxHops
	}
	var out [][]PathStep
	var walk func(node uint, hops int, path []PathStep, visited map[uint]bool)
	walk = func(node uint, hops int, path []PathStep, visited map[uint]bool) {
		if len(out) >= graphMaxPaths {
			return
		}
		if hops == 0 {
			return
		}
		for _, e := range adj[node] {
			if visited[e.To] {
				continue
			}
			step := PathStep{FromId: node, Relation: e.Relation, ToId: e.To}
			next := append(append([]PathStep{}, path...), step)
			out = append(out, next)
			if len(out) >= graphMaxPaths {
				return
			}
			visited[e.To] = true
			walk(e.To, hops-1, next, visited)
			visited[e.To] = false
			if len(out) >= graphMaxPaths { // 递归触顶后不再继续兄弟分支
				return
			}
		}
	}
	walk(start, maxHops, nil, map[uint]bool{start: true})
	return out
}

// GraphMultiHopQuery 多跳推理：起点出发枚举路径（relation 可选过滤）
func (s *LlmopsServiceStruct) GraphMultiHopQuery(kbId, startNodeId uint, maxHops int, relation string) ([][]PathStep, error) {
	kb, err := s.repo.FindKnowledgeByID(s.dbh(), kbId)
	if err != nil {
		return nil, codeErr(ErrCodeKbNotFound, "知识库不存在")
	}
	if kb.Type != "graph" {
		return nil, codeErrf(ErrCodeGpKbTypeBad, "仅 graph 类型知识库支持多跳推理（当前 %s）", kb.Type)
	}
	if _, err := s.repo.FindGraphNodeInKb(s.dbh(), kbId, startNodeId); err != nil {
		return nil, codeErr(ErrCodeGpNodeMiss, "起点节点不存在")
	}
	edges, err := s.repo.GraphEdgesByKb(s.dbh(), kbId)
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "查询图谱边失败", err)
	}
	adj := make(map[uint][]GraphEdgeRef, len(edges))
	for _, e := range edges {
		if relation != "" && e.Relation != relation {
			continue
		}
		adj[e.FromNodeId] = append(adj[e.FromNodeId], GraphEdgeRef{To: e.ToNodeId, Relation: e.Relation})
	}
	paths := BfsPaths(adj, startNodeId, maxHops)
	// 回填节点名（附随装饰读：名称装载失败仅留空，不阻断路径返回）
	names := map[uint]string{}
	if nodes, err := s.repo.GraphNodesByKb(s.dbh(), kbId); err == nil {
		for _, n := range nodes {
			names[n.ID] = n.Name
		}
	}
	for i := range paths {
		for j := range paths[i] {
			paths[i][j].FromName = names[paths[i][j].FromId]
			paths[i][j].ToName = names[paths[i][j].ToId]
		}
	}
	return paths, nil
}
