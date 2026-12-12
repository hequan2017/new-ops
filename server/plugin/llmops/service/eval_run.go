// Package service llmops：模型评估（要求(4)）——样本调用生成 + 指标判分 + 结果留档
// 口径：指标白名单 exact/contains/keyword；chat 调用以 chatFn 注入（单测用假模型）；
// 单轮同步批量上限 50 样本；明细全量落库。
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
	ErrCodeEvalNotFound = 2259
	ErrCodeEvalMetric   = 2260
	ErrCodeEvalSample   = 2261
	evalMaxSamples      = 50
)

// EvalMetric 指标定义
type EvalMetric struct {
	Type      string   `json:"type"` // exact/contains/keyword
	Threshold float64  `json:"threshold"`
	Keywords  []string `json:"keywords"`
}

// EvalSample 评测样本
type EvalSample struct {
	Question string `json:"question"`
	Expected string `json:"expected"`
}

// ParseEvalMetric 指标定义解析（白名单+阈值夹取+keyword 必须带词表）
func ParseEvalMetric(raw string) (*EvalMetric, error) {
	m := &EvalMetric{Type: "contains", Threshold: 1}
	if strings.TrimSpace(raw) != "" {
		if err := json.Unmarshal([]byte(raw), m); err != nil {
			return nil, codeWrapf(ErrCodeEvalMetric, "指标定义解析失败", err)
		}
	}
	switch m.Type {
	case "exact", "contains":
	case "keyword":
		if len(m.Keywords) == 0 {
			return nil, codeErr(ErrCodeEvalMetric, "keyword 指标必须提供词表")
		}
	default:
		return nil, codeErrf(ErrCodeEvalMetric, "不支持的指标类型: %s", m.Type)
	}
	if m.Threshold <= 0 || m.Threshold > 1 {
		m.Threshold = 0.6
	}
	return m, nil
}

// ParseEvalSamples 样本解析（非空校验+上限）
func ParseEvalSamples(raw string) ([]EvalSample, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, codeErr(ErrCodeEvalSample, "评测样本不能为空")
	}
	var samples []EvalSample
	if err := json.Unmarshal([]byte(raw), &samples); err != nil {
		return nil, codeWrapf(ErrCodeEvalSample, "样本解析失败", err)
	}
	if len(samples) == 0 {
		return nil, codeErr(ErrCodeEvalSample, "评测样本不能为空")
	}
	if len(samples) > evalMaxSamples {
		return nil, codeErrf(ErrCodeEvalSample, "样本数超上限 %d", evalMaxSamples)
	}
	for i, s := range samples {
		if strings.TrimSpace(s.Question) == "" {
			return nil, codeErrf(ErrCodeEvalSample, "第 %d 条样本问题为空", i+1)
		}
	}
	return samples, nil
}

// ScoreAnswer 判分（纯函数，测试锚点）：exact 归一全等/contains 包含/keyword 命中率
func ScoreAnswer(m *EvalMetric, expected, actual string) float64 {
	a := strings.ToLower(strings.TrimSpace(actual))
	switch m.Type {
	case "exact":
		if a == strings.ToLower(strings.TrimSpace(expected)) {
			return 1
		}
		return 0
	case "contains":
		if strings.Contains(a, strings.ToLower(strings.TrimSpace(expected))) {
			return 1
		}
		return 0
	default: // keyword
		if len(m.Keywords) == 0 {
			return 0
		}
		hit := 0
		for _, k := range m.Keywords {
			if strings.Contains(a, strings.ToLower(strings.TrimSpace(k))) {
				hit++
			}
		}
		return float64(hit) / float64(len(m.Keywords))
	}
}

// chatFunc 单轮问答注入点
type chatFunc func(question string) (string, error)

// evalSamples 批量评测（注入 chatFn；返回明细与通过数）
func evalSamples(fn chatFunc, samples []EvalSample, m *EvalMetric) ([]model.LlmopsEvalResult, int, error) {
	results := make([]model.LlmopsEvalResult, 0, len(samples))
	pass := 0
	for i, s := range samples {
		actual, err := fn(s.Question)
		if err != nil {
			return nil, 0, fmt.Errorf("第 %d 条样本调用失败: %w", i+1, err)
		}
		score := ScoreAnswer(m, s.Expected, actual)
		p := score >= m.Threshold
		if p {
			pass++
		}
		results = append(results, model.LlmopsEvalResult{
			Idx: i + 1, Question: s.Question, Expected: s.Expected,
			Actual: actual, Score: score, Pass: p,
		})
	}
	return results, pass, nil
}

