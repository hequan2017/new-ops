// 流水线定义聚合（Pipeline/Stage/Step）数据访问：只做查询与写库；
// 结构校验、Sort 归一、事务编排等业务规则留在 service。
// 方法首参 db 为当前会话（全局库或事务 tx），由 service 决定传入哪一个。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/pipeline/model"
)

// PipelineCountByName 统计同名流水线数（重名校验；无同名返回 0）
func (Repo) PipelineCountByName(db *gorm.DB, name string) (int64, error) {
	var count int64
	err := db.Model(&model.Pipeline{}).Where("name = ?", name).Count(&count).Error
	return count, err
}

// PipelineCountByNameExclude 统计同名且非自身的流水线数（更新时重名校验；无同名返回 0）
func (Repo) PipelineCountByNameExclude(db *gorm.DB, name string, id uint) (int64, error) {
	var count int64
	err := db.Model(&model.Pipeline{}).Where("name = ? AND id <> ?", name, id).Count(&count).Error
	return count, err
}

// CreatePipeline 落库流水线主行（Omit 防止 GVA 关联自动落库丢失 Sort 归一，阶段/步骤由调用方统一写入）
func (Repo) CreatePipeline(db *gorm.DB, p *model.Pipeline) error {
	return db.Omit("Stages").Create(p).Error
}

// FindPipeline 按主键取流水线（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindPipeline(db *gorm.DB, id uint) (*model.Pipeline, error) {
	var p model.Pipeline
	err := db.First(&p, id).Error
	return &p, err
}

// FindPipelineDetail 按主键取流水线并预载阶段与步骤（阶段/步骤按 sort 升序；
// 记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindPipelineDetail(db *gorm.DB, id uint) (*model.Pipeline, error) {
	var p model.Pipeline
	err := db.Preload("Stages", func(db *gorm.DB) *gorm.DB {
		return db.Order("sort ASC")
	}).Preload("Stages.Steps", func(db *gorm.DB) *gorm.DB {
		return db.Order("sort ASC")
	}).First(&p, id).Error
	return &p, err
}

// UpdatePipelineColumns 更新流水线指定列（条件为传入行的主键）
func (Repo) UpdatePipelineColumns(db *gorm.DB, p *model.Pipeline, cols map[string]any) error {
	return db.Model(p).Omit("Stages").Updates(cols).Error
}

// FindStagesByPipeline 取流水线的全部阶段（无阶段返回空切片且 err 为 nil）
func (Repo) FindStagesByPipeline(db *gorm.DB, pipelineID uint) ([]model.PipelineStage, error) {
	var stages []model.PipelineStage
	err := db.Where("pipeline_id = ?", pipelineID).Find(&stages).Error
	return stages, err
}

// DeleteStepsByStage 删除阶段的全部步骤（无匹配行时受影响 0 行、err 为 nil）
func (Repo) DeleteStepsByStage(db *gorm.DB, stageID uint) error {
	return db.Where("stage_id = ?", stageID).Delete(&model.PipelineStep{}).Error
}

// DeleteStagesByPipeline 删除流水线的全部阶段（无匹配行时受影响 0 行、err 为 nil）
func (Repo) DeleteStagesByPipeline(db *gorm.DB, pipelineID uint) error {
	return db.Where("pipeline_id = ?", pipelineID).Delete(&model.PipelineStage{}).Error
}

// CreateStage 落库单个阶段（回填自增 ID 到传入行）
func (Repo) CreateStage(db *gorm.DB, st *model.PipelineStage) error {
	return db.Create(st).Error
}

// CreateSteps 批量落库步骤（回填自增 ID 到传入切片）
func (Repo) CreateSteps(db *gorm.DB, steps *[]model.PipelineStep) error {
	return db.Create(steps).Error
}

// DeletePipeline 按主键删除流水线（软删除；记录不存在时受影响 0 行、err 为 nil）
func (Repo) DeletePipeline(db *gorm.DB, id uint) error {
	return db.Delete(&model.Pipeline{}, id).Error
}

// PipelineList 流水线列表（keyword 对名称/描述模糊过滤，预载嵌套定义，id 倒序上限 200；
// 无匹配返回空切片且 err 为 nil）
func (Repo) PipelineList(db *gorm.DB, keyword string) ([]*model.Pipeline, error) {
	q := db.Model(&model.Pipeline{})
	if keyword != "" {
		q = q.Where("name LIKE ? OR description LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
	}
	var list []*model.Pipeline
	err := q.Preload("Stages").Preload("Stages.Steps").Order("id DESC").Limit(200).Find(&list).Error
	return list, err
}
