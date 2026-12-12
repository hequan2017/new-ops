// Package service container：接入点 DB 路径单测（data.OpenMemory 内存库注入）：
// 创建/更新/删除/列表/详情（重名拦截 1402、校验错误码、状态默认值、id 倒序与 keyword/status
// 过滤、不存在 1404）、巡检回写 markStatus 字段口径、存储故障统一 1416
// （含原先被吞掉的重名计数查询失败路径——现已改为显式返回）。
package service

import (
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/container/model"
)

// epSeed 落一个合法接入点（造数辅助）
func epSeed(t *testing.T, s *EndpointService, name, addr string) *model.DockerEndpoint {
	t.Helper()
	ep := &model.DockerEndpoint{Name: name, Addr: addr}
	if err := s.CreateEndpoint(ep); err != nil {
		t.Fatalf("创建接入点 %s: %v", name, err)
	}
	return ep
}

// TestEndpointCRUDDB 接入点增删改查主流程（内存库）
func TestEndpointCRUDDB(t *testing.T) {
	base, db := newCtTestBase(t, &model.DockerEndpoint{})
	s := &EndpointService{base}

	// 业务校验错误码一字不改：空名 1401、地址前缀非法 1403
	if err := s.CreateEndpoint(&model.DockerEndpoint{Name: "  ", Addr: "unix:///run/docker.sock"}); err == nil {
		t.Fatal("空名应报 1401")
	} else {
		wantCtCode(t, "空名创建", err, ErrCodeEpNameRequired)
	}
	if err := s.CreateEndpoint(&model.DockerEndpoint{Name: "a", Addr: "http://x"}); err == nil {
		t.Fatal("非法地址应报 1403")
	} else {
		wantCtCode(t, "非法地址创建", err, ErrCodeEpAddrInvalid)
	}

	ep1 := epSeed(t, s, "ep-a", "unix:///var/run/docker.sock")
	ep2 := epSeed(t, s, "ep-b", "tcp://10.0.0.2:2376")

	// 创建落库：服务置状态未知；重名拦截 1402（先于唯一约束命中，错误码可直达）
	if ep1.Status != model.EndpointUnknown {
		t.Fatalf("创建后状态应未知: %s", ep1.Status)
	}
	var row model.DockerEndpoint
	if err := db.First(&row, ep2.ID).Error; err != nil || row.Name != "ep-b" || row.Addr != "tcp://10.0.0.2:2376" {
		t.Fatalf("创建应落库: err=%v row=%+v", err, row)
	}
	if err := s.CreateEndpoint(&model.DockerEndpoint{Name: "ep-a", Addr: "unix:///other.sock"}); err == nil {
		t.Fatal("重名创建应报错")
	} else {
		wantCtCode(t, "重名创建", err, ErrCodeEpDuplicate)
	}

	// 列表：id 倒序；keyword 命中 addr；status 精确过滤
	list, err := s.GetEndpointList("", "")
	if err != nil || len(list) != 2 || list[0].ID != ep2.ID || list[1].ID != ep1.ID {
		t.Fatalf("列表应 id 倒序 2 条: err=%v n=%d", err, len(list))
	}
	if list, err = s.GetEndpointList("10.0.0", ""); err != nil || len(list) != 1 || list[0].ID != ep2.ID {
		t.Fatalf("keyword 应命中 addr: err=%v n=%d", err, len(list))
	}
	if list, err = s.GetEndpointList("", model.EndpointUnknown); err != nil || len(list) != 2 {
		t.Fatalf("status 过滤应 2 条: err=%v n=%d", err, len(list))
	}
	if list, err = s.GetEndpointList("", model.EndpointOffline); err != nil || len(list) != 0 {
		t.Fatalf("离线过滤应空: err=%v n=%d", err, len(list))
	}

	// 详情：命中与不存在（1404）
	got, err := s.GetEndpoint(ep1.ID)
	if err != nil || got.Name != "ep-a" {
		t.Fatalf("详情应命中: err=%v got=%+v", err, got)
	}
	if _, err = s.GetEndpoint(9999); err == nil {
		t.Fatal("不存在的接入点应报错")
	} else {
		wantCtCode(t, "详情不存在", err, ErrCodeEpNotFound)
	}

	// 更新：白名单列落库（含 TLS 凭据指针）；同名同 ID 放行（排除自身）；与他人重名 1402
	cid := uint(5)
	ep1.Addr = "unix:///new.sock"
	ep1.Notes = "改过"
	ep1.TLSCredentialID = &cid
	if err := s.UpdateEndpoint(ep1); err != nil {
		t.Fatalf("更新接入点: %v", err)
	}
	row = model.DockerEndpoint{} // 清掉上次 First 残留的主键，避免并入查询条件
	if err := db.First(&row, ep1.ID).Error; err != nil || row.Addr != "unix:///new.sock" || row.Notes != "改过" || row.TLSCredentialID == nil || *row.TLSCredentialID != 5 {
		t.Fatalf("更新应落库: err=%v row=%+v", err, row)
	}
	self := *ep1 // 同名同 ID（排除自身）
	self.TLSCredentialID = nil
	if err := s.UpdateEndpoint(&self); err != nil {
		t.Fatalf("同名同 ID 更新应放行: %v", err)
	}
	dup := *ep1
	dup.Name = "ep-b"
	if err := s.UpdateEndpoint(&dup); err == nil {
		t.Fatal("与他人重名更新应报错")
	} else {
		wantCtCode(t, "更新重名拦截", err, ErrCodeEpDuplicate)
	}

	// 删除（软删除）后详情不可见
	if err := s.DeleteEndpoint(ep2.ID); err != nil {
		t.Fatalf("删除接入点: %v", err)
	}
	if _, err = s.GetEndpoint(ep2.ID); err == nil {
		t.Fatal("删除后详情应不存在")
	} else {
		wantCtCode(t, "删除后详情", err, ErrCodeEpNotFound)
	}
	if list, err = s.GetEndpointList("", ""); err != nil || len(list) != 1 {
		t.Fatalf("删除后列表应 1 条: err=%v n=%d", err, len(list))
	}
}

