// 技能包导入导出聚合数据访问：按 ID 批量取技能、既有技能全量、按名覆盖更新。
// 只做查询与写库；包解析、冲突规划与归型（extended）留在 service。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// FindSkillByIdList 按 ID 集合取技能（导出打包用；无数据返回空切片）
func (Repo) FindSkillByIdList(db *gorm.DB, ids []uint) ([]model.LlmopsSkill, error) {
	var list []model.LlmopsSkill
	err := db.Where("id IN ?", ids).Find(&list).Error
	return list, err
}

// FindSkillAll 技能全量（导入前冲突规划用；无数据返回空切片）
func (Repo) FindSkillAll(db *gorm.DB) ([]model.LlmopsSkill, error) {
	var list []model.LlmopsSkill
	err := db.Find(&list).Error
	return list, err
}

// UpdateSkillColumnsByName 按技能名更新指定列（包导入覆盖更新；技能不存在影响 0 行）
func (Repo) UpdateSkillColumnsByName(db *gorm.DB, name string, cols map[string]any) error {
	return db.Model(&model.LlmopsSkill{}).Where("name = ?", name).
		Updates(cols).Error
}
