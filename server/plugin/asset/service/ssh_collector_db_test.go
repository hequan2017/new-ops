// Package service asset：SSH 采集 DB 路径单测（data.OpenMemory 内存库注入：
// CollectHostFromCredential 中不触发拨号、不读取凭据的守卫分支）
package service

import (
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/asset/model"
)

// TestAssetCollectorGuardDB 采集入口守卫：主机不存在走存储码；主机缺少内网IP 走业务码
func TestAssetCollectorGuardDB(t *testing.T) {
	base, db := newAssetTestBase(t, &model.AssetHost{})
	s := &AssetHostService{base}

	// 主机不存在 → 查询错误携带存储统一码 1023
	_, err := s.CollectHostFromCredential(999, 0, "tester")
	if err == nil {
		t.Fatal("主机不存在应报错")
	}
	wantAssetCode(t, "主机不存在", err, ErrCodeAssetStore)

	// 主机缺少内网IP → 在读取凭据/拨号前拦截（错误码 1002）
	row := &model.AssetHost{Hostname: "noip", IP: ""}
	if err := db.Create(row).Error; err != nil {
		t.Fatalf("造数失败: %v", err)
	}
	_, err = s.CollectHostFromCredential(row.ID, 0, "tester")
	if err == nil {
		t.Fatal("缺少内网IP应报错")
	}
	wantAssetCode(t, "主机缺少内网IP", err, ErrCodeIPInvalid)
}
