package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// ---------- AI-12345 工单 ----------

// CountEduTicketByNoPrefix 当日序号计数：编号前缀（如 T-20260112-）匹配的工单数
func (Repo) CountEduTicketByNoPrefix(db *gorm.DB, prefix string) (int64, error) {
	var count int64
	err := db.Model(&model.EduTicket{}).Where("ticket_no LIKE ?", prefix+"%").Count(&count).Error
	return count, err
}

// CreateEduTicket 落库工单
func (Repo) CreateEduTicket(db *gorm.DB, in *model.EduTicket) error {
	return db.Create(in).Error
}

// FindEduTicket 按主键取工单（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindEduTicket(db *gorm.DB, id uint) (*model.EduTicket, error) {
	var ticket model.EduTicket
	err := db.First(&ticket, id).Error
	return &ticket, err
}

// UpdateEduTicketStatus 更新工单状态（条件为主键，取自传入行）
func (Repo) UpdateEduTicketStatus(db *gorm.DB, ticket *model.EduTicket, status string) error {
	return db.Model(ticket).Update("status", status).Error
}

// EduTicketPage 工单分页（渠道/状态/诉求类型关键字过滤，id 倒序；先 Count 后 Offset/Limit）
func (Repo) EduTicketPage(db *gorm.DB, channel, status, demandType string, page, pageSize int) ([]model.EduTicket, int64, error) {
	q := db.Model(&model.EduTicket{})
	if channel != "" {
		q = q.Where("channel = ?", channel)
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if demandType != "" {
		q = q.Where("demand_type LIKE ?", "%"+demandType+"%")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.EduTicket
	err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}
