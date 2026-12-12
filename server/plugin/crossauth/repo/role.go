package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
)

// FindCaRoleTemplateByName 按角色名取模板（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindCaRoleTemplateByName(db *gorm.DB, roleName string) (*model.CaRoleTemplate, error) {
	var t model.CaRoleTemplate
	err := db.Where("role_name = ?", roleName).First(&t).Error
	return &t, err
}

// UpdateCaRoleTemplateColumns 更新模板指定列（条件为主键，取自传入行）
func (Repo) UpdateCaRoleTemplateColumns(db *gorm.DB, t *model.CaRoleTemplate, cols map[string]any) error {
	return db.Model(t).Updates(cols).Error
}

// CreateCaRoleTemplate 落库模板
func (Repo) CreateCaRoleTemplate(db *gorm.DB, in *model.CaRoleTemplate) error {
	return db.Create(in).Error
}

// CaRoleTemplateList 模板列表（分类过滤，id 升序，上限 100）
func (Repo) CaRoleTemplateList(db *gorm.DB, category string) ([]model.CaRoleTemplate, error) {
	q := db.Model(&model.CaRoleTemplate{})
	if category != "" {
		q = q.Where("category = ?", category)
	}
	var list []model.CaRoleTemplate
	err := q.Order("id ASC").Limit(100).Find(&list).Error
	return list, err
}
