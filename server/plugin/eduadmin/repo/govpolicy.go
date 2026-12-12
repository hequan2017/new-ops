package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// EduGovPolicyCountByHash 按内容哈希计数（幂等去重；表错误原样返回）
func (Repo) EduGovPolicyCountByHash(db *gorm.DB, hash string) (int64, error) {
	var count int64
	err := db.Model(&model.EduGovPolicy{}).Where("content_hash = ?", hash).Count(&count).Error
	return count, err
}

// CreateEduGovPolicy 落库政策条目
func (Repo) CreateEduGovPolicy(db *gorm.DB, rec *model.EduGovPolicy) error {
	return db.Create(rec).Error
}

// EduGovPolicyList 政策列表（source 非空时按来源过滤，发布时间倒序分页；先 Count 后 Offset/Limit，返回总数）
func (Repo) EduGovPolicyList(db *gorm.DB, source string, page, pageSize int) ([]model.EduGovPolicy, int64, error) {
	q := db.Model(&model.EduGovPolicy{})
	if source != "" {
		q = q.Where("source = ?", source)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.EduGovPolicy
	err := q.Order("published_at DESC, id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}
