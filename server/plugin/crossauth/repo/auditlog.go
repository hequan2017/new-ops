// 三级审计（需求 3.7-14）数据访问：统一审计事件表写库与分层过滤查询。
// 方法首参 db 为当前会话（全局库或事务 tx），由 service 决定传入哪一个。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
)

// ---------- 审计事件 ----------

// CreateAuditEvent 落库审计事件
func (Repo) CreateAuditEvent(db *gorm.DB, in *model.CaAuditEvent) error {
	return db.Create(in).Error
}

// CountAuditEvents 分层事件计数（level 必带，school/dept/userName 可空叠加过滤）
func (Repo) CountAuditEvents(db *gorm.DB, level, school, dept, userName string) (int64, error) {
	q := db.Model(&model.CaAuditEvent{}).Where("level = ?", level)
	if school != "" {
		q = q.Where("school = ?", school)
	}
	if dept != "" {
		q = q.Where("dept = ?", dept)
	}
	if userName != "" {
		q = q.Where("user_name = ?", userName)
	}
	var total int64
	err := q.Count(&total).Error
	return total, err
}

// FindAuditEvents 分层事件分页（id 倒序；page/pageSize 已由 service 归一）
func (Repo) FindAuditEvents(db *gorm.DB, level, school, dept, userName string, page, pageSize int) ([]model.CaAuditEvent, error) {
	q := db.Model(&model.CaAuditEvent{}).Where("level = ?", level)
	if school != "" {
		q = q.Where("school = ?", school)
	}
	if dept != "" {
		q = q.Where("dept = ?", dept)
	}
	if userName != "" {
		q = q.Where("user_name = ?", userName)
	}
	var list []model.CaAuditEvent
	err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, err
}
