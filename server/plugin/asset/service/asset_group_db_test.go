// Package service asset：资产组 DB 路径单测（data.OpenMemory 内存库注入）。
// 覆盖：建改删主流程与重名校验、关联主机/用户映射落库与替换、重复主机触发事务回滚
// （组行与映射均不留半截数据）、列表关联 ID 聚合与计数、用户授权主机 ID 联表去重。
package service

import (
	"testing"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/asset/model"
)

// assetGroupSeed 直连内存库落一个资产组（含主机/用户映射造数）
func assetGroupSeed(t *testing.T, db *gorm.DB, name string, hostIDs, userIDs []uint) *model.AssetGroup {
	t.Helper()
	g := &model.AssetGroup{Name: name}
	if err := db.Create(g).Error; err != nil {
		t.Fatalf("造资产组 %s: %v", name, err)
	}
	for _, hid := range hostIDs {
		if err := db.Create(&model.AssetGroupHost{GroupID: g.ID, HostID: hid}).Error; err != nil {
			t.Fatalf("造组-主机关联: %v", err)
		}
	}
	for _, uid := range userIDs {
		if err := db.Create(&model.AssetGroupUser{GroupID: g.ID, UserID: uid}).Error; err != nil {
			t.Fatalf("造组-用户关联: %v", err)
		}
	}
	return g
}

// assetGroupMappingCount 统计两张映射表总行数（断言清理/回滚用）
func assetGroupMappingCount(t *testing.T, db *gorm.DB) (hosts, users int64) {
	t.Helper()
	if err := db.Model(&model.AssetGroupHost{}).Count(&hosts).Error; err != nil {
		t.Fatalf("数组-主机关联: %v", err)
	}
	if err := db.Model(&model.AssetGroupUser{}).Count(&users).Error; err != nil {
		t.Fatalf("数组-用户关联: %v", err)
	}
	return hosts, users
}

// assetGroupSameUintSet 断言两片 uint 集合相等（顺序无关）
func assetGroupSameUintSet(t *testing.T, where string, got, want []uint) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s 应 %v，实际 %v", where, want, got)
	}
	seen := make(map[uint]bool, len(got))
	for _, v := range got {
		seen[v] = true
	}
	for _, v := range want {
		if !seen[v] {
			t.Fatalf("%s 应 %v，实际 %v", where, want, got)
		}
	}
}

// assetGroupHostIDsOf 查某组的全部主机 ID（断言映射替换用）
func assetGroupHostIDsOf(t *testing.T, db *gorm.DB, groupID uint) []uint {
	t.Helper()
	var rows []model.AssetGroupHost
	if err := db.Where("group_id = ?", groupID).Find(&rows).Error; err != nil {
		t.Fatalf("查组-主机关联: %v", err)
	}
	ids := make([]uint, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.HostID)
	}
	return ids
}

