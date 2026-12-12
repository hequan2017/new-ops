package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// EduInvoiceCountByNo 按发票号计数（重复报销检测；表错误原样返回）
func (Repo) EduInvoiceCountByNo(db *gorm.DB, invoiceNo string) (int64, error) {
	var count int64
	err := db.Model(&model.EduInvoice{}).Where("invoice_no = ?", invoiceNo).Count(&count).Error
	return count, err
}

// EduInvoiceCountSamePersonDay 同人同金额同日期计数（排除驳回态，重复报销检测；表错误原样返回）
func (Repo) EduInvoiceCountSamePersonDay(db *gorm.DB, applicant string, amount float64, invoiceDate string) (int64, error) {
	var count int64
	err := db.Model(&model.EduInvoice{}).Where(
		"applicant = ? AND amount = ? AND invoice_date = ? AND status <> ?",
		applicant, amount, invoiceDate, "驳回").Count(&count).Error
	return count, err
}

// CreateEduInvoice 落库报销单
func (Repo) CreateEduInvoice(db *gorm.DB, in *model.EduInvoice) error {
	return db.Create(in).Error
}

// FindEduInvoice 按主键取报销单（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindEduInvoice(db *gorm.DB, id uint) (*model.EduInvoice, error) {
	var inv model.EduInvoice
	err := db.First(&inv, id).Error
	return &inv, err
}

// UpdateEduInvoiceColumns 更新报销单指定列（条件为主键，取自传入行）
func (Repo) UpdateEduInvoiceColumns(db *gorm.DB, inv *model.EduInvoice, cols map[string]any) error {
	return db.Model(inv).Updates(cols).Error
}

// EduInvoiceList 报销单列表（status/dept 过滤，id 倒序分页；先 Count 后 Offset/Limit，返回总数）
func (Repo) EduInvoiceList(db *gorm.DB, status, dept string, page, pageSize int) ([]model.EduInvoice, int64, error) {
	q := db.Model(&model.EduInvoice{})
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if dept != "" {
		q = q.Where("dept LIKE ?", "%"+dept+"%")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.EduInvoice
	err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}
