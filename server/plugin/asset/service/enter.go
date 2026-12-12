// Package service asset：资产中心服务组（主机/机房/机柜/产品线/分组/凭据保险库）
package service

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/global"
	"github.com/hequan2017/new-ops/server/plugin/asset/repo"
)

// ErrCodeAssetStore 存储类错误统一码（asset 段 1000-1099 内首个未用码 1023）：
// 裸 gorm 错误经 errx.Wrap 携带分段码，替代此前裸返回与静默丢弃的落库/计数错误
const ErrCodeAssetStore = 1023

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

// ServiceGroup asset 插件服务组
type ServiceGroup struct {
	AssetHostService
	AssetRoomService
	AssetRackService
	AssetProductLineService
	AssetGroupService
	CredCredentialService
}

var Service = new(ServiceGroup)
