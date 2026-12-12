// Package service llmops：DB 路径单测公共夹具（data.OpenMemory 内存库 + 注入基座）。
// 各聚合根的 *_db_test.go 复用本夹具：newLlmopsTestBase 传入本测试涉及的模型即可，
// 再以 &LlmopsServiceStruct{base} 组装被测服务。
package service

import (
	"testing"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/global"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/data"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// newLlmopsTestBase 打开仅含给定模型的内存库并返回注入后的服务基座（同时返回库句柄供断言与造数）。
// 同时把底座 logger 换成空实现（旁路日志路径不致空指针），测试结束恢复。
func newLlmopsTestBase(t *testing.T, models ...any) (serviceBase, *gorm.DB) {
	t.Helper()
	db, err := data.OpenMemory(models...)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	oldLog := global.GVA_LOG
	global.GVA_LOG = zap.NewNop()
	t.Cleanup(func() { global.GVA_LOG = oldLog })
	return serviceBase{db: db}, db
}

// wantLlmopsCode 断言错误携带指定分段错误码
func wantLlmopsCode(t *testing.T, where string, err error, code int) {
	t.Helper()
	if errx.CodeOf(err) != code {
		t.Fatalf("%s 应 %d，实际 code=%d err=%v", where, code, errx.CodeOf(err), err)
	}
}
