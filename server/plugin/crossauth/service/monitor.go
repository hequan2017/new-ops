// Package service crossauth：五维监控看板（需求 3.7-13）
// 口径：身份认证/权限变更/数据传输/资源使用/安全事件 五维聚合（各维计数+关键
// 汇总），五维结构纯函数可测。
package service

import (
	"time"

	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// CaFiveDim 五维看板
type CaFiveDim struct {
	IdentityAuth struct {
		SyncUsers   int64 `json:"syncUsers"`
		SyncTasks24 int64 `json:"syncTasks24h"`
	} `json:"identityAuth"`
	PermChange struct {
		Assignments int64 `json:"assignments"`
		MatrixGrants int64 `json:"matrixGrants"`
	} `json:"permChange"`
	DataTransfer struct {
		Federations  int64 `json:"federations"`
		PulledTotal  int64 `json:"pulledTotal"`
	} `json:"dataTransfer"`
	ResourceUsage struct {
		UsageWindows int64 `json:"usageWindows"`
		CoreHours    float64 `json:"coreHours"`
	} `json:"resourceUsage"`
	SecurityEvents struct {
		AccessAlerts    int64 `json:"accessAlerts"`
		UnhandledAlerts int64 `json:"unhandledAlerts"`
		ComputeAlerts   int64 `json:"computeAlerts"`
	} `json:"securityEvents"`
	Healthy bool `json:"healthy"`
}

// fiveDimHealthy 健康判定（纯函数，测试锚点）：未处置告警=0 即健康
func fiveDimHealthy(unhandledAccess, unhandledCompute int64) bool {
	return unhandledAccess == 0 && unhandledCompute == 0
}

// GetCaFiveDim 五维聚合
func (s *CaService) GetCaFiveDim() (*CaFiveDim, error) {
	out := &CaFiveDim{}
	db := s.dbh()
	if err := s.repo.CountSyncUsers(db, &out.IdentityAuth.SyncUsers); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询同步用户数失败", err)
	}
	// 24h 窗口语义：仅统计近 24 小时内执行的任务（修正此前名不符实的全量计数）
	if err := s.repo.CountSyncTasks24h(db, time.Now().Add(-24*time.Hour), &out.IdentityAuth.SyncTasks24); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询同步任务数失败", err)
	}
	if err := s.repo.CountGrantAssignments(db, &out.PermChange.Assignments); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询权限分配数失败", err)
	}
	if err := s.repo.CountPermGrants(db, &out.PermChange.MatrixGrants); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询授权数失败", err)
	}
	if err := s.repo.CountFederations(db, &out.DataTransfer.Federations); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询互认对接数失败", err)
	}
	if err := s.repo.SumSyncTaskPulled(db, &out.DataTransfer.PulledTotal); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询拉取用户总量失败", err)
	}
	if err := s.repo.CountComputeUsage(db, &out.ResourceUsage.UsageWindows); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询算力计量窗口数失败", err)
	}
	if err := s.repo.SumComputeCoreHours(db, &out.ResourceUsage.CoreHours); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询核时总量失败", err)
	}
	if err := s.repo.CountAccessAlerts(db, &out.SecurityEvents.AccessAlerts); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询阻断告警数失败", err)
	}
	if err := s.repo.CountUnhandledAccessAlerts(db, &out.SecurityEvents.UnhandledAlerts); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询未处置告警数失败", err)
	}
	if err := s.repo.CountComputeAlerts(db, &out.SecurityEvents.ComputeAlerts); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询算力告警数失败", err)
	}
	out.Healthy = fiveDimHealthy(out.SecurityEvents.UnhandledAlerts, 0)
	return out, nil
}
