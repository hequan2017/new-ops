package repo

import (
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// ---------- 配额查询 ----------

// FindQuotaByScope 按维度与键取配额行（不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindQuotaByScope(db *gorm.DB, scope, scopeKey string) (*model.LlmopsQuota, error) {
	var q model.LlmopsQuota
	err := db.Where("scope = ? AND scope_key = ?", scope, scopeKey).First(&q).Error
	if err != nil {
		return nil, err
	}
	return &q, nil
}

// LockQuotaByScope 行锁取配额行（FOR UPDATE，扣减事务内用；不存在返回 gorm.ErrRecordNotFound）
func (Repo) LockQuotaByScope(db *gorm.DB, scope, scopeKey string) (*model.LlmopsQuota, error) {
	var q model.LlmopsQuota
	err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("scope = ? AND scope_key = ?", scope, scopeKey).First(&q).Error
	if err != nil {
		return nil, err
	}
	return &q, nil
}

// QuotaList 配额列表（scope 非空时过滤；id 升序）
func (Repo) QuotaList(db *gorm.DB, scope string) ([]model.LlmopsQuota, error) {
	q := db.Model(&model.LlmopsQuota{})
	if scope != "" {
		q = q.Where("scope = ?", scope)
	}
	var list []model.LlmopsQuota
	err := q.Order("id").Find(&list).Error
	return list, err
}

// ---------- 配额写入 ----------

// CreateQuota 落库配额档
func (Repo) CreateQuota(db *gorm.DB, q *model.LlmopsQuota) error {
	return db.Create(q).Error
}

// UpdateQuotaColumns 更新配额指定列（cols 列集合由 service 构造，按主键更新）
func (Repo) UpdateQuotaColumns(db *gorm.DB, q *model.LlmopsQuota, cols map[string]any) error {
	return db.Model(q).Updates(cols).Error
}
