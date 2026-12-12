// Package repo oplib 数据访问层：只做查询与写库；业务规则（算子分类/实现类型白名单/
// schema 校验/解释器守卫/结果缓存/拓扑编排）留在 service。方法首参 db 为当前会话，
// 由 service 决定传入哪一个。
//
// 分页口径冻结：执行留痕为 page 下限 1、pageSize 钳位 [1,100] 缺省 20——service 归一后
// 与 data.Page（page>0 精确分页）语义等价，故直接走 data.Page。
package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/oplib/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/data"
)

// Repo oplib 数据访问（无状态，可零值使用）
type Repo struct{}

// ---------- 算子 ----------

// OperatorList 算子列表（category/implType 精确过滤，空串不过滤；按分类、id 升序）
func (Repo) OperatorList(db *gorm.DB, category, implType string) ([]model.OplibOperator, error) {
	var list []model.OplibOperator
	q := db.Model(&model.OplibOperator{})
	if category != "" {
		q = q.Where("category = ?", category)
	}
	if implType != "" {
		q = q.Where("impl_type = ?", implType)
	}
	err := q.Order("category, id").Find(&list).Error
	return list, err
}

// OperatorCountByNameExcept 重名校验：同名算子数，excludeID>0 时排除自身（更新口径）
func (Repo) OperatorCountByNameExcept(db *gorm.DB, name string, excludeID uint) (int64, error) {
	var count int64
	q := db.Model(&model.OplibOperator{}).Where("name = ?", name)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	err := q.Count(&count).Error
	return count, err
}

// FindOperator 取算子（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindOperator(db *gorm.DB, id uint) (*model.OplibOperator, error) {
	var op model.OplibOperator
	err := db.First(&op, id).Error
	return &op, err
}

// FindOperatorByName 按算子名取（管道节点执行器用；记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindOperatorByName(db *gorm.DB, name string) (*model.OplibOperator, error) {
	var op model.OplibOperator
	err := db.Where("name = ?", name).First(&op).Error
	return &op, err
}

// CreateOperator 落库算子
func (Repo) CreateOperator(db *gorm.DB, op *model.OplibOperator) error {
	return db.Create(op).Error
}

// UpdateOperatorColumns 更新算子指定列
func (Repo) UpdateOperatorColumns(db *gorm.DB, id uint, cols map[string]any) error {
	return db.Model(&model.OplibOperator{}).Where("id = ?", id).Updates(cols).Error
}

// DeleteOperator 软删除算子，返回受影响行数（0=不存在）
func (Repo) DeleteOperator(db *gorm.DB, id uint) (int64, error) {
	res := db.Delete(&model.OplibOperator{}, id)
	return res.RowsAffected, res.Error
}

// ---------- 执行留痕 ----------

// CreateRunLog 落库执行留痕
func (Repo) CreateRunLog(db *gorm.DB, log *model.OplibRunLog) error {
	return db.Create(log).Error
}

// RunLogList 执行留痕分页（operatorId>0 过滤；id 倒序；page/pageSize 已由 service 归一）
func (Repo) RunLogList(db *gorm.DB, operatorID uint, page, pageSize int) ([]model.OplibRunLog, int64, error) {
	q := db.Model(&model.OplibRunLog{})
	if operatorID > 0 {
		q = q.Where("operator_id = ?", operatorID)
	}
	q = q.Order("id desc")
	var list []model.OplibRunLog
	total, err := data.Page(q, page, pageSize, &list)
	return list, total, err
}

// ---------- 管道 ----------

// PipelineList 管道全量（id 升序）
func (Repo) PipelineList(db *gorm.DB) ([]model.OplibPipeline, error) {
	var list []model.OplibPipeline
	err := db.Order("id").Find(&list).Error
	return list, err
}

// PipelineCountByNameExcept 重名校验：同名管道数，excludeID>0 时排除自身（更新口径）
func (Repo) PipelineCountByNameExcept(db *gorm.DB, name string, excludeID uint) (int64, error) {
	var count int64
	q := db.Model(&model.OplibPipeline{}).Where("name = ?", name)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	err := q.Count(&count).Error
	return count, err
}

// FindPipeline 取管道（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindPipeline(db *gorm.DB, id uint) (*model.OplibPipeline, error) {
	var p model.OplibPipeline
	err := db.First(&p, id).Error
	return &p, err
}

// CreatePipeline 落库管道
func (Repo) CreatePipeline(db *gorm.DB, p *model.OplibPipeline) error {
	return db.Create(p).Error
}

// UpdatePipelineColumns 更新管道指定列
func (Repo) UpdatePipelineColumns(db *gorm.DB, id uint, cols map[string]any) error {
	return db.Model(&model.OplibPipeline{}).Where("id = ?", id).Updates(cols).Error
}

// DeletePipeline 软删除管道，返回受影响行数（0=不存在）
func (Repo) DeletePipeline(db *gorm.DB, id uint) (int64, error) {
	res := db.Delete(&model.OplibPipeline{}, id)
	return res.RowsAffected, res.Error
}
