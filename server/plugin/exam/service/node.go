// Package service exam：分布式调度（采购件③）——节点注册/心跳 + 领卷分片分配
// 口径：节点按 region 优先 + 负载升序择优；分片以 sheetId 唯一索引幂等（重复领取返回原分配）；
// 心跳超时节点自动离线（阈值可注入）。
package service

import (
	"errors"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/exam/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（exam 段续用）
const (
	ErrCodeNodeBad      = 2417
	nodeStaleDefaultMin = 5
)

// isStale 心跳超时判定（纯函数，测试锚点）
func isStale(last, now time.Time, staleMinutes int) bool {
	return now.Sub(last) > time.Duration(staleMinutes)*time.Minute
}

// pickNode 择优节点（纯函数，测试锚点）：online → region 优先 → 负载升序 → 名称序
func pickNode(nodes []model.ExamNode, preferRegion string) (string, error) {
	var candidates []model.ExamNode
	for _, n := range nodes {
		if n.Status == "online" {
			candidates = append(candidates, n)
		}
	}
	if len(candidates) == 0 {
		return "", examErr(ErrCodeNodeBad, "无在线考试节点")
	}
	sort.Slice(candidates, func(i, j int) bool {
		ri, rj := candidates[i].Region == preferRegion, candidates[j].Region == preferRegion
		if ri != rj {
			return ri
		}
		if candidates[i].Load != candidates[j].Load {
			return candidates[i].Load < candidates[j].Load
		}
		return candidates[i].NodeKey < candidates[j].NodeKey
	})
	return candidates[0].NodeKey, nil
}

// ExamServiceApp 引用（避免循环说明：调度方法挂 ExamService）

// RegisterNode 注册/更新节点（upsert 幂等）
func (s *ExamService) RegisterNode(nodeKey, name, region string) (*model.ExamNode, error) {
	if strings.TrimSpace(nodeKey) == "" {
		return nil, examErr(ErrCodeNodeBad, "节点标识不能为空")
	}
	db := s.dbh()
	node, err := s.repo.FindNodeByKey(db, nodeKey)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		node = &model.ExamNode{NodeKey: nodeKey, Name: name, Region: region,
			LastHeartbeat: time.Now(), Status: "online"}
		if err := s.repo.CreateNode(db, node); err != nil {
			return nil, errx.Wrap(ErrCodeExamStore, "节点注册落库失败", err)
		}
		return node, nil
	}
	if err != nil {
		return nil, errx.Wrap(ErrCodeExamStore, "查询节点失败", err)
	}
	updates := map[string]any{"last_heartbeat": time.Now(), "status": "online"}
	if name != "" {
		updates["name"] = name
	}
	if region != "" {
		updates["region"] = region
	}
	if err := s.repo.UpdateNodeColumns(db, node.ID, updates); err != nil {
		return nil, errx.Wrap(ErrCodeExamStore, "节点更新失败", err)
	}
	node.Status = "online"
	return node, nil
}

// NodeHeartbeat 心跳（不存在自动注册；负载回传）
func (s *ExamService) NodeHeartbeat(nodeKey string, load int) (*model.ExamNode, error) {
	node, err := s.repo.FindNodeByKey(s.dbh(), nodeKey)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return s.RegisterNode(nodeKey, "", "")
		}
		return nil, errx.Wrap(ErrCodeExamStore, "查询节点失败", err)
	}
	if err := s.repo.UpdateNodeColumns(s.dbh(), node.ID, map[string]any{
		"last_heartbeat": time.Now(), "load": load, "status": "online",
	}); err != nil {
		return nil, errx.Wrap(ErrCodeExamStore, "节点心跳落库失败", err)
	}
	node.Load, node.Status = load, "online"
	return node, nil
}

// MarkStaleNodesOffline 超时节点批量离线（返回离线数）
func (s *ExamService) MarkStaleNodesOffline(staleMinutes int) (int64, error) {
	if staleMinutes <= 0 {
		staleMinutes = nodeStaleDefaultMin
	}
	threshold := time.Now().Add(-time.Duration(staleMinutes) * time.Minute)
	affected, err := s.repo.NodesMarkStaleOffline(s.dbh(), threshold)
	if err != nil {
		return 0, errx.Wrap(ErrCodeExamStore, "离线清扫失败", err)
	}
	return affected, nil
}

// GetNodes 节点列表
func (s *ExamService) GetNodes() ([]model.ExamNode, error) {
	list, err := s.repo.NodeList(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeExamStore, "查询节点列表失败", err)
	}
	return list, nil
}

// AssignShard 领卷分片（行锁事务 + sheetId 唯一幂等）
func (s *ExamService) AssignShard(examId, sheetId uint, preferRegion string) (*model.ExamShard, error) {
	var result *model.ExamShard
	err := s.dbh().Transaction(func(tx *gorm.DB) error {
		// 幂等：已分配直接返回
		exist, err := s.repo.FindShardBySheetLock(tx, sheetId)
		if err == nil {
			result = exist
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return errx.Wrap(ErrCodeExamStore, "查询分片失败", err)
		}
		// 候选节点（行锁防并发同择）
		nodes, err := s.repo.FindNodesOnlineLock(tx)
		if err != nil {
			return errx.Wrap(ErrCodeExamStore, "查询在线节点失败", err)
		}
		nodeKey, err := pickNode(nodes, preferRegion)
		if err != nil {
			return err
		}
		shard := &model.ExamShard{ExamId: examId, SheetId: sheetId, NodeKey: nodeKey, IssuedAt: time.Now()}
		if err := s.repo.CreateShard(tx, shard); err != nil {
			return errx.Wrap(ErrCodeExamStore, "分片落库失败", err)
		}
		if err := s.repo.BumpNodeLoad(tx, nodeKey); err != nil {
			return errx.Wrap(ErrCodeExamStore, "节点负载累加失败", err)
		}
		result = shard
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// NodeIn 节点注册请求
type NodeIn struct {
	NodeKey string `json:"nodeKey" binding:"required"`
	Name    string `json:"name"`
	Region  string `json:"region"`
}

// NodeHeartbeatIn 心跳请求
type NodeHeartbeatIn struct {
	NodeKey string `json:"nodeKey" binding:"required"`
	Load    int    `json:"load"`
}

// AssignIn 分片分配请求
type AssignIn struct {
	ExamId  uint   `json:"examId" binding:"required"`
	SheetId uint   `json:"sheetId" binding:"required"`
	Region  string `json:"region"`
}
