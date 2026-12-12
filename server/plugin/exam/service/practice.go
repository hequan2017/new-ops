// Package service exam：实操题执行（采购件④）——算子/智能体双通道 + 过程留痕
// 口径：operator 通道跨插件调用 oplib 执行引擎（schema 校验+内置/脚本全量）；
// agent 通道跨插件调用 llmops 网关单轮作答（多轮工具回路走调试面，注明口径）；
// 执行输出自动写回答卷（questionId → 输出前 1000 rune，version=-1 强制保存）作为判分依据。
package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/hequan2017/new-ops/server/global"
	oplibModel "github.com/hequan2017/new-ops/server/plugin/oplib/model"
	oplibService "github.com/hequan2017/new-ops/server/plugin/oplib/service"

	"github.com/hequan2017/new-ops/server/plugin/exam/model"
	llmopsService "github.com/hequan2017/new-ops/server/plugin/llmops/service"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/text"
)

// 错误码（exam 段续用）
const (
	ErrCodePracticeBad = 2420
	practiceOutputMax  = 1000
)

// PracticeChannels 实操通道白名单
var PracticeChannels = []string{"operator", "agent"}

// ValidPracticeChannel 通道白名单
func ValidPracticeChannel(c string) bool {
	return c == "operator" || c == "agent"
}

// operatorRunFn 算子执行调用点（测试替换锚点；默认 oplib 执行引擎）。
// 约定：执行失败时同时返回留痕与错误，留痕内的输出仍作为作答过程记录。
var operatorRunFn = func(operatorId uint, argsJSON string) (*oplibModel.OplibRunLog, error) {
	return oplibService.OplibApp.ExecuteOperator(operatorId, argsJSON)
}

// agentChatFn 智能体作答调用点（测试替换锚点；默认 llmops 网关：能力调度选型 + 单轮作答）
var agentChatFn = func(ctx context.Context, input string) (string, error) {
	m, err := llmopsService.LlmopsService.SelectModel("chat")
	if err != nil {
		return "", err
	}
	content, _, err := llmopsService.LlmopsService.ChatCompletion(ctx, m.ID,
		[]llmopsService.ChatMessage{{Role: "user", Content: input}}, nil)
	return content, err
}

// truncatePracticeOutput 输出截断（纯函数：写回答卷的摘要口径）
func truncatePracticeOutput(s string) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= practiceOutputMax {
		return string(r)
	}
	return string(r[:practiceOutputMax]) + "…(截断)"
}

// RunPractice 实操执行：校验→执行→留痕→写回答卷
func (s *ExamService) RunPractice(sheetId, questionId uint, channel, target, input string) (*model.ExamPracticeLog, error) {
	if !ValidPracticeChannel(channel) {
		return nil, examErr(ErrCodePracticeBad, "通道须为 operator/agent")
	}
	if strings.TrimSpace(target) == "" {
		return nil, examErr(ErrCodePracticeBad, "执行目标不能为空")
	}
	db := s.dbh()
	sheet, err := s.repo.FindSheet(db, sheetId)
	if err != nil {
		return nil, examErr(ErrCodeSheetBad, "答卷不存在")
	}
	if sheet.Status != "ongoing" {
		return nil, examErr(ErrCodeSheetBad, "答卷已交卷")
	}
	exam, err := s.repo.FindExam(db, sheet.ExamId)
	if err != nil {
		return nil, errx.Wrap(ErrCodeExamStore, "查询考试失败", err)
	}
	if err := withinExamWindow(exam.StartTime, exam.EndTime, time.Now()); err != nil {
		return nil, err
	}

	log := &model.ExamPracticeLog{
		SheetId: sheetId, QuestionId: questionId, Channel: channel, Target: target, Input: input,
	}
	started := time.Now()
	switch channel {
	case "operator":
		runLog, err := operatorRunFn(parseUintTarget(target), input)
		log.LatencyMs = time.Since(started).Milliseconds()
		if err != nil {
			log.Ok = false
			log.ErrMsg = text.Truncate(err.Error(), 64)
			if runLog != nil && runLog.ResultJSON != "" {
				log.Output = runLog.ResultJSON
			}
		} else {
			log.Ok = true
			log.Output = runLog.ResultJSON
		}
	default: // agent：单轮对话作答（模型由能力调度选出）
		ctx, cancel := contextWithTimeout()
		defer cancel()
		content, errChat := agentChatFn(ctx, input)
		log.LatencyMs = time.Since(started).Milliseconds()
		if errChat != nil {
			log.Ok, log.ErrMsg = false, text.Truncate(errChat.Error(), 64)
		} else {
			log.Ok, log.Output = true, content
		}
	}
	if err := s.repo.CreatePracticeLog(db, log); err != nil {
		return nil, errx.Wrap(ErrCodeExamStore, "实操留痕落库失败", err)
	}
	// 输出写回答卷作为判分依据（强制版本）
	if log.Ok && log.Output != "" {
		answers := map[string]string{}
		if _, _, saved, err := s.GetSheetQuestions(sheetId); err == nil {
			for k, v := range saved {
				answers[k] = v
			}
		}
		answers[fmt.Sprintf("%d", questionId)] = truncatePracticeOutput(log.Output)
		if _, err := s.SaveAnswers(sheetId, answers, -1); err != nil {
			global.GVA_LOG.Error(fmt.Sprintf("llmops exam 实操输出写回失败: %v", err))
		}
	}
	return log, nil
}

// PracticeIn 实操执行请求
type PracticeIn struct {
	SheetId    uint   `json:"sheetId" binding:"required"`
	QuestionId uint   `json:"questionId" binding:"required"`
	Channel    string `json:"channel" binding:"required"`
	Target     string `json:"target" binding:"required"`
	Input      string `json:"input"`
}

// GetPracticeLogs 实操过程日志（终端面：sheetId 即凭证口径，仅返回本卷日志）
func (s *ExamService) GetPracticeLogs(sheetId, questionId uint) ([]model.ExamPracticeLog, error) {
	list, err := s.repo.PracticeLogList(s.dbh(), sheetId, questionId)
	if err != nil {
		return nil, errx.Wrap(ErrCodeExamStore, "查询实操日志失败", err)
	}
	return list, nil
}
