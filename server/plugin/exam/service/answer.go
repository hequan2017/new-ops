// Package service exam：答题链路（券码登录→拉题脱敏→答案幂等保存→交卷防重）
// 口径：拉题剥除标准答案；保存走乐观锁版本号（幂等：同版本重复保存返回成功）；
// 保存/交卷均校验考试进行中 + 时间窗；交卷状态机 ongoing→submitted 行锁防重。
package service

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/exam/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（exam 段续用）
const (
	ErrCodeSheetBad    = 2411
	ErrCodeSheetWindow = 2412
	ErrCodeSheetVer    = 2413
)

// stripAnswers 拉题脱敏（纯函数，测试锚点）：剥除标准答案
func stripAnswers(qs []model.ExamQuestion) []model.ExamQuestion {
	out := make([]model.ExamQuestion, len(qs))
	for i, q := range qs {
		q.Answer = ""
		out[i] = q
	}
	return out
}

// checkVersion 乐观锁版本校验（纯函数：incoming<0 视为强制；不等报 2413）
func checkVersion(current, incoming int) error {
	if incoming < 0 {
		return nil
	}
	if incoming != current {
		return examErr(ErrCodeSheetVer, "版本冲突（当前 v%d，提交 v%d），请刷新后重试", current, incoming)
	}
	return nil
}

// withinExamWindow 作答时间窗校验（纯函数）
func withinExamWindow(start, end, now time.Time) error {
	if now.Before(start) {
		return examErr(ErrCodeSheetWindow, "考试未开始")
	}
	if now.After(end) {
		return examErr(ErrCodeSheetWindow, "考试已结束")
	}
	return nil
}

// LoginByTicket 券码登录：校验考生与考试 → 幂等创建答卷
func (s *ExamService) LoginByTicket(ticket, userKey string) (*model.ExamAnswerSheet, *model.ExamExam, error) {
	ticket = strings.ToUpper(strings.TrimSpace(ticket))
	if ticket == "" {
		return nil, nil, examErr(ErrCodeSheetBad, "券码不能为空")
	}
	db := s.dbh()
	cand, err := s.repo.FindCandidateByTicket(db, ticket)
	if err != nil {
		return nil, nil, examErr(ErrCodeSheetBad, "券码无效")
	}
	exam, err := s.repo.FindExam(db, cand.ExamId)
	if err != nil {
		return nil, nil, examErr(ErrCodeExamNotFound, "考试不存在")
	}
	if exam.Status != "ongoing" {
		return nil, nil, examErr(ErrCodeSheetWindow, "考试未在进行中（当前 %s）", exam.Status)
	}
	if err := withinExamWindow(exam.StartTime, exam.EndTime, time.Now()); err != nil {
		return nil, nil, err
	}
	// 关联 userKey（幂等；旁路留痕，失败不影响登录）
	if userKey != "" && cand.UserKey != userKey {
		_ = s.repo.UpdateCandidateColumns(db, cand.ID, map[string]any{"user_key": userKey})
	}
	sheet, err := s.repo.FindSheetByExamCand(db, exam.ID, cand.ID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		sheet = &model.ExamAnswerSheet{
			ExamId: exam.ID, CandidateId: cand.ID,
			AnswersJSON: "{}", StartedAt: time.Now(), Status: "ongoing",
		}
		if err := s.repo.CreateSheet(db, sheet); err != nil {
			return nil, nil, errx.Wrap(ErrCodeExamStore, "答卷落库失败", err)
		}
	} else if err != nil {
		return nil, nil, errx.Wrap(ErrCodeExamStore, "查询答卷失败", err)
	}
	// 状态推进为已入场（旁路留痕，失败不影响登录）
	_ = s.repo.UpdateCandidateColumns(db, cand.ID, map[string]any{"status": "entered"})
	return sheet, exam, nil
}

