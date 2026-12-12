// 智能体监控数据访问：调用日志窗口查询与异常会话聚合。

package repo

import (
	"time"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// AgentCallLogList 智能体窗口内调用日志全量（E09 统计与 E10 监控共用）
func (Repo) AgentCallLogList(db *gorm.DB, agentId uint, since time.Time) ([]model.LlmopsAgentCallLog, error) {
	var rows []model.LlmopsAgentCallLog
	err := db.Where("agent_id = ? AND created_at > ?", agentId, since).Find(&rows).Error
	return rows, err
}

// AbnormalSessionCount 窗口内存在失败调用的去重会话数
func (Repo) AbnormalSessionCount(db *gorm.DB, agentId uint, since time.Time) (int64, error) {
	var abnormal int64
	err := db.Model(&model.LlmopsAgentCallLog{}).
		Where("agent_id = ? AND created_at > ? AND ok = ?", agentId, since, false).
		Distinct("session_id").Count(&abnormal).Error
	return abnormal, err
}

// AgentAbnormalAggRow 异常会话失败聚合行
type AgentAbnormalAggRow struct {
	SessionId uint
	FailCount int64
	LastErr   string
}

// AgentAbnormalAggList 窗口内失败调用按会话聚合（失败次数倒序）
func (Repo) AgentAbnormalAggList(db *gorm.DB, agentId uint, since time.Time) ([]AgentAbnormalAggRow, error) {
	var aggs []AgentAbnormalAggRow
	err := db.Model(&model.LlmopsAgentCallLog{}).
		Select("session_id, COUNT(*) as fail_count, MAX(err_msg) as last_err").
		Where("agent_id = ? AND created_at > ? AND ok = ?", agentId, since, false).
		Group("session_id").Order("fail_count desc").Find(&aggs).Error
	return aggs, err
}
