// 智能体运营数据访问：调用流水落库。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// CreateAgentCallLog 新建智能体调用日志（chat/debugChat 双入口流水）
func (Repo) CreateAgentCallLog(db *gorm.DB, log *model.LlmopsAgentCallLog) error {
	return db.Create(log).Error
}
