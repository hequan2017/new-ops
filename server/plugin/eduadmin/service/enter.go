// Package service eduadmin：智慧校园行政运维服务聚合
package service

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/global"
	"github.com/hequan2017/new-ops/server/plugin/eduadmin/repo"
)

// ErrCodeEduStore 存储类错误统一码（eduadmin 段 2800-2899 内首个未用码 2841）：
// 裸 gorm 错误经 errx.Wrap 携带分段码，替代此前裸返回与静默丢弃的落库/计数错误
const ErrCodeEduStore = 2841

// EduadminService eduadmin 服务（依赖注入：db 为 nil 时惰性回退底座全局库——
// 包级单例构造早于底座建库，禁止在构造期捕获 GVA_DB）
type EduadminService struct {
	db   *gorm.DB
	repo repo.Repo
}

// NewEduadminService 构造：显式传 db 供单测内存库注入，生产传 nil
func NewEduadminService(db *gorm.DB) *EduadminService {
	return &EduadminService{db: db}
}

// dbh 当前会话：显式注入优先，否则底座全局库
func (s *EduadminService) dbh() *gorm.DB {
	if s.db != nil {
		return s.db
	}
	return global.GVA_DB
}

// EduadminApp 服务单例出口（eduadmin 域服务聚合；api 层引用标识不变）
var EduadminApp = NewEduadminService(nil)
