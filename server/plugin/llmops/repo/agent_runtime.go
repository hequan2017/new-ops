// 智能体运行时数据访问：会话与消息读写。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// FindAgentSession 按主键取单个会话
func (Repo) FindAgentSession(db *gorm.DB, sessionId uint) (model.LlmopsAgentSession, error) {
	var sess model.LlmopsAgentSession
	err := db.First(&sess, sessionId).Error
	return sess, err
}

// CreateAgentSession 新建会话
func (Repo) CreateAgentSession(db *gorm.DB, sess *model.LlmopsAgentSession) error {
	return db.Create(sess).Error
}

// AgentMessageList 会话消息（id 倒序取近 limit 条；正序重排在 service）
func (Repo) AgentMessageList(db *gorm.DB, sessionId uint, limit int) ([]model.LlmopsAgentMessage, error) {
	var list []model.LlmopsAgentMessage
	err := db.Where("session_id = ?", sessionId).Order("id desc").Limit(limit).Find(&list).Error
	return list, err
}

// CreateAgentMessage 新建会话消息（chat/debugChat 消息双写共用）
func (Repo) CreateAgentMessage(db *gorm.DB, msg *model.LlmopsAgentMessage) error {
	return db.Create(msg).Error
}
