package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// ---------- 审计知识语料（service/audit.go） ----------

// SearchEduAuditItems 检索候选集（域过滤可空，上限 2000；空表返回空切片）
func (Repo) SearchEduAuditItems(db *gorm.DB, domain string) ([]model.EduAuditItem, error) {
	q := db.Model(&model.EduAuditItem{})
	if domain != "" {
		q = q.Where("domain = ?", domain)
	}
	var list []model.EduAuditItem
	err := q.Limit(2000).Find(&list).Error
	return list, err
}

// FindEduAuditItemByID 按主键取条目（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindEduAuditItemByID(db *gorm.DB, id uint) (*model.EduAuditItem, error) {
	var item model.EduAuditItem
	err := db.First(&item, id).Error
	return &item, err
}

// UpdateEduAuditItemColumns 更新条目指定列（条件为主键，取自传入行）
func (Repo) UpdateEduAuditItemColumns(db *gorm.DB, item *model.EduAuditItem, cols map[string]any) error {
	return db.Model(item).Updates(cols).Error
}

// CreateEduAuditItem 落库条目
func (Repo) CreateEduAuditItem(db *gorm.DB, in *model.EduAuditItem) error {
	return db.Create(in).Error
}

// PageEduAuditItems 条目分页（域过滤可空，id 倒序；先 Count 后 Offset/Limit，空表返回 total 0）
func (Repo) PageEduAuditItems(db *gorm.DB, domain string, offset, limit int) ([]model.EduAuditItem, int64, error) {
	q := db.Model(&model.EduAuditItem{})
	if domain != "" {
		q = q.Where("domain = ?", domain)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.EduAuditItem
	err := q.Order("id DESC").Offset(offset).Limit(limit).Find(&list).Error
	return list, total, err
}
