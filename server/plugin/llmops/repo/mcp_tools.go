// MCP 工具数据访问：工具 CRUD、重名计数、启用工具装载。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// McpToolList MCP 工具全量列表（id 正序）
func (Repo) McpToolList(db *gorm.DB) ([]model.LlmopsMcpTool, error) {
	var list []model.LlmopsMcpTool
	err := db.Order("id").Find(&list).Error
	return list, err
}

// CountMcpToolByName 按名称计数 MCP 工具（重名检查；excludeId>0 时排除该 ID）
func (Repo) CountMcpToolByName(db *gorm.DB, name string, excludeId uint) (int64, error) {
	q := db.Model(&model.LlmopsMcpTool{}).Where("name = ?", name)
	if excludeId > 0 {
		q = q.Where("id <> ?", excludeId)
	}
	var count int64
	err := q.Count(&count).Error
	return count, err
}

// FindMcpTool 按主键取单个 MCP 工具
func (Repo) FindMcpTool(db *gorm.DB, id uint) (model.LlmopsMcpTool, error) {
	var t model.LlmopsMcpTool
	err := db.First(&t, id).Error
	return t, err
}

// UpdateMcpToolColumns 更新 MCP 工具指定列（以 t 主键定位）
func (Repo) UpdateMcpToolColumns(db *gorm.DB, t *model.LlmopsMcpTool, cols map[string]any) error {
	return db.Model(t).Updates(cols).Error
}

// CreateMcpTool 新建 MCP 工具
func (Repo) CreateMcpTool(db *gorm.DB, t *model.LlmopsMcpTool) error {
	return db.Create(t).Error
}

// DeleteMcpTool 按主键删除 MCP 工具（返回影响行数供 service 判不存在）
func (Repo) DeleteMcpTool(db *gorm.DB, id uint) (int64, error) {
	res := db.Delete(&model.LlmopsMcpTool{}, id)
	return res.RowsAffected, res.Error
}

// McpToolEnabledList 启用中的 MCP 工具全量（启动期适配器装载用）
func (Repo) McpToolEnabledList(db *gorm.DB) ([]model.LlmopsMcpTool, error) {
	var tools []model.LlmopsMcpTool
	err := db.Where("status = 'enabled'").Find(&tools).Error
	return tools, err
}
