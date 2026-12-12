// 模型在线测试台聚合数据访问：调用日志留痕与倒序分页。
// 只做查询与写库；协议校验、分页归一与结果拼装留在 service。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// CreateModelCallLog 落库模型调用日志
func (Repo) CreateModelCallLog(db *gorm.DB, log *model.LlmopsModelCallLog) error {
	return db.Create(log).Error
}

// ModelCallLogPage 调用日志倒序分页（modelId>0 按模型过滤，ok 非 nil 按成败过滤；
// page/pageSize 为调用方归一后的值；同一链 Count 后 Find；count 或 find 失败原样返回错误）
func (Repo) ModelCallLogPage(db *gorm.DB, modelId uint, ok *bool, page, pageSize int) ([]model.LlmopsModelCallLog, int64, error) {
	db = db.Model(&model.LlmopsModelCallLog{})
	if modelId > 0 {
		db = db.Where("model_id = ?", modelId)
	}
	if ok != nil {
		db = db.Where("ok = ?", *ok)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.LlmopsModelCallLog
	err := db.Order("id desc").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}
