// Package repo crossauth 数据访问层——权限生命周期（需求 3.7-8）：
// 只做查询与写库；业务规则（到期三档决策、回收/提醒编排与幂等判定）留在 service。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
)

// ---------- 授权有效期 ----------

// ListCaGrantExpiriesActive 未回收有效期全量（原口径 Limit(1000)，无排序；扫描输入）
func (Repo) ListCaGrantExpiriesActive(db *gorm.DB) ([]model.CaGrantExpiry, error) {
	var list []model.CaGrantExpiry
	err := db.Where("revoked = ?", false).Limit(1000).Find(&list).Error
	return list, err
}

// FindCaGrantExpiryActive 按用户+角色取未回收有效期（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindCaGrantExpiryActive(db *gorm.DB, userName, roleName string) (*model.CaGrantExpiry, error) {
	var g model.CaGrantExpiry
	err := db.Where("user_name = ? AND role_name = ? AND revoked = ?", userName, roleName, false).First(&g).Error
	return &g, err
}

// UpdateCaGrantExpiryColumns 更新有效期指定列（登记覆盖/回收置位）
func (Repo) UpdateCaGrantExpiryColumns(db *gorm.DB, id uint, cols map[string]any) error {
	return db.Model(&model.CaGrantExpiry{}).Where("id = ?", id).Updates(cols).Error
}

// CreateCaGrantExpiry 落库有效期
func (Repo) CreateCaGrantExpiry(db *gorm.DB, in *model.CaGrantExpiry) error {
	return db.Create(in).Error
}

// ListCaGrantExpiries 有效期列表（用户过滤，id 倒序，上限 200）
func (Repo) ListCaGrantExpiries(db *gorm.DB, userName string) ([]model.CaGrantExpiry, error) {
	q := db.Model(&model.CaGrantExpiry{})
	if userName != "" {
		q = q.Where("user_name = ?", userName)
	}
	var list []model.CaGrantExpiry
	err := q.Order("id DESC").Limit(200).Find(&list).Error
	return list, err
}

// ---------- 到期提醒 ----------

// CountCaExpiryReminders 用户×角色的已发提醒数（扫描幂等判定）
func (Repo) CountCaExpiryReminders(db *gorm.DB, userName, roleName string) (int64, error) {
	var count int64
	err := db.Model(&model.CaExpiryReminder{}).
		Where("user_name = ? AND role_name = ?", userName, roleName).Count(&count).Error
	return count, err
}

// CreateCaExpiryReminder 落库到期提醒
func (Repo) CreateCaExpiryReminder(db *gorm.DB, in *model.CaExpiryReminder) error {
	return db.Create(in).Error
}

// ListCaExpiryReminders 提醒列表（id 倒序，上限 200）
func (Repo) ListCaExpiryReminders(db *gorm.DB) ([]model.CaExpiryReminder, error) {
	var list []model.CaExpiryReminder
	err := db.Order("id DESC").Limit(200).Find(&list).Error
	return list, err
}
