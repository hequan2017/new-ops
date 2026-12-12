// 智能体管理（六阶段生命周期）数据访问：CRUD、重名计数、版本快照。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// AgentList 智能体全量列表（id 倒序）
func (Repo) AgentList(db *gorm.DB) ([]model.LlmopsAgent, error) {
	var list []model.LlmopsAgent
	err := db.Order("id desc").Find(&list).Error
	return list, err
}

// CountAgentByName 按名称计数智能体（重名检查；excludeId>0 时排除该 ID 即更新场景）
func (Repo) CountAgentByName(db *gorm.DB, name string, excludeId uint) (int64, error) {
	q := db.Model(&model.LlmopsAgent{}).Where("name = ?", name)
	if excludeId > 0 {
		q = q.Where("id <> ?", excludeId)
	}
	var count int64
	err := q.Count(&count).Error
	return count, err
}

// FindAgent 按主键取单个智能体
func (Repo) FindAgent(db *gorm.DB, id uint) (model.LlmopsAgent, error) {
	var ag model.LlmopsAgent
	err := db.First(&ag, id).Error
	return ag, err
}

// UpdateAgentColumns 更新智能体指定列（cols 由 service 构造；以 ag 主键定位）
func (Repo) UpdateAgentColumns(db *gorm.DB, ag *model.LlmopsAgent, cols map[string]any) error {
	return db.Model(ag).Updates(cols).Error
}

// UpdateAgentStatus 更新智能体生命周期状态单列
func (Repo) UpdateAgentStatus(db *gorm.DB, ag *model.LlmopsAgent, status string) error {
	return db.Model(ag).Update("status", status).Error
}

// CreateAgent 新建智能体
func (Repo) CreateAgent(db *gorm.DB, ag *model.LlmopsAgent) error {
	return db.Create(ag).Error
}

// MaxAgentVersion 智能体已有发布版本最大号（无版本时 0）
func (Repo) MaxAgentVersion(db *gorm.DB, agentId uint) (int, error) {
	var maxVer int
	err := db.Model(&model.LlmopsAgentVersion{}).Where("agent_id = ?", agentId).
		Select("COALESCE(MAX(version),0)").Scan(&maxVer).Error
	return maxVer, err
}

// CreateAgentVersion 新建发布版本快照
func (Repo) CreateAgentVersion(db *gorm.DB, ver *model.LlmopsAgentVersion) error {
	return db.Create(ver).Error
}

// AgentVersionList 智能体版本列表（版本号倒序）
func (Repo) AgentVersionList(db *gorm.DB, agentId uint) ([]model.LlmopsAgentVersion, error) {
	var list []model.LlmopsAgentVersion
	err := db.Where("agent_id = ?", agentId).Order("version desc").Find(&list).Error
	return list, err
}

// FindAgentVersion 按智能体与版本号取版本快照
func (Repo) FindAgentVersion(db *gorm.DB, agentId uint, version int) (model.LlmopsAgentVersion, error) {
	var ver model.LlmopsAgentVersion
	err := db.Where("agent_id = ? AND version = ?", agentId, version).First(&ver).Error
	return ver, err
}

// DeleteAgent 按主键删除智能体（软删除；返回影响行数供 service 判不存在）
func (Repo) DeleteAgent(db *gorm.DB, id uint) (int64, error) {
	res := db.Delete(&model.LlmopsAgent{}, id)
	return res.RowsAffected, res.Error
}
