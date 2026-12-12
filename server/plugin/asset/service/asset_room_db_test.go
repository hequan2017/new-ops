// Package service asset：机房/机柜/产品线 DB 路径单测（data.OpenMemory 内存库注入）。
// 覆盖：建改删查主流程、重名校验、机房不存在校验、机房下有机柜删除守卫、
// 产品线删除时清空主机关联、列表 keyword 过滤与排序。
package service

import (
	"testing"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/asset/model"
)

// assetRoomSeed 直连内存库落一个机房（机柜等用例造数用）
func assetRoomSeed(t *testing.T, db *gorm.DB, name, region string) *model.AssetRoom {
	t.Helper()
	r := &model.AssetRoom{Name: name, Region: region}
	if err := db.Create(r).Error; err != nil {
		t.Fatalf("造机房 %s: %v", name, err)
	}
	return r
}

// TestAssetRoomDB 机房：建改删查主流程、重名校验、机柜删除守卫、列表过滤
func TestAssetRoomDB(t *testing.T) {
	base, db := newAssetTestBase(t, &model.AssetRoom{}, &model.AssetRack{})
	s := &AssetRoomService{base}

	// 名称校验 → 1005
	wantAssetCode(t, "空名称创建机房", s.CreateAssetRoom(&model.AssetRoom{Region: "华北"}), ErrCodeRoomNameRequired)

	// 创建落库
	if err := s.CreateAssetRoom(&model.AssetRoom{Name: "北京一机房", Region: "华北", Address: "xx路1号", Notes: "主中心"}); err != nil {
		t.Fatalf("创建机房: %v", err)
	}
	var row model.AssetRoom
	if err := db.Where("name = ?", "北京一机房").First(&row).Error; err != nil || row.Region != "华北" || row.Address != "xx路1号" || row.Notes != "主中心" {
		t.Fatalf("机房应落库: err=%v row=%+v", err, row)
	}

	// 重名创建 → 1006
	wantAssetCode(t, "重名创建机房", s.CreateAssetRoom(&model.AssetRoom{Name: "北京一机房"}), ErrCodeRoomDuplicate)

	// 更新落库
	row.Address = "yy路2号"
	if err := s.UpdateAssetRoom(&row); err != nil {
		t.Fatalf("更新机房: %v", err)
	}
	var reloaded model.AssetRoom
	if err := db.First(&reloaded, row.ID).Error; err != nil || reloaded.Address != "yy路2号" {
		t.Fatalf("更新应落库: err=%v row=%+v", err, reloaded)
	}

	// 更新撞他人名字 → 1006（自身名字除外）
	assetRoomSeed(t, db, "上海机房", "华东")
	row.Name = "上海机房"
	wantAssetCode(t, "更新撞名机房", s.UpdateAssetRoom(&row), ErrCodeRoomDuplicate)

	// 列表：keyword 过滤（name/region 模糊）+ id 倒序
	list, err := s.GetAssetRoomList("北京")
	if err != nil || len(list) != 1 || list[0].Name != "北京一机房" {
		t.Fatalf("keyword=北京 应 1 条: err=%v n=%d", err, len(list))
	}
	if list, err = s.GetAssetRoomList("华"); err != nil || len(list) != 2 {
		t.Fatalf("keyword=华 应按 region 匹配 2 条: err=%v n=%d", err, len(list))
	}
	if list, err = s.GetAssetRoomList(""); err != nil || len(list) != 2 || list[0].ID < list[1].ID {
		t.Fatalf("全量应 2 条且 id 倒序: err=%v n=%d", err, len(list))
	}

	// 删除守卫：机房下有 机柜 → 1010；机柜清走后可删
	room := assetRoomSeed(t, db, "成都机房", "西南")
	if err := db.Create(&model.AssetRack{RoomID: room.ID, Name: "A-01", TotalU: 42}).Error; err != nil {
		t.Fatalf("造机柜: %v", err)
	}
	wantAssetCode(t, "有机柜删机房", s.DeleteAssetRoom(room.ID), ErrCodeRoomHasRacks)
	if err := db.Where("room_id = ?", room.ID).Delete(&model.AssetRack{}).Error; err != nil {
		t.Fatalf("清机柜: %v", err)
	}
	if err := s.DeleteAssetRoom(room.ID); err != nil {
		t.Fatalf("无机柜删除机房: %v", err)
	}
	var cnt int64
	if err := db.Model(&model.AssetRoom{}).Where("id = ?", room.ID).Count(&cnt).Error; err != nil || cnt != 0 {
		t.Fatalf("机房应已删除: err=%v n=%d", err, cnt)
	}
}

