// llmops 业务错误构造：分段码既写入错误的 Code 字段（errx.AppError，经 errx.Respond 直达响应 code），
// 又保留既有「[码]文案」消息形态——既有文案、既有测试断言（按码数字匹配 err.Error()）与前端提示均不变。

package service

import (
	"fmt"

	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// codeErr 等价于 fmt.Errorf("[%d]%s", code, msg)
func codeErr(code int, msg string) error {
	return errx.New(code, fmt.Sprintf("[%d]%s", code, msg))
}

// codeErrf 等价于 fmt.Errorf("[%d]"+format, code, a...)；format 不得含 %w（带原因的错误用 codeWrapf）
func codeErrf(code int, format string, a ...any) error {
	return errx.New(code, fmt.Sprintf("[%d]"+format, append([]any{code}, a...)...))
}

// codeWrapf 等价于 fmt.Errorf("[%d]"+format+": %w", code, append(a, cause)...)：
// 消息追加「: 原因」并保留 Unwrap 链；只在 cause 非 nil 的分支里调用
func codeWrapf(code int, format string, cause error, a ...any) error {
	return errx.Wrap(code, fmt.Sprintf("[%d]"+format, append([]any{code}, a...)...), cause)
}
