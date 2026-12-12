package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/asset/model"
)

// ---------- 机房 ----------

// FindRoom 按主键取机房（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindRoom(db *gorm.DB, id uint) (*model.AssetRoom, error) {
	var row model.AssetRoom
	err := db.First(&row, id).Error
	return &row, err
}

// RoomCountByName 按名称统计机房数（创建重名校验；无匹配行返回 0）
func (Repo) RoomCountByName(db *gorm.DB, name string) (int64, error) {
	var count int64
	err := db.Model(&model.AssetRoom{}).Where("name = ?", name).Count(&count).Error
	return count, err
}

// RoomCountByNameExcludeID 统计同名且排除指定 ID 的机房数（更新重名校验；无匹配行返回 0）
func (Repo) RoomCountByNameExcludeID(db *gorm.DB, id uint, name string) (int64, error) {
	var count int64
	err := db.Model(&model.AssetRoom{}).Where("name = ? AND id <> ?", name, id).Count(&count).Error
	return count, err
}

// RackCountByRoom 统计机房下机柜数（删除机房守卫；机房下无机柜返回 0）
func (Repo) RackCountByRoom(db *gorm.DB, roomID uint) (int64, error) {
	var count int64
	err := db.Model(&model.AssetRack{}).Where("room_id = ?", roomID).Count(&count).Error
	return count, err
}

// CreateRoom 落库机房
func (Repo) CreateRoom(db *gorm.DB, r *model.AssetRoom) error {
	return db.Create(r).Error
}

// UpdateRoomColumns 按主键更新机房指定列
func (Repo) UpdateRoomColumns(db *gorm.DB, id uint, cols map[string]any) error {
	return db.Model(&model.AssetRoom{}).Where("id = ?", id).Omit("ID").Updates(cols).Error
}

// DeleteRoom 按主键删除机房
func (Repo) DeleteRoom(db *gorm.DB, id uint) error {
	return db.Delete(&model.AssetRoom{}, id).Error
}

// RoomList 机房全量列表（keyword 非空时模糊匹配名称/区域，id 倒序）
func (Repo) RoomList(db *gorm.DB, keyword string) ([]*model.AssetRoom, error) {
	q := db.Model(&model.AssetRoom{})
	if keyword != "" {
		kw := "%" + keyword + "%"
		q = q.Where("name LIKE ? OR region LIKE ?", kw, kw)
	}
	var list []*model.AssetRoom
	err := q.Order("id DESC").Find(&list).Error
	return list, err
}

// ---------- 机柜 ----------

// CreateRack 落库机柜
func (Repo) CreateRack(db *gorm.DB, r *model.AssetRack) error {
	return db.Create(r).Error
}

// UpdateRackColumns 按主键更新机柜指定列
func (Repo) UpdateRackColumns(db *gorm.DB, id uint, cols map[string]any) error {
	return db.Model(&model.AssetRack{}).Where("id = ?", id).Omit("ID").Updates(cols).Error
}

// DeleteRack 按主键删除机柜
func (Repo) DeleteRack(db *gorm.DB, id uint) error {
	return db.Delete(&model.AssetRack{}, id).Error
}

// RackList 机柜列表（roomID 非空且 >0 时按机房过滤，预载所属机房，id 倒序）
func (Repo) RackList(db *gorm.DB, roomID *uint) ([]*model.AssetRack, error) {
	q := db.Model(&model.AssetRack{})
	if roomID != nil && *roomID > 0 {
		q = q.Where("room_id = ?", *roomID)
	}
	var list []*model.AssetRack
	err := q.Preload("Room").Order("id DESC").Find(&list).Error
	return list, err
}

// ---------- 产品线 ----------

// FindProductLine 按主键取产品线（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindProductLine(db *gorm.DB, id uint) (*model.AssetProductLine, error) {
	var row model.AssetProductLine
	err := db.First(&row, id).Error
	return &row, err
}

// ProductLineCountByName 按名称统计产品线数（创建重名校验；无匹配行返回 0）
func (Repo) ProductLineCountByName(db *gorm.DB, name string) (int64, error) {
	var count int64
	err := db.Model(&model.AssetProductLine{}).Where("name = ?", name).Count(&count).Error
	return count, err
}

// ProductLineCountByNameExcludeID 统计同名且排除指定 ID 的产品线数（更新重名校验；无匹配行返回 0）
func (Repo) ProductLineCountByNameExcludeID(db *gorm.DB, id uint, name string) (int64, error) {
	var count int64
	err := db.Model(&model.AssetProductLine{}).Where("name = ? AND id <> ?", name, id).Count(&count).Error
	return count, err
}

// CreateProductLine 落库产品线
func (Repo) CreateProductLine(db *gorm.DB, p *model.AssetProductLine) error {
	return db.Create(p).Error
}

// UpdateProductLineColumns 按主键更新产品线指定列
func (Repo) UpdateProductLineColumns(db *gorm.DB, id uint, cols map[string]any) error {
	return db.Model(&model.AssetProductLine{}).Where("id = ?", id).Omit("ID").Updates(cols).Error
}

// ClearProductLineHosts 清空产品线的主机多对多关联（删产品线前调用）
func (Repo) ClearProductLineHosts(db *gorm.DB, p *model.AssetProductLine) error {
	return db.Model(p).Association("Hosts").Clear()
}

// DeleteProductLine 删除产品线行（按传入行主键；主机关联由调用方先行清空）
func (Repo) DeleteProductLine(db *gorm.DB, p *model.AssetProductLine) error {
	return db.Delete(p).Error
}

// ProductLineList 产品线全量列表（keyword 非空时模糊匹配名称/负责人，id 倒序）
func (Repo) ProductLineList(db *gorm.DB, keyword string) ([]*model.AssetProductLine, error) {
	q := db.Model(&model.AssetProductLine{})
	if keyword != "" {
		kw := "%" + keyword + "%"
		q = q.Where("name LIKE ? OR owner LIKE ?", kw, kw)
	}
	var list []*model.AssetProductLine
	err := q.Order("id DESC").Find(&list).Error
	return list, err
}
