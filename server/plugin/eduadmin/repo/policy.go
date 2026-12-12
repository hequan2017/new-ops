package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// ---------- 六大知识库（policy） ----------

// EduPolicySearchList 检索候选集（域过滤可空，上限 2000 条）
func (Repo) EduPolicySearchList(db *gorm.DB, domain string) ([]model.EduPolicy, error) {
	q := db.Model(&model.EduPolicy{})
	if domain != "" {
		q = q.Where("domain = ?", domain)
	}
	var list []model.EduPolicy
	err := q.Limit(2000).Find(&list).Error
	return list, err
}

// FindEduPolicy 按主键取条目（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindEduPolicy(db *gorm.DB, id uint) (*model.EduPolicy, error) {
	var exist model.EduPolicy
	err := db.First(&exist, id).Error
	return &exist, err
}

// UpdateEduPolicyColumns 更新条目指定列（条件为主键，取自传入行）
func (Repo) UpdateEduPolicyColumns(db *gorm.DB, exist *model.EduPolicy, cols map[string]any) error {
	return db.Model(exist).Updates(cols).Error
}

// CreateEduPolicy 落库条目
func (Repo) CreateEduPolicy(db *gorm.DB, in *model.EduPolicy) error {
	return db.Create(in).Error
}

// DeleteEduPolicy 删除条目（软删除），返回删除行数（0=条目不存在）
func (Repo) DeleteEduPolicy(db *gorm.DB, id uint) (int64, error) {
	res := db.Delete(&model.EduPolicy{}, id)
	return res.RowsAffected, res.Error
}

// EduPolicyPage 条目分页（域过滤可空，id 倒序；先 Count 后 Offset/Limit）
func (Repo) EduPolicyPage(db *gorm.DB, domain string, page, pageSize int) ([]model.EduPolicy, int64, error) {
	q := db.Model(&model.EduPolicy{})
	if domain != "" {
		q = q.Where("domain = ?", domain)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.EduPolicy
	err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}
