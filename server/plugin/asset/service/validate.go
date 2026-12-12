// Package service asset 插件业务逻辑
package service

import (
	"fmt"
	"net"

	"github.com/hequan2017/new-ops/server/plugin/asset/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// asset 插件错误码段：1000-1099
const (
	ErrCodeHostnameRequired = 1001
	ErrCodeIPInvalid        = 1002
	ErrCodeIPDuplicate      = 1003
	ErrCodeStatusInvalid    = 1004
	ErrCodeJumpHostInvalid  = 1021 // 原与 GroupNameRequired 重号 1012，错开
	ErrCodeHostFPMismatch   = 1022 // SSH 主机公钥指纹不匹配（安全拒绝；原与 GroupDuplicate 重号 1013，错开）
)

// ServiceError 带业务错误码的错误：类型别名为内核 errx.AppError，分段码经 errx.Respond 直达响应 code 字段
// （既有调用点 newServiceErr 与 errors.As(err, *ServiceError) 断言零改动）
type ServiceError = errx.AppError

func newServiceErr(code int, msg string) *ServiceError {
	return errx.New(code, msg)
}

// validateHost 主机资产校验（纯逻辑，不依赖 DB，可单测）
func validateHost(h *model.AssetHost) error {
	if h == nil {
		return newServiceErr(ErrCodeHostnameRequired, "主机信息不能为空")
	}
	if h.Hostname == "" {
		return newServiceErr(ErrCodeHostnameRequired, "主机名不能为空")
	}
	if net.ParseIP(h.IP) == nil {
		return newServiceErr(ErrCodeIPInvalid, fmt.Sprintf("内网IP格式不合法: %s", h.IP))
	}
	if h.PublicIP != "" && net.ParseIP(h.PublicIP) == nil {
		return newServiceErr(ErrCodeIPInvalid, fmt.Sprintf("公网IP格式不合法: %s", h.PublicIP))
	}
	switch h.Status {
	case "":
		h.Status = model.AssetStatusRunning // 默认状态
	case model.AssetStatusRunning, model.AssetStatusStopped,
		model.AssetStatusMaintain, model.AssetStatusRetired:
	default:
		return newServiceErr(ErrCodeStatusInvalid, fmt.Sprintf("非法的资产状态: %s", h.Status))
	}
	// 跳板机自引用在源头拦截（级联侧 buildJumpChain 亦有环检测兜底）
	if h.JumpHostID != nil && *h.JumpHostID != 0 && *h.JumpHostID == h.ID {
		return newServiceErr(ErrCodeJumpHostInvalid, "跳板机不能指向自身")
	}
	return nil
}
