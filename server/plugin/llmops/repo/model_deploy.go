// 模型服务一键部署聚合数据访问：部署计划 CRUD。
// 只做查询与写库；部署校验、状态机与容器编排留在 service。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// FindModelDeployList 部署列表（id 升序；无数据返回空切片）
func (Repo) FindModelDeployList(db *gorm.DB) ([]model.LlmopsModelDeploy, error) {
	var list []model.LlmopsModelDeploy
	err := db.Order("id").Find(&list).Error
	return list, err
}

// CountModelDeployByName 统计同名部署数（excludeId>0 时排除自身，重名判断用）
func (Repo) CountModelDeployByName(db *gorm.DB, name string, excludeId uint) (int64, error) {
	var count int64
	q := db.Model(&model.LlmopsModelDeploy{}).Where("name = ?", name)
	if excludeId > 0 {
		q = q.Where("id <> ?", excludeId)
	}
	err := q.Count(&count).Error
	return count, err
}

// FindModelDeployById 按主键取部署（不存在返回 gorm.ErrRecordNotFound，out 不变）
func (Repo) FindModelDeployById(db *gorm.DB, id uint, out *model.LlmopsModelDeploy) error {
	return db.First(out, id).Error
}

// CreateModelDeploy 落库部署计划
func (Repo) CreateModelDeploy(db *gorm.DB, d *model.LlmopsModelDeploy) error {
	return db.Create(d).Error
}

// UpdateModelDeployColumns 更新部署指定列（cols 列白名单由 service 构造；主键取自传入行）
func (Repo) UpdateModelDeployColumns(db *gorm.DB, d *model.LlmopsModelDeploy, cols map[string]any) error {
	return db.Model(d).Updates(cols).Error
}

// DeleteModelDeploy 删除部署计划（传入已加载行，软删除）
func (Repo) DeleteModelDeploy(db *gorm.DB, d *model.LlmopsModelDeploy) error {
	return db.Delete(d).Error
}
