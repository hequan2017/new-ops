package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// ---------- 能耗优化 ----------

// EduEnergyRecordListByMonth 某年某月的能耗记录（limit 上限）
func (Repo) EduEnergyRecordListByMonth(db *gorm.DB, year, month, limit int) ([]model.EduEnergyRecord, error) {
	var list []model.EduEnergyRecord
	err := db.Where("year = ? AND month = ?", year, month).Limit(limit).Find(&list).Error
	return list, err
}

// CreateEduEnergyRecord 落库能耗记录
func (Repo) CreateEduEnergyRecord(db *gorm.DB, in *model.EduEnergyRecord) error {
	return db.Create(in).Error
}

// EduEnergyRecordList 能耗记录列表（building 非空过滤，年月倒序，limit 上限）
func (Repo) EduEnergyRecordList(db *gorm.DB, building string, limit int) ([]model.EduEnergyRecord, error) {
	q := db.Model(&model.EduEnergyRecord{})
	if building != "" {
		q = q.Where("building = ?", building)
	}
	var list []model.EduEnergyRecord
	err := q.Order("year DESC, month DESC").Limit(limit).Find(&list).Error
	return list, err
}
