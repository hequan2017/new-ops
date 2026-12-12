package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// ---------- 智能预算（service/budget.go） ----------

// FindEduBudgetByYearDept 按年度+部门取预算（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindEduBudgetByYearDept(db *gorm.DB, year int, dept string) (*model.EduBudget, error) {
	var budget model.EduBudget
	err := db.Where("year = ? AND dept = ?", year, dept).First(&budget).Error
	return &budget, err
}

// UpdateEduBudgetAmount 更新预算金额列（条件为主键，取自传入行）
func (Repo) UpdateEduBudgetAmount(db *gorm.DB, budget *model.EduBudget, amount float64) error {
	return db.Model(budget).Update("amount", amount).Error
}

// CreateEduBudget 落库预算
func (Repo) CreateEduBudget(db *gorm.DB, in *model.EduBudget) error {
	return db.Create(in).Error
}

// ListEduBudgets 预算列表（year>0 按年过滤，年+部门升序，上限 500；空表返回空切片）
func (Repo) ListEduBudgets(db *gorm.DB, year int) ([]model.EduBudget, error) {
	q := db.Model(&model.EduBudget{})
	if year > 0 {
		q = q.Where("year = ?", year)
	}
	var list []model.EduBudget
	err := q.Order("year ASC, dept ASC").Limit(500).Find(&list).Error
	return list, err
}

// ListEduBudgetsByDept 部门预算序列（年升序，上限 50；无数据返回空切片）
func (Repo) ListEduBudgetsByDept(db *gorm.DB, dept string) ([]model.EduBudget, error) {
	var list []model.EduBudget
	err := db.Where("dept = ?", dept).Order("year ASC").Limit(50).Find(&list).Error
	return list, err
}

// ListEduBudgetsByYear 年度全部预算（不过滤金额，保持自然行序；无数据返回空切片）
func (Repo) ListEduBudgetsByYear(db *gorm.DB, year int) ([]model.EduBudget, error) {
	var list []model.EduBudget
	err := db.Where("year = ?", year).Find(&list).Error
	return list, err
}

// LatestEduBudgetYear 库内最大预算年度（空表返回 0）
func (Repo) LatestEduBudgetYear(db *gorm.DB) (int, error) {
	var latest int
	err := db.Model(&model.EduBudget{}).Select("MAX(year) as latest").Scan(&latest).Error
	return latest, err
}
