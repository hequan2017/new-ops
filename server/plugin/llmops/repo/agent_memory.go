// 智能体长期记忆数据访问：记忆条目增删查。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// CreateAgentMemory 新建记忆条目
func (Repo) CreateAgentMemory(db *gorm.DB, m *model.LlmopsAgentMemory) error {
	return db.Create(m).Error
}

// AgentMemoryList 记忆列表（用户专属 + 全局记忆；id 倒序限条）
func (Repo) AgentMemoryList(db *gorm.DB, agentId uint, userKey string, limit int) ([]model.LlmopsAgentMemory, error) {
	var list []model.LlmopsAgentMemory
	err := db.Where("agent_id = ?", agentId).
		Where("user_key = ? OR user_key = ''", userKey). // 用户专属 + 全局记忆
		Order("id desc").Limit(limit).Find(&list).Error
	return list, err
}

// DeleteAgentMemory 按主键删除记忆（返回影响行数供 service 判不存在）
func (Repo) DeleteAgentMemory(db *gorm.DB, id uint) (int64, error) {
	res := db.Delete(&model.LlmopsAgentMemory{}, id)
	return res.RowsAffected, res.Error
}
