package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// ---------- 人才预测 ----------

// EduTalentStatList 年度人才统计列表（year 升序，limit 上限）
func (Repo) EduTalentStatList(db *gorm.DB, limit int) ([]model.EduTalentStat, error) {
	var list []model.EduTalentStat
	err := db.Order("year ASC").Limit(limit).Find(&list).Error
	return list, err
}

// FindEduTalentStatByYear 按年度取统计行（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindEduTalentStatByYear(db *gorm.DB, year int) (*model.EduTalentStat, error) {
	var exist model.EduTalentStat
	err := db.Where("year = ?", year).First(&exist).Error
	return &exist, err
}

// UpdateEduTalentStatColumns 更新年度统计指定列（条件为主键，取自传入行）
func (Repo) UpdateEduTalentStatColumns(db *gorm.DB, stat *model.EduTalentStat, cols map[string]any) error {
	return db.Model(stat).Updates(cols).Error
}

// CreateEduTalentStat 落库年度统计
func (Repo) CreateEduTalentStat(db *gorm.DB, in *model.EduTalentStat) error {
	return db.Create(in).Error
}
