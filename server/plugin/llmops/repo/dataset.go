package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// ---------- 数据集查询 ----------

// DatasetList 数据集列表（purpose 非空时过滤；id 倒序）
func (Repo) DatasetList(db *gorm.DB, purpose string) ([]model.LlmopsDataset, error) {
	q := db.Model(&model.LlmopsDataset{})
	if purpose != "" {
		q = q.Where("purpose = ?", purpose)
	}
	var list []model.LlmopsDataset
	err := q.Order("id desc").Find(&list).Error
	return list, err
}

// CountDatasetByName 名称重名计数（excludeId>0 时排除自身，更新态查重用）
func (Repo) CountDatasetByName(db *gorm.DB, name string, excludeId uint) (int64, error) {
	q := db.Model(&model.LlmopsDataset{}).Where("name = ?", name)
	if excludeId > 0 {
		q = q.Where("id <> ?", excludeId)
	}
	var n int64
	err := q.Count(&n).Error
	return n, err
}

// FindDatasetByID 按主键取数据集（不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindDatasetByID(db *gorm.DB, id uint) (*model.LlmopsDataset, error) {
	var d model.LlmopsDataset
	err := db.First(&d, id).Error
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// ---------- 数据集写入 ----------

// CreateDataset 落库数据集
func (Repo) CreateDataset(db *gorm.DB, d *model.LlmopsDataset) error {
	return db.Create(d).Error
}

// UpdateDatasetColumns 更新数据集指定列（cols 列集合由 service 构造，按主键更新；
// 导入重写内容/样本数与保存白名单列共用）
func (Repo) UpdateDatasetColumns(db *gorm.DB, d *model.LlmopsDataset, cols map[string]any) error {
	return db.Model(d).Updates(cols).Error
}

// DeleteDataset 按主键删除数据集（模型含 DeletedAt，软删除）；返回影响行数供 service 判存在性
func (Repo) DeleteDataset(db *gorm.DB, id uint) (int64, error) {
	res := db.Delete(&model.LlmopsDataset{}, id)
	return res.RowsAffected, res.Error
}
