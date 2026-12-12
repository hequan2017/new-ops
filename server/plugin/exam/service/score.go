// Package service exam：成绩与等级（采购件③）——判分发布落档 + 配置化分数线 + CSV 导出
// 口径：等级按得分率匹配（取满足的最高档；无匹配→不及格）；无配置时默认
// 优秀 0.9 / 良好 0.75 / 及格 0.6；发布逐卷判分并按 sheetId 幂等 upsert。
package service

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/exam/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（exam 段续用）
const ErrCodeScoreBad = 2416

// defaultLevelRules 默认分数线
func defaultLevelRules() []model.ExamLevelRule {
	return []model.ExamLevelRule{
		{Level: "优秀", MinRatio: 0.9},
		{Level: "良好", MinRatio: 0.75},
		{Level: "及格", MinRatio: 0.6},
	}
}

// DetermineLevel 等级判定（纯函数，测试锚点）：取满足的最高档
func DetermineLevel(rules []model.ExamLevelRule, total, full float64) string {
	if full <= 0 {
		return "不及格"
	}
	ratio := total / full
	sorted := make([]model.ExamLevelRule, len(rules))
	copy(sorted, rules)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].MinRatio > sorted[j].MinRatio })
	for _, r := range sorted {
		if ratio >= r.MinRatio {
			return r.Level
		}
	}
	return "不及格"
}

// scoresToCSV 成绩 CSV（纯函数，测试锚点）
func scoresToCSV(scores []model.ExamScore, names map[uint]string) string {
	var sb strings.Builder
	sb.WriteString("考生,总分,满分,等级\n")
	for _, s := range scores {
		sb.WriteString(fmt.Sprintf("%s,%.1f,%.1f,%s\n", names[s.CandidateId], s.Total, s.Full, s.Level))
	}
	return sb.String()
}

// PublishScores 发布成绩：逐卷判分 + 幂等落档
func (s *ExamService) PublishScores(examId uint, judgeModelId uint, multiPartial bool) (int, error) {
	db := s.dbh()
	exam, err := s.repo.FindExam(db, examId)
	if err != nil {
		return 0, examErr(ErrCodeExamNotFound, "考试不存在")
	}
	paper, err := s.repo.FindPaper(db, exam.PaperId)
	if err != nil {
		return 0, errx.Wrap(ErrCodeExamStore, "查询试卷失败", err)
	}
	sheets, err := s.repo.SheetsSubmittedByExam(db, examId)
	if err != nil {
		return 0, errx.Wrap(ErrCodeExamStore, "查询答卷失败", err)
	}
	if len(sheets) == 0 {
		return 0, examErr(ErrCodeScoreBad, "无已交卷答卷")
	}
	// 等级规则：考试级覆盖全局（查询失败按未配置处理，回退默认分数线）
	rules, _ := s.repo.LevelRulesByExam(db, examId)
	if len(rules) == 0 {
		rules, _ = s.repo.LevelRulesByExam(db, 0)
	}
	if len(rules) == 0 {
		rules = defaultLevelRules()
	}
	published := 0
	for _, sheet := range sheets {
		total, err := s.GradeSheet(sheet.ID, judgeModelId, multiPartial)
		if err != nil {
			return published, fmt.Errorf("答卷 %d 判分失败: %w", sheet.ID, err)
		}
		level := DetermineLevel(rules, total, s.paperTotalScore(paper))
		exist, err := s.repo.FindScoreBySheet(db, sheet.ID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			row := &model.ExamScore{ExamId: examId, SheetId: sheet.ID, CandidateId: sheet.CandidateId,
				Total: total, Full: s.paperTotalScore(paper), Level: level}
			if err := s.repo.CreateScore(db, row); err != nil {
				return published, errx.Wrap(ErrCodeExamStore, "成绩落档失败", err)
			}
		} else if err == nil {
			if err := s.repo.UpdateScoreColumns(db, exist.ID, map[string]any{
				"total": total, "full": s.paperTotalScore(paper), "level": level,
			}); err != nil {
				return published, errx.Wrap(ErrCodeExamStore, "成绩更新失败", err)
			}
		} else {
			return published, errx.Wrap(ErrCodeExamStore, "查询成绩失败", err)
		}
		published++
	}
	return published, nil
}

// paperTotalScore 试卷满分（锁定题目分值合计；查询失败按 0 计——与原口径一致）
func (s *ExamService) paperTotalScore(paper *model.ExamPaper) float64 {
	ids := paperQuestionIds(paper.QuestionIds)
	if len(ids) == 0 {
		return 0
	}
	total, _ := s.repo.QuestionScoreSum(s.dbh(), ids)
	return total
}

// GetScores 成绩单列表（examId 过滤，总分倒序）
func (s *ExamService) GetScores(examId uint, page, pageSize int) ([]model.ExamScore, int64, error) {
	// 分页口径冻结：page 下限 1、pageSize 钳位 [1,100] 缺省 20——归一后与 data.Page 语义等价
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	list, total, err := s.repo.ScoreList(s.dbh(), examId, page, pageSize)
	if err != nil {
		return nil, 0, errx.Wrap(ErrCodeExamStore, "查询成绩列表失败", err)
	}
	return list, total, nil
}

// ExportScores 成绩 CSV 导出（按总分降序）
func (s *ExamService) ExportScores(examId uint) (string, error) {
	db := s.dbh()
	list, err := s.repo.ScoresByExam(db, examId)
	if err != nil {
		return "", errx.Wrap(ErrCodeExamStore, "查询成绩失败", err)
	}
	if len(list) == 0 {
		return "", examErr(ErrCodeScoreBad, "暂无成绩")
	}
	names := map[uint]string{}
	cands, _ := s.repo.CandidatesByExam(db, examId)
	for _, c := range cands {
		names[c.ID] = c.Name
	}
	return scoresToCSV(list, names), nil
}

// PublishIn 成绩发布请求
type PublishIn struct {
	ExamId       uint `json:"examId" binding:"required"`
	JudgeModelId uint `json:"judgeModelId"`
	MultiPartial bool `json:"multiPartial"`
}
