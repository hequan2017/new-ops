// 脚本库与变量组数据访问（对应 service/job_script.go）：
// 只做查询与写库，原样返回 gorm 错误；脚本/变量组校验与重名判定留在 service。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/job/model"
)

// ---------- 脚本库 ----------

// CountScriptByName 按名称查脚本数（重名校验；不存在返回 0）
func (Repo) CountScriptByName(db *gorm.DB, name string) (int64, error) {
	var count int64
	err := db.Model(&model.JobScript{}).Where("name = ?", name).Count(&count).Error
	return count, err
}

// CountScriptByNameNotID 按名称查脚本数（排除指定ID，更新期重名校验；不存在返回 0）
func (Repo) CountScriptByNameNotID(db *gorm.DB, name string, id uint) (int64, error) {
	var count int64
	err := db.Model(&model.JobScript{}).Where("name = ? AND id <> ?", name, id).Count(&count).Error
	return count, err
}

// FindScript 按ID取脚本（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindScript(db *gorm.DB, id uint) (*model.JobScript, error) {
	var sc model.JobScript
	err := db.First(&sc, id).Error
	return &sc, err
}

// CreateScript 落库脚本
func (Repo) CreateScript(db *gorm.DB, sc *model.JobScript) error {
	return db.Create(sc).Error
}

// CreateScriptVersion 落库脚本历史版本
func (Repo) CreateScriptVersion(db *gorm.DB, v *model.JobScriptVersion) error {
	return db.Create(v).Error
}

// UpdateScriptColumns 更新脚本指定列（条件为主键ID，记录不存在返回 0 行不报错）
func (Repo) UpdateScriptColumns(db *gorm.DB, id uint, cols map[string]any) error {
	return db.Model(&model.JobScript{}).Where("id = ?", id).Updates(cols).Error
}

// DeleteScriptVersions 删除脚本全部历史版本（联动删除；无匹配返回 0 行不报错）
func (Repo) DeleteScriptVersions(db *gorm.DB, scriptID uint) error {
	return db.Where("script_id = ?", scriptID).Delete(&model.JobScriptVersion{}).Error
}

// DeleteScript 删除脚本（无匹配返回 0 行不报错）
func (Repo) DeleteScript(db *gorm.DB, id uint) error {
	return db.Delete(&model.JobScript{}, id).Error
}

// JobScriptList 脚本列表（keyword 模糊名称/备注，language 精确过滤；id 倒序；无记录返回空列表）
func (Repo) JobScriptList(db *gorm.DB, keyword, language string) ([]*model.JobScript, error) {
	q := db.Model(&model.JobScript{})
	if keyword != "" {
		kw := "%" + keyword + "%"
		q = q.Where("name LIKE ? OR notes LIKE ?", kw, kw)
	}
	if language != "" {
		q = q.Where("language = ?", language)
	}
	var list []*model.JobScript
	err := q.Order("id DESC").Find(&list).Error
	return list, err
}

// scriptUseCountRow 脚本被批次引用计数扫描行
type scriptUseCountRow struct {
	ScriptID uint
	C        int64
}

// JobScriptUseCounts 脚本被执行批次引用计数（按 script_id 聚合；无引用的脚本不在结果中，service 取值为 0）
func (Repo) JobScriptUseCounts(db *gorm.DB, scriptIDs []uint) (map[uint]int64, error) {
	var rows []scriptUseCountRow
	err := db.Model(&model.JobExecRecord{}).
		Select("script_id, COUNT(*) AS c").
		Where("script_id IN ?", scriptIDs).
		Group("script_id").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	m := make(map[uint]int64, len(rows))
	for _, r := range rows {
		m[r.ScriptID] = r.C
	}
	return m, nil
}

// JobScriptVersionList 脚本历史版本（version 倒序，上限 50；无记录返回空列表）
func (Repo) JobScriptVersionList(db *gorm.DB, scriptID uint) ([]*model.JobScriptVersion, error) {
	var list []*model.JobScriptVersion
	err := db.Where("script_id = ?", scriptID).Order("version DESC").Limit(50).Find(&list).Error
	return list, err
}

// ---------- 变量组 ----------

// FindVarGroup 按ID取变量组（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindVarGroup(db *gorm.DB, id uint) (*model.JobVariableGroup, error) {
	var vg model.JobVariableGroup
	err := db.First(&vg, id).Error
	return &vg, err
}

// FindVarGroupAll 变量组全量（自动注入按资产组建索引用；无记录返回空列表）
func (Repo) FindVarGroupAll(db *gorm.DB) ([]model.JobVariableGroup, error) {
	var vgs []model.JobVariableGroup
	err := db.Find(&vgs).Error
	return vgs, err
}

// CountVarGroupByName 按名称查变量组数（重名校验；不存在返回 0）
func (Repo) CountVarGroupByName(db *gorm.DB, name string) (int64, error) {
	var count int64
	err := db.Model(&model.JobVariableGroup{}).Where("name = ?", name).Count(&count).Error
	return count, err
}

// CountVarGroupByNameNotID 按名称查变量组数（排除指定ID，更新期重名校验；不存在返回 0）
func (Repo) CountVarGroupByNameNotID(db *gorm.DB, name string, id uint) (int64, error) {
	var count int64
	err := db.Model(&model.JobVariableGroup{}).Where("name = ? AND id <> ?", name, id).Count(&count).Error
	return count, err
}

// CreateVarGroup 落库变量组
func (Repo) CreateVarGroup(db *gorm.DB, vg *model.JobVariableGroup) error {
	return db.Create(vg).Error
}

// UpdateVarGroupColumns 更新变量组指定列（条件为主键ID，Omit 主键防覆盖；记录不存在返回 0 行不报错）
func (Repo) UpdateVarGroupColumns(db *gorm.DB, id uint, cols map[string]any) error {
	return db.Model(&model.JobVariableGroup{}).Where("id = ?", id).Omit("ID").Updates(cols).Error
}

// DeleteVarGroup 删除变量组（无匹配返回 0 行不报错）
func (Repo) DeleteVarGroup(db *gorm.DB, id uint) error {
	return db.Delete(&model.JobVariableGroup{}, id).Error
}

// JobVarGroupList 变量组列表（keyword 模糊名称/备注；id 倒序；无记录返回空列表）
func (Repo) JobVarGroupList(db *gorm.DB, keyword string) ([]*model.JobVariableGroup, error) {
	q := db.Model(&model.JobVariableGroup{})
	if keyword != "" {
		kw := "%" + keyword + "%"
		q = q.Where("name LIKE ? OR notes LIKE ?", kw, kw)
	}
	var list []*model.JobVariableGroup
	err := q.Order("id DESC").Find(&list).Error
	return list, err
}
