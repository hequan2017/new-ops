// Package service job 插件业务逻辑与错误码
// 错误码分段：1201-1207 脚本库/变量组（job_script.go）、1211-1214 批量执行
package service

import "github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"

// 批量执行错误码
const (
	ErrCodeParamInvalid      = 1211
	ErrCodeHostNotAuthorized = 1212
	ErrCodeNoCredential      = 1213
	ErrCodeBatchNotRunning   = 1214
)

// JobError 带业务错误码的错误：类型别名为内核 errx.AppError，分段码经 errx.Respond 直达响应 code 字段
// （既有调用点与 errors.As / 类型断言零改动）
type JobError = errx.AppError

func newJobErr(code int, msg string) *JobError {
	return errx.New(code, msg)
}
