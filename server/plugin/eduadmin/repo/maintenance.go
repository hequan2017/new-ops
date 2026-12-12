package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// EduRepairOrderCountByNoPrefix 按工单号前缀计数（当日序号递增的依据；表错误原样返回）
func (Repo) EduRepairOrderCountByNoPrefix(db *gorm.DB, prefix string) (int64, error) {
	var count int64
	err := db.Model(&model.EduRepairOrder{}).Where("order_no LIKE ?", prefix+"%").Count(&count).Error
	return count, err
}

// CreateEduRepairOrder 落库维修工单
func (Repo) CreateEduRepairOrder(db *gorm.DB, order *model.EduRepairOrder) error {
	return db.Create(order).Error
}

// FindEduRepairOrder 按主键取维修工单（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindEduRepairOrder(db *gorm.DB, id uint) (*model.EduRepairOrder, error) {
	var order model.EduRepairOrder
	err := db.First(&order, id).Error
	return &order, err
}

// UpdateEduRepairOrderColumns 更新维修工单指定列（条件为主键，取自传入行）
func (Repo) UpdateEduRepairOrderColumns(db *gorm.DB, order *model.EduRepairOrder, cols map[string]any) error {
	return db.Model(order).Updates(cols).Error
}

// EduRepairOrderList 维修工单列表（status 非空时过滤，id 倒序分页；先 Count 后 Offset/Limit，返回总数）
func (Repo) EduRepairOrderList(db *gorm.DB, status string, page, pageSize int) ([]model.EduRepairOrder, int64, error) {
	q := db.Model(&model.EduRepairOrder{})
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.EduRepairOrder
	err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}
