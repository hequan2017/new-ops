// Package service oplib：算子库服务聚合（算子注册/执行/编排）
package service

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/global"
	"github.com/hequan2017/new-ops/server/plugin/oplib/repo"
)

// 内置算子入参错误码（原 builtins.go 内联 "[2305]" 等字面量提升为具名；oplib 段 2300-2399）
const (
	ErrCodeOpData     = 2305 // data 入参非对象数组 / CSV 解析失败
	ErrCodeOpRegex    = 2306 // 正则入参非法
	ErrCodeOpCaseMode = 2307 // 大小写归一 mode 非法
)

// ErrCodeOpStore 存储类错误统一码（oplib 段内首个未用码 2313）：裸 gorm 错误经 errx.Wrap
// 携带分段码，替代此前裸返回的落库错误与 2 处静默丢弃的重名计数错误
const ErrCodeOpStore = 2313

// OplibService oplib 服务（依赖注入：db 为 nil 时惰性回退底座全局库——
// 包级单例构造早于底座建库，禁止在构造期捕获 GVA_DB）
type OplibService struct {
	db   *gorm.DB
	repo repo.Repo
}

// NewOplibService 构造：显式传 db 供单测内存库注入，生产传 nil
func NewOplibService(db *gorm.DB) *OplibService {
	return &OplibService{db: db}
}

// dbh 当前会话：显式注入优先，否则底座全局库
func (s *OplibService) dbh() *gorm.DB {
	if s.db != nil {
		return s.db
	}
	return global.GVA_DB
}

// OplibApp 服务单例出口（算子域服务聚合；exam 实操题经此调用 ExecuteOperator）
var OplibApp = NewOplibService(nil)
