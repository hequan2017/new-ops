// Package service llmops：智能体管理（要求(5)）——CRUD + 六阶段状态 + 发布版本快照
package service

import (
	"encoding/json"
	"strings"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（llmops 段续用）
const (
	ErrCodeAgentNotFound = 2264
	ErrCodeAgentModeBad  = 2265
	ErrCodeAgentNameDup  = 2266
	ErrCodeAgentConfig   = 2267
	ErrCodeAgentStage    = 2268
)

// AgentModes 构建模式白名单（要求(5)：问答助手/交互应用/工作流/多智能体/Agentic）
var AgentModes = []string{"qa", "interactive", "workflow", "multi", "agentic"}

// AgentStages 六阶段白名单
var AgentStages = []string{"draft", "debug", "eval", "published", "operating", "monitor"}

// ValidAgentMode 模式白名单
func ValidAgentMode(m string) bool {
	for _, v := range AgentModes {
		if v == m {
			return true
		}
	}
	return false
}

// ValidAgentStage 阶段白名单
func ValidAgentStage(s string) bool {
	for _, v := range AgentStages {
		if v == s {
			return true
		}
	}
	return false
}

// clampMaxTurns 轮次上限夹取 1-20
func clampMaxTurns(n int) int {
	if n <= 0 {
		return 5
	}
	if n > 20 {
		return 20
	}
	return n
}

// AgentIn 智能体保存入参
type AgentIn struct {
	ID           uint   `json:"id"`
	Name         string `json:"name"`
	Mode         string `json:"mode"`
	Desc         string `json:"desc"`
	SysPrompt    string `json:"sysPrompt"`
	ModelId      uint   `json:"modelId"`
	KnowledgeIds string `json:"knowledgeIds"`
	MaxTurns     int    `json:"maxTurns"`
	ConfigJSON   string `json:"configJSON"`
}

// GetAgents 智能体列表
func (s *LlmopsServiceStruct) GetAgents() ([]model.LlmopsAgent, error) {
	list, err := s.repo.AgentList(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "查询智能体列表失败", err)
	}
	return list, nil
}

// SaveAgent 新建/更新智能体（名称唯一/模式白名单/配置 JSON 对象即检）
func (s *LlmopsServiceStruct) SaveAgent(in *AgentIn) (*model.LlmopsAgent, error) {
	if in == nil || strings.TrimSpace(in.Name) == "" || !ValidAgentMode(in.Mode) {
		return nil, codeErr(ErrCodeAgentModeBad, "名称必填且模式须为 qa/interactive/workflow/multi/agentic")
	}
	if strings.TrimSpace(in.ConfigJSON) != "" {
		var m map[string]any
		if err := json.Unmarshal([]byte(in.ConfigJSON), &m); err != nil {
			return nil, codeWrapf(ErrCodeAgentConfig, "配置须为 JSON 对象", err)
		}
	}
	count, err := s.repo.CountAgentByName(s.dbh(), in.Name, in.ID)
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "查询智能体重名失败", err)
	}
	if count > 0 {
		return nil, codeErr(ErrCodeAgentNameDup, "智能体名已存在")
	}
	maxTurns := clampMaxTurns(in.MaxTurns)
	if in.ID > 0 {
		ag, err := s.repo.FindAgent(s.dbh(), in.ID)
		if err != nil {
			return nil, codeErr(ErrCodeAgentNotFound, "智能体不存在")
		}
		if err := s.repo.UpdateAgentColumns(s.dbh(), &ag, map[string]any{
			"name": in.Name, "mode": in.Mode, "desc": in.Desc, "sys_prompt": in.SysPrompt,
			"model_id": in.ModelId, "knowledge_ids": in.KnowledgeIds,
			"max_turns": maxTurns, "config_json": in.ConfigJSON,
		}); err != nil {
			return nil, errx.Wrap(ErrCodeLlmopsStore, "更新智能体失败", err)
		}
		return &ag, nil
	}
	ag := &model.LlmopsAgent{
		Name: in.Name, Mode: in.Mode, Desc: in.Desc, SysPrompt: in.SysPrompt,
		ModelId: in.ModelId, KnowledgeIds: in.KnowledgeIds,
		MaxTurns: maxTurns, ConfigJSON: in.ConfigJSON, Status: "draft",
	}
	if err := s.repo.CreateAgent(s.dbh(), ag); err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "创建智能体失败", err)
	}
	return ag, nil
}

// SetAgentStage 生命周期阶段流转（白名单校验）
func (s *LlmopsServiceStruct) SetAgentStage(id uint, stage string) (*model.LlmopsAgent, error) {
	if !ValidAgentStage(stage) {
		return nil, codeErrf(ErrCodeAgentStage, "不支持的生命周期阶段: %s", stage)
	}
	ag, err := s.repo.FindAgent(s.dbh(), id)
	if err != nil {
		return nil, codeErr(ErrCodeAgentNotFound, "智能体不存在")
	}
	if err := s.repo.UpdateAgentStatus(s.dbh(), &ag, stage); err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "更新智能体阶段失败", err)
	}
	ag.Status = stage
	return &ag, nil
}

// PublishAgent 发布：配置快照落版本表（版本号自增）+ 状态置 published
func (s *LlmopsServiceStruct) PublishAgent(id uint, remark string) (*model.LlmopsAgentVersion, error) {
	ag, err := s.repo.FindAgent(s.dbh(), id)
	if err != nil {
		return nil, codeErr(ErrCodeAgentNotFound, "智能体不存在")
	}
	snapshot, _ := json.Marshal(map[string]any{
		"name": ag.Name, "mode": ag.Mode, "sysPrompt": ag.SysPrompt,
		"modelId": ag.ModelId, "knowledgeIds": ag.KnowledgeIds,
		"maxTurns": ag.MaxTurns, "configJSON": ag.ConfigJSON,
	})
	maxVer, err := s.repo.MaxAgentVersion(s.dbh(), id)
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "查询智能体最新版本号失败", err)
	}
	ver := &model.LlmopsAgentVersion{
		AgentId: id, Version: maxVer + 1, Snapshot: string(snapshot), Remark: remark,
	}
	if err := s.repo.CreateAgentVersion(s.dbh(), ver); err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "创建智能体版本失败", err)
	}
	if err := s.repo.UpdateAgentStatus(s.dbh(), &ag, "published"); err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "更新智能体状态失败", err)
	}
	return ver, nil
}

// GetAgentVersions 版本列表（倒序）
func (s *LlmopsServiceStruct) GetAgentVersions(agentId uint) ([]model.LlmopsAgentVersion, error) {
	list, err := s.repo.AgentVersionList(s.dbh(), agentId)
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "查询智能体版本列表失败", err)
	}
	return list, nil
}

// DeleteAgent 删除智能体（软删除）
func (s *LlmopsServiceStruct) DeleteAgent(id uint) error {
	rows, err := s.repo.DeleteAgent(s.dbh(), id)
	if err != nil {
		return errx.Wrap(ErrCodeLlmopsStore, "删除智能体失败", err)
	}
	if rows == 0 {
		return codeErr(ErrCodeAgentNotFound, "智能体不存在")
	}
	return nil
}
