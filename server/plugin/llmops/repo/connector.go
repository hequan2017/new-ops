package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// ---------- 连接器查询 ----------

// ConnectorList 连接器全量（id 升序）
func (Repo) ConnectorList(db *gorm.DB) ([]model.LlmopsConnector, error) {
	var list []model.LlmopsConnector
	err := db.Order("id").Find(&list).Error
	return list, err
}

// CountConnectorByName 名称重名计数（excludeId>0 时排除自身，更新态查重用）
func (Repo) CountConnectorByName(db *gorm.DB, name string, excludeId uint) (int64, error) {
	q := db.Model(&model.LlmopsConnector{}).Where("name = ?", name)
	if excludeId > 0 {
		q = q.Where("id <> ?", excludeId)
	}
	var n int64
	err := q.Count(&n).Error
	return n, err
}

// FindConnectorByID 按主键取连接器（不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindConnectorByID(db *gorm.DB, id uint) (*model.LlmopsConnector, error) {
	var c model.LlmopsConnector
	err := db.First(&c, id).Error
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// ---------- 连接器写入 ----------

// CreateConnector 落库连接器
func (Repo) CreateConnector(db *gorm.DB, c *model.LlmopsConnector) error {
	return db.Create(c).Error
}

// UpdateConnectorColumns 更新连接器指定列（cols 列集合由 service 构造，按主键更新）
func (Repo) UpdateConnectorColumns(db *gorm.DB, c *model.LlmopsConnector, cols map[string]any) error {
	return db.Model(c).Updates(cols).Error
}

// DeleteConnector 按主键删除连接器（模型含 DeletedAt，软删除）；返回影响行数供 service 判存在性
func (Repo) DeleteConnector(db *gorm.DB, id uint) (int64, error) {
	res := db.Delete(&model.LlmopsConnector{}, id)
	return res.RowsAffected, res.Error
}
