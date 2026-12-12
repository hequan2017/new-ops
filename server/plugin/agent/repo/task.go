// Agent 任务聚合数据访问：留痕落库与分页查询。
// 只做查询与写库；任务状态流转（成功/失败/超时判定）与超时兜底留在 service。

package repo

import (
	"gorm.io/gorm"

	model "github.com/hequan2017/new-ops/server/plugin/agent/model"
)

// AgentTaskPage 任务留痕分页（assetId>0 过滤，id 倒序；空表返回空切片与 0）
func (Repo) AgentTaskPage(db *gorm.DB, page, pageSize int, assetID uint) ([]model.AgentTask, int64, error) {
	q := db.Model(&model.AgentTask{})
	if assetID > 0 {
		q = q.Where("asset_id = ?", assetID)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.AgentTask
	err := q.Order("id DESC").Limit(pageSize).Offset((page - 1) * pageSize).Find(&list).Error
	return list, total, err
}

// CreateAgentTask 任务留痕落库（best-effort 留痕，错误原样返回给调用方处置）
func (Repo) CreateAgentTask(db *gorm.DB, row *model.AgentTask) error {
	return db.Create(row).Error
}
