// Prompt 模板聚合数据访问：模板 CRUD、版本快照与级联删除。
// 只做查询与写库；重名校验、版本自增与事务编排留在 service。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// FindPromptTemplateList 模板列表（id 升序；无数据返回空切片）
func (Repo) FindPromptTemplateList(db *gorm.DB) ([]model.LlmopsPromptTemplate, error) {
	var list []model.LlmopsPromptTemplate
	err := db.Order("id").Find(&list).Error
	return list, err
}

// CountPromptTemplateByName 统计同名模板数（excludeId>0 时排除自身，重名判断用）
func (Repo) CountPromptTemplateByName(db *gorm.DB, name string, excludeId uint) (int64, error) {
	var count int64
	q := db.Model(&model.LlmopsPromptTemplate{}).Where("name = ?", name)
	if excludeId > 0 {
		q = q.Where("id <> ?", excludeId)
	}
	err := q.Count(&count).Error
	return count, err
}

// FindPromptTemplateById 按主键取模板（不存在返回 gorm.ErrRecordNotFound，out 不变；
// 优化入口与渲染入口复用同一查询）
func (Repo) FindPromptTemplateById(db *gorm.DB, id uint, out *model.LlmopsPromptTemplate) error {
	return db.First(out, id).Error
}

// CreatePromptTemplate 落库模板
func (Repo) CreatePromptTemplate(db *gorm.DB, tpl *model.LlmopsPromptTemplate) error {
	return db.Create(tpl).Error
}

// UpdatePromptTemplateColumns 更新模板指定列（cols 列白名单由 service 构造；主键取自传入行）
func (Repo) UpdatePromptTemplateColumns(db *gorm.DB, tpl *model.LlmopsPromptTemplate, cols map[string]any) error {
	return db.Model(tpl).Updates(cols).Error
}

// CreatePromptVersion 落库模板版本快照（更新事务内登记）
func (Repo) CreatePromptVersion(db *gorm.DB, v *model.LlmopsPromptVersion) error {
	return db.Create(v).Error
}

// FindPromptVersionListByTemplate 模板版本快照列表（version 倒序；无数据返回空切片）
func (Repo) FindPromptVersionListByTemplate(db *gorm.DB, templateId uint) ([]model.LlmopsPromptVersion, error) {
	var list []model.LlmopsPromptVersion
	err := db.Where("template_id = ?", templateId).Order("version desc").Find(&list).Error
	return list, err
}

// DeletePromptVersionByTemplateId 按模板删版本快照（删除事务内先删快照）
func (Repo) DeletePromptVersionByTemplateId(db *gorm.DB, templateId uint) error {
	return db.Where("template_id = ?", templateId).Delete(&model.LlmopsPromptVersion{}).Error
}

// DeletePromptTemplate 删除模板（传入已加载行，软删除；删除事务内后删模板）
func (Repo) DeletePromptTemplate(db *gorm.DB, tpl *model.LlmopsPromptTemplate) error {
	return db.Delete(tpl).Error
}
