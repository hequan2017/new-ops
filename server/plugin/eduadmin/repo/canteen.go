package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// ---------- 食堂优化 ----------

// EduMealRecordListAll 消费记录全量（预测口径，id 升序，limit 上限）
func (Repo) EduMealRecordListAll(db *gorm.DB, limit int) ([]model.EduMealRecord, error) {
	var list []model.EduMealRecord
	err := db.Order("id ASC").Limit(limit).Find(&list).Error
	return list, err
}

// EduMealRecordList 消费记录列表（date 非空时按日过滤，date 倒序，limit 上限）
func (Repo) EduMealRecordList(db *gorm.DB, date string, limit int) ([]model.EduMealRecord, error) {
	q := db.Model(&model.EduMealRecord{})
	if date != "" {
		q = q.Where("date = ?", date)
	}
	var list []model.EduMealRecord
	err := q.Order("date DESC").Limit(limit).Find(&list).Error
	return list, err
}

// CreateEduMealRecord 落库消费记录
func (Repo) CreateEduMealRecord(db *gorm.DB, in *model.EduMealRecord) error {
	return db.Create(in).Error
}
