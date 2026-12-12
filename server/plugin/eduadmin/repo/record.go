package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// ---------- 全场景数据接入（record） ----------

// FindEduRecordByKey 按唯一键（domain+externalKey）取记录（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindEduRecordByKey(db *gorm.DB, domain, externalKey string) (*model.EduRecord, error) {
	var exist model.EduRecord
	err := db.Where("domain = ? AND external_key = ?", domain, externalKey).First(&exist).Error
	return &exist, err
}

// FindEduRecord 按主键取记录（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindEduRecord(db *gorm.DB, id uint) (*model.EduRecord, error) {
	var exist model.EduRecord
	err := db.First(&exist, id).Error
	return &exist, err
}

// UpdateEduRecordColumns 更新记录指定列（条件为主键，取自传入行）
func (Repo) UpdateEduRecordColumns(db *gorm.DB, exist *model.EduRecord, cols map[string]any) error {
	return db.Model(exist).Updates(cols).Error
}

// CountEduRecordByKey 唯一键（domain+externalKey）记录数（0=键未占用）
func (Repo) CountEduRecordByKey(db *gorm.DB, domain, externalKey string) (int64, error) {
	var count int64
	err := db.Model(&model.EduRecord{}).
		Where("domain = ? AND external_key = ?", domain, externalKey).Count(&count).Error
	return count, err
}

// CreateEduRecord 落库记录
func (Repo) CreateEduRecord(db *gorm.DB, in *model.EduRecord) error {
	return db.Create(in).Error
}

// DeleteEduRecord 删除记录（软删除），返回删除行数（0=记录不存在）
func (Repo) DeleteEduRecord(db *gorm.DB, id uint) (int64, error) {
	res := db.Delete(&model.EduRecord{}, id)
	return res.RowsAffected, res.Error
}

// EduRecordPage 记录分页（域精确过滤/来源关键字 LIKE 可空，id 倒序；先 Count 后 Offset/Limit）
func (Repo) EduRecordPage(db *gorm.DB, domain, source string, page, pageSize int) ([]model.EduRecord, int64, error) {
	q := db.Model(&model.EduRecord{})
	if domain != "" {
		q = q.Where("domain = ?", domain)
	}
	if source != "" {
		q = q.Where("source LIKE ?", "%"+source+"%")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.EduRecord
	err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}
