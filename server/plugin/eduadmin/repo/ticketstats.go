package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// ---------- 工单统计报表 ----------

// EduTicketListForStats 统计口径的工单全量（id 升序，limit 上限）
func (Repo) EduTicketListForStats(db *gorm.DB, limit int) ([]model.EduTicket, error) {
	var list []model.EduTicket
	err := db.Order("id ASC").Limit(limit).Find(&list).Error
	return list, err
}

// EduTicketUrgeListForStats 督办记录全量（limit 上限）
func (Repo) EduTicketUrgeListForStats(db *gorm.DB, limit int) ([]model.EduTicketUrge, error) {
	var list []model.EduTicketUrge
	err := db.Limit(limit).Find(&list).Error
	return list, err
}

// EduTicketReviewListForStats 评价记录全量（limit 上限）
func (Repo) EduTicketReviewListForStats(db *gorm.DB, limit int) ([]model.EduTicketReview, error) {
	var list []model.EduTicketReview
	err := db.Limit(limit).Find(&list).Error
	return list, err
}

// EduDispatchLogListForStats 分派记录全量（limit 上限）
func (Repo) EduDispatchLogListForStats(db *gorm.DB, limit int) ([]model.EduDispatchLog, error) {
	var list []model.EduDispatchLog
	err := db.Limit(limit).Find(&list).Error
	return list, err
}
