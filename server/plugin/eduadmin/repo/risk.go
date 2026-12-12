package repo

import (
	"strings"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// ---------- 财务风险预警（risk） ----------

// EduPaidInvoiceList 已支付发票全量（id 升序，上限 2000 条）
func (Repo) EduPaidInvoiceList(db *gorm.DB) ([]model.EduInvoice, error) {
	var invoices []model.EduInvoice
	err := db.Where("status = ?", "支付").Order("id ASC").Limit(2000).Find(&invoices).Error
	return invoices, err
}

// CountEduRiskAlert 同类型同关联键预警记录数（0=尚未告警过）
func (Repo) CountEduRiskAlert(db *gorm.DB, alertType, refKey string) (int64, error) {
	var count int64
	err := db.Model(&model.EduRiskAlert{}).
		Where("type = ? AND ref_key = ?", alertType, refKey).Count(&count).Error
	return count, err
}

// CreateEduRiskAlert 落库财务预警
func (Repo) CreateEduRiskAlert(db *gorm.DB, alert *model.EduRiskAlert) error {
	return db.Create(alert).Error
}

// EduRiskAlertPage 预警分页（类型过滤可空；handled 仅识别 yes/true/no/false，其余值不加过滤；
// id 倒序，先 Count 后 Offset/Limit）
func (Repo) EduRiskAlertPage(db *gorm.DB, alertType, handled string, page, pageSize int) ([]model.EduRiskAlert, int64, error) {
	q := db.Model(&model.EduRiskAlert{})
	if alertType != "" {
		q = q.Where("type = ?", alertType)
	}
	if strings.TrimSpace(handled) != "" {
		if handled == "yes" || handled == "true" {
			q = q.Where("handled = ?", true)
		} else if handled == "no" || handled == "false" {
			q = q.Where("handled = ?", false)
		}
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.EduRiskAlert
	err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}

// HandleEduRiskAlert 标记预警已处理（按主键），返回更新行数（0=预警不存在）
func (Repo) HandleEduRiskAlert(db *gorm.DB, id uint) (int64, error) {
	res := db.Model(&model.EduRiskAlert{}).Where("id = ?", id).Update("handled", true)
	return res.RowsAffected, res.Error
}
