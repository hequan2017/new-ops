package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// ---------- 分类目录 ----------

// FindCategoryByID 按主键取分类（不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindCategoryByID(db *gorm.DB, id uint) (*model.LlmopsCategory, error) {
	var cat model.LlmopsCategory
	err := db.First(&cat, id).Error
	if err != nil {
		return nil, err
	}
	return &cat, nil
}

// CategoryList 分类全量（sort asc, id asc；树组装在 service）
func (Repo) CategoryList(db *gorm.DB) ([]model.LlmopsCategory, error) {
	var cats []model.LlmopsCategory
	err := db.Order("sort asc, id asc").Find(&cats).Error
	return cats, err
}

// CreateCategory 落库分类
func (Repo) CreateCategory(db *gorm.DB, cat *model.LlmopsCategory) error {
	return db.Create(cat).Error
}

// UpdateCategoryColumns 更新分类指定列（cols 列集合由 service 构造，按主键更新）
func (Repo) UpdateCategoryColumns(db *gorm.DB, cat *model.LlmopsCategory, cols map[string]any) error {
	return db.Model(cat).Updates(cols).Error
}

// CountCategoryChildren 子分类计数（parent_id 引用计数，删除前校验用）
func (Repo) CountCategoryChildren(db *gorm.DB, id uint) (int64, error) {
	var n int64
	err := db.Model(&model.LlmopsCategory{}).Where("parent_id = ?", id).Count(&n).Error
	return n, err
}

// CountDataAssetByCategory 挂该分类的资产计数（删除前校验用）
func (Repo) CountDataAssetByCategory(db *gorm.DB, categoryId uint) (int64, error) {
	var n int64
	err := db.Model(&model.LlmopsDataAsset{}).Where("category_id = ?", categoryId).Count(&n).Error
	return n, err
}

// DeleteCategory 按主键删除分类（模型含 DeletedAt，软删除）；返回影响行数供 service 判存在性
func (Repo) DeleteCategory(db *gorm.DB, id uint) (int64, error) {
	res := db.Delete(&model.LlmopsCategory{}, id)
	return res.RowsAffected, res.Error
}

// ---------- 资产生命周期事件流水 ----------

// CreateAssetEvent 写事件流水
func (Repo) CreateAssetEvent(db *gorm.DB, ev *model.LlmopsAssetEvent) error {
	return db.Create(ev).Error
}

// AssetEventPage 资产事件流水分页（asset_id 过滤，id 倒序；count 与 find 共用同一链，
// offset/limit 由 service 按 page/pageSize 归一后传入）
func (Repo) AssetEventPage(db *gorm.DB, assetId uint, offset, limit int) ([]model.LlmopsAssetEvent, int64, error) {
	q := db.Model(&model.LlmopsAssetEvent{}).Where("asset_id = ?", assetId)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.LlmopsAssetEvent
	err := q.Order("id desc").Offset(offset).Limit(limit).Find(&list).Error
	return list, total, err
}
