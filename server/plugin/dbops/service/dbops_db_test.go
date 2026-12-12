// Package service dbops：实例纳管与 SQL 工单 DB 路径单测（data.OpenMemory 内存库注入：
// 重名/列表过滤/详情脱敏/更新/凭据/未结束工单拦截删除/取消乐观守卫/连通探活回写/工单分页）
package service

import (
	"net"
	"testing"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/dbops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/data"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// newDbopsService 内存库 + 注入构造的 dbops 服务（同时返回库句柄供断言与造数）
func newDbopsService(t *testing.T) (*DbopsService, *gorm.DB) {
	t.Helper()
	db, err := data.OpenMemory(&model.DbopsInstance{}, &model.DbopsOrder{}, &model.DbopsInceptionConfig{})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	return NewDbopsService(db), db
}

// closedLocalPort 本机已关闭端口（监听后立即释放，连接必被拒）
func closedLocalPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

// openLocalPort 本机可达端口（接受连接后立即断开：TCP 可达，但非 MySQL/goInception 协议）
func openLocalPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

// TestInstanceServiceDB 实例管理主流程（内存库）
func TestInstanceServiceDB(t *testing.T) {
	s, _ := newDbopsService(t)

	if errx.CodeOf(s.CreateInstance(nil)) != ErrCodeInstNameRequired {
		t.Fatalf("nil 实例应 1701，实际 code=%d", errx.CodeOf(s.CreateInstance(nil)))
	}
	inst := &model.DbopsInstance{Name: "db1", Host: "127.0.0.1", Username: "rw", Database: "biz"}
	if err := s.CreateInstance(inst); err != nil {
		t.Fatalf("CreateInstance: %v", err)
	}
	if inst.Port != 3306 || inst.Status != model.InstanceUnknown {
		t.Fatalf("端口缺省应兜底 3306、初始状态未知: port=%d status=%q", inst.Port, inst.Status)
	}
	if err := s.CreateInstance(&model.DbopsInstance{Name: "db1", Host: "10.0.0.8"}); errx.CodeOf(err) != ErrCodeInstDuplicate {
		t.Fatalf("重名应 1702，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 列表：关键字对名称/主机/备注模糊，状态精确
	for _, c := range []struct {
		keyword, status string
		want            int
	}{
		{"", "", 1}, {"db1", "", 1}, {"127.0.0.1", "", 1}, {"nomatch", "", 0},
		{"", "未知", 1}, {"", "在线", 0},
	} {
		list, err := s.GetInstanceList(c.keyword, c.status)
		if err != nil || len(list) != c.want {
			t.Fatalf("GetInstanceList(%q,%q) 应 %d 条: err=%v len=%d", c.keyword, c.status, c.want, err, len(list))
		}
	}

	// 详情：密码不回显；不存在 1704
	got, err := s.GetInstance(inst.ID)
	if err != nil || got.Name != "db1" || got.PasswordEnc != "" {
		t.Fatalf("GetInstance 不符: err=%v inst=%+v", err, got)
	}
	if _, err := s.GetInstance(9999); errx.CodeOf(err) != ErrCodeInstNotFound {
		t.Fatalf("不存在实例应 1704，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 更新：缺 ID 1701；更新回写
	if err := s.UpdateInstance(&model.DbopsInstance{Name: "db1", Host: "127.0.0.1"}); errx.CodeOf(err) != ErrCodeInstNameRequired {
		t.Fatalf("更新缺 ID 应 1701，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	upd := &model.DbopsInstance{
		Name: "db1", Host: "127.0.0.1", Port: 3307, Username: "rw", Database: "biz", Notes: "n1",
	}
	upd.ID = inst.ID
	if err := s.UpdateInstance(upd); err != nil {
		t.Fatalf("UpdateInstance: %v", err)
	}
	if got, err = s.GetInstance(inst.ID); err != nil || got.Port != 3307 || got.Notes != "n1" {
		t.Fatalf("更新未回写: err=%v inst=%+v", err, got)
	}

	// 凭据：未设密码时口令为空
	host, port, user, pass, err := s.GetInstanceCredential(inst.ID)
	if err != nil || host != "127.0.0.1" || port != 3307 || user != "rw" || pass != "" {
		t.Fatalf("GetInstanceCredential 不符: %s:%d %s/%q err=%v", host, port, user, pass, err)
	}
	if _, _, _, _, err := s.GetInstanceCredential(9999); errx.CodeOf(err) != ErrCodeInstNotFound {
		t.Fatalf("不存在实例凭据应 1704，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 有未结束工单时拒绝删除
	order, err := s.CreateOrder(inst.ID, "t1", "select 1", "alice", 1)
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	if err := s.DeleteInstance(inst.ID); errx.CodeOf(err) != ErrCodeOrderInvalid {
		t.Fatalf("有未结束工单应 1706，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 取消：仅待审核可取消；取消后落结束时间
	if err := s.CancelOrder(order.ID, "alice"); err != nil {
		t.Fatalf("CancelOrder: %v", err)
	}
	if err := s.CancelOrder(order.ID, "alice"); errx.CodeOf(err) != ErrCodeOrderInvalid {
		t.Fatalf("重复取消应 1706，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if fresh, err := s.repo.FindOrder(s.dbh(), order.ID); err != nil ||
		fresh.Status != model.OrderCanceled || fresh.FinishedAt == nil {
		t.Fatalf("取消后工单应已取消并落结束时间: err=%v order=%+v", err, fresh)
	}
	if err := s.CancelOrder(9999, "alice"); errx.CodeOf(err) != ErrCodeOrderNotFound {
		t.Fatalf("取消不存在工单应 1707，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 工单结束后可删
	if err := s.DeleteInstance(inst.ID); err != nil {
		t.Fatalf("DeleteInstance: %v", err)
	}
	if _, err := s.GetInstance(inst.ID); errx.CodeOf(err) != ErrCodeInstNotFound {
		t.Fatalf("删除后应 1704，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}

// TestConnectionServiceDB 连通探活（内存库）：离线回写状态并以 1705 返回；可达回写在线
func TestConnectionServiceDB(t *testing.T) {
	s, _ := newDbopsService(t)

	offline := &model.DbopsInstance{Name: "off", Host: "127.0.0.1", Port: closedLocalPort(t)}
	if err := s.CreateInstance(offline); err != nil {
		t.Fatalf("CreateInstance: %v", err)
	}
	online, detail, err := s.TestConnection(offline.ID)
	if online || detail != "" || errx.CodeOf(err) != ErrCodeInstOffline {
		t.Fatalf("离线应 online=false 且 1705: online=%v detail=%q code=%d err=%v", online, detail, errx.CodeOf(err), err)
	}
	if got, _ := s.GetInstance(offline.ID); got.Status != model.InstanceOffline || got.LastCheckAt == nil {
		t.Fatalf("离线应回写状态与检测时间: %+v", got)
	}

	reachable := &model.DbopsInstance{Name: "on", Host: "127.0.0.1", Port: openLocalPort(t)}
	if err := s.CreateInstance(reachable); err != nil {
		t.Fatalf("CreateInstance: %v", err)
	}
	online, detail, err = s.TestConnection(reachable.ID)
	if !online || detail != "TCP 可达" || err != nil {
		t.Fatalf("可达应 online=true: online=%v detail=%q err=%v", online, detail, err)
	}
	if got, _ := s.GetInstance(reachable.ID); got.Status != model.InstanceOnline || got.LastCheckAt == nil {
		t.Fatalf("可达应回写在线与检测时间: %+v", got)
	}
	if _, _, err := s.TestConnection(9999); errx.CodeOf(err) != ErrCodeInstNotFound {
		t.Fatalf("不存在实例应 1704，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}

// TestOrderListServiceDB 工单创建与分页（内存库）：归属过滤/发起人模糊/状态精确/分页口径
func TestOrderListServiceDB(t *testing.T) {
	s, _ := newDbopsService(t)
	inst := &model.DbopsInstance{Name: "db1", Host: "127.0.0.1", Database: "biz"}
	if err := s.CreateInstance(inst); err != nil {
		t.Fatalf("CreateInstance: %v", err)
	}
	if _, err := s.CreateOrder(9999, "t", "select 1", "a", 1); errx.CodeOf(err) != ErrCodeInstNotFound {
		t.Fatalf("实例不存在应 1704，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.CreateOrder(inst.ID, "", "select 1", "a", 1); errx.CodeOf(err) != ErrCodeOrderInvalid {
		t.Fatalf("空标题应 1706，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.CreateOrder(inst.ID, "t", "  ", "a", 1); errx.CodeOf(err) != ErrCodeOrderInvalid {
		t.Fatalf("空 SQL 应 1706，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	var last uint
	for _, o := range []struct {
		title, creator string
		user           uint
	}{{"t-a1", "alice", 1}, {"t-a2", "alice", 1}, {"t-b1", "bob", 2}} {
		order, err := s.CreateOrder(inst.ID, o.title, "select 1", o.creator, o.user)
		if err != nil {
			t.Fatalf("CreateOrder %s: %v", o.title, err)
		}
		if order.Status != model.OrderPending || order.InstanceNm != "db1" {
			t.Fatalf("新建工单应待审核并快照实例名: %+v", order)
		}
		last = order.ID
	}

	// 归属：普通用户仅本人，超管全量
	list, total, err := s.GetOrderList(1, 10, "", "", 1, false)
	if err != nil || total != 2 || len(list) != 2 {
		t.Fatalf("普通用户应仅见本人 2 单: err=%v total=%d len=%d", err, total, len(list))
	}
	if _, total, err = s.GetOrderList(1, 10, "", "", 1, true); err != nil || total != 3 {
		t.Fatalf("超管应见全量 3 单: err=%v total=%d", err, total)
	}
	// 发起人模糊 / 状态精确
	if _, total, err = s.GetOrderList(1, 10, "bo", "", 9, true); err != nil || total != 1 {
		t.Fatalf("发起人模糊应 1 单: err=%v total=%d", err, total)
	}
	if _, total, err = s.GetOrderList(1, 10, "", model.OrderPending, 9, true); err != nil || total != 3 {
		t.Fatalf("待审核应 3 单: err=%v total=%d", err, total)
	}
	if _, total, err = s.GetOrderList(1, 10, "", model.OrderCanceled, 9, true); err != nil || total != 0 {
		t.Fatalf("已取消应 0 单: err=%v total=%d", err, total)
	}

	// 分页口径冻结：page 下限 1、pageSize 缺省 10 / 钳位 [1,100]；id 倒序
	list, total, err = s.GetOrderList(0, 0, "", "", 9, true)
	if err != nil || total != 3 || len(list) != 3 {
		t.Fatalf("缺省分页应回第一页全部: err=%v total=%d len=%d", err, total, len(list))
	}
	p1, total, err := s.GetOrderList(1, 2, "", "", 9, true)
	if err != nil || total != 3 || len(p1) != 2 || p1[0].ID != last || p1[0].ID <= p1[1].ID {
		t.Fatalf("第一页应最新两单: err=%v total=%d len=%d", err, total, len(p1))
	}
	p2, _, err := s.GetOrderList(2, 2, "", "", 9, true)
	if err != nil || len(p2) != 1 || p2[0].ID >= p1[1].ID {
		t.Fatalf("第二页应余下最旧一单: err=%v len=%d", err, len(p2))
	}
	if big, _, err := s.GetOrderList(1, 5000, "", "", 9, true); err != nil || len(big) != 3 {
		t.Fatalf("超上限页大小应钳位后返回: err=%v len=%d", err, len(big))
	}
}
