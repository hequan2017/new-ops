// Package repo crossauth 数据访问层：密钥轮换（只做查询与写库；密钥生成/加解密、周期
// 推算与幂等键决策留在 service）。方法首参 db 为当前会话（全局库或事务 tx），
// 由 service 决定传入哪一个。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
)

// FindKeyRotationByName 按密钥名取轮换记录（无记录返回 gorm.ErrRecordNotFound）
func (Repo) FindKeyRotationByName(db *gorm.DB, keyName string) (*model.CaKeyRotation, error) {
	var rec model.CaKeyRotation
	err := db.Where("key_name = ?", keyName).First(&rec).Error
	return &rec, err
}

// UpdateKeyRotationColumns 更新轮换记录指定列
func (Repo) UpdateKeyRotationColumns(db *gorm.DB, id uint, cols map[string]any) error {
	return db.Model(&model.CaKeyRotation{}).Where("id = ?", id).Updates(cols).Error
}

// CreateKeyRotation 落库轮换记录
func (Repo) CreateKeyRotation(db *gorm.DB, rec *model.CaKeyRotation) error {
	return db.Create(rec).Error
}

// FindActiveKeyRotation 取启用状态密钥（无记录或非启用返回 gorm.ErrRecordNotFound）
func (Repo) FindActiveKeyRotation(db *gorm.DB, keyName string) (*model.CaKeyRotation, error) {
	var rec model.CaKeyRotation
	err := db.Where("key_name = ? AND status = ?", keyName, "启用").First(&rec).Error
	return &rec, err
}

// KeyRotationList 轮换表全量（id 升序，固定上限 100）
func (Repo) KeyRotationList(db *gorm.DB) ([]model.CaKeyRotation, error) {
	var list []model.CaKeyRotation
	err := db.Order("id ASC").Limit(100).Find(&list).Error
	return list, err
}
