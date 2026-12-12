// Package service asset：网段发现 DB 路径单测（data.OpenMemory 内存库注入：
// ImportDiscoveredHosts 的新建/去重/占用跳过与 DiscoverHosts 不触发拨号的入参守卫）
package service

import (
	"context"
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/asset/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestAssetDiscoverImportDB 发现结果导入主流程：新建落库、主机名先取 IP、默认运行中、
// 备注含 SSH 横幅、事务内批量写入创建历史
func TestAssetDiscoverImportDB(t *testing.T) {
	base, db := newAssetTestBase(t, &model.AssetHost{}, &model.AssetHostHistory{})
	s := &AssetHostService{base}

	created, skipped, err := s.ImportDiscoveredHosts([]DiscoveredHost{
		{IP: "10.0.0.5", Banner: "SSH-2.0-OpenSSH_8.9p1"},
		{IP: "10.0.0.6"},
	}, "tester")
	if err != nil {
		t.Fatalf("导入不应报错: %v", err)
	}
	if created != 2 || skipped != 0 {
		t.Fatalf("应新建 2 台跳过 0 台: created=%d skipped=%d", created, skipped)
	}
	var h1 model.AssetHost
	if err := db.Where("ip = ?", "10.0.0.5").First(&h1).Error; err != nil {
		t.Fatalf("发现主机应落库: %v", err)
	}
	if h1.Hostname != "10.0.0.5" || h1.Status != model.AssetStatusRunning {
		t.Fatalf("主机名应先取 IP 且默认运行中: %+v", h1)
	}
	if h1.Notes != "网段发现导入，SSH横幅: SSH-2.0-OpenSSH_8.9p1" {
		t.Fatalf("备注应含 SSH 横幅: %q", h1.Notes)
	}
	var h2 model.AssetHost
	if err := db.Where("ip = ?", "10.0.0.6").First(&h2).Error; err != nil {
		t.Fatalf("无横幅主机也应落库: %v", err)
	}
	if h2.Notes != "网段发现导入" {
		t.Fatalf("无横幅备注应为「网段发现导入」: %q", h2.Notes)
	}
	// 事务内批量写入创建历史
	var hist model.AssetHostHistory
	if err := db.Where("host_id = ?", h1.ID).First(&hist).Error; err != nil {
		t.Fatalf("应写入创建历史: %v", err)
	}
	if hist.Action != model.HostHistoryCreate || hist.Operator != "tester" {
		t.Fatalf("历史应为创建动作且含操作人: %+v", hist)
	}
	if !strings.Contains(hist.Snapshot, "10.0.0.5") {
		t.Fatalf("历史快照应含主机 IP: %q", hist.Snapshot)
	}
}

// TestAssetDiscoverImportSkipDB 导入去重与占用跳过：非法 IP、输入内重复按跳过计数；
// 已存在 IP（含软删行）不重建
func TestAssetDiscoverImportSkipDB(t *testing.T) {
	base, db := newAssetTestBase(t, &model.AssetHost{}, &model.AssetHostHistory{})
	s := &AssetHostService{base}

	created, skipped, err := s.ImportDiscoveredHosts([]DiscoveredHost{
		{IP: "10.0.0.5"},
		{IP: "10.0.0.5"},  // 输入内重复
		{IP: "not-an-ip"}, // 非法 IP
	}, "tester")
	if err != nil {
		t.Fatalf("导入不应报错: %v", err)
	}
	if created != 1 || skipped != 2 {
		t.Fatalf("应新建 1 台跳过 2 台: created=%d skipped=%d", created, skipped)
	}
	var count int64
	db.Model(&model.AssetHost{}).Count(&count)
	if count != 1 {
		t.Fatalf("应只落库 1 台: %d", count)
	}

	// 再导入同一 IP：活行占用 → 跳过
	created2, skipped2, err := s.ImportDiscoveredHosts([]DiscoveredHost{{IP: "10.0.0.5"}}, "tester")
	if err != nil || created2 != 0 || skipped2 != 1 {
		t.Fatalf("已占用 IP 应跳过: err=%v created=%d skipped=%d", err, created2, skipped2)
	}

	// 软删行也按占用计（与 CreateAssetHost 唯一性口径一致）
	var host model.AssetHost
	if err := db.Where("ip = ?", "10.0.0.5").First(&host).Error; err != nil {
		t.Fatalf("应查到已建主机: %v", err)
	}
	if err := db.Delete(&host).Error; err != nil {
		t.Fatalf("软删失败: %v", err)
	}
	created3, skipped3, err := s.ImportDiscoveredHosts([]DiscoveredHost{{IP: "10.0.0.5"}}, "tester")
	if err != nil || created3 != 0 || skipped3 != 1 {
		t.Fatalf("软删行占用也应跳过: err=%v created=%d skipped=%d", err, created3, skipped3)
	}
	var total int64
	db.Unscoped().Model(&model.AssetHost{}).Count(&total)
	if total != 1 {
		t.Fatalf("跳过路径不应新建行（含软删共 1 行）: %d", total)
	}
}

// TestAssetDiscoverImportEmptyDB 空入参与全非法入参直接返回，不触库
func TestAssetDiscoverImportEmptyDB(t *testing.T) {
	base, db := newAssetTestBase(t, &model.AssetHost{}, &model.AssetHostHistory{})
	s := &AssetHostService{base}

	created, skipped, err := s.ImportDiscoveredHosts(nil, "tester")
	if err != nil || created != 0 || skipped != 0 {
		t.Fatalf("空入参应零值返回: err=%v created=%d skipped=%d", err, created, skipped)
	}
	created, skipped, err = s.ImportDiscoveredHosts([]DiscoveredHost{{IP: "bad"}}, "tester")
	if err != nil || created != 0 || skipped != 1 {
		t.Fatalf("全非法入参应跳过计数返回: err=%v created=%d skipped=%d", err, created, skipped)
	}
	var count int64
	db.Model(&model.AssetHost{}).Count(&count)
	if count != 0 {
		t.Fatalf("不应落库: %d", count)
	}
}

// TestAssetDiscoverHostsGuardDB DiscoverHosts 入参守卫：非法/超限 CIDR 在展开阶段即报
// ErrCodeCIDRInvalid，不触发任何拨号
func TestAssetDiscoverHostsGuardDB(t *testing.T) {
	base, _ := newAssetTestBase(t, &model.AssetHost{}, &model.AssetHostHistory{})
	s := &AssetHostService{base}

	if _, err := s.DiscoverHosts(context.Background(), "not-a-cidr", 0, 0, 0); errx.CodeOf(err) != ErrCodeCIDRInvalid {
		t.Fatalf("非法 CIDR 应 %d: code=%d err=%v", ErrCodeCIDRInvalid, errx.CodeOf(err), err)
	}
	if _, err := s.DiscoverHosts(context.Background(), "2001:db8::/64", 0, 0, 0); errx.CodeOf(err) != ErrCodeCIDRInvalid {
		t.Fatalf("IPv6 网段应 %d: code=%d err=%v", ErrCodeCIDRInvalid, errx.CodeOf(err), err)
	}
	// /8 展开超 4096 上限，在拨号前被拦截
	if _, err := s.DiscoverHosts(context.Background(), "10.0.0.0/8", 0, 0, 0); errx.CodeOf(err) != ErrCodeCIDRInvalid {
		t.Fatalf("超上限网段应 %d: code=%d err=%v", ErrCodeCIDRInvalid, errx.CodeOf(err), err)
	}
}