// assetRackSeed 直连内存库落一个机柜
func assetRackSeed(t *testing.T, db *gorm.DB, roomID uint, name string) *model.AssetRack {
	t.Helper()
	r := &model.AssetRack{RoomID: roomID, Name: name, TotalU: 42}
	if err := db.Create(r).Error; err != nil {
		t.Fatalf("造机柜 %s: %v", name, err)
	}
	return r
}

// TestAssetRackDB 机柜：所属机房不存在校验、建改删查、机房过滤与预载
func TestAssetRackDB(t *testing.T) {
	base, db := newAssetTestBase(t, &model.AssetRoom{}, &model.AssetRack{})
	s := &AssetRackService{base}

	room := assetRoomSeed(t, db, "北京一机房", "华北")

	// 所属机房不存在 → 1007
	wantAssetCode(t, "机房不存在建机柜",
		s.CreateAssetRack(&model.AssetRack{RoomID: room.ID + 999, Name: "A-01", TotalU: 42}), ErrCodeRackRoomNotFound)

	// 创建落库
	rack := &model.AssetRack{RoomID: room.ID, Name: "A-01", TotalU: 42, Notes: "靠窗"}
	if err := s.CreateAssetRack(rack); err != nil || rack.ID == 0 {
		t.Fatalf("创建机柜: err=%v id=%d", err, rack.ID)
	}
	var rowInDB model.AssetRack
	if err := db.First(&rowInDB, rack.ID).Error; err != nil || rowInDB.RoomID != room.ID || rowInDB.TotalU != 42 {
		t.Fatalf("机柜应落库: err=%v row=%+v", err, rowInDB)
	}

	// 更新落库
	rowInDB.Name = "A-02"
	rowInDB.TotalU = 48
	if err := s.UpdateAssetRack(&rowInDB); err != nil {
		t.Fatalf("更新机柜: %v", err)
	}
	var reloaded model.AssetRack
	if err := db.First(&reloaded, rowInDB.ID).Error; err != nil || reloaded.Name != "A-02" || reloaded.TotalU != 48 {
		t.Fatalf("更新应落库: err=%v row=%+v", err, reloaded)
	}

	// 列表：机房过滤 + 预载机房
	room2 := assetRoomSeed(t, db, "上海机房", "华东")
	assetRackSeed(t, db, room2.ID, "B-01")
	list, err := s.GetAssetRackList(&room.ID)
	if err != nil || len(list) != 1 || list[0].Name != "A-02" || list[0].Room == nil || list[0].Room.Name != "北京一机房" {
		t.Fatalf("机房过滤应 1 条且预载机房: err=%v list=%+v", err, list)
	}
	if list, err = s.GetAssetRackList(nil); err != nil || len(list) != 2 {
		t.Fatalf("不过滤应 2 条: err=%v n=%d", err, len(list))
	}

	// 删除
	if err := s.DeleteAssetRack(rack.ID); err != nil {
		t.Fatalf("删除机柜: %v", err)
	}
	var cnt int64
	if err := db.Model(&model.AssetRack{}).Where("id = ?", rack.ID).Count(&cnt).Error; err != nil || cnt != 0 {
		t.Fatalf("机柜应已删除: err=%v n=%d", err, cnt)
	}
}