// TestEndpointMarkStatusDB 巡检回写字段口径：版本随写、空版本不覆盖已存版本；回写失败不 panic
func TestEndpointMarkStatusDB(t *testing.T) {
	base, db := newCtTestBase(t, &model.DockerEndpoint{})
	s := &EndpointService{base}

	ep := epSeed(t, s, "ep-m", "unix:///var/run/docker.sock")

	s.markStatus(ep.ID, model.EndpointOnline, "27.3.1")
	var row model.DockerEndpoint
	if err := db.First(&row, ep.ID).Error; err != nil {
		t.Fatalf("回写后读取: %v", err)
	}
	if row.Status != model.EndpointOnline || row.DockerVersion != "27.3.1" || row.LastCheckAt == nil {
		t.Fatalf("在线回写应落 status/version/last_check_at: %+v", row)
	}

	// 空版本不覆盖 docker_version（updates 列集按版本有无构造）
	s.markStatus(ep.ID, model.EndpointOffline, "")
	if err := db.First(&row, ep.ID).Error; err != nil || row.Status != model.EndpointOffline || row.DockerVersion != "27.3.1" {
		t.Fatalf("离线回写应保留原版本: err=%v row=%+v", err, row)
	}

	// 表被删后回写失败仅忽略（旁路写），不得 panic
	if err := db.Migrator().DropTable(&model.DockerEndpoint{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	s.markStatus(ep.ID, model.EndpointOnline, "x")
}

// TestEndpointStoreErrorCodeDB 存储故障统一 1416：删表后各路径返回分段码
func TestEndpointStoreErrorCodeDB(t *testing.T) {
	base, db := newCtTestBase(t, &model.DockerEndpoint{})
	s := &EndpointService{base}

	// 先落一行（取非零 ID 过更新入口的 ID 守卫），再删表
	ep := epSeed(t, s, "ep-x", "unix:///x")

	// 重名计数查询失败原先被吞掉（count=0 继续落库），现已改为检查并显式返回：
	// 删表后创建/更新应停在计数查询一步，携带 1416 与「查询接入点重名失败」前缀
	if err := db.Migrator().DropTable(&model.DockerEndpoint{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	err := s.CreateEndpoint(&model.DockerEndpoint{Name: "ep-y", Addr: "unix:///y"})
	if err == nil {
		t.Fatal("删表后创建应报错")
	}
	wantCtCode(t, "删表后创建（重名计数收紧路径）", err, ErrCodeCtStore)
	if !strings.HasPrefix(err.Error(), "查询接入点重名失败") {
		t.Fatalf("应停在重名计数查询: %v", err)
	}
	upd := *ep
	upd.Name = "ep-y"
	if err = s.UpdateEndpoint(&upd); err == nil {
		t.Fatal("删表后更新应报错")
	} else {
		wantCtCode(t, "删表后更新（重名计数收紧路径）", err, ErrCodeCtStore)
	}
	if err = s.DeleteEndpoint(ep.ID); err == nil {
		t.Fatal("删表后删除应报错")
	} else {
		wantCtCode(t, "删表后删除", err, ErrCodeCtStore)
	}
	if _, err = s.GetEndpointList("", ""); err == nil {
		t.Fatal("删表后列表应报错")
	} else {
		wantCtCode(t, "删表后列表", err, ErrCodeCtStore)
	}
	if _, err = s.GetEndpoint(ep.ID); err == nil {
		t.Fatal("删表后详情应报错")
	} else {
		wantCtCode(t, "删表后详情", err, ErrCodeCtStore)
	}
}

// TestEndpointWriteStoreErrorCodeDB 写库失败路径（计数查询可成功）：删 addr 列后
// 计数查询（不取 addr）通过，创建/更新的 INSERT/UPDATE 因缺列失败，统一 1416
func TestEndpointWriteStoreErrorCodeDB(t *testing.T) {
	base, db := newCtTestBase(t, &model.DockerEndpoint{})
	s := &EndpointService{base}

	if err := db.Migrator().DropColumn(&model.DockerEndpoint{}, "addr"); err != nil {
		t.Fatalf("删列: %v", err)
	}
	err := s.CreateEndpoint(&model.DockerEndpoint{Name: "ep-w", Addr: "unix:///x"})
	if err == nil {
		t.Fatal("缺列创建应报错")
	}
	wantCtCode(t, "缺列创建（写库失败路径）", err, ErrCodeCtStore)
	if !strings.HasPrefix(err.Error(), "创建接入点失败") {
		t.Fatalf("应停在创建写库: %v", err)
	}

	// 重建表结构以覆盖更新写库失败：直接落一行合法数据再删列
	if err := db.Migrator().AutoMigrate(&model.DockerEndpoint{}); err != nil {
		t.Fatalf("补列: %v", err)
	}
	row := &model.DockerEndpoint{Name: "ep-w2", Addr: "unix:///y"}
	if err := db.Create(row).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}
	if err := db.Migrator().DropColumn(&model.DockerEndpoint{}, "notes"); err != nil {
		t.Fatalf("删列: %v", err)
	}
	row.Notes = "改"
	if err = s.UpdateEndpoint(row); err == nil {
		t.Fatal("缺列更新应报错")
	}
	wantCtCode(t, "缺列更新（写库失败路径）", err, ErrCodeCtStore)
}
