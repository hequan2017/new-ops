// Package service crossauth：资源访问权限匹配与告警（需求 3.7-11）
// 口径：访问校验=矩阵(Q08)+互认(Q03)双门，任一拒绝即阻断并落告警（推送 归属校
// 管理员+安全团队，响应 ≤5 分钟口径字段）；放行仅留访问日志。
package service

import (
	"fmt"
	"strings"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（crossauth 段 2900-2999）
const ErrCodeCaAccessParam = 2919

// accessVerdict 双门判定（纯函数，测试锚点）
func accessVerdict(matrixAllowed bool, trustAllowed bool, matrixReason, trustReason string) (bool, string) {
	switch {
	case !matrixAllowed && !trustAllowed:
		return false, "矩阵拒绝(" + matrixReason + ")；互认拒绝(" + trustReason + ")"
	case !matrixAllowed:
		return false, "矩阵拒绝: " + matrixReason
	case !trustAllowed:
		return false, "互认拒绝: " + trustReason
	default:
		return true, "矩阵与互认均放行"
	}
}

// AccessCheckReq 访问校验入参（导出供 API 层绑定）
type AccessCheckReq struct {
	UserName string `json:"userName"`
	School   string `json:"school"`
	Dept     string `json:"dept"`
	Identity string `json:"identity"`
	Resource string `json:"resource"`
}

// CheckCaAccess 访问校验（双门+阻断告警）
func (s *CaService) CheckCaAccess(in AccessCheckReq) (map[string]any, error) {
	if strings.TrimSpace(in.Resource) == "" {
		return nil, errx.New(ErrCodeCaAccessParam, "资源必填")
	}
	matrixOut, err := s.CheckCaMatrix(in.School, in.Dept, in.UserName, in.Resource)
	if err != nil {
		return nil, err
	}
	trustOut, err := s.CheckCaTrust(in.Identity, in.Resource)
	if err != nil {
		return nil, err
	}
	allowed, reason := accessVerdict(
		matrixOut["allowed"].(bool), trustOut["allowed"].(bool),
		fmt.Sprintf("%v", matrixOut["reason"]), fmt.Sprintf("%v", trustOut["reason"]),
	)
	db := s.dbh()
	log := model.CaAccessLog{
		UserName: in.UserName, School: in.School, Resource: in.Resource,
		Allowed: allowed, Reason: reason,
	}
	if err := s.repo.CreateAccessLog(db, &log); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "记录访问日志失败", err)
	}
	out := map[string]any{"allowed": allowed, "reason": reason, "logId": log.ID}
	if !allowed {
		alert := model.CaAlert{
			UserName: in.UserName, School: in.School, Resource: in.Resource,
			BlockReason: reason, PushedTo: "归属校管理员+安全团队", ResponseMinutes: 5,
		}
		if err := s.repo.CreateAlert(db, &alert); err != nil {
			return nil, errx.Wrap(ErrCodeCaStore, "创建阻断告警失败", err)
		}
		out["alertId"] = alert.ID
	}
	return out, nil
}

// GetCaAccessLogs 访问日志（用户过滤，倒序分页）
func (s *CaService) GetCaAccessLogs(userName string, page, pageSize int) ([]model.CaAccessLog, int64, error) {
	// 口径冻结：与 data.Page 不等价（page<1 视为第 1 页；pageSize<1 或 >200 归一为 20，
	// 非 data.Page 的钳位 100、page<=0 全量 500），保留本地 Count+Offset/Limit
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 20
	}
	db := s.dbh()
	total, err := s.repo.CountAccessLogs(db, userName)
	if err != nil {
		return nil, 0, errx.Wrap(ErrCodeCaStore, "统计访问日志失败", err)
	}
	list, err := s.repo.FindAccessLogs(db, userName, page, pageSize)
	if err != nil {
		return nil, 0, errx.Wrap(ErrCodeCaStore, "查询访问日志失败", err)
	}
	return list, total, nil
}

// GetCaAlerts 告警列表（处置状态过滤，倒序分页）
func (s *CaService) GetCaAlerts(handled string, page, pageSize int) ([]model.CaAlert, int64, error) {
	// 口径冻结：与 data.Page 不等价（page<1 视为第 1 页；pageSize<1 或 >200 归一为 20，
	// 非 data.Page 的钳位 100、page<=0 全量 500），保留本地 Count+Offset/Limit
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 20
	}
	db := s.dbh()
	total, err := s.repo.CountAlertsByHandled(db, handled)
	if err != nil {
		return nil, 0, errx.Wrap(ErrCodeCaStore, "统计阻断告警失败", err)
	}
	list, err := s.repo.FindAlertsByHandled(db, handled, page, pageSize)
	if err != nil {
		return nil, 0, errx.Wrap(ErrCodeCaStore, "查询阻断告警失败", err)
	}
	return list, total, nil
}

// HandleCaAlert 处置告警
func (s *CaService) HandleCaAlert(id uint) error {
	rows, err := s.repo.UpdateAlertHandled(s.dbh(), id)
	if err != nil {
		return errx.Wrap(ErrCodeCaStore, "处置告警失败", err)
	}
	if rows == 0 {
		return errx.New(ErrCodeCaAccessParam, "告警不存在")
	}
	return nil
}
