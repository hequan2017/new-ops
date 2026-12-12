package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/container/model"
)

// ---------- 应用模板（service/app_template.go） ----------

// AppTemplateList 应用模板全量（category,id 排序；无记录返回空切片）
func (Repo) AppTemplateList(db *gorm.DB) ([]model.DockerAppTemplate, error) {
	var list []model.DockerAppTemplate
	err := db.Order("category, id").Find(&list).Error
	return list, err
}

// FindAppTemplate 按主键取应用模板（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindAppTemplate(db *gorm.DB, id uint) (*model.DockerAppTemplate, error) {
	var tpl model.DockerAppTemplate
	err := db.First(&tpl, id).Error
	return &tpl, err
}

// CountAppTemplateByName 同名模板计数（创建前重名判断）
func (Repo) CountAppTemplateByName(db *gorm.DB, name string) (int64, error) {
	var count int64
	err := db.Model(&model.DockerAppTemplate{}).Where("name = ?", name).Count(&count).Error
	return count, err
}

// CreateAppTemplate 落库应用模板
func (Repo) CreateAppTemplate(db *gorm.DB, t *model.DockerAppTemplate) error {
	return db.Create(t).Error
}

// UpdateAppTemplateColumns 更新模板指定列（cols 由 service 构造；记录不存在影响 0 行）
func (Repo) UpdateAppTemplateColumns(db *gorm.DB, id uint, cols map[string]any) error {
	return db.Model(&model.DockerAppTemplate{}).Where("id = ?", id).Updates(cols).Error
}

// DeleteAppTemplate 按主键删除应用模板（模型含 DeletedAt，软删除；记录不存在影响 0 行）
func (Repo) DeleteAppTemplate(db *gorm.DB, id uint) error {
	return db.Delete(&model.DockerAppTemplate{}, id).Error
}

// ---------- 模板部署实例（service/app_template.go） ----------

// AppInstanceList 部署实例全量（id 倒序；无记录返回空切片）
func (Repo) AppInstanceList(db *gorm.DB) ([]model.DockerAppInstance, error) {
	var list []model.DockerAppInstance
	err := db.Order("id desc").Find(&list).Error
	return list, err
}

// FindAppInstanceByProjectName 按项目名取部署实例（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindAppInstanceByProjectName(db *gorm.DB, projectName string) (*model.DockerAppInstance, error) {
	var inst model.DockerAppInstance
	err := db.Where("project_name = ?", projectName).First(&inst).Error
	return &inst, err
}

// CreateAppInstance 落库部署实例
func (Repo) CreateAppInstance(db *gorm.DB, inst *model.DockerAppInstance) error {
	return db.Create(inst).Error
}

// UpdateAppInstanceColumns 回写部署实例指定列（cols 由 service 构造；按已载入行主键定位，
// 行不存在影响 0 行）
func (Repo) UpdateAppInstanceColumns(db *gorm.DB, inst *model.DockerAppInstance, cols map[string]any) error {
	return db.Model(inst).Updates(cols).Error
}
