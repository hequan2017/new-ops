package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/container/model"
)

// ---------- Compose 编排项目（service/compose.go） ----------

// FindComposeProject 按主键取 compose 项目（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindComposeProject(db *gorm.DB, id uint) (*model.DockerComposeProject, error) {
	var p model.DockerComposeProject
	err := db.First(&p, id).Error
	return &p, err
}

// FindComposeProjectByName 按项目名取 compose 项目（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindComposeProjectByName(db *gorm.DB, name string) (*model.DockerComposeProject, error) {
	var p model.DockerComposeProject
	err := db.Where("name = ?", name).First(&p).Error
	return &p, err
}

// CountComposeProjectByName 同名 compose 项目计数（创建前重名判断）
func (Repo) CountComposeProjectByName(db *gorm.DB, name string) (int64, error) {
	var count int64
	err := db.Model(&model.DockerComposeProject{}).Where("name = ?", name).Count(&count).Error
	return count, err
}

// CreateComposeProject 落库 compose 项目
func (Repo) CreateComposeProject(db *gorm.DB, p *model.DockerComposeProject) error {
	return db.Create(p).Error
}

// UpdateComposeProjectColumns 回写 compose 项目指定列（cols 由 service 构造；按已载入行主键定位，
// 行不存在影响 0 行）
func (Repo) UpdateComposeProjectColumns(db *gorm.DB, p *model.DockerComposeProject, cols map[string]any) error {
	return db.Model(p).Updates(cols).Error
}

// UpdateComposeProjectContent 按主键更新 compose 内容（记录不存在影响 0 行）
func (Repo) UpdateComposeProjectContent(db *gorm.DB, projectID uint, content string) error {
	return db.Model(&model.DockerComposeProject{}).Where("id = ?", projectID).Update("content", content).Error
}

// DeleteComposeProject 按主键删除 compose 项目登记（模型含 DeletedAt，软删除；记录不存在影响 0 行）
func (Repo) DeleteComposeProject(db *gorm.DB, id uint) error {
	return db.Delete(&model.DockerComposeProject{}, id).Error
}

// ComposeProjectList 项目列表（keyword 模糊名称/备注；id 倒序；无记录返回空切片）
func (Repo) ComposeProjectList(db *gorm.DB, keyword string) ([]model.DockerComposeProject, error) {
	q := db.Model(&model.DockerComposeProject{})
	if keyword != "" {
		kw := "%" + keyword + "%"
		q = q.Where("name LIKE ? OR notes LIKE ?", kw, kw)
	}
	var list []model.DockerComposeProject
	err := q.Order("id DESC").Find(&list).Error
	return list, err
}
