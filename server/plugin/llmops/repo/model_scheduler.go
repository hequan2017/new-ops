// 多模型调度聚合数据访问：候选模型查询与调度统计用的调用日志窗口。
// 只做查询与写库；能力精确校验、DefaultFor 优先与时延择优留在 service。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// FindModelEnabledByCapability 启用中且能力 LIKE 命中的候选模型（id 升序；LIKE 收敛后的精确校验在 service）
func (Repo) FindModelEnabledByCapability(db *gorm.DB, capability string) ([]model.LlmopsModel, error) {
	var candidates []model.LlmopsModel
	err := db.Where("status = 'enabled'").
		Where("capability LIKE ?", "%"+capability+"%").
		Order("id").Find(&candidates).Error
	return candidates, err
}

// FindModelCallLogOkList 调用日志成功记录（指定模型集合，id 倒序全量；窗口截取在 service 内存完成，兼容无窗口函数的 MySQL 版本）
func (Repo) FindModelCallLogOkList(db *gorm.DB, modelIds []uint) ([]model.LlmopsModelCallLog, error) {
	var logs []model.LlmopsModelCallLog
	err := db.
		Where("model_id IN ? AND ok = ?", modelIds, true).
		Order("id desc").
		Find(&logs).Error
	return logs, err
}
