// Package service asset：主机资产 DB 路径单测（data.OpenMemory 内存库注入：
// 新建校验错误码/IP 唯一与软删清理/跳板机校验/更新与取消跳板机/单个与批量删除/
// TOFU 指纹/列表过滤与排序白名单/存储错误统一码）
package service

import (
	"errors"
	"testing"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/model/common/request"
	"github.com/hequan2017/new-ops/server/plugin/asset/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// assetHostModels 主机资产主流程涉及的表（join 表随 many2many 标签自动建）
func assetHostModels() []any {
	return []any{
		&model.AssetHost{}, &model.AssetRoom{}, &model.AssetRack{},
		&model.AssetProductLine{}, &model.AssetHostHistory{},
	}
}

// assetHostSeed 造一台合法主机并落库（tweak 可选：调整入参字段后再创建）
func assetHostSeed(t *testing.T, s *AssetHostService, hostname, ip string, tweak func(*model.AssetHost)) *model.AssetHost {
	t.Helper()
	h := &model.AssetHost{Hostname: hostname, IP: ip}
	if tweak != nil {
		tweak(h)
	}
	if err := s.CreateAssetHost(h, "tester"); err != nil {
		t.Fatalf("造主机 %s(%s): %v", hostname, ip, err)
	}
	return h
}

// assetHostHistoryCount 统计某主机某动作的变更历史条数
func assetHostHistoryCount(t *testing.T, db *gorm.DB, hostID uint, action string) int64 {
	t.Helper()
	var n int64
	if err := db.Model(&model.AssetHostHistory{}).
		Where("host_id = ? AND action = ?", hostID, action).Count(&n).Error; err != nil {
		t.Fatalf("统计变更历史: %v", err)
	}
	return n
}

// TestAssetHostCreateValidation 新建：校验错误码 + 默认状态 + 预置指纹清空 + 创建历史留痕
func TestAssetHostCreateValidation(t *testing.T) {
	base, db := newAssetTestBase(t, assetHostModels()...)
	s := &AssetHostService{base}

	// 主机名缺失 → 1001
	wantAssetCode(t, "缺主机名",
		s.CreateAssetHost(&model.AssetHost{IP: "10.0.0.1"}, "tester"), ErrCodeHostnameRequired)
	// 内网IP非法 → 1002
	wantAssetCode(t, "内网IP非法",
		s.CreateAssetHost(&model.AssetHost{Hostname: "web01", IP: "999.1.1.1"}, "tester"), ErrCodeIPInvalid)
	// 公网IP非法 → 1002
	wantAssetCode(t, "公网IP非法",
		s.CreateAssetHost(&model.AssetHost{Hostname: "web01", IP: "10.0.0.1", PublicIP: "bad-ip"}, "tester"), ErrCodeIPInvalid)
	// 状态非法 → 1004
	wantAssetCode(t, "状态非法",
		s.CreateAssetHost(&model.AssetHost{Hostname: "web01", IP: "10.0.0.1", Status: model.AssetStatus("未知")}, "tester"), ErrCodeStatusInvalid)
	// 跳板机不存在 → 1021
	ghost := uint(9999)
	wantAssetCode(t, "跳板机不存在",
		s.CreateAssetHost(&model.AssetHost{Hostname: "web01", IP: "10.0.0.1", JumpHostID: &ghost}, "tester"), ErrCodeJumpHostInvalid)

	// 合法创建：预置指纹被清空、未指定状态默认运行中
	h := assetHostSeed(t, s, "web01", "10.0.0.1", func(x *model.AssetHost) { x.SSHFP = "SHA256:fake" })
	var row model.AssetHost
	if err := db.First(&row, h.ID).Error; err != nil {
		t.Fatalf("主机应落库: %v", err)
	}
	if row.SSHFP != "" {
		t.Fatalf("创建请求预置的指纹应被清空, got %q", row.SSHFP)
	}
	if row.Status != model.AssetStatusRunning {
		t.Fatalf("未指定状态应默认运行中, got %s", row.Status)
	}
	// 创建应留一条变更历史
	if n := assetHostHistoryCount(t, db, h.ID, model.HostHistoryCreate); n != 1 {
		t.Fatalf("创建应留 1 条历史, got %d", n)
	}
}

// TestAssetHostIPDuplicateAndPurge IP 唯一性：重复创建 1003；软删除后同 IP 重建应物理清理旧行
func TestAssetHostIPDuplicateAndPurge(t *testing.T) {
	base, db := newAssetTestBase(t, assetHostModels()...)
	s := &AssetHostService{base}

	h := assetHostSeed(t, s, "web01", "10.0.0.1", nil)
	wantAssetCode(t, "IP重复",
		s.CreateAssetHost(&model.AssetHost{Hostname: "web02", IP: "10.0.0.1"}, "tester"), ErrCodeIPDuplicate)

	// 软删除后同 IP 重建：软删除行被物理清理，不再撞唯一索引
	if err := s.DeleteAssetHost(h.ID, "tester"); err != nil {
		t.Fatalf("删除主机: %v", err)
	}
	if err := s.CreateAssetHost(&model.AssetHost{Hostname: "web01", IP: "10.0.0.1"}, "tester"); err != nil {
		t.Fatalf("软删除后同 IP 重建应成功: %v", err)
	}
	var alive, all int64
	if err := db.Model(&model.AssetHost{}).Where("ip = ?", "10.0.0.1").Count(&alive).Error; err != nil {
		t.Fatalf("统计存活行: %v", err)
	}
	if err := db.Unscoped().Model(&model.AssetHost{}).Where("ip = ?", "10.0.0.1").Count(&all).Error; err != nil {
		t.Fatalf("统计含软删行: %v", err)
	}
	if alive != 1 || all != 1 {
		t.Fatalf("同IP软删除行应被物理清理: alive=%d all=%d", alive, all)
	}
}

// TestAssetHostUpdate 更新：跳板机设置/自引用 1021/不存在 1021/IP 占用 1003/取消跳板机写 NULL/更新历史
func TestAssetHostUpdate(t *testing.T) {
	base, db := newAssetTestBase(t, assetHostModels()...)
	s := &AssetHostService{base}

	a := assetHostSeed(t, s, "host-a", "10.0.0.1", nil)
	b := assetHostSeed(t, s, "host-b", "10.0.0.2", nil)

	// 跳板机设为 a
	b.JumpHostID = &a.ID
	if err := s.UpdateAssetHost(b, "tester"); err != nil {
		t.Fatalf("设置跳板机: %v", err)
	}
	var row model.AssetHost
	if err := db.First(&row, b.ID).Error; err != nil || row.JumpHostID == nil || *row.JumpHostID != a.ID {
		t.Fatalf("跳板机应落库: err=%v row=%+v", err, row)
	}

	// 跳板机指向自身 → 1021
	b.JumpHostID = &b.ID
	wantAssetCode(t, "跳板机指向自身", s.UpdateAssetHost(b, "tester"), ErrCodeJumpHostInvalid)
	// 跳板机不存在 → 1021
	ghost := uint(4321)
	b.JumpHostID = &ghost
	wantAssetCode(t, "跳板机不存在", s.UpdateAssetHost(b, "tester"), ErrCodeJumpHostInvalid)
	// IP 被其它主机占用 → 1003
	b.IP = "10.0.0.1"
	b.JumpHostID = nil
	wantAssetCode(t, "IP被占用", s.UpdateAssetHost(b, "tester"), ErrCodeIPDuplicate)

	// 恢复自身 IP 后正常更新：取消跳板机（nil 显式写 NULL）+ 字段落库
	b.IP = "10.0.0.2"
	b.Owner = "李四"
	if err := s.UpdateAssetHost(b, "tester"); err != nil {
		t.Fatalf("取消跳板机: %v", err)
	}
	if err := db.First(&row, b.ID).Error; err != nil {
		t.Fatalf("更新后取行: %v", err)
	}
	if row.JumpHostID != nil {
		t.Fatalf("取消跳板机应写 NULL, got %d", *row.JumpHostID)
	}
	if row.Owner != "李四" || row.Hostname != "host-b" {
		t.Fatalf("更新应落库: %+v", row)
	}
	if n := assetHostHistoryCount(t, db, b.ID, model.HostHistoryUpdate); n < 1 {
		t.Fatalf("更新应留变更历史, got %d", n)
	}

	// 软删除后的主机不可再用作跳板 → 1021
	if err := s.DeleteAssetHost(a.ID, "tester"); err != nil {
		t.Fatalf("删除 a: %v", err)
	}
	b.JumpHostID = &a.ID
	wantAssetCode(t, "软删除主机作跳板", s.UpdateAssetHost(b, "tester"), ErrCodeJumpHostInvalid)
}

// TestAssetHostDelete 单个与批量删除：软删生效、join 表清理、删除历史留痕、空入参与不存在 ID
func TestAssetHostDelete(t *testing.T) {
	base, db := newAssetTestBase(t, assetHostModels()...)
	s := &AssetHostService{base}

	pl1 := &model.AssetProductLine{Name: "电商"}
	pl2 := &model.AssetProductLine{Name: "运维平台"}
	if err := db.Create(pl1).Error; err != nil {
		t.Fatalf("造产品线1: %v", err)
	}
	if err := db.Create(pl2).Error; err != nil {
		t.Fatalf("造产品线2: %v", err)
	}
	h1 := assetHostSeed(t, s, "h1", "10.0.1.1", func(x *model.AssetHost) {
		x.ProductLines = []model.AssetProductLine{*pl1, *pl2}
	})
	h2 := assetHostSeed(t, s, "h2", "10.0.1.2", func(x *model.AssetHost) {
		x.ProductLines = []model.AssetProductLine{*pl1}
	})
	h3 := assetHostSeed(t, s, "h3", "10.0.1.3", nil)

	// 删除不存在的 ID → 原语义静默成功
	if err := s.DeleteAssetHost(99999, "tester"); err != nil {
		t.Fatalf("删除不存在主机应返回 nil: %v", err)
	}

	// 单个删除：软删 + 关联清理 + 历史
	if err := s.DeleteAssetHost(h1.ID, "tester"); err != nil {
		t.Fatalf("删除 h1: %v", err)
	}
	var row model.AssetHost
	if err := db.First(&row, h1.ID).Error; !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("h1 应软删除: err=%v", err)
	}
	var joins int64
	if err := db.Table("asset_host_product_lines").Where("asset_host_id = ?", h1.ID).Count(&joins).Error; err != nil {
		t.Fatalf("统计关联行: %v", err)
	}
	if joins != 0 {
		t.Fatalf("删除后产品线关联应清空, got %d", joins)
	}
	if n := assetHostHistoryCount(t, db, h1.ID, model.HostHistoryDelete); n != 1 {
		t.Fatalf("删除应留 1 条历史, got %d", n)
	}

	// 批量删除：混入不存在 ID；软删行自然排除
	if err := s.DeleteAssetHostByIds([]uint{h2.ID, h3.ID, 99999}, "tester"); err != nil {
		t.Fatalf("批量删除: %v", err)
	}
	var alive int64
	if err := db.Model(&model.AssetHost{}).Count(&alive).Error; err != nil {
		t.Fatalf("统计存活: %v", err)
	}
	if alive != 0 {
		t.Fatalf("h2/h3 应已删除, alive=%d", alive)
	}
	var delHist int64
	if err := db.Model(&model.AssetHostHistory{}).Where("action = ?", model.HostHistoryDelete).Count(&delHist).Error; err != nil {
		t.Fatalf("统计删除历史: %v", err)
	}
	if delHist != 3 {
		t.Fatalf("删除历史应共 3 条(1+2), got %d", delHist)
	}
	var joinAll int64
	if err := db.Table("asset_host_product_lines").Count(&joinAll).Error; err != nil {
		t.Fatalf("统计 join 表: %v", err)
	}
	if joinAll != 0 {
		t.Fatalf("批量删除后 join 表应清空, got %d", joinAll)
	}

	// 空入参直接成功
	if err := s.DeleteAssetHostByIds(nil, "tester"); err != nil {
		t.Fatalf("空批量删除应 nil: %v", err)
	}
}

