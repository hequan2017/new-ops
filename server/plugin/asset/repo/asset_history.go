// Package repo asset：主机资产变更历史数据访问（包说明见 repo.go）。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/asset/model"
)

// CreateHostHistory 落库一条主机资产变更历史
func (Repo) CreateHostHistory(db *gorm.DB, row *model.AssetHostHistory) error {
	return db.Create(row).Error
}

// HostHistoryPage 主机变更历史分页（host_id 过滤，id 倒序 = 新→旧）：
// 无记录返回空列表与 total=0；paginate 为 GVA 标准分页 scope（info.Paginate()）
func (Repo) HostHistoryPage(db *gorm.DB, hostID uint, paginate func(*gorm.DB) *gorm.DB) ([]*model.AssetHostHistory, int64, error) {
	q := db.Model(&model.AssetHostHistory{}).Where("host_id = ?", hostID)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []*model.AssetHostHistory
	err := q.Scopes(paginate).Order("id DESC").Find(&list).Error
	return list, total, err
}

// CreateHostHistories 批量写入主机变更历史（失败返回 gorm 错误）
func (Repo) CreateHostHistories(db *gorm.DB, histories []model.AssetHostHistory) error {
	return db.Create(&histories).Error
}
