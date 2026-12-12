// Package service crossauth：跨域认证授权服务聚合
package service

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/global"
	"github.com/hequan2017/new-ops/server/plugin/crossauth/repo"
)

// ErrCodeCaStore 存储类错误统一码（crossauth 段 2900-2999 内首个未用码 2927）：
// 裸 gorm 错误经 errx.Wrap 携带分段码，替代此前裸返回与静默丢弃的落库/计数错误
const ErrCodeCaStore = 2927

// CaService crossauth 服务（依赖注入：db 为 nil 时惰性回退底座全局库——
// 包级单例构造早于底座建库，禁止在构造期捕获 GVA_DB）
type CaService struct {
	db   *gorm.DB
	repo repo.Repo
}

// NewCaService 构造：显式传 db 供单测内存库注入，生产传 nil
func NewCaService(db *gorm.DB) *CaService {
	return &CaService{db: db}
}

// dbh 当前会话：显式注入优先，否则底座全局库
func (s *CaService) dbh() *gorm.DB {
	if s.db != nil {
		return s.db
	}
	return global.GVA_DB
}

// CaApp 服务单例出口（crossauth 域服务聚合；api 层引用标识不变）
var CaApp = NewCaService(nil)
