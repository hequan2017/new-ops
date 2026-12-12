package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// EduRecordListByDomain 域内数据记录（id 升序，上限 500，批量脱敏预览用）
func (Repo) EduRecordListByDomain(db *gorm.DB, domain string) ([]model.EduRecord, error) {
	var records []model.EduRecord
	err := db.Where("domain = ?", domain).Order("id ASC").Limit(500).Find(&records).Error
	return records, err
}
