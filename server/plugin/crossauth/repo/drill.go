// 应急演练与预案（需求 3.7-16）数据访问：预案版本写库/演练计划年度唯一/复盘归档。
// 方法首参 db 为当前会话（全局库或事务 tx），由 service 决定传入哪一个。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
)

// ---------- 应急预案 ----------

// FindPlaybookByName 按事件名取预案（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindPlaybookByName(db *gorm.DB, eventName string) (*model.CaPlaybook, error) {
	var exist model.CaPlaybook
	err := db.Where("event_name = ?", eventName).First(&exist).Error
	return &exist, err
}

// UpdatePlaybookColumns 按主键更新预案指定列（版本+1 写库）
func (Repo) UpdatePlaybookColumns(db *gorm.DB, exist *model.CaPlaybook, cols map[string]any) error {
	return db.Model(exist).Updates(cols).Error
}

// CreatePlaybook 落库预案
func (Repo) CreatePlaybook(db *gorm.DB, in *model.CaPlaybook) error {
	return db.Create(in).Error
}

// FindPlaybooks 预案全量（id 升序，固定上限 100，非分页入参）
func (Repo) FindPlaybooks(db *gorm.DB) ([]model.CaPlaybook, error) {
	var list []model.CaPlaybook
	err := db.Order("id ASC").Limit(100).Find(&list).Error
	return list, err
}

// ---------- 演练计划 ----------

// CountDrillPlansByNameYear 同预案同年度已有计划数（年度唯一守卫）
func (Repo) CountDrillPlansByNameYear(db *gorm.DB, playbookName string, year int) (int64, error) {
	var count int64
	err := db.Model(&model.CaDrillPlan{}).
		Where("playbook_name = ? AND year = ?", playbookName, year).
		Count(&count).Error
	return count, err
}

// CreateDrillPlan 落库演练计划
func (Repo) CreateDrillPlan(db *gorm.DB, in *model.CaDrillPlan) error {
	return db.Create(in).Error
}

// FindDrillPlan 取演练计划（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindDrillPlan(db *gorm.DB, id uint) (*model.CaDrillPlan, error) {
	var plan model.CaDrillPlan
	err := db.First(&plan, id).Error
	return &plan, err
}

// UpdateDrillPlanColumns 按主键更新演练计划指定列（复盘归档写库）
func (Repo) UpdateDrillPlanColumns(db *gorm.DB, plan *model.CaDrillPlan, cols map[string]any) error {
	return db.Model(plan).Updates(cols).Error
}

// FindDrillPlans 演练计划列表（年度过滤 year<=0 全量；id 升序，固定上限 200，非分页入参）
func (Repo) FindDrillPlans(db *gorm.DB, year int) ([]model.CaDrillPlan, error) {
	q := db.Model(&model.CaDrillPlan{})
	if year > 0 {
		q = q.Where("year = ?", year)
	}
	var list []model.CaDrillPlan
	err := q.Order("id ASC").Limit(200).Find(&list).Error
	return list, err
}
