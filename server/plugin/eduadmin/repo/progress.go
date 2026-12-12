package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// ---------- 工单进度与督办（progress） ----------

// CreateEduTicketTimeline 落库工单时间线
func (Repo) CreateEduTicketTimeline(db *gorm.DB, in *model.EduTicketTimeline) error {
	return db.Create(in).Error
}

// EduTicketTimelineList 工单时间线（按工单过滤，id 倒序，上限 200 条）
func (Repo) EduTicketTimelineList(db *gorm.DB, ticketId uint) ([]model.EduTicketTimeline, error) {
	var list []model.EduTicketTimeline
	err := db.Where("ticket_id = ?", ticketId).Order("id DESC").Limit(200).Find(&list).Error
	return list, err
}

// EduTicketScanList 超时扫描候选工单（分派/办理态，上限 1000 条）
func (Repo) EduTicketScanList(db *gorm.DB) ([]model.EduTicket, error) {
	var tickets []model.EduTicket
	err := db.Where("status IN ?", []string{"分派", "办理"}).Limit(1000).Find(&tickets).Error
	return tickets, err
}

// CountEduTicketUrge 同工单同等级督办记录数（0=尚未督办过）
func (Repo) CountEduTicketUrge(db *gorm.DB, ticketId uint, level string) (int64, error) {
	var count int64
	err := db.Model(&model.EduTicketUrge{}).
		Where("ticket_id = ? AND level = ?", ticketId, level).Count(&count).Error
	return count, err
}

// CreateEduTicketUrge 落库督办记录
func (Repo) CreateEduTicketUrge(db *gorm.DB, urge *model.EduTicketUrge) error {
	return db.Create(urge).Error
}

// EduTicketUrgeList 督办记录列表（等级过滤可空，id 倒序，上限 500 条）
func (Repo) EduTicketUrgeList(db *gorm.DB, level string) ([]model.EduTicketUrge, error) {
	q := db.Model(&model.EduTicketUrge{})
	if level != "" {
		q = q.Where("level = ?", level)
	}
	var list []model.EduTicketUrge
	err := q.Order("id DESC").Limit(500).Find(&list).Error
	return list, err
}
