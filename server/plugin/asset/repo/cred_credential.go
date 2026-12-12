// Package repo asset：凭据保险库数据访问（对应 service/cred_credential.go）。
// 只做查询与写库，原样返回 gorm 的错误；校验、加密、引用计数判定等业务规则留在 service。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/asset/model"
)

// CreateCredCredential 落库新凭据
func (Repo) CreateCredCredential(db *gorm.DB, c *model.CredCredential) error {
	return db.Create(c).Error
}

// UpdateCredCredentialColumns 按主键更新凭据指定列（记录不存在时更新 0 行、无错误）
func (Repo) UpdateCredCredentialColumns(db *gorm.DB, id uint, cols map[string]any) error {
	return db.Model(&model.CredCredential{}).Where("id = ?", id).Updates(cols).Error
}

// FindCredCredentialByID 按主键取单条凭据（不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindCredCredentialByID(db *gorm.DB, id uint) (*model.CredCredential, error) {
	var cred model.CredCredential
	err := db.First(&cred, id).Error
	return &cred, err
}

// DeleteCredCredential 按传入行的主键删除凭据（记录不存在时删除 0 行、无错误）
func (Repo) DeleteCredCredential(db *gorm.DB, cred *model.CredCredential) error {
	return db.Delete(cred).Error
}

// CredCredentialList 凭据列表（keyword 非空时模糊匹配名称/用户名/备注，id 倒序；无匹配返回空切片、无错误）
func (Repo) CredCredentialList(db *gorm.DB, keyword string) ([]*model.CredCredential, error) {
	q := db.Model(&model.CredCredential{})
	if keyword != "" {
		kw := "%" + keyword + "%"
		q = q.Where("name LIKE ? OR username LIKE ? OR remark LIKE ?", kw, kw, kw)
	}
	var list []*model.CredCredential
	err := q.Order("id DESC").Find(&list).Error
	return list, err
}

// IncrCredRefCount 凭据引用计数 +1（行不存在时更新 0 行、无错误）
func (Repo) IncrCredRefCount(db *gorm.DB, id uint) error {
	return db.Model(&model.CredCredential{}).Where("id = ?", id).
		UpdateColumn("ref_count", gorm.Expr("ref_count + 1")).Error
}

// DecrCredRefCount 凭据引用计数 -1（仅 ref_count > 0 的行；行不存在或计数为 0 时更新 0 行、无错误）
func (Repo) DecrCredRefCount(db *gorm.DB, id uint) error {
	return db.Model(&model.CredCredential{}).Where("id = ? AND ref_count > 0", id).
		UpdateColumn("ref_count", gorm.Expr("ref_count - 1")).Error
}
