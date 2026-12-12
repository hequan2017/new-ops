// Package repo crossauth 数据访问层：算力使用防护（只做查询与写库；阈值决策、小时窗口
// 归一与越阈告警触发条件留在 service）。方法首参 db 为当前会话（全局库或事务 tx），
// 由 service 决定传入哪一个。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
)

// ---------- 算力用量 ----------

// FindComputeUsage 取用户×小时窗口的用量累计行（无记录返回 gorm.ErrRecordNotFound）
func (Repo) FindComputeUsage(db *gorm.DB, userName, window string) (*model.CaComputeUsage, error) {
	var usage model.CaComputeUsage
	err := db.Where("user_name = ? AND window_hour = ?", userName, window).First(&usage).Error
	return &usage, err
}

// UpdateComputeUsageColumns 更新用量指定列
func (Repo) UpdateComputeUsageColumns(db *gorm.DB, id uint, cols map[string]any) error {
	return db.Model(&model.CaComputeUsage{}).Where("id = ?", id).Updates(cols).Error
}

// CreateComputeUsage 落库用量累计行
func (Repo) CreateComputeUsage(db *gorm.DB, usage *model.CaComputeUsage) error {
	return db.Create(usage).Error
}

// ComputeUsageList 用量列表（userName 非空时过滤；id 倒序，固定上限 500）
func (Repo) ComputeUsageList(db *gorm.DB, userName string) ([]model.CaComputeUsage, error) {
	q := db.Model(&model.CaComputeUsage{})
	if userName != "" {
		q = q.Where("user_name = ?", userName)
	}
	var list []model.CaComputeUsage
	err := q.Order("id DESC").Limit(500).Find(&list).Error
	return list, err
}

// ---------- 算力告警 ----------

// CreateComputeAlert 落库越阈告警
func (Repo) CreateComputeAlert(db *gorm.DB, alert *model.CaComputeAlert) error {
	return db.Create(alert).Error
}

// ComputeAlertList 告警列表（handled: yes/true 仅已处置、no/false 仅未处置、其余不过滤；
// id 倒序，固定上限 500）
func (Repo) ComputeAlertList(db *gorm.DB, handled string) ([]model.CaComputeAlert, error) {
	q := db.Model(&model.CaComputeAlert{})
	if handled == "yes" || handled == "true" {
		q = q.Where("handled = ?", true)
	} else if handled == "no" || handled == "false" {
		q = q.Where("handled = ?", false)
	}
	var list []model.CaComputeAlert
	err := q.Order("id DESC").Limit(500).Find(&list).Error
	return list, err
}

// SetComputeAlertHandled 处置标记，返回受影响行数（0=告警不存在）
func (Repo) SetComputeAlertHandled(db *gorm.DB, id uint) (int64, error) {
	res := db.Model(&model.CaComputeAlert{}).Where("id = ?", id).Update("handled", true)
	return res.RowsAffected, res.Error
}
