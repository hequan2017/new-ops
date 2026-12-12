// Package service llmops：多模型调度（按能力选模型：DefaultFor 优先，其余按近 N 次成功调用时延均值）
package service

import (
	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 调度口径常量
const (
	schedulerLatencyWindow = 10 // 近 N 次成功调用统计窗口
)

// PickByLatency 时延择优（纯函数，测试锚点）：无调用记录视为 0 优先；同分取 ID 小者
func PickByLatency(candidates []model.LlmopsModel, avgLatency map[uint]int64) uint {
	best := uint(0)
	bestScore := int64(-1)
	for _, m := range candidates {
		score := avgLatency[m.ID] // 无记录 → 0
		if bestScore < 0 || score < bestScore || (score == bestScore && m.ID < best) {
			best, bestScore = m.ID, score
		}
	}
	return best
}

// AvgLatencies 近 N 次成功调用时延均值（毫秒；无记录不计入返回 map）
func (s *LlmopsServiceStruct) AvgLatencies(modelIds []uint) map[uint]int64 {
	out := make(map[uint]int64, len(modelIds))
	if len(modelIds) == 0 {
		return out
	}
	// 取每模型近 N 次 ok 记录的均值：先查窗口内记录再聚合（兼容无窗口函数的 MySQL 版本）
	// 读失败按无记录处理：时延统计是调度择优的旁路输入，失败退化为同分（方法无错误返回位）
	logs, err := s.repo.FindModelCallLogOkList(s.dbh(), modelIds)
	if err != nil {
		return out
	}
	sum := make(map[uint]int64, len(modelIds))
	cnt := make(map[uint]int64, len(modelIds))
	for _, l := range logs { // 倒序遍历，每模型计满窗口即止
		if cnt[l.ModelId] >= schedulerLatencyWindow {
			continue
		}
		sum[l.ModelId] += l.LatencyMs
		cnt[l.ModelId]++
	}
	for id, c := range cnt {
		if c > 0 {
			out[id] = sum[id] / c
		}
	}
	return out
}

// SelectModel 按能力调度模型：DefaultFor 优先 → 其余按近 N 次成功调用时延均值择优
func (s *LlmopsServiceStruct) SelectModel(capability string) (*model.LlmopsModel, error) {
	if !ValidCapability(capability) {
		return nil, codeErrf(ErrCodeModelCapBad, "不支持的能力标签: %s", capability)
	}
	candidates, err := s.repo.FindModelEnabledByCapability(s.dbh(), capability)
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "查询候选模型失败", err)
	}
	// LIKE 收敛后再精确校验能力标签（避免 chat 误匹配 chats 等）
	var exact []model.LlmopsModel
	for _, m := range candidates {
		if modelHasCapability(&m, capability) {
			exact = append(exact, m)
		}
	}
	if len(exact) == 0 {
		return nil, codeErrf(ErrCodeGatewayCap, "无可用 %s 模型，请先注册", capability)
	}
	// DefaultFor 优先
	var ids []uint
	for _, m := range exact {
		if m.DefaultFor == capability {
			return &m, nil
		}
		ids = append(ids, m.ID)
	}
	latency := s.AvgLatencies(ids)
	bestId := PickByLatency(exact, latency)
	for _, m := range exact {
		if m.ID == bestId {
			return &m, nil
		}
	}
	return nil, codeErrf(ErrCodeGatewayCap, "无可用 %s 模型", capability)
}
