package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// ---------- 智能采购（purchase） ----------

// EduPurchaseHistoryList 品目采购历史（年月升序，上限 500 条）
func (Repo) EduPurchaseHistoryList(db *gorm.DB, item string) ([]model.EduPurchase, error) {
	var list []model.EduPurchase
	err := db.Where("item = ?", item).Order("year ASC, month ASC").Limit(500).Find(&list).Error
	return list, err
}

// CreateEduPurchase 落库采购记录
func (Repo) CreateEduPurchase(db *gorm.DB, in *model.EduPurchase) error {
	return db.Create(in).Error
}

// EduPurchaseList 采购记录列表（品目过滤可空，年月升序，上限 500 条）
func (Repo) EduPurchaseList(db *gorm.DB, item string) ([]model.EduPurchase, error) {
	q := db.Model(&model.EduPurchase{})
	if item != "" {
		q = q.Where("item = ?", item)
	}
	var list []model.EduPurchase
	err := q.Order("year ASC, month ASC").Limit(500).Find(&list).Error
	return list, err
}
