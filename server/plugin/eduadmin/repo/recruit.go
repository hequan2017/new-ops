package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// ---------- 智能招聘（recruit） ----------

// FindEduPosition 按主键取岗位（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindEduPosition(db *gorm.DB, id uint) (*model.EduPosition, error) {
	var position model.EduPosition
	err := db.First(&position, id).Error
	return &position, err
}

// FindEduResume 按主键取简历（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindEduResume(db *gorm.DB, id uint) (*model.EduResume, error) {
	var exist model.EduResume
	err := db.First(&exist, id).Error
	return &exist, err
}

// UpdateEduResumeColumns 更新简历指定列（条件为主键，取自传入行）
func (Repo) UpdateEduResumeColumns(db *gorm.DB, exist *model.EduResume, cols map[string]any) error {
	return db.Model(exist).Updates(cols).Error
}

// CreateEduResume 落库简历
func (Repo) CreateEduResume(db *gorm.DB, in *model.EduResume) error {
	return db.Create(in).Error
}

// EduResumeScreenList 筛选候选简历全量（id 升序，上限 500 条）
func (Repo) EduResumeScreenList(db *gorm.DB) ([]model.EduResume, error) {
	var resumes []model.EduResume
	err := db.Order("id ASC").Limit(500).Find(&resumes).Error
	return resumes, err
}

// EduResumePage 简历分页（id 倒序；先 Count 后 Offset/Limit）
func (Repo) EduResumePage(db *gorm.DB, page, pageSize int) ([]model.EduResume, int64, error) {
	q := db.Model(&model.EduResume{})
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.EduResume
	err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}

// UpdateEduPositionColumns 更新岗位指定列（条件为主键，取自传入行）
func (Repo) UpdateEduPositionColumns(db *gorm.DB, exist *model.EduPosition, cols map[string]any) error {
	return db.Model(exist).Updates(cols).Error
}

// CreateEduPosition 落库岗位
func (Repo) CreateEduPosition(db *gorm.DB, in *model.EduPosition) error {
	return db.Create(in).Error
}

// EduPositionPage 岗位分页（id 倒序；先 Count 后 Offset/Limit）
func (Repo) EduPositionPage(db *gorm.DB, page, pageSize int) ([]model.EduPosition, int64, error) {
	q := db.Model(&model.EduPosition{})
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.EduPosition
	err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}
