// 模型注册聚合数据访问：模型注册表 CRUD 与 DefaultFor 互斥清位。
// 只做查询与写库；能力标签校验、密钥加解密与 DefaultFor 互斥规则留在 service。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// FindModelList 模型注册列表（id 升序；无数据返回空切片）
func (Repo) FindModelList(db *gorm.DB) ([]model.LlmopsModel, error) {
	var list []model.LlmopsModel
	err := db.Order("id").Find(&list).Error
	return list, err
}

// CountModelByName 统计同名模型数（excludeId>0 时排除自身，重名判断用）
func (Repo) CountModelByName(db *gorm.DB, name string, excludeId uint) (int64, error) {
	var count int64
	q := db.Model(&model.LlmopsModel{}).Where("name = ?", name)
	if excludeId > 0 {
		q = q.Where("id <> ?", excludeId)
	}
	err := q.Count(&count).Error
	return count, err
}

// FindModelById 按主键取模型（不存在返回 gorm.ErrRecordNotFound，out 不变）
func (Repo) FindModelById(db *gorm.DB, id uint, out *model.LlmopsModel) error {
	return db.First(out, id).Error
}

// FindModelByName 按注册名取模型（不存在返回 gorm.ErrRecordNotFound，out 不变）
func (Repo) FindModelByName(db *gorm.DB, name string, out *model.LlmopsModel) error {
	return db.Where("name = ?", name).First(out).Error
}

// CreateModel 落库模型注册
func (Repo) CreateModel(db *gorm.DB, m *model.LlmopsModel) error {
	return db.Create(m).Error
}

// UpdateModelColumns 更新模型指定列（cols 列白名单由 service 构造；主键取自传入行）
func (Repo) UpdateModelColumns(db *gorm.DB, m *model.LlmopsModel, cols map[string]any) error {
	return db.Model(m).Updates(cols).Error
}

// ClearModelDefaultForExcept DefaultFor 互斥清位：同能力其它模型的 default_for 置空串
func (Repo) ClearModelDefaultForExcept(db *gorm.DB, capability, name string) error {
	return db.Model(&model.LlmopsModel{}).
		Where("default_for = ? AND name <> ?", capability, name).Update("default_for", "").Error
}

// DeleteModel 按主键删除模型注册（软删除；返回影响行数，0 表示不存在）
func (Repo) DeleteModel(db *gorm.DB, id uint) (int64, error) {
	res := db.Delete(&model.LlmopsModel{}, id)
	return res.RowsAffected, res.Error
}
