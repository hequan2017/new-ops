// Package service llmops：智能体调测（要求(5) 调测阶段）——工具回路接入的调试对话 + 会话历史
// 口径：debugChat 与普通 chat 的差别——非 qa 模式走 E03 工具回路（注册表内全部工具可用），
// trace 落消息 TraceJSON；qa 模式复用普通链路。
package service

import (
	"context"
	"encoding/json"
	"time"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// debugNow 调试对话计时起点（独立小函数便于测试替换）
func debugNow() time.Time { return time.Now() }

// collectAgentTools 注册表快照（调试会话可用工具面）
func collectAgentTools() map[string]AgentTool {
	toolRegMu.RLock()
	defer toolRegMu.RUnlock()
	out := make(map[string]AgentTool, len(toolRegistry))
	for k, v := range toolRegistry {
		out[k] = v
	}
	return out
}

// AgentDebugChat 调试对话：非 qa 模式走工具回路，trace 留档
func (s *LlmopsServiceStruct) AgentDebugChat(sessionId uint, userMsg string) (string, *AgentPlan, []ToolTrace, error) {
	sess, err := s.repo.FindAgentSession(s.dbh(), sessionId)
	if err != nil {
		return "", nil, nil, codeErr(ErrCodeSessionMiss, "会话不存在")
	}
	ag, err := s.repo.FindAgent(s.dbh(), sess.AgentId)
	if err != nil {
		return "", nil, nil, codeErr(ErrCodeAgentNotFound, "智能体不存在")
	}
	history, err := s.GetSessionMessages(sessionId, agentHistoryWindow)
	if err != nil {
		return "", nil, nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), chatHTTPClient.Timeout)
	defer cancel()
	chatFn := func(_ string, msgs []ChatMessage) (string, error) {
		content, _, err := s.ChatCompletion(ctx, ag.ModelId, msgs, nil)
		return content, err
	}

	var reply string
	var plan *AgentPlan
	var traces []ToolTrace
	started := debugNow()
	if ag.Mode == "qa" {
		reply, plan, err = runAgentTurn(chatFn, "qa", ag.SysPrompt, historyMessages(history), userMsg, ag.MaxTurns)
	} else {
		// 先拆解（容忍失败——调试模式下拆解失败继续走工具回路）
		_, plan, _ = runAgentTurn(chatFn, "workflow", ag.SysPrompt, nil, userMsg, 1)
		msgs := make([]ChatMessage, 0, len(history)+2)
		if ag.SysPrompt != "" {
			msgs = append(msgs, ChatMessage{Role: "system", Content: ag.SysPrompt})
		}
		msgs = append(msgs, historyMessages(history)...)
		msgs = append(msgs, ChatMessage{Role: "user", Content: userMsg})
		loopFn := func(_ string, loopMsgs []ChatMessage) (string, error) {
			return chatFn("", loopMsgs)
		}
		reply, traces, err = runToolLoop(loopFn, collectAgentTools(), userMsg, ag.MaxTurns)
	}
	s.recordAgentCall(ag.ID, sessionId, started, err)
	if err != nil {
		return "", nil, nil, err
	}
	planJSON := ""
	if plan != nil {
		b, _ := json.Marshal(plan)
		planJSON = string(b)
	}
	traceJSON := ""
	if len(traces) > 0 {
		b, _ := json.Marshal(traces)
		traceJSON = string(b)
	}
	err = s.dbh().Transaction(func(tx *gorm.DB) error {
		if err := s.repo.CreateAgentMessage(tx, &model.LlmopsAgentMessage{SessionId: sessionId, Role: "user", Content: userMsg}); err != nil {
			return err
		}
		return s.repo.CreateAgentMessage(tx, &model.LlmopsAgentMessage{SessionId: sessionId, Role: "assistant", Content: reply, PlanJSON: planJSON, TraceJSON: traceJSON})
	})
	if err != nil {
		return "", nil, nil, errx.Wrap(ErrCodeLlmopsStore, "调试会话消息落库失败", err)
	}
	return reply, plan, traces, nil
}

// ListAgentSessions 会话列表（调试历史入口）
func (s *LlmopsServiceStruct) ListAgentSessions(agentId uint, userKey string, page, pageSize int) ([]model.LlmopsAgentSession, int64, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	list, total, err := s.repo.AgentSessionPage(s.dbh(), agentId, userKey, page, pageSize)
	if err != nil {
		return nil, 0, errx.Wrap(ErrCodeLlmopsStore, "查询会话列表失败", err)
	}
	return list, total, nil
}
