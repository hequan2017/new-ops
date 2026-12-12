// Package repo crossauth 数据访问层——权限分配双模式（需求 3.7-6）：
// 只做查询与写库；业务规则（自动匹配算法、审核状态机、模板缺失跳过建分配的既有口径）留在 service。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
)

// ---------- 自动匹配规则 ----------

// ListCaAutoGrantRules 规则全量（原口径 Limit(500)，无排序）
func (Repo) ListCaAutoGrantRules(db *gorm.DB) ([]model.CaAutoGrantRule, error) {
	var list []model.CaAutoGrantRule
	err := db.Limit(500).Find(&list).Error
	return list, err
}

// FindCaAutoGrantRuleBySchoolDept 按院校+部门取规则（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindCaAutoGrantRuleBySchoolDept(db *gorm.DB, school, dept string) (*model.CaAutoGrantRule, error) {
	var r model.CaAutoGrantRule
	err := db.Where("school = ? AND dept = ?", school, dept).First(&r).Error
	return &r, err
}

// UpdateCaAutoGrantRuleRoleName 更新规则的角色模板列
func (Repo) UpdateCaAutoGrantRuleRoleName(db *gorm.DB, id uint, roleName string) error {
	return db.Model(&model.CaAutoGrantRule{}).Where("id = ?", id).Update("role_name", roleName).Error
}

// CreateCaAutoGrantRule 落库规则
func (Repo) CreateCaAutoGrantRule(db *gorm.DB, in *model.CaAutoGrantRule) error {
	return db.Create(in).Error
}

// ---------- 人工审核申请与分配 ----------

// CreateCaGrantRequest 落库申请
func (Repo) CreateCaGrantRequest(db *gorm.DB, in *model.CaGrantRequest) error {
	return db.Create(in).Error
}

// FindCaGrantRequest 取申请（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindCaGrantRequest(db *gorm.DB, id uint) (*model.CaGrantRequest, error) {
	var req model.CaGrantRequest
	err := db.First(&req, id).Error
	return &req, err
}

// UpdateCaGrantRequestColumns 更新申请指定列（状态推进/审核人/推送留痕）
func (Repo) UpdateCaGrantRequestColumns(db *gorm.DB, id uint, cols map[string]any) error {
	return db.Model(&model.CaGrantRequest{}).Where("id = ?", id).Updates(cols).Error
}

// ListCaGrantRequests 申请列表（状态过滤，id 倒序，上限 200）
func (Repo) ListCaGrantRequests(db *gorm.DB, status string) ([]model.CaGrantRequest, error) {
	q := db.Model(&model.CaGrantRequest{})
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var list []model.CaGrantRequest
	err := q.Order("id DESC").Limit(200).Find(&list).Error
	return list, err
}

// CreateCaGrantAssignment 落库分配
func (Repo) CreateCaGrantAssignment(db *gorm.DB, in *model.CaGrantAssignment) error {
	return db.Create(in).Error
}

// ListCaGrantAssignments 分配列表（用户过滤，id 倒序，上限 200）
func (Repo) ListCaGrantAssignments(db *gorm.DB, userName string) ([]model.CaGrantAssignment, error) {
	q := db.Model(&model.CaGrantAssignment{})
	if userName != "" {
		q = q.Where("user_name = ?", userName)
	}
	var list []model.CaGrantAssignment
	err := q.Order("id DESC").Limit(200).Find(&list).Error
	return list, err
}
