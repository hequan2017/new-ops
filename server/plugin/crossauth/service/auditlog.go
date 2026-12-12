// Package service crossauth：三级审计（需求 3.7-14）
// 口径：统一事件表+层级过滤——校级=全量（可按校筛选）、院系级=校+院系必填、
// 用户级=用户必填；层级白名单校验；事件登记 CST 时间。
package service

import (
	"strings"
	"time"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（crossauth 段 2900-2999）
const ErrCodeCaAuditEventParam = 2922

// CaAuditLevels 层级白名单
var CaAuditLevels = []string{"校级", "院系级", "用户级"}

// ValidCaAuditLevel 层级白名单
func ValidCaAuditLevel(l string) bool {
	for _, v := range CaAuditLevels {
		if v == l {
			return true
		}
	}
	return false
}

// RecordCaAuditEvent 登记事件
func (s *CaService) RecordCaAuditEvent(in *model.CaAuditEvent) (*model.CaAuditEvent, error) {
	if !ValidCaAuditLevel(in.Level) {
		return nil, errx.New(ErrCodeCaAuditEventParam, "层级须为 校级/院系级/用户级")
	}
	if strings.TrimSpace(in.Action) == "" {
		return nil, errx.New(ErrCodeCaAuditEventParam, "动作必填")
	}
	if in.OccurredAt == "" {
		in.OccurredAt = time.Now().In(caCst).Format("2006-01-02 15:04:05")
	}
	if err := s.repo.CreateAuditEvent(s.dbh(), in); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "登记审计事件失败", err)
	}
	return in, nil
}

// GetCaAuditEvents 分层查询
func (s *CaService) GetCaAuditEvents(level, school, dept, userName string, page, pageSize int) ([]model.CaAuditEvent, int64, error) {
	if !ValidCaAuditLevel(level) {
		return nil, 0, errx.New(ErrCodeCaAuditEventParam, "层级须为 校级/院系级/用户级")
	}
	// 层级口径约束
	switch level {
	case "院系级":
		if school == "" || dept == "" {
			return nil, 0, errx.New(ErrCodeCaAuditEventParam, "院系级查询须指定院校与院系")
		}
	case "用户级":
		if strings.TrimSpace(userName) == "" {
			return nil, 0, errx.New(ErrCodeCaAuditEventParam, "用户级查询须指定用户")
		}
	}
	// 口径冻结：与 data.Page 不等价（page<1 视为第 1 页；pageSize<1 或 >200 归一为 50，
	// 非 data.Page 的缺省 20、钳位 100、page<=0 全量 500），保留本地 Count+Offset/Limit
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 50
	}
	db := s.dbh()
	total, err := s.repo.CountAuditEvents(db, level, school, dept, userName)
	if err != nil {
		return nil, 0, errx.Wrap(ErrCodeCaStore, "统计审计事件失败", err)
	}
	list, err := s.repo.FindAuditEvents(db, level, school, dept, userName, page, pageSize)
	if err != nil {
		return nil, 0, errx.Wrap(ErrCodeCaStore, "查询审计事件失败", err)
	}
	return list, total, nil
}
