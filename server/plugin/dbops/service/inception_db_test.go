// Package service dbops：审核引擎配置与工单审核/执行状态机 DB 路径单测（data.OpenMemory 内存库注入）。
// 无真实 goInception：以「引擎未配置 / 引擎已配置但不可达」两种提交前失败场景验证状态机——
// 审核不落库、执行安全回退"审核通过"、滞留"执行中"清扫。（提交后失败不回退的路径需真实引擎，未覆盖）
package service

import (
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/hequan2017/new-ops/server/global"
	"github.com/hequan2017/new-ops/server/plugin/dbops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// setOrderStatus 直接改写工单状态（造数：绕过引擎把工单推进到指定状态）
func setOrderStatus(t *testing.T, s *DbopsService, id uint, status string) {
	t.Helper()
	if err := s.dbh().Model(&model.DbopsOrder{}).Where("id = ?", id).Update("status", status).Error; err != nil {
		t.Fatalf("造数改状态 %q: %v", status, err)
	}
}

// orderStatusOf 读回工单
func orderStatusOf(t *testing.T, s *DbopsService, id uint) *model.DbopsOrder {
	t.Helper()
	order, err := s.repo.FindOrder(s.dbh(), id)
	if err != nil {
		t.Fatalf("FindOrder %d: %v", id, err)
	}
	return order
}

// TestInceptionConfigServiceDB 审核引擎配置（内存库）：未配置回默认值 / 单行 upsert / 连通探活
func TestInceptionConfigServiceDB(t *testing.T) {
	s, db := newDbopsService(t)

	// 未配置：读取回默认值不报错；连通测试 1708
	cfg, err := s.GetInceptionConfig()
	if err != nil || cfg.Name != "default" || cfg.Port != 4000 || cfg.BackupPort != 3306 {
		t.Fatalf("未配置应回默认值: err=%v cfg=%+v", err, cfg)
	}
	if _, _, err := s.TestInception(); errx.CodeOf(err) != ErrCodeAuditNotConfigured {
		t.Fatalf("未配置连通测试应 1708，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if err := s.SaveInceptionConfig(nil); errx.CodeOf(err) != ErrCodeOrderInvalid {
		t.Fatalf("空配置应 1706，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 首次保存新建（端口缺省兜底）
	if err := s.SaveInceptionConfig(&model.DbopsInceptionConfig{Host: "h1"}); err != nil {
		t.Fatalf("SaveInceptionConfig create: %v", err)
	}
	if cfg, err = s.GetInceptionConfig(); err != nil || cfg.Host != "h1" || cfg.Port != 4000 {
		t.Fatalf("新建后读取不符: err=%v cfg=%+v", err, cfg)
	}
	// 再次保存更新同一行（单行语义，不新增）
	if err := s.SaveInceptionConfig(&model.DbopsInceptionConfig{Host: "h2", Port: 5001, Notes: "n"}); err != nil {
		t.Fatalf("SaveInceptionConfig update: %v", err)
	}
	if cfg, err = s.GetInceptionConfig(); err != nil || cfg.Host != "h2" || cfg.Port != 5001 || cfg.Notes != "n" {
		t.Fatalf("更新后读取不符: err=%v cfg=%+v", err, cfg)
	}
	var n int64
	if err := db.Model(&model.DbopsInceptionConfig{}).Count(&n).Error; err != nil || n != 1 {
		t.Fatalf("配置应始终单行: err=%v count=%d", err, n)
	}

	// 连通探活：主机未配置 / 不可达 → 1709；端口可达 → 通过
	if err := s.SaveInceptionConfig(&model.DbopsInceptionConfig{}); err != nil {
		t.Fatalf("SaveInceptionConfig empty host: %v", err)
	}
	if _, _, err := s.TestInception(); errx.CodeOf(err) != ErrCodeInceptionConnFailed {
		t.Fatalf("主机未配置应 1709，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if err := s.SaveInceptionConfig(&model.DbopsInceptionConfig{Host: "127.0.0.1", Port: closedLocalPort(t)}); err != nil {
		t.Fatalf("SaveInceptionConfig closed: %v", err)
	}
	if _, _, err := s.TestInception(); errx.CodeOf(err) != ErrCodeInceptionConnFailed {
		t.Fatalf("引擎不可达应 1709，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if err := s.SaveInceptionConfig(&model.DbopsInceptionConfig{Host: "127.0.0.1", Port: openLocalPort(t)}); err != nil {
		t.Fatalf("SaveInceptionConfig open: %v", err)
	}
	ok, msg, err := s.TestInception()
	if !ok || err != nil || !strings.Contains(msg, "goInception 端口可达") {
		t.Fatalf("引擎可达应通过: ok=%v msg=%q err=%v", ok, msg, err)
	}
}

// TestOrderStateMachineServiceDB 审核与执行状态机（内存库，无真实引擎）：
// 提交前失败不改写审核结论、执行安全回退；滞留"执行中"清扫
func TestOrderStateMachineServiceDB(t *testing.T) {
	s, db := newDbopsService(t)
	// 清扫路径会写底座日志：注入空 logger 避免单测空指针
	oldLog := global.GVA_LOG
	global.GVA_LOG = zap.NewNop()
	t.Cleanup(func() { global.GVA_LOG = oldLog })

	inst := &model.DbopsInstance{Name: "db1", Host: "127.0.0.1", Database: "biz"}
	if err := s.CreateInstance(inst); err != nil {
		t.Fatalf("CreateInstance: %v", err)
	}
	order, err := s.CreateOrder(inst.ID, "t1", "update t set a=1", "alice", 1)
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	if _, err := s.AuditOrder(9999, "auditor"); errx.CodeOf(err) != ErrCodeOrderNotFound {
		t.Fatalf("审核不存在工单应 1707，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.ExecuteOrder(9999, "auditor"); errx.CodeOf(err) != ErrCodeOrderNotFound {
		t.Fatalf("执行不存在工单应 1707，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 引擎未配置：审核 1708，工单保持待审核且不落审核结论（未提交引擎，无状态改写）
	if _, err := s.AuditOrder(order.ID, "auditor"); errx.CodeOf(err) != ErrCodeAuditNotConfigured {
		t.Fatalf("引擎未配置审核应 1708，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if fresh := orderStatusOf(t, s, order.ID); fresh.Status != model.OrderPending || fresh.AuditResult != "" {
		t.Fatalf("提交前失败不应改写工单: %+v", fresh)
	}

	// 引擎已配置但不可达：审核 1709，同样不改写
	if err := s.SaveInceptionConfig(&model.DbopsInceptionConfig{Host: "127.0.0.1", Port: closedLocalPort(t)}); err != nil {
		t.Fatalf("SaveInceptionConfig: %v", err)
	}
	if _, err := s.AuditOrder(order.ID, "auditor"); errx.CodeOf(err) != ErrCodeInceptionConnFailed {
		t.Fatalf("引擎不可达审核应 1709，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if fresh := orderStatusOf(t, s, order.ID); fresh.Status != model.OrderPending {
		t.Fatalf("引擎不可达审核后应仍待审核: %+v", fresh)
	}

	// 状态守卫：执行中的工单不可取消
	setOrderStatus(t, s, order.ID, model.OrderExecuting)
	if err := s.CancelOrder(order.ID, "alice"); errx.CodeOf(err) != ErrCodeOrderInvalid {
		t.Fatalf("执行中不可取消应 1706，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 执行前失败安全回退：审核通过的工单在引擎不可达时执行 → 1709，状态回退"审核通过"可重试
	setOrderStatus(t, s, order.ID, model.OrderApproved)
	if _, err := s.ExecuteOrder(order.ID, "auditor"); errx.CodeOf(err) != ErrCodeInceptionConnFailed {
		t.Fatalf("引擎不可达执行应 1709，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if fresh := orderStatusOf(t, s, order.ID); fresh.Status != model.OrderApproved {
		t.Fatalf("提交前失败应回退审核通过: %+v", fresh)
	}
	// 非审核通过状态不可执行
	setOrderStatus(t, s, order.ID, model.OrderExecuting)
	if _, err := s.ExecuteOrder(order.ID, "auditor"); errx.CodeOf(err) != ErrCodeOrderInvalid {
		t.Fatalf("非审核通过执行应 1706，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 滞留清扫：2 小时未动的"执行中"置失败并标注结果未知；近期的不动
	stale := time.Now().Add(-2 * time.Hour)
	if err := db.Model(&model.DbopsOrder{}).Where("id = ?", order.ID).Update("updated_at", stale).Error; err != nil {
		t.Fatalf("造数改 updated_at: %v", err)
	}
	recent, err := s.CreateOrder(inst.ID, "t2", "select 1", "bob", 2)
	if err != nil {
		t.Fatalf("CreateOrder recent: %v", err)
	}
	setOrderStatus(t, s, recent.ID, model.OrderExecuting)
	s.SweepStuckExecuting()
	if fresh := orderStatusOf(t, s, order.ID); fresh.Status != model.OrderFailed ||
		!strings.Contains(fresh.ExecResult, "结果未知") || fresh.FinishedAt == nil {
		t.Fatalf("滞留工单应置失败并标注结果未知: %+v", fresh)
	}
	if fresh := orderStatusOf(t, s, recent.ID); fresh.Status != model.OrderExecuting {
		t.Fatalf("近期执行中工单不应被清扫: %+v", fresh)
	}
	// 清扫后滞留工单已结束，不再拦截实例删除
	setOrderStatus(t, s, recent.ID, model.OrderCanceled)
	if err := s.DeleteInstance(inst.ID); err != nil {
		t.Fatalf("清扫后应可删除实例: %v", err)
	}
}
