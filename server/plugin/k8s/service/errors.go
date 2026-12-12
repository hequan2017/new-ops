package service

import "github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"

// k8s 插件错误码段：1500-1599
const (
	ErrCodeClusterNameRequired = 1501
	ErrCodeClusterDuplicate    = 1502
	ErrCodeKubeconfigInvalid   = 1503
	ErrCodeClusterNotFound     = 1504
	// 1505-1507 见 k8s_write.go（ReplicasInvalid/NamespaceReq/WorkloadNotFound）
	ErrCodeNodeNotFound          = 1508
	ErrCodeKindUnsupported       = 1509
	ErrCodeYAMLIdentityMismatch  = 1510
	ErrCodeYAMLEmpty             = 1511
	ErrCodeRepoURLInvalid        = 1512
	ErrCodeNsForbidden           = 1513
	ErrCodeK8sAgentUnsupported   = 1514
	ErrCodeK8sAgentAssetRequired = 1515
)

// K8sError 带业务错误码的错误：类型别名为内核 errx.AppError，分段码经 errx.Respond 直达响应 code 字段
// （既有调用点与 errors.As / 类型断言零改动）
type K8sError = errx.AppError

func newK8sErr(code int, msg string) *K8sError {
	return errx.New(code, msg)
}
