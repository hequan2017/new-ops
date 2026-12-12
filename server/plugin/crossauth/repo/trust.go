package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
)

// CaTrustRuleAll 互认规则全量（上限 1000，判定用）
func (Repo) CaTrustRuleAll(db *gorm.DB) ([]model.CaTrustRule, error) {
	var rules []model.CaTrustRule
	err := db.Limit(1000).Find(&rules).Error
	return rules, err
}

// FindCaTrustRuleByID 按 ID 取规则（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindCaTrustRuleByID(db *gorm.DB, id uint) (*model.CaTrustRule, error) {
	var rule model.CaTrustRule
	err := db.First(&rule, id).Error
	return &rule, err
}

// UpdateCaTrustRuleColumns 更新规则指定列（条件为主键，取自传入行）
func (Repo) UpdateCaTrustRuleColumns(db *gorm.DB, rule *model.CaTrustRule, cols map[string]any) error {
	return db.Model(rule).Updates(cols).Error
}

// CreateCaTrustRule 落库规则
func (Repo) CreateCaTrustRule(db *gorm.DB, in *model.CaTrustRule) error {
	return db.Create(in).Error
}

// CaTrustRuleList 规则列表（身份过滤，id 升序，上限 200）
func (Repo) CaTrustRuleList(db *gorm.DB, identity string) ([]model.CaTrustRule, error) {
	q := db.Model(&model.CaTrustRule{})
	if identity != "" {
		q = q.Where("home_identity = ?", identity)
	}
	var list []model.CaTrustRule
	err := q.Order("id ASC").Limit(200).Find(&list).Error
	return list, err
}

// DeleteCaTrustRule 删除规则，返回受影响行数（0=记录不存在）
func (Repo) DeleteCaTrustRule(db *gorm.DB, id uint) (int64, error) {
	res := db.Delete(&model.CaTrustRule{}, id)
	return res.RowsAffected, res.Error
}
