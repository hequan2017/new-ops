// Prompt 配套资产聚合数据访问：规则/术语/思维链资产 CRUD。
// 只做查询与写库；类型白名单校验与重名等业务规则留在 service。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// FindPromptAssetList 资产列表（kind 非空时按类型过滤；id 倒序；无数据返回空切片）
func (Repo) FindPromptAssetList(db *gorm.DB, kind string) ([]model.LlmopsPromptAsset, error) {
	db = db.Model(&model.LlmopsPromptAsset{})
	if kind != "" {
		db = db.Where("kind = ?", kind)
	}
	var list []model.LlmopsPromptAsset
	err := db.Order("id desc").Find(&list).Error
	return list, err
}

// FindPromptAssetById 按主键取资产（不存在返回 gorm.ErrRecordNotFound，out 不变）
func (Repo) FindPromptAssetById(db *gorm.DB, id uint, out *model.LlmopsPromptAsset) error {
	return db.First(out, id).Error
}

// CreatePromptAsset 落库资产
func (Repo) CreatePromptAsset(db *gorm.DB, a *model.LlmopsPromptAsset) error {
	return db.Create(a).Error
}

// UpdatePromptAssetColumns 更新资产指定列（cols 列白名单由 service 构造；主键取自传入行）
func (Repo) UpdatePromptAssetColumns(db *gorm.DB, a *model.LlmopsPromptAsset, cols map[string]any) error {
	return db.Model(a).Updates(cols).Error
}

// DeletePromptAsset 按主键删除资产（软删除；返回影响行数，0 表示不存在）
func (Repo) DeletePromptAsset(db *gorm.DB, id uint) (int64, error) {
	res := db.Delete(&model.LlmopsPromptAsset{}, id)
	return res.RowsAffected, res.Error
}
