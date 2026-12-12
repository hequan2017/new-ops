// Package service eduadmin：智能招聘（需求 3.6-12）
// 口径：匹配度=关键词重合率×0.7 + 经验达标率×0.3（经验达标率=min(1,年限/max(最低年限,1))），
// 高≥0.7 / 中≥0.45 / 低；筛选=按融合分降序输出三档标记，纯函数可测。
package service

import (
	"math"
	"sort"
	"strings"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（eduadmin 段 2800-2899）
const (
	ErrCodeEduRecruitParam   = 2807
	ErrCodeEduRecruitNotFound = 2808
)

// splitSkills 逗号分隔技能集合（小写去空白）
func splitSkills(s string) map[string]bool {
	set := map[string]bool{}
	for _, part := range strings.Split(s, ",") {
		p := strings.ToLower(strings.TrimSpace(part))
		if p != "" {
			set[p] = true
		}
	}
	return set
}

// recruitMatch 匹配结果
type recruitMatch struct {
	model.EduResume
	Overlap float64 `json:"overlap"` // 技能重合率
	Score   float64 `json:"score"`   // 融合分
	Level   string  `json:"level"`   // 高/中/低
}

// matchResume 匹配打分（纯函数，测试锚点）
func matchResume(resume model.EduResume, position model.EduPosition) recruitMatch {
	req := splitSkills(position.RequiredSkill)
	own := splitSkills(resume.Skills)
	overlap := 0.0
	if len(req) > 0 {
		hit := 0
		for k := range req {
			if own[k] {
				hit++
			}
		}
		overlap = float64(hit) / float64(len(req))
	}
	minYears := position.MinYears
	if minYears < 1 {
		minYears = 1
	}
	expFactor := float64(resume.Years) / float64(minYears)
	if expFactor > 1 {
		expFactor = 1
	}
	if expFactor < 0 {
		expFactor = 0
	}
	score := round2(0.7*overlap + 0.3*expFactor)
	level := "低"
	switch {
	case score >= 0.7:
		level = "高"
	case score >= 0.45:
		level = "中"
	}
	return recruitMatch{EduResume: resume, Overlap: round2(overlap), Score: score, Level: level}
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// ScreenCandidates 候选人筛选（按融合分降序）
func (s *EduadminService) ScreenCandidates(positionId uint) ([]recruitMatch, error) {
	position, err := s.repo.FindEduPosition(s.dbh(), positionId)
	if err != nil {
		return nil, errx.New(ErrCodeEduRecruitNotFound, "岗位不存在")
	}
	resumes, err := s.repo.EduResumeScreenList(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "查询简历失败", err)
	}
	matches := make([]recruitMatch, 0, len(resumes))
	for _, r := range resumes {
		matches = append(matches, matchResume(r, *position))
	}
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].Score != matches[j].Score {
			return matches[i].Score > matches[j].Score
		}
		return matches[i].ID < matches[j].ID
	})
	return matches, nil
}

// SaveEduResume 新建/更新简历
func (s *EduadminService) SaveEduResume(in *model.EduResume) (*model.EduResume, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, errx.New(ErrCodeEduRecruitParam, "姓名必填")
	}
	if in.ID > 0 {
		exist, err := s.repo.FindEduResume(s.dbh(), in.ID)
		if err != nil {
			return nil, errx.New(ErrCodeEduRecruitNotFound, "简历不存在")
		}
		if err := s.repo.UpdateEduResumeColumns(s.dbh(), exist, map[string]any{
			"name": in.Name, "education": in.Education, "years": in.Years,
			"skills": in.Skills, "resume_text": in.ResumeText,
		}); err != nil {
			return nil, errx.Wrap(ErrCodeEduStore, "更新简历失败", err)
		}
		return exist, nil
	}
	if err := s.repo.CreateEduResume(s.dbh(), in); err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "创建简历失败", err)
	}
	return in, nil
}

// GetEduResumes 简历列表
func (s *EduadminService) GetEduResumes(page, pageSize int) ([]model.EduResume, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 20
	}
	list, total, err := s.repo.EduResumePage(s.dbh(), page, pageSize)
	if err != nil {
		return nil, 0, errx.Wrap(ErrCodeEduStore, "查询简历失败", err)
	}
	return list, total, nil
}

// SaveEduPosition 新建/更新岗位
func (s *EduadminService) SaveEduPosition(in *model.EduPosition) (*model.EduPosition, error) {
	if strings.TrimSpace(in.Title) == "" || strings.TrimSpace(in.RequiredSkill) == "" {
		return nil, errx.New(ErrCodeEduRecruitParam, "岗位名与必备技能必填")
	}
	if in.ID > 0 {
		exist, err := s.repo.FindEduPosition(s.dbh(), in.ID)
		if err != nil {
			return nil, errx.New(ErrCodeEduRecruitNotFound, "岗位不存在")
		}
		if err := s.repo.UpdateEduPositionColumns(s.dbh(), exist, map[string]any{
			"title": in.Title, "dept": in.Dept, "required_skill": in.RequiredSkill,
			"min_years": in.MinYears, "min_education": in.MinEducation, "headcount": in.Headcount,
		}); err != nil {
			return nil, errx.Wrap(ErrCodeEduStore, "更新岗位失败", err)
		}
		return exist, nil
	}
	if err := s.repo.CreateEduPosition(s.dbh(), in); err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "创建岗位失败", err)
	}
	return in, nil
}

// GetEduPositions 岗位列表
func (s *EduadminService) GetEduPositions(page, pageSize int) ([]model.EduPosition, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 20
	}
	list, total, err := s.repo.EduPositionPage(s.dbh(), page, pageSize)
	if err != nil {
		return nil, 0, errx.Wrap(ErrCodeEduStore, "查询岗位失败", err)
	}
	return list, total, nil
}
