package repo

import (
	"time"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/container/model"
)

// ---------- 接入点（service/docker_endpoint.go；compose 与应用模板共用） ----------

// FindEndpoint 按主键取接入点（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindEndpoint(db *gorm.DB, id uint) (*model.DockerEndpoint, error) {
	var ep model.DockerEndpoint
	err := db.First(&ep, id).Error
	return &ep, err
}

// EndpointList 全部接入点（无记录返回空切片且 err 为 nil）
func (Repo) EndpointList(db *gorm.DB) ([]model.DockerEndpoint, error) {
	var list []model.DockerEndpoint
	err := db.Find(&list).Error
	return list, err
}

// CreateEndpoint 落库接入点
func (Repo) CreateEndpoint(db *gorm.DB, ep *model.DockerEndpoint) error {
	return db.Create(ep).Error
}

// UpdateEndpointColumns 更新接入点指定列（cols 列集由 service 构造：巡检回写与编辑更新共用；
// 接入点不存在影响 0 行）
func (Repo) UpdateEndpointColumns(db *gorm.DB, id uint, cols map[string]any) error {
	return db.Model(&model.DockerEndpoint{}).Where("id = ?", id).Updates(cols).Error
}

// UpdateEndpointLastEventAt 推进接入点事件拉取水位（事件拉取正常收尾后回写）
func (Repo) UpdateEndpointLastEventAt(db *gorm.DB, id uint, until time.Time) error {
	return db.Model(&model.DockerEndpoint{}).Where("id = ?", id).Update("last_event_at", until).Error
}

// DeleteEndpoint 按主键删除接入点（模型含 DeletedAt，软删除；不存在影响 0 行）
func (Repo) DeleteEndpoint(db *gorm.DB, id uint) error {
	return db.Delete(&model.DockerEndpoint{}, id).Error
}

// CountEndpointByName 同名接入点计数（创建前重名拦截；无同名返回 0）
func (Repo) CountEndpointByName(db *gorm.DB, name string) (int64, error) {
	var count int64
	err := db.Model(&model.DockerEndpoint{}).Where("name = ?", name).Count(&count).Error
	return count, err
}

// CountEndpointByNameExclude 同名接入点计数（更新前重名拦截，excludeID 为自身主键；无同名返回 0）
func (Repo) CountEndpointByNameExclude(db *gorm.DB, name string, excludeID uint) (int64, error) {
	var count int64
	err := db.Model(&model.DockerEndpoint{}).Where("name = ? AND id <> ?", name, excludeID).Count(&count).Error
	return count, err
}

// EndpointFilterList 接入点列表（keyword 模糊匹配 name/addr/notes，status 精确过滤，
// 空串不过滤；id 倒序；无数据返回空切片）
func (Repo) EndpointFilterList(db *gorm.DB, keyword, status string) ([]*model.DockerEndpoint, error) {
	q := db.Model(&model.DockerEndpoint{})
	if keyword != "" {
		kw := "%" + keyword + "%"
		q = q.Where("name LIKE ? OR addr LIKE ? OR notes LIKE ?", kw, kw, kw)
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var list []*model.DockerEndpoint
	err := q.Order("id DESC").Find(&list).Error
	return list, err
}
