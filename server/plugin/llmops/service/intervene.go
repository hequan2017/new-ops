// Package service llmops：干预机制（要求(8)）——会话人工接管 + 敏感词拦截
// 口径：接管中会话拒绝自动回复（返回接管提示）；敏感词两动作——block 命中即拒、
// replace 命中替换后放行；词匹配纯函数注入词表可测；chat 入口前置校验。
package service

import (
	"strings"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// ErrCodeIntervene 敏感词域错误码。原为 2298，与提示词资产码 ErrCodePromptAssetKind 撞号——后者先定义、
// 保留 2298，本码让位到段内腾出的空号（原占用者 ErrCodeAssetEvent 从未被引用，已移除）
const ErrCodeIntervene = 2222

// takeoverNotice 接管中自动回复文案
const takeoverNotice = "本会话已由人工接管，自动回复暂停。请稍候或联系值守人员。"

// TakeOverSession 人工接管
func (s *LlmopsServiceStruct) TakeOverSession(sessionId uint, operator string) (*model.LlmopsAgentSession, error) {
	sess, err := s.repo.FindAgentSession(s.dbh(), sessionId)
	if err != nil {
		return nil, codeErr(ErrCodeSessionMiss, "会话不存在")
	}
	if err := s.repo.UpdateAgentSessionColumns(s.dbh(), &sess, map[string]any{
		"taken_over": true, "taken_over_by": strings.TrimSpace(operator),
	}); err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "更新会话接管状态失败", err)
	}
	sess.TakenOver, sess.TakenOverBy = true, operator
	return &sess, nil
}

// ReleaseSession 解除接管
func (s *LlmopsServiceStruct) ReleaseSession(sessionId uint) (*model.LlmopsAgentSession, error) {
	sess, err := s.repo.FindAgentSession(s.dbh(), sessionId)
	if err != nil {
		return nil, codeErr(ErrCodeSessionMiss, "会话不存在")
	}
	if err := s.repo.UpdateAgentSessionColumns(s.dbh(), &sess, map[string]any{
		"taken_over": false, "taken_over_by": "",
	}); err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "更新会话接管状态失败", err)
	}
	sess.TakenOver, sess.TakenOverBy = false, ""
	return &sess, nil
}

// wordHit 词命中结果（纯函数载体）
type wordHit struct {
	Word        string
	Action      string
	Replacement string
}

// matchSensitiveWords 词表匹配（纯函数，测试锚点）：返回命中的词与替换后文本
func matchSensitiveWords(text string, words []model.LlmopsSensitiveWord) (hits []wordHit, replaced string) {
	replaced = text
	for _, w := range words {
		if !w.Enabled || w.Word == "" {
			continue
		}
		if strings.Contains(text, w.Word) {
			hits = append(hits, wordHit{Word: w.Word, Action: w.Action, Replacement: w.Replacement})
			if w.Action == "replace" && w.Replacement != "" {
				replaced = strings.ReplaceAll(replaced, w.Word, w.Replacement)
			}
		}
	}
	return hits, replaced
}

// CheckTextInput 文本前置校验（chat 入口用）：block 命中 → 拒；replace → 返回净化文本
func (s *LlmopsServiceStruct) CheckTextInput(text string) (blocked bool, cleaned string, hits []string, err error) {
	words, err := s.repo.SensitiveWordEnabledList(s.dbh())
	if err != nil {
		return false, text, nil, errx.Wrap(ErrCodeLlmopsStore, "查询敏感词失败", err)
	}
	wordHits, replaced := matchSensitiveWords(text, words)
	if len(wordHits) == 0 {
		return false, text, nil, nil
	}
	names := make([]string, 0, len(wordHits))
	for _, h := range wordHits {
		names = append(names, h.Word)
	}
	for _, h := range wordHits {
		if h.Action == "block" {
			return true, text, names, codeErr(ErrCodeIntervene, "内容含受限词，已被拦截")
		}
	}
	return false, replaced, names, nil
}

// ListSensitiveWords 敏感词列表
func (s *LlmopsServiceStruct) ListSensitiveWords() ([]model.LlmopsSensitiveWord, error) {
	list, err := s.repo.SensitiveWordList(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "查询敏感词列表失败", err)
	}
	return list, nil
}

// SaveSensitiveWord 新增/更新敏感词
func (s *LlmopsServiceStruct) SaveSensitiveWord(in *model.LlmopsSensitiveWord) (*model.LlmopsSensitiveWord, error) {
	if in == nil || strings.TrimSpace(in.Word) == "" {
		return nil, codeErr(ErrCodeIntervene, "敏感词不能为空")
	}
	if in.Action != "block" && in.Action != "replace" {
		in.Action = "block"
	}
	count, err := s.repo.CountSensitiveWordByWord(s.dbh(), in.Word, in.ID)
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "查询敏感词重名失败", err)
	}
	if count > 0 {
		return nil, codeErr(ErrCodeIntervene, "敏感词已存在")
	}
	if in.ID > 0 {
		w, err := s.repo.FindSensitiveWord(s.dbh(), in.ID)
		if err != nil {
			return nil, codeErr(ErrCodeIntervene, "敏感词不存在")
		}
		if err := s.repo.UpdateSensitiveWordColumns(s.dbh(), &w, map[string]any{
			"word": in.Word, "action": in.Action, "replacement": in.Replacement, "enabled": in.Enabled,
		}); err != nil {
			return nil, errx.Wrap(ErrCodeLlmopsStore, "更新敏感词失败", err)
		}
		return &w, nil
	}
	if err := s.repo.CreateSensitiveWord(s.dbh(), in); err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "创建敏感词失败", err)
	}
	return in, nil
}

// DeleteSensitiveWord 删除敏感词
func (s *LlmopsServiceStruct) DeleteSensitiveWord(id uint) error {
	rows, err := s.repo.DeleteSensitiveWord(s.dbh(), id)
	if err != nil {
		return errx.Wrap(ErrCodeLlmopsStore, "删除敏感词失败", err)
	}
	if rows == 0 {
		return codeErr(ErrCodeIntervene, "敏感词不存在")
	}
	return nil
}

// TakeOverIn 接管请求
type TakeOverIn struct {
	SessionId uint   `json:"sessionId" binding:"required"`
	Operator  string `json:"operator" binding:"required"`
}