// GetSheetQuestions 拉题（答卷 + 试卷题目脱敏 + 已存答案）
func (s *ExamService) GetSheetQuestions(sheetId uint) ([]model.ExamQuestion, *model.ExamAnswerSheet, map[string]string, error) {
	db := s.dbh()
	sheetRow, err := s.repo.FindSheet(db, sheetId)
	if err != nil {
		return nil, nil, nil, examErr(ErrCodeSheetBad, "答卷不存在")
	}
	exam, err := s.repo.FindExam(db, sheetRow.ExamId)
	if err != nil {
		return nil, nil, nil, errx.Wrap(ErrCodeExamStore, "查询考试失败", err)
	}
	paper, err := s.repo.FindPaper(db, exam.PaperId)
	if err != nil {
		return nil, nil, nil, errx.Wrap(ErrCodeExamStore, "查询试卷失败", err)
	}
	if paper.QuestionIds == "" {
		return []model.ExamQuestion{}, sheetRow, map[string]string{}, nil
	}
	idStrs := strings.Split(paper.QuestionIds, ",")
	ids := make([]uint, 0, len(idStrs))
	for _, idStr := range idStrs {
		if id, e := strconv.ParseUint(strings.TrimSpace(idStr), 10, 64); e == nil {
			ids = append(ids, uint(id))
		}
	}
	questions, err := s.repo.FindQuestionsByIds(db, ids)
	if err != nil {
		return nil, nil, nil, errx.Wrap(ErrCodeExamStore, "拉题失败", err)
	}
	questions = stripAnswers(questions)
	answers := map[string]string{}
	_ = json.Unmarshal([]byte(sheetRow.AnswersJSON), &answers)
	return questions, sheetRow, answers, nil
}

// SaveAnswers 答案保存（乐观锁幂等；进行中+时间窗校验）
func (s *ExamService) SaveAnswers(sheetId uint, answers map[string]string, version int) (*model.ExamAnswerSheet, error) {
	var sheet *model.ExamAnswerSheet
	err := s.dbh().Transaction(func(tx *gorm.DB) error {
		row, err := s.repo.FindSheetLock(tx, sheetId)
		if err != nil {
			return examErr(ErrCodeSheetBad, "答卷不存在")
		}
		sheet = row
		if sheet.Status != "ongoing" {
			return examErr(ErrCodeSheetBad, "答卷已交卷，不可再保存")
		}
		exam, err := s.repo.FindExam(tx, sheet.ExamId)
		if err != nil {
			return errx.Wrap(ErrCodeExamStore, "查询考试失败", err)
		}
		if err := withinExamWindow(exam.StartTime, exam.EndTime, time.Now()); err != nil {
			return err
		}
		if err := checkVersion(sheet.Version, version); err != nil {
			return err
		}
		b, _ := json.Marshal(answers)
		return s.repo.UpdateSheetColumns(tx, sheet.ID, map[string]any{
			"answers_json": string(b), "version": sheet.Version + 1,
		})
	})
	if err != nil {
		return nil, err
	}
	sheet.Version++
	return sheet, nil
}

// SubmitSheet 交卷（行锁状态机防重；幂等返回已交卷答卷）
func (s *ExamService) SubmitSheet(sheetId uint) (*model.ExamAnswerSheet, error) {
	var result *model.ExamAnswerSheet
	err := s.dbh().Transaction(func(tx *gorm.DB) error {
		sheet, err := s.repo.FindSheetLock(tx, sheetId)
		if err != nil {
			return examErr(ErrCodeSheetBad, "答卷不存在")
		}
		if sheet.Status == "submitted" {
			result = sheet // 幂等
			return nil
		}
		now := time.Now()
		if err := s.repo.UpdateSheetColumns(tx, sheet.ID, map[string]any{
			"status": "submitted", "submitted_at": now,
		}); err != nil {
			return errx.Wrap(ErrCodeExamStore, "交卷落库失败", err)
		}
		sheet.Status, sheet.SubmittedAt = "submitted", &now
		result = sheet
		return nil
	})
	if err != nil {
		return nil, err
	}
	// 考生状态推进为已交卷（旁路留痕，失败不影响交卷结果）
	_ = s.repo.UpdateCandidateColumns(s.dbh(), result.CandidateId, map[string]any{"status": "submitted"})
	return result, nil
}

// TicketLoginIn 券码登录请求
type TicketLoginIn struct {
	Ticket  string `json:"ticket" binding:"required"`
	UserKey string `json:"userKey"`
}

// SaveAnswersIn 答案保存请求（version=-1 强制）
type SaveAnswersIn struct {
	SheetId uint              `json:"sheetId" binding:"required"`
	Answers map[string]string `json:"answers"`
	Version int               `json:"version"`
}

// SubmitIn 交卷请求
type SubmitIn struct {
	SheetId uint `json:"sheetId" binding:"required"`
}