// TestAssetHostFingerprint TOFU 指纹：空指纹跳过、首录写入并留痕、已有值不覆盖不留痕
func TestAssetHostFingerprint(t *testing.T) {
	base, db := newAssetTestBase(t, assetHostModels()...)
	s := &AssetHostService{base}
	h := assetHostSeed(t, s, "fp-host", "10.0.2.1", nil)

	// 空指纹直接成功，不新增历史（此时仅创建那 1 条）
	if err := s.RecordHostFingerprint(h.ID, "", "tester"); err != nil {
		t.Fatalf("空指纹应 nil: %v", err)
	}
	if n := assetHostHistoryCount(t, db, h.ID, model.HostHistoryUpdate); n != 0 {
		t.Fatalf("空指纹不应新增历史, got %d", n)
	}

	// 首次 TOFU 录入：写入 + 留痕
	if err := s.RecordHostFingerprint(h.ID, "SHA256:AAA", "alice"); err != nil {
		t.Fatalf("TOFU 录入: %v", err)
	}
	var row model.AssetHost
	if err := db.First(&row, h.ID).Error; err != nil || row.SSHFP != "SHA256:AAA" {
		t.Fatalf("指纹应写入: err=%v fp=%q", err, row.SSHFP)
	}
	if n := assetHostHistoryCount(t, db, h.ID, model.HostHistoryUpdate); n != 1 {
		t.Fatalf("TOFU 录入应留 1 条历史, got %d", n)
	}

	// 已有指纹不覆盖（TOFU 语义），也不新增历史
	if err := s.RecordHostFingerprint(h.ID, "SHA256:BBB", "bob"); err != nil {
		t.Fatalf("重复录入应 nil: %v", err)
	}
	if err := db.First(&row, h.ID).Error; err != nil || row.SSHFP != "SHA256:AAA" {
		t.Fatalf("已有指纹不应被覆盖: err=%v fp=%q", err, row.SSHFP)
	}
	if n := assetHostHistoryCount(t, db, h.ID, model.HostHistoryUpdate); n != 1 {
		t.Fatalf("不覆盖也不应新增历史, got %d", n)
	}
}

