// Agent 通道服务入口：各子服务共用的数据访问基座与存储错误码。

package service

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/global"
	"github.com/hequan2017/new-ops/server/plugin/agent/repo"
)

// ErrCodeAgentStore 存储类错误统一码（agent 已占 2001-2005；2000-2199 为 agent/org/aiops 共用段，
// 取其后首个空号）：裸 gorm 错误经 errx.Wrap 携带分段码，替代此前裸返回与静默丢弃的落库/计数错误
const ErrCodeAgentStore = 2006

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
