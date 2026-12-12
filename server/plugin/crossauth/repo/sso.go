// Package repo crossauth 数据访问层——SSO 单点登录（需求 3.7-4）：
// 只做查询与写库；业务规则（票据签发与防重放判定、回调地址校验、清理口径与统计口径）留在 service。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
)

// ---------- SSO 应用 ----------

// FindCaSsoAppByKey 按应用标识取应用（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindCaSsoAppByKey(db *gorm.DB, appKey string) (*model.CaSsoApp, error) {
	var app model.CaSsoApp
	err := db.Where("app_key = ?", appKey).First(&app).Error
	return &app, err
}

// CreateCaSsoApp 落库应用
func (Repo) CreateCaSsoApp(db *gorm.DB, in *model.CaSsoApp) error {
	return db.Create(in).Error
}

// UpdateCaSsoAppColumns 更新应用指定列
func (Repo) UpdateCaSsoAppColumns(db *gorm.DB, id uint, cols map[string]any) error {
	return db.Model(&model.CaSsoApp{}).Where("id = ?", id).Updates(cols).Error
}

// ListCaSsoApps 应用全量（id 升序，上限 100）
func (Repo) ListCaSsoApps(db *gorm.DB) ([]model.CaSsoApp, error) {
	var list []model.CaSsoApp
	err := db.Order("id ASC").Limit(100).Find(&list).Error
	return list, err
}

// ---------- SSO 票据 ----------

// CreateCaSsoTicket 落库票据
func (Repo) CreateCaSsoTicket(db *gorm.DB, t *model.CaSsoTicket) error {
	return db.Create(t).Error
}

// FindCaSsoTicket 按票据串取票据（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindCaSsoTicket(db *gorm.DB, ticket string) (*model.CaSsoTicket, error) {
	var rec model.CaSsoTicket
	err := db.Where("ticket = ?", ticket).First(&rec).Error
	return &rec, err
}

// UpdateCaSsoTicketColumns 更新票据指定列（换取置 used/used_at）
func (Repo) UpdateCaSsoTicketColumns(db *gorm.DB, id uint, cols map[string]any) error {
	return db.Model(&model.CaSsoTicket{}).Where("id = ?", id).Updates(cols).Error
}

// CountCaSsoTickets 票据总数（存量统计）
func (Repo) CountCaSsoTickets(db *gorm.DB) (int64, error) {
	var count int64
	err := db.Model(&model.CaSsoTicket{}).Count(&count).Error
	return count, err
}

// CountCaSsoTicketsUsed 已换取票据数（存量统计/清理回显）
func (Repo) CountCaSsoTicketsUsed(db *gorm.DB) (int64, error) {
	var count int64
	err := db.Model(&model.CaSsoTicket{}).Where("used = ?", true).Count(&count).Error
	return count, err
}

// CountCaSsoTicketsExpired 未换取且已过期票据数（存量统计/清理回显）
func (Repo) CountCaSsoTicketsExpired(db *gorm.DB, cutoff int64) (int64, error) {
	var count int64
	err := db.Model(&model.CaSsoTicket{}).Where("used = ? AND expired_at < ?", false, cutoff).Count(&count).Error
	return count, err
}

// DeleteCaSsoTicketsUsedOrExpired 删除 已用或过期 的票据，返回受影响行数
func (Repo) DeleteCaSsoTicketsUsedOrExpired(db *gorm.DB, cutoff int64) (int64, error) {
	res := db.Where("used = ? OR expired_at < ?", true, cutoff).Delete(&model.CaSsoTicket{})
	return res.RowsAffected, res.Error
}
