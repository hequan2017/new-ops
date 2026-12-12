package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/asset/model"
)

// GroupCountByName 按名称统计资产组数（创建重名校验；无匹配行返回 0）
func (Repo) GroupCountByName(db *gorm.DB, name string) (int64, error) {
	var count int64
	err := db.Model(&model.AssetGroup{}).Where("name = ?", name).Count(&count).Error
	return count, err
}

// GroupCountByNameExcludeID 统计同名且排除指定 ID 的资产组数（更新重名校验；无匹配行返回 0）
func (Repo) GroupCountByNameExcludeID(db *gorm.DB, id uint, name string) (int64, error) {
	var count int64
	err := db.Model(&model.AssetGroup{}).Where("name = ? AND id <> ?", name, id).Count(&count).Error
	return count, err
}

// CreateGroup 落库资产组
func (Repo) CreateGroup(db *gorm.DB, g *model.AssetGroup) error {
	return db.Create(g).Error
}

// UpdateGroupColumns 按主键更新资产组指定列
func (Repo) UpdateGroupColumns(db *gorm.DB, id uint, cols map[string]any) error {
	return db.Model(&model.AssetGroup{}).Where("id = ?", id).Omit("ID").Updates(cols).Error
}

// DeleteGroup 按主键删除资产组（关联行由调用方在事务内先行清理）
func (Repo) DeleteGroup(db *gorm.DB, id uint) error {
	return db.Delete(&model.AssetGroup{}, id).Error
}

// DeleteGroupHostsByGroup 删除资产组的全部组-主机关联行
func (Repo) DeleteGroupHostsByGroup(db *gorm.DB, groupID uint) error {
	return db.Where("group_id = ?", groupID).Delete(&model.AssetGroupHost{}).Error
}

// DeleteGroupUsersByGroup 删除资产组的全部组-用户关联行
func (Repo) DeleteGroupUsersByGroup(db *gorm.DB, groupID uint) error {
	return db.Where("group_id = ?", groupID).Delete(&model.AssetGroupUser{}).Error
}

// CreateGroupHost 落库一条组-主机关联（组ID+主机ID 为联合主键，重复插入报唯一键冲突）
func (Repo) CreateGroupHost(db *gorm.DB, row *model.AssetGroupHost) error {
	return db.Create(row).Error
}

// CreateGroupUser 落库一条组-用户关联（组ID+用户ID 为联合主键，重复插入报唯一键冲突）
func (Repo) CreateGroupUser(db *gorm.DB, row *model.AssetGroupUser) error {
	return db.Create(row).Error
}

// GroupList 资产组全量（id 倒序）
func (Repo) GroupList(db *gorm.DB) ([]model.AssetGroup, error) {
	var list []model.AssetGroup
	err := db.Order("id DESC").Find(&list).Error
	return list, err
}

// GroupMappingRow 组-主机/组-用户关联扫描行（两表扫描共用列口径，未选列保持零值）
type GroupMappingRow struct {
	GroupID uint
	HostID  uint
	UserID  uint
}

// GroupHostRows 全量组-主机关联行（仅取 group_id, host_id 两列，扫描进调用方切片）
func (Repo) GroupHostRows(db *gorm.DB, rows *[]GroupMappingRow) error {
	return db.Model(&model.AssetGroupHost{}).Select("group_id, host_id").Find(rows).Error
}

// GroupUserRows 全量组-用户关联行（仅取 group_id, user_id 两列，扫描进调用方切片）
func (Repo) GroupUserRows(db *gorm.DB, rows *[]GroupMappingRow) error {
	return db.Model(&model.AssetGroupUser{}).Select("group_id, user_id").Find(rows).Error
}

// AuthorizedHostIDsByUser 查询用户经资产组授权的全部主机 ID（组-主机 × 组-用户联表去重；无授权返回空切片）
func (Repo) AuthorizedHostIDsByUser(db *gorm.DB, userID uint) ([]uint, error) {
	ids := []uint{}
	err := db.
		Table("asset_group_hosts").
		Joins("JOIN asset_group_users ON asset_group_users.group_id = asset_group_hosts.group_id").
		Where("asset_group_users.user_id = ?", userID).
		Distinct().Pluck("asset_group_hosts.host_id", &ids).Error
	return ids, err
}