// TestAssetHostListFilterSort 列表：keyword/status/room/productLine 过滤、排序白名单与回退、分页
func TestAssetHostListFilterSort(t *testing.T) {
	base, db := newAssetTestBase(t, assetHostModels()...)
	s := &AssetHostService{base}

	r1 := &model.AssetRoom{Name: "北京机房"}
	r2 := &model.AssetRoom{Name: "上海机房"}
	if err := db.Create(r1).Error; err != nil {
		t.Fatalf("造机房1: %v", err)
	}
	if err := db.Create(r2).Error; err != nil {
		t.Fatalf("造机房2: %v", err)
	}
	pl := &model.AssetProductLine{Name: "大数据"}
	if err := db.Create(pl).Error; err != nil {
		t.Fatalf("造产品线: %v", err)
	}

	h1 := assetHostSeed(t, s, "web01", "10.1.0.1", func(x *model.AssetHost) {
		x.Status = model.AssetStatusRunning
		x.RoomID = &r1.ID
		x.SN = "SN-001"
		x.ProductLines = []model.AssetProductLine{*pl}
	})
	assetHostSeed(t, s, "web02", "10.1.0.2", func(x *model.AssetHost) {
		x.Status = model.AssetStatusStopped
		x.RoomID = &r2.ID
	})
	h3 := assetHostSeed(t, s, "db01", "10.1.0.3", func(x *model.AssetHost) {
		x.Status = model.AssetStatusRunning
		x.RoomID = &r1.ID
		x.ProductLines = []model.AssetProductLine{*pl}
	})

	page := func(size int) request.PageInfo { return request.PageInfo{Page: 1, PageSize: size} }
	ids := func(list []*model.AssetHost) []uint {
		out := make([]uint, 0, len(list))
		for _, h := range list {
			out = append(out, h.ID)
		}
		return out
	}

	// 无过滤：默认 id 倒序（h3, h1?, h2? —— 按 id DESC）
	list, total, err := s.GetAssetHostList(page(10), "", nil, nil, nil, "", "")
	if err != nil || total != 3 || len(list) != 3 {
		t.Fatalf("无过滤应 3 条: err=%v total=%d n=%d", err, total, len(list))
	}
	if got := ids(list); got[0] != h3.ID {
		t.Fatalf("默认排序应 id 倒序, got %v", got)
	}

	// keyword 按主机名模糊（keyword 经 PageInfo.Keyword 传入）
	if _, total, err = s.GetAssetHostList(request.PageInfo{Page: 1, PageSize: 10, Keyword: "web"}, "", nil, nil, nil, "", ""); err != nil || total != 2 {
		t.Fatalf("keyword=web 应 2 条: err=%v total=%d", err, total)
	}
	// keyword 按 SN 模糊
	list, total, err = s.GetAssetHostList(request.PageInfo{Page: 1, PageSize: 10, Keyword: "SN-001"}, "", nil, nil, nil, "", "")
	if err != nil || total != 1 || len(list) != 1 || list[0].ID != h1.ID {
		t.Fatalf("keyword=SN-001 应命中 h1: err=%v total=%d", err, total)
	}
	// 状态过滤
	if _, total, err = s.GetAssetHostList(page(10), string(model.AssetStatusStopped), nil, nil, nil, "", ""); err != nil || total != 1 {
		t.Fatalf("停机状态应 1 条: err=%v total=%d", err, total)
	}
	// 机房过滤
	if _, total, err = s.GetAssetHostList(page(10), "", &r1.ID, nil, nil, "", ""); err != nil || total != 2 {
		t.Fatalf("北京机房应 2 条: err=%v total=%d", err, total)
	}
	// 产品线过滤（join）
	list, total, err = s.GetAssetHostList(page(10), "", nil, &pl.ID, nil, "", "")
	if err != nil || total != 2 || len(list) != 2 {
		t.Fatalf("产品线过滤应 2 条: err=%v total=%d", err, total)
	}

	// 排序白名单：id 升序
	list, _, err = s.GetAssetHostList(page(10), "", nil, nil, nil, "id", "asc")
	if err != nil {
		t.Fatalf("id 升序: %v", err)
	}
	if got := ids(list); got[0] != h1.ID || got[2] != h3.ID {
		t.Fatalf("id 升序应为 h1→h3, got %v", got)
	}
	// 白名单外整体回退默认 id DESC（防注入语义）
	list, _, err = s.GetAssetHostList(page(10), "", nil, nil, nil, "ip; DROP TABLE asset_hosts;--", "asc")
	if err != nil {
		t.Fatalf("白名单外: %v", err)
	}
	if got := ids(list); got[0] != h3.ID {
		t.Fatalf("白名单外应回退 id DESC, got %v", got)
	}
	// 白名单内 updatedAt 列可用（不报错且全量返回）
	if _, total, err = s.GetAssetHostList(page(10), "", nil, nil, nil, "updatedAt", "desc"); err != nil || total != 3 {
		t.Fatalf("updatedAt 排序应可用: err=%v total=%d", err, total)
	}

	// 分页：每页 2 条，第 1 页 2 条、第 2 页 1 条
	list, total, err = s.GetAssetHostList(request.PageInfo{Page: 1, PageSize: 2}, "", nil, nil, nil, "", "")
	if err != nil || total != 3 || len(list) != 2 {
		t.Fatalf("第1页应 2 条: err=%v total=%d n=%d", err, total, len(list))
	}
	list, total, err = s.GetAssetHostList(request.PageInfo{Page: 2, PageSize: 2}, "", nil, nil, nil, "", "")
	if err != nil || total != 3 || len(list) != 1 {
		t.Fatalf("第2页应 1 条: err=%v total=%d n=%d", err, total, len(list))
	}
}

