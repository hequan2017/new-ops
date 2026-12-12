package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// ---------- 数据源查询 ----------

// CountDataSourceByName 名称重名计数（excludeId>0 时排除自身，更新态查重用）
func (Repo) CountDataSourceByName(db *gorm.DB, name string, excludeId uint) (int64, error) {
	q := db.Model(&model.LlmopsDataSource{}).Where("name = ?", name)
	if excludeId > 0 {
		q = q.Where("id <> ?", excludeId)
	}
	var n int64
	err := q.Count(&n).Error
	return n, err
}

// FindDataSourceByID 按主键取数据源（不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindDataSourceByID(db *gorm.DB, id uint) (*model.LlmopsDataSource, error) {
	var ds model.LlmopsDataSource
	err := db.First(&ds, id).Error
	if err != nil {
		return nil, err
	}
	return &ds, nil
}

// DataSourceList 数据源全量（id 升序）
func (Repo) DataSourceList(db *gorm.DB) ([]model.LlmopsDataSource, error) {
	var list []model.LlmopsDataSource
	err := db.Order("id").Find(&list).Error
	return list, err
}

// ---------- 数据源写入 ----------

// CreateDataSource 落库数据源
func (Repo) CreateDataSource(db *gorm.DB, ds *model.LlmopsDataSource) error {
	return db.Create(ds).Error
}

// UpdateDataSourceColumns 更新数据源指定列（cols 列集合由 service 构造，按主键更新）
func (Repo) UpdateDataSourceColumns(db *gorm.DB, ds *model.LlmopsDataSource, cols map[string]any) error {
	return db.Model(ds).Updates(cols).Error
}

// DeleteDataSource 按主键删除数据源（模型含 DeletedAt，软删除）；返回影响行数供 service 判存在性
func (Repo) DeleteDataSource(db *gorm.DB, id uint) (int64, error) {
	res := db.Delete(&model.LlmopsDataSource{}, id)
	return res.RowsAffected, res.Error
}
