// Package service llmops：智能体评测（要求(5) 评测阶段）——评测集运行 + 规则/LLM 双轨打分
// 口径：被测回答经 qa 链单轮（sysPrompt+问题）；评分三型 contains/keyword(词表)/llm(评判模型
// 输出 {"score","reason"})；被测与评判双注入可测；明细留档。
package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（llmops 段续用）
const (
	ErrCodeAgentEvalMiss = 2276
	ErrCodeAgentScorer   = 2277
	agentEvalMaxSamples  = 30
)

// ParseAgentKeywords 词表解析（逗号分隔去空白去重）
func ParseAgentKeywords(csvLine string) []string {
	seen := map[string]bool{}
	var out []string
	for _, k := range strings.Split(csvLine, ",") {
		k = strings.TrimSpace(k)
		if k != "" && !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
}

// buildJudgePrompt LLM 评分 prompt（纯函数）
func buildJudgePrompt(question, expected, reply string) string {
	return "你是评测裁判。判断「回答」是否正确满足「期望」。只输出 JSON：{\"score\":0到1的分数,\"reason\":\"一句话理由\"}\n" +
		"问题：" + question + "\n期望：" + expected + "\n回答：" + reply
}

// ParseJudgeOutput 评判输出解析（纯函数：均衡截取+分数夹取 0-1）
func ParseJudgeOutput(text string) (float64, string, error) {
	obj, ok := extractJSONObject(text)
	if !ok {
		return 0, "", codeErr(ErrCodeAgentScorer, "评判输出解析失败")
	}
	var parsed struct {
		Score  *float64 `json:"score"`
		Reason string   `json:"reason"`
	}
	if err := json.Unmarshal([]byte(obj), &parsed); err != nil || parsed.Score == nil {
		return 0, "", codeErr(ErrCodeAgentScorer, "评判输出解析失败")
	}
	score := *parsed.Score
	if score < 0 {
		score = 0
	}
	if score > 1 {
		score = 1
	}
	return score, strings.TrimSpace(parsed.Reason), nil
}

// agentEvalDeps 评测依赖注入
type agentEvalDeps struct {
	replyFn func(question string) (string, error)                           // 被测智能体
	judgeFn func(question, expected, reply string) (float64, string, error) // LLM 评判（llm 型）
}

// evalAgentSamples 评测核心（注入式，测试锚点）：阈值 0.6（llm 型以评判分为准）
func evalAgentSamples(deps *agentEvalDeps, samples []EvalSample, scorerType string, keywords []string) ([]model.LlmopsAgentEvalResult, int, error) {
	results := make([]model.LlmopsAgentEvalResult, 0, len(samples))
	pass := 0
	for i, s := range samples {
		reply, err := deps.replyFn(s.Question)
		if err != nil {
			return nil, 0, fmt.Errorf("第 %d 条样本被测失败: %w", i+1, err)
		}
		var score float64
		detail := ""
		switch scorerType {
		case "contains":
			score = ScoreAnswer(&EvalMetric{Type: "contains"}, s.Expected, reply)
			detail = "包含匹配"
		case "keyword":
			score = ScoreAnswer(&EvalMetric{Type: "keyword", Keywords: keywords}, s.Expected, reply)
			detail = fmt.Sprintf("词表命中 %d/%d", countKeywordHits(keywords, reply), len(keywords))
		default: // llm
			score, detail, err = deps.judgeFn(s.Question, s.Expected, reply)
			if err != nil {
				return nil, 0, fmt.Errorf("第 %d 条样本评判失败: %w", i+1, err)
			}
		}
		p := score >= 0.6
		if p {
			pass++
		}
		results = append(results, model.LlmopsAgentEvalResult{
			Idx: i + 1, Question: s.Question, Reply: reply, Score: score, Pass: p, Detail: detail,
		})
	}
	return results, pass, nil
}

func countKeywordHits(keywords []string, reply string) int {
	lower := strings.ToLower(reply)
	n := 0
	for _, k := range keywords {
		if strings.Contains(lower, strings.ToLower(k)) {
			n++
		}
	}
	return n
}

// RunAgentEval 执行智能体评测
func (s *LlmopsServiceStruct) RunAgentEval(evalId uint) (*model.LlmopsAgentEval, error) {
	ev, err := s.repo.FindAgentEval(s.dbh(), evalId)
	if err != nil {
		return nil, codeErr(ErrCodeAgentEvalMiss, "评测任务不存在")
	}
	if ev.Status == "running" {
		return nil, codeErr(ErrCodeAgentScorer, "评测进行中")
	}
	ag, err := s.repo.FindAgent(s.dbh(), ev.AgentId)
	if err != nil {
		return nil, codeErr(ErrCodeAgentNotFound, "被测智能体不存在")
	}
	if ev.ScorerType == "llm" && ev.JudgeModelId == 0 {
		return nil, codeErr(ErrCodeAgentScorer, "llm 评分必须指定评判模型")
	}
	samples, err := ParseEvalSamples(ev.SamplesJSON)
	if err != nil {
		return nil, err
	}
	if len(samples) > agentEvalMaxSamples {
		samples = samples[:agentEvalMaxSamples]
	}
	// 状态机流转 running：重入闸门依赖该状态，落库失败必须显式返回
	if err := s.repo.UpdateAgentEvalColumns(s.dbh(), &ev, map[string]any{"status": "running", "err_msg": ""}); err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "更新评测任务状态失败", err)
	}

	keywords := ParseAgentKeywords(ev.Keywords)
	deps := &agentEvalDeps{
		replyFn: func(q string) (string, error) {
			ctx, cancel := context.WithTimeout(context.Background(), chatHTTPClient.Timeout)
			defer cancel()
			reply, _, err := runAgentTurn(func(_ string, msgs []ChatMessage) (string, error) {
				content, _, err := s.ChatCompletion(ctx, ag.ModelId, msgs, nil)
				return content, err
			}, "qa", ag.SysPrompt, nil, q, ag.MaxTurns)
			return reply, err
		},
		judgeFn: func(question, expected, reply string) (float64, string, error) {
			ctx, cancel := context.WithTimeout(context.Background(), chatHTTPClient.Timeout)
			defer cancel()
			content, _, err := s.ChatCompletion(ctx, ev.JudgeModelId, []ChatMessage{{Role: "user", Content: buildJudgePrompt(question, expected, reply)}}, nil)
			if err != nil {
				return 0, "", err
			}
			return ParseJudgeOutput(content)
		},
	}
	results, pass, evalErr := evalAgentSamples(deps, samples, ev.ScorerType, keywords)
	if evalErr != nil {
		// 失败状态回写为旁路尽力而为：已在返回原评测错误，状态落库失败不再覆盖该错误
		_ = s.repo.UpdateAgentEvalColumns(s.dbh(), &ev, map[string]any{"status": "failed", "err_msg": truncateSample(evalErr.Error())})
		return nil, evalErr
	}
	err = s.dbh().Transaction(func(tx *gorm.DB) error {
		if err := s.repo.DeleteAgentEvalResultsByEvalId(tx, evalId); err != nil {
			return err
		}
		for i := range results {
			results[i].EvalId = evalId
		}
		if err := s.repo.CreateAgentEvalResults(tx, results); err != nil {
			return err
		}
		return s.repo.UpdateAgentEvalColumns(tx, &ev, map[string]any{
			"status": "done", "sample_count": len(samples), "pass_count": pass, "err_msg": "",
		})
	})
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "评测结果落库失败", err)
	}
	ev.Status, ev.SampleCount, ev.PassCount = "done", len(samples), pass
	return &ev, nil
}