// TestAssetGroupDB 资产组：建改删主流程、重名校验、映射替换与事务回滚、列表聚合、授权主机查询
func TestAssetGroupDB(t *testing.T) {
	base, db := newAssetTestBase(t, &model.AssetGroup{}, &model.AssetGroupHost{}, &model.AssetGroupUser{})
	s := &AssetGroupService{base}

	// 名称校验 → 1012
	wantAssetCode(t, "空名称创建资产组", s.CreateAssetGroup(&model.AssetGroup{Notes: "x"}, nil, nil), ErrCodeGroupNameRequired)

	// 创建：组行 + 主机/用户映射落库
	g := &model.AssetGroup{Name: "华东组", Notes: "华东所有主机"}
	if err := s.CreateAssetGroup(g, []uint{11, 12}, []uint{7}); err != nil || g.ID == 0 {
		t.Fatalf("创建资产组: err=%v id=%d", err, g.ID)
	}
	var row model.AssetGroup
	if err := db.First(&row, g.ID).Error; err != nil || row.Name != "华东组" || row.Notes != "华东所有主机" {
		t.Fatalf("资产组应落库: err=%v row=%+v", err, row)
	}
	hosts, users := assetGroupMappingCount(t, db)
	if hosts != 2 || users != 1 {
		t.Fatalf("映射应落库: hosts=%d users=%d", hosts, users)
	}

	// 重名创建 → 1013
	wantAssetCode(t, "重名创建资产组", s.CreateAssetGroup(&model.AssetGroup{Name: "华东组"}, nil, nil), ErrCodeGroupDuplicate)

	// 更新：改备注 + 关联重写（旧主机 11 换为 13）
	row.Notes = "调整"
	if err := s.UpdateAssetGroup(&row, []uint{12, 13}, []uint{7, 8}); err != nil {
		t.Fatalf("更新资产组: %v", err)
	}
	var reloaded model.AssetGroup
	if err := db.First(&reloaded, g.ID).Error; err != nil || reloaded.Notes != "调整" {
		t.Fatalf("更新应落库: err=%v row=%+v", err, reloaded)
	}
	assetGroupSameUintSet(t, "更新后主机关联", assetGroupHostIDsOf(t, db, g.ID), []uint{12, 13})
	hosts, users = assetGroupMappingCount(t, db)
	if hosts != 2 || users != 2 {
		t.Fatalf("关联重写应整表生效: hosts=%d users=%d", hosts, users)
	}

	// 更新撞他人名字 → 1013
	assetGroupSeed(t, db, "华北组", nil, nil)
	row.Name = "华北组"
	wantAssetCode(t, "更新撞名资产组", s.UpdateAssetGroup(&row, nil, nil), ErrCodeGroupDuplicate)
	row.Name = "华东组"

	// 创建回滚：重复 hostID 触发联合主键唯一冲突 → 组行不落地、映射不留半截
	rb := &model.AssetGroup{Name: "回滚组"}
	wantAssetCode(t, "重复主机ID创建应回滚", s.CreateAssetGroup(rb, []uint{9, 9}, nil), ErrCodeAssetStore)
	var cnt int64
	if err := db.Model(&model.AssetGroup{}).Where("name = ?", "回滚组").Count(&cnt).Error; err != nil || cnt != 0 {
		t.Fatalf("回滚后组行不应存在: err=%v n=%d", err, cnt)
	}
	hosts, users = assetGroupMappingCount(t, db)
	if hosts != 2 || users != 2 {
		t.Fatalf("回滚后映射不应留下半截数据: hosts=%d users=%d", hosts, users)
	}

	// 更新回滚：重复 hostID → 名称与旧映射均保持原样
	wantAssetCode(t, "重复主机ID更新应回滚", s.UpdateAssetGroup(&row, []uint{9, 9}, nil), ErrCodeAssetStore)
	if err := db.First(&reloaded, g.ID).Error; err != nil || reloaded.Name != "华东组" {
		t.Fatalf("回滚后名称应保持原样: err=%v row=%+v", err, reloaded)
	}
	assetGroupSameUintSet(t, "回滚后主机关联应还原", assetGroupHostIDsOf(t, db, g.ID), []uint{12, 13})

	// 列表：关联 ID 与计数（id 倒序、空关联返回非 nil 空数组）
	list, err := s.GetAssetGroupList()
	if err != nil || len(list) != 2 {
		t.Fatalf("列表应 2 组: err=%v n=%d", err, len(list))
	}
	if list[0].Name != "华北组" || list[1].Name != "华东组" {
		t.Fatalf("列表应按 id 倒序: [0]=%s [1]=%s", list[0].Name, list[1].Name)
	}
	if list[0].HostIDs == nil || list[0].UserIDs == nil || len(list[0].HostIDs) != 0 || len(list[0].UserIDs) != 0 || list[0].HostNum != 0 || list[0].UserNum != 0 {
		t.Fatalf("无关联组应返回空数组且计数 0: %+v", list[0])
	}
	assetGroupSameUintSet(t, "华东组主机ID", list[1].HostIDs, []uint{12, 13})
	assetGroupSameUintSet(t, "华东组用户ID", list[1].UserIDs, []uint{7, 8})
	if list[1].HostNum != 2 || list[1].UserNum != 2 {
		t.Fatalf("华东组计数应 2/2: hostNum=%d userNum=%d", list[1].HostNum, list[1].UserNum)
	}

	// 删除：组行与两张映射表联动清理
	if err := s.DeleteAssetGroup(g.ID); err != nil {
		t.Fatalf("删除资产组: %v", err)
	}
	if err := db.First(&model.AssetGroup{}, g.ID).Error; err == nil {
		t.Fatal("资产组应已删除")
	}
	hosts, users = assetGroupMappingCount(t, db)
	if hosts != 0 || users != 0 {
		t.Fatalf("删除后映射应联动清理: hosts=%d users=%d", hosts, users)
	}

	// 用户授权主机：组-主机 × 组-用户 联表去重
	assetGroupSeed(t, db, "组A", []uint{11, 12}, []uint{1, 2})
	assetGroupSeed(t, db, "组B", []uint{12, 13}, []uint{2})
	ids, err := s.GetUserAuthorizedHostIDs(1)
	if err != nil {
		t.Fatalf("查用户1授权主机: %v", err)
	}
	assetGroupSameUintSet(t, "用户1授权主机", ids, []uint{11, 12})
	if ids, err = s.GetUserAuthorizedHostIDs(2); err != nil {
		t.Fatalf("查用户2授权主机: %v", err)
	}
	assetGroupSameUintSet(t, "用户2授权主机应跨组去重", ids, []uint{11, 12, 13})
	if ids, err = s.GetUserAuthorizedHostIDs(3); err != nil || len(ids) != 0 {
		t.Fatalf("无授权用户应空集: err=%v ids=%v", err, ids)
	}
}

// TestAssetGroupMappingRowAlias 组-用户扫描行与组-主机扫描行共用列口径（未选列保持零值）
func TestAssetGroupMappingRowAlias(t *testing.T) {
	base, db := newAssetTestBase(t, &model.AssetGroup{}, &model.AssetGroupHost{}, &model.AssetGroupUser{})
	s := &AssetGroupService{base}
	if err := s.CreateAssetGroup(&model.AssetGroup{Name: "列口径组"}, []uint{5}, []uint{6}); err != nil {
		t.Fatalf("造资产组: %v", err)
	}
	var rows []groupMappingRow
	if err := db.Model(&model.AssetGroupHost{}).Select("group_id, host_id").Find(&rows).Error; err != nil {
		t.Fatalf("按共用行扫描组-主机: %v", err)
	}
	if len(rows) != 1 || rows[0].GroupID == 0 || rows[0].HostID != 5 || rows[0].UserID != 0 {
		t.Fatalf("组-主机扫描行不符: %+v", rows)
	}
	if err := db.Model(&model.AssetGroupUser{}).Select("group_id, user_id").Find(&rows).Error; err != nil {
		t.Fatalf("按共用行扫描组-用户: %v", err)
	}
	if len(rows) != 1 || rows[0].HostID != 0 || rows[0].UserID != 6 {
		t.Fatalf("组-用户扫描行不符: %+v", rows)
	}
}
