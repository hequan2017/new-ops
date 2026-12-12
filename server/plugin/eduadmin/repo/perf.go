package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// EduPerfRecordListByStaffYear 按姓名+年度取绩效数据（id 升序，报告聚合用；表错误原样返回）
func (Repo) EduPerfRecordListByStaffYear(db *gorm.DB, staffName string, year int) ([]model.EduPerfRecord, error) {
	var records []model.EduPerfRecord
	err := db.Where("staff_name = ? AND year = ?", staffName, year).Order("id ASC").Find(&records).Error
	return records, err
}

// FindEduPerfRecord 按主键取绩效数据（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindEduPerfRecord(db *gorm.DB, id uint) (*model.EduPerfRecord, error) {
	var exist model.EduPerfRecord
	err := db.First(&exist, id).Error
	return &exist, err
}

// UpdateEduPerfRecordColumns 更新绩效数据指定列（条件为主键，取自传入行）
func (Repo) UpdateEduPerfRecordColumns(db *gorm.DB, rec *model.EduPerfRecord, cols map[string]any) error {
	return db.Model(rec).Updates(cols).Error
}

// CreateEduPerfRecord 落库绩效数据
func (Repo) CreateEduPerfRecord(db *gorm.DB, in *model.EduPerfRecord) error {
	return db.Create(in).Error
}

// FindEduPerfReportByStaffYear 按姓名+年度取绩效报告（记录不存在返回 gorm.ErrRecordNotFound；同年同人幂等覆盖用）
func (Repo) FindEduPerfReportByStaffYear(db *gorm.DB, staffName string, year int) (*model.EduPerfReport, error) {
	var exist model.EduPerfReport
	err := db.Where("staff_name = ? AND year = ?", staffName, year).First(&exist).Error
	return &exist, err
}

// UpdateEduPerfReportColumns 更新绩效报告指定列（条件为主键，取自传入行）
func (Repo) UpdateEduPerfReportColumns(db *gorm.DB, report *model.EduPerfReport, cols map[string]any) error {
	return db.Model(report).Updates(cols).Error
}

// CreateEduPerfReport 落库绩效报告
func (Repo) CreateEduPerfReport(db *gorm.DB, report *model.EduPerfReport) error {
	return db.Create(report).Error
}

// EduPerfRecordList 绩效数据列表（姓名模糊/年度过滤，id 倒序分页；先 Count 后 Offset/Limit，返回总数）
func (Repo) EduPerfRecordList(db *gorm.DB, staffName string, year, page, pageSize int) ([]model.EduPerfRecord, int64, error) {
	q := db.Model(&model.EduPerfRecord{})
	if staffName != "" {
		q = q.Where("staff_name LIKE ?", "%"+staffName+"%")
	}
	if year > 0 {
		q = q.Where("year = ?", year)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.EduPerfRecord
	err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}

// EduPerfReportList 绩效报告列表（姓名模糊/年度过滤，id 倒序分页；先 Count 后 Offset/Limit，返回总数）
func (Repo) EduPerfReportList(db *gorm.DB, staffName string, year, page, pageSize int) ([]model.EduPerfReport, int64, error) {
	q := db.Model(&model.EduPerfReport{})
	if staffName != "" {
		q = q.Where("staff_name LIKE ?", "%"+staffName+"%")
	}
	if year > 0 {
		q = q.Where("year = ?", year)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.EduPerfReport
	err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}