// RunEval 执行评估（同步小批量；状态机 pending/failed→running→done/failed）
func (s *LlmopsServiceStruct) RunEval(runId uint) (*model.LlmopsEvalRun, error) {
	run, err := s.repo.FindEvalRun(s.dbh(), runId)
	if err != nil {
		return nil, codeErr(ErrCodeEvalNotFound, "评估任务不存在")
	}
	if run.Status == "running" {
		return nil, codeErr(ErrCodeEvalMetric, "评估进行中")
	}
	metric, err := ParseEvalMetric(run.MetricJSON)
	if err != nil {
		return nil, err
	}
	samples, err := ParseEvalSamples(run.SamplesJSON)
	if err != nil {
		return nil, err
	}
	// 状态机流转 running：重入闸门依赖该状态，落库失败必须显式返回
	if err := s.repo.UpdateEvalRunColumns(s.dbh(), &run, map[string]any{"status": "running", "err_msg": ""}); err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "更新评估任务状态失败", err)
	}

	chat := func(q string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), chatHTTPClient.Timeout)
		defer cancel()
		content, _, err := s.ChatCompletion(ctx, run.ModelId, []ChatMessage{{Role: "user", Content: q}}, nil)
		return content, err
	}
	results, pass, evalErr := evalSamples(chat, samples, metric)
	if evalErr != nil {
		// 失败状态回写为旁路尽力而为：已在返回原评估错误，状态落库失败不再覆盖该错误
		_ = s.repo.UpdateEvalRunColumns(s.dbh(), &run, map[string]any{"status": "failed", "err_msg": truncateSample(evalErr.Error())})
		return nil, evalErr
	}
	err = s.dbh().Transaction(func(tx *gorm.DB) error {
		if err := s.repo.DeleteEvalResultsByRunId(tx, runId); err != nil {
			return err
		}
		for i := range results {
			results[i].RunId = runId
		}
		if err := s.repo.CreateEvalResults(tx, results); err != nil {
			return err
		}
		return s.repo.UpdateEvalRunColumns(tx, &run, map[string]any{
			"status": "done", "sample_count": len(samples), "pass_count": pass, "err_msg": "",
		})
	})
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "评估结果落库失败", err)
	}
	run.Status, run.SampleCount, run.PassCount = "done", len(samples), pass
	return &run, nil
}

// GetEvalRuns 评估任务列表
func (s *LlmopsServiceStruct) GetEvalRuns(page, pageSize int) ([]model.LlmopsEvalRun, int64, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 10
	}
	list, total, err := s.repo.EvalRunPage(s.dbh(), page, pageSize)
	if err != nil {
		return nil, 0, errx.Wrap(ErrCodeLlmopsStore, "查询评估任务列表失败", err)
	}
	return list, total, nil
}

// SaveEvalRun 新建/更新评估任务（名称唯一；指标/样本即检）
func (s *LlmopsServiceStruct) SaveEvalRun(in *model.LlmopsEvalRun) (*model.LlmopsEvalRun, error) {
	if in == nil || strings.TrimSpace(in.Name) == "" || in.ModelId == 0 {
		return nil, codeErr(ErrCodeEvalNotFound, "名称与被测模型必填")
	}
	if _, err := ParseEvalMetric(in.MetricJSON); err != nil {
		return nil, err
	}
	if _, err := ParseEvalSamples(in.SamplesJSON); err != nil {
		return nil, err
	}
	count, err := s.repo.CountEvalRunByName(s.dbh(), in.Name, in.ID)
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "查询评估任务重名失败", err)
	}
	if count > 0 {
		return nil, codeErr(ErrCodeEvalNotFound, "评估名已存在")
	}
	if in.ID > 0 {
		run, err := s.repo.FindEvalRun(s.dbh(), in.ID)
		if err != nil {
			return nil, codeErr(ErrCodeEvalNotFound, "评估任务不存在")
		}
		if err := s.repo.UpdateEvalRunColumns(s.dbh(), &run, map[string]any{
			"name": in.Name, "model_id": in.ModelId, "dataset_id": in.DatasetId,
			"samples_json": in.SamplesJSON, "metric_json": in.MetricJSON, "status": "pending",
		}); err != nil {
			return nil, errx.Wrap(ErrCodeLlmopsStore, "更新评估任务失败", err)
		}
		return &run, nil
	}
	in.Status = "pending"
	if err := s.repo.CreateEvalRun(s.dbh(), in); err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "创建评估任务失败", err)
	}
	return in, nil
}

// GetEvalResults 评估明细
func (s *LlmopsServiceStruct) GetEvalResults(runId uint) ([]model.LlmopsEvalResult, error) {
	list, err := s.repo.EvalResultList(s.dbh(), runId)
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "查询评估明细失败", err)
	}
	return list, nil
}
