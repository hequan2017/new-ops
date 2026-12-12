package repo

import (
	"time"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// ---------- 数据驾驶舱（service/dashboard.go） ----------

// eduDashboardBase 记录聚合公共链（域/来源过滤均可空；来源为模糊匹配）。
// 每条聚合都从本函数新起一条链：GORM 的 Where/Group 子句会在同一条链上跨查询累加，
// 若复用同一条链连发多条聚合，后续查询的分组与条件会被前面的污染
// （原实现即如此：来源分布实际按「域+来源」分组，跨域来源的计数被拆行后只留最后一行）。
func eduDashboardBase(db *gorm.DB, domain, source string) *gorm.DB {
	q := db.Model(&model.EduRecord{})
	if domain != "" {
		q = q.Where("domain = ?", domain)
	}
	if source != "" {
		q = q.Where("source LIKE ?", "%"+source+"%")
	}
	return q
}

// EduDashboardDomainCounts 四域计数（按 domain 分组，软删行由显式条件排除；空表返回空切片）
func (Repo) EduDashboardDomainCounts(db *gorm.DB, domain, source string) ([]struct {
	Domain string
	Cnt    int64
}, error) {
	var rows []struct {
		Domain string
		Cnt    int64
	}
	err := eduDashboardBase(db, domain, source).
		Select("domain, COUNT(*) as cnt").Where("deleted_at IS NULL").Group("domain").Find(&rows).Error
	return rows, err
}

// EduDashboardSourceCounts 来源分布（按 source 分组；空表返回空切片）
func (Repo) EduDashboardSourceCounts(db *gorm.DB, domain, source string) ([]struct {
	Source string
	Cnt    int64
}, error) {
	var rows []struct {
		Source string
		Cnt    int64
	}
	err := eduDashboardBase(db, domain, source).
		Select("source, COUNT(*) as cnt").Where("deleted_at IS NULL").Group("source").Find(&rows).Error
	return rows, err
}

// EduDashboardMonthCounts 指定月份起的按月聚合（month 形如 yyyy-MM，经 DATE_FORMAT 取月键；
// 空表返回空切片；DATE_FORMAT 为 MySQL 方言，sqlite 无此函数会返回方言错误）
func (Repo) EduDashboardMonthCounts(db *gorm.DB, domain, source, month string) ([]struct {
	Month string
	Cnt   int64
}, error) {
	var rows []struct {
		Month string
		Cnt   int64
	}
	err := eduDashboardBase(db, domain, source).
		Select("DATE_FORMAT(created_at, '%Y-%m') as month, COUNT(*) as cnt").
		Where("deleted_at IS NULL AND created_at >= ?", month+"-01").
		Group("DATE_FORMAT(created_at, '%Y-%m')").Find(&rows).Error
	return rows, err
}

// EduDashboardTrendCounts 近 N 日按日聚合（since 为起点下界；空表返回空切片）
func (Repo) EduDashboardTrendCounts(db *gorm.DB, domain, source string, since time.Time) ([]struct {
	Day string
	Cnt int64
}, error) {
	var rows []struct {
		Day string
		Cnt int64
	}
	err := eduDashboardBase(db, domain, source).
		Select("DATE(created_at) as day, COUNT(*) as cnt").
		Where("deleted_at IS NULL AND created_at > ?", since).
		Group("DATE(created_at)").Find(&rows).Error
	return rows, err
}
