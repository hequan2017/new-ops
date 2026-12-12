// 跨校联合运维（需求 3.7-15）数据访问：工单/协同消息/远程协助授权。
// 方法首参 db 为当前会话（全局库或事务 tx），由 service 决定传入哪一个。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
)

// ---------- 运维工单 ----------

// CountOpsTickets 工单总数（工单号 CAOPS-%04d 编号基数）
func (Repo) CountOpsTickets(db *gorm.DB) (int64, error) {
	var count int64
	err := db.Model(&model.CaOpsTicket{}).Count(&count).Error
	return count, err
}

// CreateOpsTicket 落库工单
func (Repo) CreateOpsTicket(db *gorm.DB, ticket *model.CaOpsTicket) error {
	return db.Create(ticket).Error
}

// FindOpsTicket 取工单（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindOpsTicket(db *gorm.DB, id uint) (*model.CaOpsTicket, error) {
	var ticket model.CaOpsTicket
	err := db.First(&ticket, id).Error
	return &ticket, err
}

// UpdateOpsTicketColumns 按主键更新工单指定列（状态机推进写库）
func (Repo) UpdateOpsTicketColumns(db *gorm.DB, ticket *model.CaOpsTicket, cols map[string]any) error {
	return db.Model(ticket).Updates(cols).Error
}

// FindOpsTickets 工单列表（状态/院校过滤；id 倒序，固定上限 200，非分页入参）
func (Repo) FindOpsTickets(db *gorm.DB, status, school string) ([]model.CaOpsTicket, error) {
	q := db.Model(&model.CaOpsTicket{})
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if school != "" {
		q = q.Where("school = ?", school)
	}
	var list []model.CaOpsTicket
	err := q.Order("id DESC").Limit(200).Find(&list).Error
	return list, err
}

// ---------- 协同消息 ----------

// CreateOpsMessage 落库协同消息
func (Repo) CreateOpsMessage(db *gorm.DB, msg *model.CaOpsMessage) error {
	return db.Create(msg).Error
}

// FindOpsMessages 工单消息（ticket_id 过滤，id 升序，固定上限 500，非分页入参）
func (Repo) FindOpsMessages(db *gorm.DB, ticketId uint) ([]model.CaOpsMessage, error) {
	var list []model.CaOpsMessage
	err := db.Where("ticket_id = ?", ticketId).Order("id ASC").Limit(500).Find(&list).Error
	return list, err
}

// ---------- 远程协助授权 ----------

// CreateRemoteAssist 落库授权记录
func (Repo) CreateRemoteAssist(db *gorm.DB, assist *model.CaRemoteAssist) error {
	return db.Create(assist).Error
}

// UpdateRemoteAssistIfActive 条件更新：仅当授权尚未撤销时写入 cols，返回受影响行数
// （0=授权不存在或已撤销）。防重复撤销覆盖首撤时间。
func (Repo) UpdateRemoteAssistIfActive(db *gorm.DB, id uint, cols map[string]any) (int64, error) {
	res := db.Model(&model.CaRemoteAssist{}).
		Where("id = ? AND revoked = ?", id, false).
		Updates(cols)
	return res.RowsAffected, res.Error
}

// FindRemoteAssists 授权记录列表（工单过滤，ticketId<=0 全量；id 倒序，固定上限 200，非分页入参）
func (Repo) FindRemoteAssists(db *gorm.DB, ticketId uint) ([]model.CaRemoteAssist, error) {
	q := db.Model(&model.CaRemoteAssist{})
	if ticketId > 0 {
		q = q.Where("ticket_id = ?", ticketId)
	}
	var list []model.CaRemoteAssist
	err := q.Order("id DESC").Limit(200).Find(&list).Error
	return list, err
}