// TestAssetHostScope 单机数据权限：nil scope 与超管放行
// （非超管分支经 GetUserAuthorizedHostIDs 直读底座全局库，属另组名下未重构文件，内存库路径无法覆盖）
func TestAssetHostScope(t *testing.T) {
	base, _ := newAssetTestBase(t, assetHostModels()...)
	s := &AssetHostService{base}
	h := assetHostSeed(t, s, "sc-host", "10.2.0.1", nil)

	ok, err := s.CheckHostInScope(h.ID, nil)
	if err != nil || !ok {
		t.Fatalf("nil scope 应放行: ok=%v err=%v", ok, err)
	}
	ok, err = s.CheckHostInScope(h.ID, &HostUserScope{IsSuperAdmin: true, UserID: 7})
	if err != nil || !ok {
		t.Fatalf("超管应放行: ok=%v err=%v", ok, err)
	}
}

// TestAssetHostStoreError 关闭底层连接模拟存储故障：裸 gorm 错误应统一携带 1023
func TestAssetHostStoreError(t *testing.T) {
	base, db := newAssetTestBase(t, assetHostModels()...)
	s := &AssetHostService{base}
	h := assetHostSeed(t, s, "store-host", "10.3.0.1", nil)

	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("取底层 DB: %v", err)
	}
	_ = sqlDB.Close()

	if _, err := s.GetAssetHost(h.ID); errx.CodeOf(err) != ErrCodeAssetStore {
		t.Fatalf("详情存储错误应 1023, got code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, _, err := s.GetAssetHostList(request.PageInfo{Page: 1, PageSize: 10}, "", nil, nil, nil, "", ""); errx.CodeOf(err) != ErrCodeAssetStore {
		t.Fatalf("列表存储错误应 1023, got code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, _, err := s.GetAssetHostHistoryList(h.ID, request.PageInfo{Page: 1, PageSize: 10}); errx.CodeOf(err) != ErrCodeAssetStore {
		t.Fatalf("历史存储错误应 1023, got code=%d err=%v", errx.CodeOf(err), err)
	}
	if err := s.CreateAssetHost(&model.AssetHost{Hostname: "x", IP: "10.3.0.9"}, "tester"); errx.CodeOf(err) != ErrCodeAssetStore {
		t.Fatalf("创建存储错误应 1023, got code=%d err=%v", errx.CodeOf(err), err)
	}
	if err := s.RecordHostFingerprint(h.ID, "SHA256:CC", "tester"); errx.CodeOf(err) != ErrCodeAssetStore {
		t.Fatalf("指纹写入存储错误应 1023, got code=%d err=%v", errx.CodeOf(err), err)
	}
}
