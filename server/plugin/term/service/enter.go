// Package service term 插件服务组
package service

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/global"
	"github.com/hequan2017/new-ops/server/plugin/term/repo"
)

// ErrCodeTermStore 存储类错误统一码（term 已占 1101-1103，取其后首个空号）：
// 会话审计的落库/查询错误经 errx.Wrap 携带分段码，替代此前裸返回的 gorm 错误
const ErrCodeTermStore = 1104

// ServiceGroup term 插件服务组
type ServiceGroup struct {
	TermAuditService
	SftpService
}

var Service = new(ServiceGroup)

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
