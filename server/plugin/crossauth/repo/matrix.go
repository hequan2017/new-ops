package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
)

// CaPermGrantAll 授权全量（上限 2000，判定用）
func (Repo) CaPermGrantAll(db *gorm.DB) ([]model.CaPermGrant, error) {
	var grants []model.CaPermGrant
	err := db.Limit(2000).Find(&grants).Error
	return grants, err
}

// CreateCaPermGrant 落库授权
func (Repo) CreateCaPermGrant(db *gorm.DB, in *model.CaPermGrant) error {
	return db.Create(in).Error
}

// CaPermGrantList 授权列表（院校过滤，id 升序，上限 500）
func (Repo) CaPermGrantList(db *gorm.DB, school string) ([]model.CaPermGrant, error) {
	q := db.Model(&model.CaPermGrant{})
	if school != "" {
		q = q.Where("school = ?", school)
	}
	var list []model.CaPermGrant
	err := q.Order("id ASC").Limit(500).Find(&list).Error
	return list, err
}

// DeleteCaPermGrant 删除授权，返回受影响行数（0=记录不存在）
func (Repo) DeleteCaPermGrant(db *gorm.DB, id uint) (int64, error) {
	res := db.Delete(&model.CaPermGrant{}, id)
	return res.RowsAffected, res.Error
}
