package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// ---------- 数据清洗（service/clean.go） ----------

// ListEduRecordsForClean 清洗扫描集（域过滤，id 升序，上限 5000；空表返回空切片）
func (Repo) ListEduRecordsForClean(db *gorm.DB, domain string) ([]model.EduRecord, error) {
	var records []model.EduRecord
	err := db.Where("domain = ?", domain).Order("id ASC").Limit(5000).Find(&records).Error
	return records, err
}

// UpdateEduRecordPayload 回写单条记录清洗后的 payload_json
func (Repo) UpdateEduRecordPayload(db *gorm.DB, id uint, payload string) error {
	return db.Model(&model.EduRecord{}).Where("id = ?", id).Update("payload_json", payload).Error
}