// GetAgentEvals 评测任务列表
func (s *LlmopsServiceStruct) GetAgentEvals() ([]model.LlmopsAgentEval, error) {
	list, err := s.repo.AgentEvalList(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "查询评测任务列表失败", err)
	}
	return list, nil
}

// SaveAgentEval 保存评测任务（评分配置即检）
func (s *LlmopsServiceStruct) SaveAgentEval(in *model.LlmopsAgentEval) (*model.LlmopsAgentEval, error) {
	if in == nil || strings.TrimSpace(in.Name) == "" || in.AgentId == 0 {
		return nil, codeErr(ErrCodeAgentEvalMiss, "名称与被测智能体必填")
	}
	switch in.ScorerType {
	case "contains", "keyword", "llm":
	default:
		return nil, codeErr(ErrCodeAgentScorer, "评分类型须为 contains/keyword/llm")
	}
	if in.ScorerType == "llm" && in.JudgeModelId == 0 {
		return nil, codeErr(ErrCodeAgentScorer, "llm 评分必须指定评判模型")
	}
	if in.ScorerType == "keyword" && len(ParseAgentKeywords(in.Keywords)) == 0 {
		return nil, codeErr(ErrCodeAgentScorer, "keyword 评分必须提供词表")
	}
	if _, err := ParseEvalSamples(in.SamplesJSON); err != nil {
		return nil, err
	}
	count, err := s.repo.CountAgentEvalByName(s.dbh(), in.Name, in.ID)
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "查询评测任务重名失败", err)
	}
	if count > 0 {
		return nil, codeErr(ErrCodeAgentEvalMiss, "评测名已存在")
	}
	if in.ID > 0 {
		ev, err := s.repo.FindAgentEval(s.dbh(), in.ID)
		if err != nil {
			return nil, codeErr(ErrCodeAgentEvalMiss, "评测任务不存在")
		}
		if err := s.repo.UpdateAgentEvalColumns(s.dbh(), &ev, map[string]any{
			"name": in.Name, "agent_id": in.AgentId, "samples_json": in.SamplesJSON,
			"scorer_type": in.ScorerType, "judge_model_id": in.JudgeModelId,
			"keywords": in.Keywords, "status": "pending",
		}); err != nil {
			return nil, errx.Wrap(ErrCodeLlmopsStore, "更新评测任务失败", err)
		}
		return &ev, nil
	}
	in.Status = "pending"
	if err := s.repo.CreateAgentEval(s.dbh(), in); err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "创建评测任务失败", err)
	}
	return in, nil
}

// GetAgentEvalResults 评测明细
func (s *LlmopsServiceStruct) GetAgentEvalResults(evalId uint) ([]model.LlmopsAgentEvalResult, error) {
	list, err := s.repo.AgentEvalResultList(s.dbh(), evalId)
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "查询评测明细失败", err)
	}
	return list, nil
}
