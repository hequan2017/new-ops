// Package service 白泽数据库工单服务聚合
package service

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/global"
	"github.com/hequan2017/new-ops/server/plugin/dbops/repo"
)

// 错误码（dbops 段 1700-1799；1709-1710 见 inception.go）
const (
	ErrCodeInstNameRequired   = 1701
	ErrCodeInstDuplicate      = 1702
	ErrCodeInstAddrInvalid    = 1703
	ErrCodeInstNotFound       = 1704
	ErrCodeInstOffline        = 1705
	ErrCodeOrderInvalid       = 1706
	ErrCodeOrderNotFound      = 1707
	ErrCodeAuditNotConfigured = 1708
)

// ErrCodeDbopsStore 存储类错误统一码（dbops 段内首个未用码 1711）：裸 gorm/crypto 错误经
// errx.Wrap 携带分段码，替代此前 typed dbopsError 之外裸返回与静默丢弃的落库/计数错误
const ErrCodeDbopsStore = 1711

// DbopsService 服务出口（依赖注入：db 为 nil 时惰性回退底座全局库——
// 包级单例与 api 层零值实例构造早于底座建库，禁止在构造期捕获 GVA_DB）
type DbopsService struct {
	db   *gorm.DB
	repo repo.Repo
}

// NewDbopsService 构造：显式传 db 供单测内存库注入，生产传 nil
func NewDbopsService(db *gorm.DB) *DbopsService {
	return &DbopsService{db: db}
}

// dbh 当前会话：显式注入优先，否则底座全局库
func (s *DbopsService) dbh() *gorm.DB {
	if s.db != nil {
		return s.db
	}
	return global.GVA_DB
}

// DbopsServiceI 服务单例出口（plugin 启动清扫入口）
var DbopsServiceI = NewDbopsService(nil)
