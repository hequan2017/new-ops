// Package repo crossauth 数据访问层——MFA 管理（需求 3.7-3）：
// 只做查询与写库；业务规则（方式白名单、TOTP 校验、加解密、登记幂等覆盖决策）留在 service。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
)

// ---------- MFA 配置 ----------

// FindCaMfaConfigByUser 按用户取 MFA 配置（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindCaMfaConfigByUser(db *gorm.DB, userName string) (*model.CaMfaConfig, error) {
	var cfg model.CaMfaConfig
	err := db.Where("user_name = ?", userName).First(&cfg).Error
	return &cfg, err
}

// UpdateCaMfaConfigColumns 更新 MFA 配置指定列
func (Repo) UpdateCaMfaConfigColumns(db *gorm.DB, id uint, cols map[string]any) error {
	return db.Model(&model.CaMfaConfig{}).Where("id = ?", id).Updates(cols).Error
}

// CreateCaMfaConfig 落库 MFA 配置
func (Repo) CreateCaMfaConfig(db *gorm.DB, cfg *model.CaMfaConfig) error {
	return db.Create(cfg).Error
}

// ListCaMfaConfigs 配置全量（id 升序，上限 200）
func (Repo) ListCaMfaConfigs(db *gorm.DB) ([]model.CaMfaConfig, error) {
	var list []model.CaMfaConfig
	err := db.Order("id ASC").Limit(200).Find(&list).Error
	return list, err
}

// ---------- MFA 强制策略 ----------

// FindCaMfaPolicyByRole 按角色名取策略（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindCaMfaPolicyByRole(db *gorm.DB, roleName string) (*model.CaMfaPolicy, error) {
	var p model.CaMfaPolicy
	err := db.Where("role_name = ?", roleName).First(&p).Error
	return &p, err
}

// UpdateCaMfaPolicyColumns 更新策略指定列
func (Repo) UpdateCaMfaPolicyColumns(db *gorm.DB, id uint, cols map[string]any) error {
	return db.Model(&model.CaMfaPolicy{}).Where("id = ?", id).Updates(cols).Error
}

// CreateCaMfaPolicy 落库策略
func (Repo) CreateCaMfaPolicy(db *gorm.DB, p *model.CaMfaPolicy) error {
	return db.Create(p).Error
}

// ListCaMfaPolicies 策略全量（id 升序，上限 100）
func (Repo) ListCaMfaPolicies(db *gorm.DB) ([]model.CaMfaPolicy, error) {
	var list []model.CaMfaPolicy
	err := db.Order("id ASC").Limit(100).Find(&list).Error
	return list, err
}
