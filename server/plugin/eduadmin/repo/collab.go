package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// ---------- 跨校协同（service/collab.go） ----------

// ListEduJointBudgets 年度联合预算（按年过滤；无数据返回空切片）
func (Repo) ListEduJointBudgets(db *gorm.DB, year int) ([]model.EduJointBudget, error) {
	var list []model.EduJointBudget
	err := db.Where("year = ?", year).Find(&list).Error
	return list, err
}

// FindEduShareResourceByID 按主键取共享资源（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindEduShareResourceByID(db *gorm.DB, id uint) (*model.EduShareResource, error) {
	var res model.EduShareResource
	err := db.First(&res, id).Error
	return &res, err
}

// UpdateEduShareResourceColumns 更新共享资源指定列（条件为主键，取自传入行）
func (Repo) UpdateEduShareResourceColumns(db *gorm.DB, res *model.EduShareResource, cols map[string]any) error {
	return db.Model(res).Updates(cols).Error
}

// CreateEduShareResource 落库共享资源
func (Repo) CreateEduShareResource(db *gorm.DB, in *model.EduShareResource) error {
	return db.Create(in).Error
}

// ListEduShareResources 共享资源列表（类别过滤可空，id 升序，上限 200；空表返回空切片）
func (Repo) ListEduShareResources(db *gorm.DB, category string) ([]model.EduShareResource, error) {
	q := db.Model(&model.EduShareResource{})
	if category != "" {
		q = q.Where("category = ?", category)
	}
	var list []model.EduShareResource
	err := q.Order("id ASC").Limit(200).Find(&list).Error
	return list, err
}

// ListEduBestPractices 培训材料/最佳实践列表（类别过滤可空，id 升序，上限 200；空表返回空切片）
func (Repo) ListEduBestPractices(db *gorm.DB, category string) ([]model.EduBestPractice, error) {
	q := db.Model(&model.EduBestPractice{})
	if category != "" {
		q = q.Where("category = ?", category)
	}
	var list []model.EduBestPractice
	err := q.Order("id ASC").Limit(200).Find(&list).Error
	return list, err
}
