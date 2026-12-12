// Package repo crossauth 数据访问层：数据分级（只做查询与写库；关键词规则、分级/分类
// 白名单校验留在 service）。方法首参 db 为当前会话（全局库或事务 tx），
// 由 service 决定传入哪一个。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
)

// CreateClassify 落库分级结果
func (Repo) CreateClassify(db *gorm.DB, rec *model.CaDataClassify) error {
	return db.Create(rec).Error
}

// ClassifyList 分级结果列表（level/category 非空时过滤，白名单校验已由 service 完成；
// id 倒序，固定上限 500）
func (Repo) ClassifyList(db *gorm.DB, level, category string) ([]model.CaDataClassify, error) {
	q := db.Model(&model.CaDataClassify{})
	if level != "" {
		q = q.Where("level = ?", level)
	}
	if category != "" {
		q = q.Where("category = ?", category)
	}
	var list []model.CaDataClassify
	err := q.Order("id DESC").Limit(500).Find(&list).Error
	return list, err
}
