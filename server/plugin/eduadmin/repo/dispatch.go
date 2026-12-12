package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// EduDispatchRuleList 分派规则全量（优先级降序，上限 200）
func (Repo) EduDispatchRuleList(db *gorm.DB) ([]model.EduDispatchRule, error) {
	var rules []model.EduDispatchRule
	err := db.Order("priority DESC").Limit(200).Find(&rules).Error
	return rules, err
}

// CreateEduDispatchLog 落库分派记录
func (Repo) CreateEduDispatchLog(db *gorm.DB, log *model.EduDispatchLog) error {
	return db.Create(log).Error
}

// EduPendingTicketList 待派池（受理态工单，id 升序分页；先 Count 后 Offset/Limit，返回总数）
func (Repo) EduPendingTicketList(db *gorm.DB, page, pageSize int) ([]model.EduTicket, int64, error) {
	q := db.Model(&model.EduTicket{}).Where("status = ?", "受理")
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.EduTicket
	err := q.Order("id ASC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}

// EduDispatchLogList 分派记录（ticketId>0 时按工单过滤，id 倒序分页；先 Count 后 Offset/Limit，返回总数）
func (Repo) EduDispatchLogList(db *gorm.DB, ticketId uint, page, pageSize int) ([]model.EduDispatchLog, int64, error) {
	q := db.Model(&model.EduDispatchLog{})
	if ticketId > 0 {
		q = q.Where("ticket_id = ?", ticketId)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.EduDispatchLog
	err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}

// FindEduDispatchRule 按主键取分派规则（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindEduDispatchRule(db *gorm.DB, id uint) (*model.EduDispatchRule, error) {
	var exist model.EduDispatchRule
	err := db.First(&exist, id).Error
	return &exist, err
}

// UpdateEduDispatchRuleColumns 更新分派规则指定列（条件为主键，取自传入行）
func (Repo) UpdateEduDispatchRuleColumns(db *gorm.DB, rule *model.EduDispatchRule, cols map[string]any) error {
	return db.Model(rule).Updates(cols).Error
}

// CreateEduDispatchRule 落库分派规则
func (Repo) CreateEduDispatchRule(db *gorm.DB, in *model.EduDispatchRule) error {
	return db.Create(in).Error
}
