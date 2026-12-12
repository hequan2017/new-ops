// 资源访问权限匹配与告警（需求 3.7-11）数据访问：访问日志/阻断告警写库与过滤分页、
// 告警处置条件更新。方法首参 db 为当前会话（全局库或事务 tx），由 service 决定传入哪一个。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
)

// ---------- 访问日志 ----------

// CreateAccessLog 落库访问日志
func (Repo) CreateAccessLog(db *gorm.DB, log *model.CaAccessLog) error {
	return db.Create(log).Error
}

// CountAccessLogs 访问日志计数（userName 可空=全量）
func (Repo) CountAccessLogs(db *gorm.DB, userName string) (int64, error) {
	q := db.Model(&model.CaAccessLog{})
	if userName != "" {
		q = q.Where("user_name = ?", userName)
	}
	var total int64
	err := q.Count(&total).Error
	return total, err
}

// FindAccessLogs 访问日志分页（id 倒序；page/pageSize 已由 service 归一）
func (Repo) FindAccessLogs(db *gorm.DB, userName string, page, pageSize int) ([]model.CaAccessLog, error) {
	q := db.Model(&model.CaAccessLog{})
	if userName != "" {
		q = q.Where("user_name = ?", userName)
	}
	var list []model.CaAccessLog
	err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, err
}

// ---------- 阻断告警 ----------
// 口径冻结：访问日志/告警两个列表分页为 page<1 视为第 1 页、pageSize<1 或 >200 归一为 20，
// 与 data.Page 不等价（非缺省 20 命中但钳位 100、page<=0 全量 500 均不同），保留本地
// Count+Offset/Limit。

// CreateAlert 落库阻断告警
func (Repo) CreateAlert(db *gorm.DB, alert *model.CaAlert) error {
	return db.Create(alert).Error
}

// caAccessHandledWhere 处置状态过滤口径：yes/true→已处置、no/false→未处置、其余=全量
func caAccessHandledWhere(q *gorm.DB, handled string) *gorm.DB {
	if handled == "yes" || handled == "true" {
		return q.Where("handled = ?", true)
	} else if handled == "no" || handled == "false" {
		return q.Where("handled = ?", false)
	}
	return q
}

// CountAlertsByHandled 告警计数（handled 为 yes/true、no/false 过滤，其余全量）
func (Repo) CountAlertsByHandled(db *gorm.DB, handled string) (int64, error) {
	var total int64
	err := caAccessHandledWhere(db.Model(&model.CaAlert{}), handled).Count(&total).Error
	return total, err
}

// FindAlertsByHandled 告警分页（id 倒序；handled 过滤同 CountAlertsByHandled 口径，
// page/pageSize 已由 service 归一）
func (Repo) FindAlertsByHandled(db *gorm.DB, handled string, page, pageSize int) ([]model.CaAlert, error) {
	var list []model.CaAlert
	err := caAccessHandledWhere(db.Model(&model.CaAlert{}), handled).
		Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, err
}

// UpdateAlertHandled 处置标记（按 id 无条件更新），返回受影响行数（0=告警不存在）
func (Repo) UpdateAlertHandled(db *gorm.DB, id uint) (int64, error) {
	res := db.Model(&model.CaAlert{}).Where("id = ?", id).Update("handled", true)
	return res.RowsAffected, res.Error
}