// assetProductLineSeed 直连内存库落一个产品线
func assetProductLineSeed(t *testing.T, db *gorm.DB, name string) *model.AssetProductLine {
	t.Helper()
	p := &model.AssetProductLine{Name: name, Owner: "ops", Level: "P1"}
	if err := db.Create(p).Error; err != nil {
		t.Fatalf("造产品线 %s: %v", name, err)
	}
	return p
}

// TestAssetProductLineDB 产品线：建改查与重名、删除不存在返回 nil、删除时清空主机关联
func TestAssetProductLineDB(t *testing.T) {
	base, db := newAssetTestBase(t, &model.AssetHost{}, &model.AssetProductLine{})
	s := &AssetProductLineService{base}

	// 名称校验 → 1008
	wantAssetCode(t, "空名称创建产品线", s.CreateAssetProductLine(&model.AssetProductLine{Owner: "ops"}), ErrCodePLNameRequired)

	// 创建落库
	if err := s.CreateAssetProductLine(&model.AssetProductLine{Name: "核心业务", Owner: "ops", Level: "P0", Notes: "重要"}); err != nil {
		t.Fatalf("创建产品线: %v", err)
	}
	var row model.AssetProductLine
	if err := db.Where("name = ?", "核心业务").First(&row).Error; err != nil || row.Owner != "ops" || row.Level != "P0" || row.Notes != "重要" {
		t.Fatalf("产品线应落库: err=%v row=%+v", err, row)
	}

	// 重名创建 → 1009
	wantAssetCode(t, "重名创建产品线", s.CreateAssetProductLine(&model.AssetProductLine{Name: "核心业务"}), ErrCodePLDuplicate)

	// 更新落库
	row.Owner = "qa"
	if err := s.UpdateAssetProductLine(&row); err != nil {
		t.Fatalf("更新产品线: %v", err)
	}
	assetProductLineSeed(t, db, "数据业务")
	row.Name = "数据业务"
	wantAssetCode(t, "更新撞名产品线", s.UpdateAssetProductLine(&row), ErrCodePLDuplicate)

	// 列表 keyword：名称/负责人
	list, err := s.GetAssetProductLineList("核心")
	if err != nil || len(list) != 1 || list[0].Name != "核心业务" {
		t.Fatalf("keyword=核心 应 1 条: err=%v n=%d", err, len(list))
	}
	if list, err = s.GetAssetProductLineList("qa"); err != nil || len(list) != 1 {
		t.Fatalf("keyword=qa 应按负责人匹配 1 条: err=%v n=%d", err, len(list))
	}
	if list, err = s.GetAssetProductLineList(""); err != nil || len(list) != 2 || list[0].ID < list[1].ID {
		t.Fatalf("全量应 2 条且 id 倒序: err=%v n=%d", err, len(list))
	}

	// 删除不存在的产品线 → nil（原样行为：查无记录即视为成功）
	if err := s.DeleteAssetProductLine(99999); err != nil {
		t.Fatalf("删除不存在产品线应返回 nil: %v", err)
	}

	// 删除：先清空主机关联再删行
	host := &model.AssetHost{Hostname: "web-1", IP: "10.0.0.5"}
	if err := db.Create(host).Error; err != nil {
		t.Fatalf("造主机: %v", err)
	}
	pl := assetProductLineSeed(t, db, "待删产品线")
	if err := db.Model(host).Association("ProductLines").Append(pl); err != nil {
		t.Fatalf("造主机关联: %v", err)
	}
	if err := s.DeleteAssetProductLine(pl.ID); err != nil {
		t.Fatalf("删除产品线: %v", err)
	}
	var cnt int64
	if err := db.Table("asset_host_product_lines").Where("asset_product_line_id = ?", pl.ID).Count(&cnt).Error; err != nil || cnt != 0 {
		t.Fatalf("主机关联应清空: err=%v n=%d", err, cnt)
	}
	if err := db.First(&model.AssetProductLine{}, pl.ID).Error; err == nil {
		t.Fatal("产品线应已删除")
	}
}
