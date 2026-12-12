// Package service asset：主机资产变更历史 DB 路径单测（data.OpenMemory 内存库注入：
// 落库留痕、host_id 隔离、id 倒序、分页与 total）
package service

import (
	"testing"

	"github.com/hequan2017/new-ops/server/model/common/request"
	"github.com/hequan2017/new-ops/server/plugin/asset/model"
)

// TestAssetHostHistoryDB 变更历史：创建/更新留痕、host_id 隔离、新→旧排序、分页
func TestAssetHostHistoryDB(t *testing.T) {
	base, db := newAssetTestBase(t, assetHostModels()...)
	s := &AssetHostService{base}

	// 经 service 路径产生 创建+更新 两条历史
	h := assetHostSeed(t, s, "hist-host", "10.4.0.1", nil)
	if err := s.UpdateAssetHost(h, "alice"); err != nil {
		t.Fatalf("更新: %v", err)
	}

	// 直接补两行历史，凑足 4 条便于分页断言
	extra := []model.AssetHostHistory{
		{HostID: h.ID, Action: "重启", Snapshot: "{}", Operator: "bob"},
		{HostID: h.ID, Action: "巡检", Snapshot: "{}", Operator: "carol"},
	}
	for i := range extra {
		if err := db.Create(&extra[i]).Error; err != nil {
			t.Fatalf("造历史行 %d: %v", i, err)
		}
	}

	// 另一台主机仅 1 条创建历史，验证 host_id 隔离
	other := assetHostSeed(t, s, "other-host", "10.4.0.2", nil)

	list, total, err := s.GetAssetHostHistoryList(h.ID, request.PageInfo{Page: 1, PageSize: 2})
	if err != nil || total != 4 {
		t.Fatalf("total 应 4: err=%v total=%d", err, total)
	}
	if len(list) != 2 {
		t.Fatalf("第1页应 2 条, got %d", len(list))
	}
	// 新→旧：id 倒序
	if list[0].ID <= list[1].ID {
		t.Fatalf("应按 id 倒序: %d %d", list[0].ID, list[1].ID)
	}

	// 第 2 页 2 条、第 3 页 0 条（total 不变）
	list, total, err = s.GetAssetHostHistoryList(h.ID, request.PageInfo{Page: 2, PageSize: 2})
	if err != nil || total != 4 || len(list) != 2 {
		t.Fatalf("第2页应 2 条: err=%v total=%d n=%d", err, total, len(list))
	}
	list, total, err = s.GetAssetHostHistoryList(h.ID, request.PageInfo{Page: 3, PageSize: 2})
	if err != nil || total != 4 || len(list) != 0 {
		t.Fatalf("第3页应 0 条: err=%v total=%d n=%d", err, total, len(list))
	}

	// 其它主机隔离：只有创建那 1 条
	_, total, err = s.GetAssetHostHistoryList(other.ID, request.PageInfo{Page: 1, PageSize: 10})
	if err != nil || total != 1 {
		t.Fatalf("other 应仅 1 条: err=%v total=%d", err, total)
	}

	// 更新留痕的动作者应落库
	var up model.AssetHostHistory
	if err := db.Where("host_id = ? AND action = ?", h.ID, model.HostHistoryUpdate).First(&up).Error; err != nil {
		t.Fatalf("更新历史应落库: %v", err)
	}
	if up.Operator != "alice" {
		t.Fatalf("操作人应落库, got %q", up.Operator)
	}
}
