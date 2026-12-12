// Package service crossauth：应急演练与预案（需求 3.7-16）
// 口径：预案 10 类事件种子幂等（响应流程/责任分工/处置措施），更新即版本+1；
// 演练计划年度 2 次口径字段（达成判定纯函数）。
package service

import (
	"fmt"
	"strings"
	"time"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（crossauth 段 2900-2999）
const (
	ErrCodeCaDrillParam    = 2925
	ErrCodeCaDrillNotFound = 2926
)

// drillTargetMet 年度演练达成（纯函数，测试锚点）：执行数 ≥ 年度目标(2)
func drillTargetMet(executed, yearlyTarget int) bool {
	if yearlyTarget < 1 {
		yearlyTarget = 2
	}
	return executed >= yearlyTarget
}

// SaveCaPlaybook 新建/更新预案（更新版本+1）
func (s *CaService) SaveCaPlaybook(in *model.CaPlaybook) (*model.CaPlaybook, error) {
	if strings.TrimSpace(in.EventName) == "" || strings.TrimSpace(in.ResponseFlow) == "" {
		return nil, errx.New(ErrCodeCaDrillParam, "事件类型与响应流程必填")
	}
	if in.Status == "" {
		in.Status = "启用"
	}
	db := s.dbh()
	exist, err := s.repo.FindPlaybookByName(db, in.EventName)
	if err == nil {
		// 版本管理：内容更新版本+1
		err := s.repo.UpdatePlaybookColumns(db, exist, map[string]any{
			"response_flow": in.ResponseFlow, "duties": in.Duties, "measures": in.Measures,
			"version": exist.Version + 1, "status": in.Status,
		})
		if err != nil {
			return exist, errx.Wrap(ErrCodeCaStore, "更新预案失败", err)
		}
		exist.Version++
		return exist, nil
	}
	in.Version = 1
	if err := s.repo.CreatePlaybook(db, in); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "创建预案失败", err)
	}
	return in, nil
}

// GetCaPlaybooks 预案列表
func (s *CaService) GetCaPlaybooks() ([]model.CaPlaybook, error) {
	list, err := s.repo.FindPlaybooks(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询预案列表失败", err)
	}
	return list, nil
}

// SaveCaDrillPlan 新建/更新演练计划
func (s *CaService) SaveCaDrillPlan(in *model.CaDrillPlan) (*model.CaDrillPlan, error) {
	if strings.TrimSpace(in.PlaybookName) == "" || in.Year < 2000 {
		return nil, errx.New(ErrCodeCaDrillParam, "预案事件与年度必填")
	}
	db := s.dbh()
	if _, err := s.repo.FindPlaybookByName(db, in.PlaybookName); err != nil {
		return nil, errx.New(ErrCodeCaDrillNotFound, "预案不存在: "+in.PlaybookName)
	}
	if in.YearlyTarget < 1 {
		in.YearlyTarget = 2
	}
	count, err := s.repo.CountDrillPlansByNameYear(db, in.PlaybookName, in.Year)
	if err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询演练计划失败", err)
	}
	if count > 0 {
		return nil, errx.New(ErrCodeCaDrillParam, fmt.Sprintf("该预案本年度已有演练计划（年度 %d 次口径）", in.YearlyTarget))
	}
	if err := s.repo.CreateDrillPlan(db, in); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "创建演练计划失败", err)
	}
	return in, nil
}

// FinishCaDrillPlan 演练复盘归档
func (s *CaService) FinishCaDrillPlan(id uint, report, grade string) (*model.CaDrillPlan, error) {
	if strings.TrimSpace(report) == "" {
		return nil, errx.New(ErrCodeCaDrillParam, "复盘报告必填")
	}
	if grade != "优" && grade != "良" && grade != "需改进" {
		return nil, errx.New(ErrCodeCaDrillParam, "评定须为 优/良/需改进")
	}
	db := s.dbh()
	plan, err := s.repo.FindDrillPlan(db, id)
	if err != nil {
		return nil, errx.New(ErrCodeCaDrillNotFound, "演练计划不存在")
	}
	now := time.Now().In(caCst).Format("2006-01-02 15:04")
	if err := s.repo.UpdateDrillPlanColumns(db, plan, map[string]any{
		"report": report, "grade": grade, "executed_at": now,
	}); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "归档演练计划失败", err)
	}
	plan.Report = report
	plan.Grade = grade
	plan.ExecutedAt = now
	return plan, nil
}

// GetCaDrillPlans 演练计划列表（年度过滤）
func (s *CaService) GetCaDrillPlans(year int) ([]model.CaDrillPlan, error) {
	list, err := s.repo.FindDrillPlans(s.dbh(), year)
	if err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询演练计划列表失败", err)
	}
	return list, nil
}
