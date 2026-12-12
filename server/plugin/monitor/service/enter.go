// Package service monitor 插件服务出口与错误码
package service

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/global"
	"github.com/hequan2017/new-ops/server/plugin/monitor/repo"
)

// monitor 插件错误码段：1800-1899
const (
	ErrCodeMetricNameInvalid = 1801

	// ErrCodeMonitorStore 存储类错误统一码（段内 1801 之后的首个空号）：
	// 裸 gorm 错误经 errx.Wrap 携带分段码，替代此前裸返回与静默丢弃的落库/计数错误
	ErrCodeMonitorStore = 1802
)

// serviceBase 各子服务共用的数据访问句柄：显式注入的 db 优先，为 nil 时惰性回退底座全局库
// （包级单例构造早于底座建库，禁止在构造期捕获 GVA_DB）
type serviceBase struct {
	db   *gorm.DB
	repo repo.Repo
}

// dbh 当前会话：显式注入优先，否则底座全局库
func (b serviceBase) dbh() *gorm.DB {
	if b.db != nil {
		return b.db
	}
	return global.GVA_DB
}

// MonitorService 监控服务
type MonitorService struct{ serviceBase }

// Service 聚合出口
var Service = new(containerlessSvc)

type containerlessSvc struct {
	Monitor MonitorService
}
