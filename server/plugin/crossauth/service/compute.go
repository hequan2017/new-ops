// Package service crossauth：算力使用防护（需求 3.7-12）
// 口径：单用户 1 小时窗口累计核时——>1000 核时=限流阻断、>800（80%）=降优先级
// 标记、其余放行（决策纯函数）；用量按 用户×小时窗口 幂等累计；越阈自动告警留痕。
package service

import (
	"fmt"
	"strings"
	"time"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（crossauth 段 2900-2999）
const ErrCodeCaComputeParam = 2921

// 算力阈值口径
const (
	CaCoreHoursLimit     = 1000.0 // 单用户 1 小时核时上限
	CaCoreHoursSoftLimit = 800.0  // 降优先级阈值（80%）
)

// computeDecision 阈值决策（纯函数，测试锚点）："放行"/"降优先级"/"限流"
func computeDecision(coreHours float64) string {
	switch {
	case coreHours > CaCoreHoursLimit:
		return "限流"
	case coreHours > CaCoreHoursSoftLimit:
		return "降优先级"
	default:
		return "放行"
	}
}

// RecordCaComputeUsage 记录用量（用户×小时窗口累计+决策）
func (s *CaService) RecordCaComputeUsage(userName string, gpuHours, coreHours float64) (map[string]any, error) {
	if strings.TrimSpace(userName) == "" || coreHours < 0 || gpuHours < 0 {
		return nil, errx.New(ErrCodeCaComputeParam, "用户必填且用量非负")
	}
	window := time.Now().In(caCst).Format("2006-01-02 15")
	db := s.dbh()
	usage, err := s.repo.FindComputeUsage(db, userName, window)
	if err == nil {
		if err := s.repo.UpdateComputeUsageColumns(db, usage.ID, map[string]any{
			"gpu_hours": usage.GpuHours + gpuHours, "core_hours": usage.CoreHours + coreHours,
		}); err != nil {
			return nil, errx.Wrap(ErrCodeCaStore, "用量累计失败", err)
		}
		usage.GpuHours += gpuHours
		usage.CoreHours += coreHours
	} else {
		usage = &model.CaComputeUsage{
			UserName: userName, WindowHour: window,
			GpuHours: gpuHours, CoreHours: coreHours,
		}
		if err := s.repo.CreateComputeUsage(db, usage); err != nil {
			return nil, errx.Wrap(ErrCodeCaStore, "用量落库失败", err)
		}
	}
	decision := computeDecision(usage.CoreHours)
	out := map[string]any{
		"userName": userName, "windowHour": window,
		"coreHours": usage.CoreHours, "decision": decision,
		"limit":     CaCoreHoursLimit, "softLimit": CaCoreHoursSoftLimit,
	}
	if decision != "放行" {
		alert := model.CaComputeAlert{
			UserName: userName, WindowHour: window, CoreHours: usage.CoreHours,
			Action: decision,
			Reason: fmt.Sprintf("小时窗口核时 %.0f 触发阈值（限流 >%.0f / 降优先级 >%.0f）", usage.CoreHours, CaCoreHoursLimit, CaCoreHoursSoftLimit),
		}
		if err := s.repo.CreateComputeAlert(db, &alert); err != nil {
			return nil, errx.Wrap(ErrCodeCaStore, "告警留痕失败", err)
		}
		out["alerted"] = true
	}
	return out, nil
}

// GetCaComputeUsages 用量列表（用户过滤）
func (s *CaService) GetCaComputeUsages(userName string) ([]model.CaComputeUsage, error) {
	list, err := s.repo.ComputeUsageList(s.dbh(), userName)
	if err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询用量失败", err)
	}
	return list, nil
}

// GetCaComputeAlerts 算力告警列表
func (s *CaService) GetCaComputeAlerts(handled string) ([]model.CaComputeAlert, error) {
	list, err := s.repo.ComputeAlertList(s.dbh(), handled)
	if err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询告警失败", err)
	}
	return list, nil
}

// HandleCaComputeAlert 处置
func (s *CaService) HandleCaComputeAlert(id uint) error {
	rows, err := s.repo.SetComputeAlertHandled(s.dbh(), id)
	if err != nil {
		return errx.Wrap(ErrCodeCaStore, "告警处置失败", err)
	}
	if rows == 0 {
		return errx.New(ErrCodeCaComputeParam, "告警不存在")
	}
	return nil
}
