package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// ---------- 办学预警 ----------

// EduRunIndexList 办学指标列表（year>0 过滤，id 升序，limit 上限）
func (Repo) EduRunIndexList(db *gorm.DB, year, limit int) ([]model.EduRunIndex, error) {
	q := db.Model(&model.EduRunIndex{})
	if year > 0 {
		q = q.Where("year = ?", year)
	}
	var list []model.EduRunIndex
	err := q.Order("id ASC").Limit(limit).Find(&list).Error
	return list, err
}

// FindEduRunIndexByNameYear 按指标名+年度取指标行（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindEduRunIndexByNameYear(db *gorm.DB, name string, year int) (*model.EduRunIndex, error) {
	var exist model.EduRunIndex
	err := db.Where("name = ? AND year = ?", name, year).First(&exist).Error
	return &exist, err
}

// UpdateEduRunIndexColumns 更新办学指标指定列（条件为主键，取自传入行）
func (Repo) UpdateEduRunIndexColumns(db *gorm.DB, idx *model.EduRunIndex, cols map[string]any) error {
	return db.Model(idx).Updates(cols).Error
}

// CreateEduRunIndex 落库办学指标
func (Repo) CreateEduRunIndex(db *gorm.DB, in *model.EduRunIndex) error {
	return db.Create(in).Error
}

// FindEduRunAlertByNameYear 按指标名+年度取预警行（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindEduRunAlertByNameYear(db *gorm.DB, indexName string, year int) (*model.EduRunAlert, error) {
	var exist model.EduRunAlert
	err := db.Where("index_name = ? AND year = ?", indexName, year).First(&exist).Error
	return &exist, err
}

// CreateEduRunAlert 落库预警记录
func (Repo) CreateEduRunAlert(db *gorm.DB, alert *model.EduRunAlert) error {
	return db.Create(alert).Error
}

// EduRunAlertList 预警列表（year>0 过滤，id 倒序，limit 上限）
func (Repo) EduRunAlertList(db *gorm.DB, year, limit int) ([]model.EduRunAlert, error) {
	q := db.Model(&model.EduRunAlert{})
	if year > 0 {
		q = q.Where("year = ?", year)
	}
	var list []model.EduRunAlert
	err := q.Order("id DESC").Limit(limit).Find(&list).Error
	return list, err
}
