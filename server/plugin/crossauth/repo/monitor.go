// 五维监控看板（需求 3.7-13）数据访问：五维聚合计数与汇总（只读，无写库）。
// 方法首参 db 为当前会话（全局库或事务 tx），由 service 决定传入哪一个。

package repo

import (
	"time"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
)

// ---------- 身份认证 ----------

// CountSyncUsers 已同步用户总数
func (Repo) CountSyncUsers(db *gorm.DB, dest *int64) error {
	return db.Model(&model.CaSyncUser{}).Count(dest).Error
}

// CountSyncTasks24h 近 24 小时内执行过的同步任务数（since 传入 now-24h）
func (Repo) CountSyncTasks24h(db *gorm.DB, since time.Time, dest *int64) error {
	return db.Model(&model.CaSyncTask{}).Where("created_at > ?", since).Count(dest).Error
}

// ---------- 权限变更 ----------

// CountGrantAssignments 权限分配结果总数
func (Repo) CountGrantAssignments(db *gorm.DB, dest *int64) error {
	return db.Model(&model.CaGrantAssignment{}).Count(dest).Error
}

// CountPermGrants 矩阵授权总数
func (Repo) CountPermGrants(db *gorm.DB, dest *int64) error {
	return db.Model(&model.CaPermGrant{}).Count(dest).Error
}

// ---------- 数据传输 ----------

// CountFederations 身份源对接总数
func (Repo) CountFederations(db *gorm.DB, dest *int64) error {
	return db.Model(&model.CaFederation{}).Count(dest).Error
}

// SumSyncTaskPulled 同步任务拉取用户总数（空表聚合为 0）
func (Repo) SumSyncTaskPulled(db *gorm.DB, dest *int64) error {
	type caMonitorPulledRow struct{ Total int64 }
	var row caMonitorPulledRow
	if err := db.Model(&model.CaSyncTask{}).
		Select("COALESCE(SUM(pulled),0) as total").Scan(&row).Error; err != nil {
		return err
	}
	*dest = row.Total
	return nil
}

// ---------- 资源使用 ----------

// CountComputeUsage 算力计量窗口总数
func (Repo) CountComputeUsage(db *gorm.DB, dest *int64) error {
	return db.Model(&model.CaComputeUsage{}).Count(dest).Error
}

// SumComputeCoreHours 算力核时总量（空表聚合为 0）
func (Repo) SumComputeCoreHours(db *gorm.DB, dest *float64) error {
	type caMonitorCoresRow struct{ Total float64 }
	var row caMonitorCoresRow
	if err := db.Model(&model.CaComputeUsage{}).
		Select("COALESCE(SUM(core_hours),0) as total").Scan(&row).Error; err != nil {
		return err
	}
	*dest = row.Total
	return nil
}

// ---------- 安全事件 ----------

// CountAccessAlerts 阻断告警总数
func (Repo) CountAccessAlerts(db *gorm.DB, dest *int64) error {
	return db.Model(&model.CaAlert{}).Count(dest).Error
}

// CountUnhandledAccessAlerts 未处置阻断告警数
func (Repo) CountUnhandledAccessAlerts(db *gorm.DB, dest *int64) error {
	return db.Model(&model.CaAlert{}).Where("handled = ?", false).Count(dest).Error
}

// CountComputeAlerts 算力告警总数
func (Repo) CountComputeAlerts(db *gorm.DB, dest *int64) error {
	return db.Model(&model.CaComputeAlert{}).Count(dest).Error
}
