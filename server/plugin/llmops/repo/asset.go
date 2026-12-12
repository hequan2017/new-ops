package repo

import (
	"time"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// ---------- 数据资产查询 ----------

// DataAssetFilter 资产列表过滤条件（data_type/status/keyword/tags/category_id/时间范围，
// 均为 service 层白名单校验与解析后的值；零值表示不过滤）
type DataAssetFilter struct {
	DataType   string
	Status     string
	Keyword    string // 已转义并加 % 包裹的 LIKE 串
	Tags       string // 已转义并加 % 包裹的 LIKE 串
	CategoryId uint
	BeginAt    time.Time
	EndAt      time.Time
}

// DataAssetPage 数据资产列表分页（多路组合过滤；id 倒序；count 与 find 共用同一链，
// offset/limit 由 service 按 page/pageSize 归一后传入）
func (Repo) DataAssetPage(db *gorm.DB, f DataAssetFilter, offset, limit int) ([]model.LlmopsDataAsset, int64, error) {
	q := db.Model(&model.LlmopsDataAsset{})
	if f.DataType != "" {
		q = q.Where("data_type = ?", f.DataType)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.Keyword != "" {
		q = q.Where("name LIKE ? OR tags LIKE ?", f.Keyword, f.Keyword)
	}
	if f.Tags != "" {
		q = q.Where("tags LIKE ?", f.Tags)
	}
	if f.CategoryId > 0 {
		q = q.Where("category_id = ?", f.CategoryId)
	}
	if !f.BeginAt.IsZero() {
		q = q.Where("created_at >= ?", f.BeginAt)
	}
	if !f.EndAt.IsZero() {
		q = q.Where("created_at <= ?", f.EndAt)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.LlmopsDataAsset
	err := q.Order("id desc").Offset(offset).Limit(limit).Find(&list).Error
	return list, total, err
}

// DataAssetRecycleBinPage 回收站列表（软删除资产，deleted_at 倒序分页；count 与 find 共用同一链）
func (Repo) DataAssetRecycleBinPage(db *gorm.DB, offset, limit int) ([]model.LlmopsDataAsset, int64, error) {
	q := db.Unscoped().Model(&model.LlmopsDataAsset{}).Where("deleted_at IS NOT NULL")
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.LlmopsDataAsset
	err := q.Order("deleted_at desc").Offset(offset).Limit(limit).Find(&list).Error
	return list, total, err
}

// FindDataAssetByID 按主键取资产（含软删过滤；不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindDataAssetByID(db *gorm.DB, id uint) (*model.LlmopsDataAsset, error) {
	var asset model.LlmopsDataAsset
	err := db.First(&asset, id).Error
	if err != nil {
		return nil, err
	}
	return &asset, nil
}

// FindDeletedDataAssetByID 回收站取资产（仅已软删可见；不存在/未软删返回 gorm.ErrRecordNotFound）
func (Repo) FindDeletedDataAssetByID(db *gorm.DB, id uint) (*model.LlmopsDataAsset, error) {
	var asset model.LlmopsDataAsset
	err := db.Unscoped().Where("id = ? AND deleted_at IS NOT NULL", id).First(&asset).Error
	if err != nil {
		return nil, err
	}
	return &asset, nil
}

// ---------- 数据资产写入 ----------

// CreateDataAsset 落库资产
func (Repo) CreateDataAsset(db *gorm.DB, asset *model.LlmopsDataAsset) error {
	return db.Create(asset).Error
}

// UpdateDataAssetColumns 更新资产指定列（cols 列集合由 service 构造，按主键更新）
func (Repo) UpdateDataAssetColumns(db *gorm.DB, asset *model.LlmopsDataAsset, cols map[string]any) error {
	return db.Model(asset).Updates(cols).Error
}

// DeleteDataAsset 软删除已载入的资产行
func (Repo) DeleteDataAsset(db *gorm.DB, asset *model.LlmopsDataAsset) error {
	return db.Delete(asset).Error
}

// RestoreDataAsset 回收站恢复（清空 deleted_at，含标签/分类原样）
func (Repo) RestoreDataAsset(db *gorm.DB, asset *model.LlmopsDataAsset) error {
	return db.Unscoped().Model(asset).Update("deleted_at", nil).Error
}

// PurgeDataAsset 彻底清除（回收站硬删）
func (Repo) PurgeDataAsset(db *gorm.DB, asset *model.LlmopsDataAsset) error {
	return db.Unscoped().Delete(asset).Error
}

// DeleteQaPairByAssetId 级联删除资产关联的问答对明细（彻底清除时的附随清理）
func (Repo) DeleteQaPairByAssetId(db *gorm.DB, assetId uint) error {
	return db.Where("asset_id = ?", assetId).Delete(&model.LlmopsQaPair{}).Error
}
