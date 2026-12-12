// 技能生态聚合数据访问：技能 CRUD 与启用技能装载。
// 只做查询与写库；类型白名单、定义解析校验与适配器注册留在 service。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// FindSkillList 技能列表（skillType/status 非空时分别过滤；id 升序；无数据返回空切片）
func (Repo) FindSkillList(db *gorm.DB, skillType, status string) ([]model.LlmopsSkill, error) {
	db = db.Model(&model.LlmopsSkill{})
	if skillType != "" {
		db = db.Where("type = ?", skillType)
	}
	if status != "" {
		db = db.Where("status = ?", status)
	}
	var list []model.LlmopsSkill
	err := db.Order("id").Find(&list).Error
	return list, err
}

// FindSkillEnabledList 启用中的技能全量（适配器批量装载用；无数据返回空切片）
func (Repo) FindSkillEnabledList(db *gorm.DB) ([]model.LlmopsSkill, error) {
	var list []model.LlmopsSkill
	err := db.Where("status = 'enabled'").Find(&list).Error
	return list, err
}

// CountSkillByName 统计同名技能数（excludeId>0 时排除自身，重名判断用）
func (Repo) CountSkillByName(db *gorm.DB, name string, excludeId uint) (int64, error) {
	var count int64
	q := db.Model(&model.LlmopsSkill{}).Where("name = ?", name)
	if excludeId > 0 {
		q = q.Where("id <> ?", excludeId)
	}
	err := q.Count(&count).Error
	return count, err
}

// FindSkillById 按主键取技能（不存在返回 gorm.ErrRecordNotFound，out 不变）
func (Repo) FindSkillById(db *gorm.DB, id uint, out *model.LlmopsSkill) error {
	return db.First(out, id).Error
}

// CreateSkill 落库技能（手动新建与包导入共用）
func (Repo) CreateSkill(db *gorm.DB, sk *model.LlmopsSkill) error {
	return db.Create(sk).Error
}

// UpdateSkillColumns 更新技能指定列（cols 列白名单由 service 构造；主键取自传入行）
func (Repo) UpdateSkillColumns(db *gorm.DB, sk *model.LlmopsSkill, cols map[string]any) error {
	return db.Model(sk).Updates(cols).Error
}

// DeleteSkill 按主键删除技能（软删除；返回影响行数，0 表示不存在）
func (Repo) DeleteSkill(db *gorm.DB, id uint) (int64, error) {
	res := db.Delete(&model.LlmopsSkill{}, id)
	return res.RowsAffected, res.Error
}
