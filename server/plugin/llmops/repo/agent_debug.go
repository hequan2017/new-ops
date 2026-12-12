// 智能体调测数据访问：调试会话分页列表。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// AgentSessionPage 智能体会话分页（userKey 非空时加过滤；同一链上先 Count 再 Order/Offset/Limit Find）
func (Repo) AgentSessionPage(db *gorm.DB, agentId uint, userKey string, page, pageSize int) ([]model.LlmopsAgentSession, int64, error) {
	q := db.Model(&model.LlmopsAgentSession{}).Where("agent_id = ?", agentId)
	if userKey != "" {
		q = q.Where("user_key = ?", userKey)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.LlmopsAgentSession
	err := q.Order("id desc").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}
