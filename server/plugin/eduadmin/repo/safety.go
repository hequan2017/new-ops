package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// ---------- 校园安防-环境监测（safety） ----------

// CreateEduEnvReading 落库环境读数
func (Repo) CreateEduEnvReading(db *gorm.DB, in *model.EduEnvReading) error {
	return db.Create(in).Error
}

// CreateEduEnvAlert 落库环境告警
func (Repo) CreateEduEnvAlert(db *gorm.DB, alert *model.EduEnvAlert) error {
	return db.Create(alert).Error
}

// EduEnvReadingPage 读数分页（类型过滤可空，id 倒序；先 Count 后 Offset/Limit）
func (Repo) EduEnvReadingPage(db *gorm.DB, envType string, page, pageSize int) ([]model.EduEnvReading, int64, error) {
	q := db.Model(&model.EduEnvReading{})
	if envType != "" {
		q = q.Where("type = ?", envType)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.EduEnvReading
	err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}

// EduEnvAlertList 告警列表（id 倒序，上限 500 条）
func (Repo) EduEnvAlertList(db *gorm.DB) ([]model.EduEnvAlert, error) {
	var list []model.EduEnvAlert
	err := db.Order("id DESC").Limit(500).Find(&list).Error
	return list, err
}
