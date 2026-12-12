// 训练任务聚合数据访问：任务分页、CRUD 与状态流转列更新。
// 只做查询与写库；类型白名单、状态机与超参校验留在 service。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// TrainJobPage 任务倒序分页（jobType/status 非空时分别过滤；page/pageSize 为调用方归一后的值；
// 同一链 Count 后 Find；count 或 find 失败原样返回错误）
func (Repo) TrainJobPage(db *gorm.DB, jobType, status string, page, pageSize int) ([]model.LlmopsTrainJob, int64, error) {
	db = db.Model(&model.LlmopsTrainJob{})
	if jobType != "" {
		db = db.Where("type = ?", jobType)
	}
	if status != "" {
		db = db.Where("status = ?", status)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.LlmopsTrainJob
	err := db.Order("id desc").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}

// CountTrainJobByName 统计同名任务数（excludeId>0 时排除自身，重名判断用）
func (Repo) CountTrainJobByName(db *gorm.DB, name string, excludeId uint) (int64, error) {
	var count int64
	q := db.Model(&model.LlmopsTrainJob{}).Where("name = ?", name)
	if excludeId > 0 {
		q = q.Where("id <> ?", excludeId)
	}
	err := q.Count(&count).Error
	return count, err
}

// FindTrainJobById 按主键取任务（不存在返回 gorm.ErrRecordNotFound，out 不变；
// 任务 CRUD/启停/渲染/RLHF 链路复用同一查询）
func (Repo) FindTrainJobById(db *gorm.DB, id uint, out *model.LlmopsTrainJob) error {
	return db.First(out, id).Error
}

// CreateTrainJob 落库训练任务
func (Repo) CreateTrainJob(db *gorm.DB, job *model.LlmopsTrainJob) error {
	return db.Create(job).Error
}

// UpdateTrainJobColumns 更新任务指定列（cols 列白名单由 service 构造；主键取自传入行）
func (Repo) UpdateTrainJobColumns(db *gorm.DB, job *model.LlmopsTrainJob, cols map[string]any) error {
	return db.Model(job).Updates(cols).Error
}

// UpdateTrainJobLogText 追写任务执行日志列（dry-run 渲染与启停共用；主键取自传入行）
func (Repo) UpdateTrainJobLogText(db *gorm.DB, job *model.LlmopsTrainJob, logText string) error {
	return db.Model(job).Update("log_text", logText).Error
}

// DeleteTrainJob 删除任务（传入已加载行，软删除）
func (Repo) DeleteTrainJob(db *gorm.DB, job *model.LlmopsTrainJob) error {
	return db.Delete(job).Error
}
