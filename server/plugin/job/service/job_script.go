// Package service job 插件：脚本库与变量组服务
package service

import (
	"encoding/json"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/job/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 脚本库/变量组错误码（批量执行见 errors.go 1211-1214）
const (
	ErrCodeScriptNameRequired = 1201
	ErrCodeScriptDuplicate    = 1202
	ErrCodeScriptLangInvalid  = 1203
	ErrCodeScriptNotFound     = 1204
	ErrCodeVarGroupRequired   = 1205
	ErrCodeVarGroupDuplicate  = 1206
	ErrCodeVariablesInvalid   = 1207
	ErrCodeVarGroupInUse      = 1208
)

// ScriptService 脚本库服务
type ScriptService struct{ serviceBase }

// validateScript 脚本校验（纯逻辑）
func validateScript(sc *model.JobScript) error {
	if sc == nil || sc.Name == "" {
		return newJobErr(ErrCodeScriptNameRequired, "脚本名称不能为空")
	}
	if !model.ValidScriptLangs()[sc.Language] {
		return newJobErr(ErrCodeScriptLangInvalid, fmt.Sprintf("非法的脚本语言: %s", sc.Language))
	}
	return nil
}

// CreateScript 创建脚本（版本号 1）
func (s *ScriptService) CreateScript(sc *model.JobScript, operator string) error {
	if err := validateScript(sc); err != nil {
		return err
	}
	db := s.dbh()
	count, err := s.repo.CountScriptByName(db, sc.Name)
	if err != nil {
		return errx.Wrap(ErrCodeJobStore, "查询重名脚本失败", err)
	}
	if count > 0 {
		return newJobErr(ErrCodeScriptDuplicate, fmt.Sprintf("脚本已存在: %s", sc.Name))
	}
	sc.Version = 1
	return db.Transaction(func(tx *gorm.DB) error {
		if err := s.repo.CreateScript(tx, sc); err != nil {
			return errx.Wrap(ErrCodeJobStore, "创建脚本失败", err)
		}
		if err := s.repo.CreateScriptVersion(tx, &model.JobScriptVersion{ScriptID: sc.ID, Version: 1, Content: sc.Content, Operator: operator}); err != nil {
			return errx.Wrap(ErrCodeJobStore, "归档脚本初始版本失败", err)
		}
		return nil
	})
}

// UpdateScript 更新脚本（内容变更时版本递增并归档旧内容）
func (s *ScriptService) UpdateScript(sc *model.JobScript, operator string) error {
	if sc == nil || sc.ID == 0 || sc.Name == "" {
		return newJobErr(ErrCodeScriptNameRequired, "脚本ID与名称不能为空")
	}
	if !model.ValidScriptLangs()[sc.Language] {
		return newJobErr(ErrCodeScriptLangInvalid, fmt.Sprintf("非法的脚本语言: %s", sc.Language))
	}
	db := s.dbh()
	exist, err := s.repo.FindScript(db, sc.ID)
	if err != nil {
		return newJobErr(ErrCodeScriptNotFound, "脚本不存在")
	}
	count, err := s.repo.CountScriptByNameNotID(db, sc.Name, sc.ID)
	if err != nil {
		return errx.Wrap(ErrCodeJobStore, "查询重名脚本失败", err)
	}
	if count > 0 {
		return newJobErr(ErrCodeScriptDuplicate, fmt.Sprintf("脚本已存在: %s", sc.Name))
	}
	newVersion := exist.Version + 1
	return db.Transaction(func(tx *gorm.DB) error {
		if err := s.repo.UpdateScriptColumns(tx, sc.ID, map[string]any{
			"name": sc.Name, "language": sc.Language, "content": sc.Content,
			"version": newVersion, "notes": sc.Notes,
		}); err != nil {
			return errx.Wrap(ErrCodeJobStore, "更新脚本失败", err)
		}
		if err := s.repo.CreateScriptVersion(tx, &model.JobScriptVersion{ScriptID: sc.ID, Version: newVersion, Content: sc.Content, Operator: operator}); err != nil {
			return errx.Wrap(ErrCodeJobStore, "归档脚本版本失败", err)
		}
		return nil
	})
}

// DeleteScript 删除脚本（联动清版本表）
func (s *ScriptService) DeleteScript(id uint) error {
	return s.dbh().Transaction(func(tx *gorm.DB) error {
		if err := s.repo.DeleteScriptVersions(tx, id); err != nil {
			return errx.Wrap(ErrCodeJobStore, "清理脚本历史版本失败", err)
		}
		if err := s.repo.DeleteScript(tx, id); err != nil {
			return errx.Wrap(ErrCodeJobStore, "删除脚本失败", err)
		}
		return nil
	})
}

// GetScriptList 脚本列表（keyword 过滤，含 content 供执行页填充；附带批次引用计数）
func (s *ScriptService) GetScriptList(keyword, language string) (list []*model.JobScript, err error) {
	db := s.dbh()
	list, err = s.repo.JobScriptList(db, keyword, language)
	if err != nil {
		return list, errx.Wrap(ErrCodeJobStore, "查询脚本列表失败", err)
	}
	// 引用计数：一次 GROUP BY 聚合（批次创建时记录 script_id）；聚合失败不阻塞列表，计数显示 0
	if len(list) > 0 {
		ids := make([]uint, 0, len(list))
		for _, sc := range list {
			ids = append(ids, sc.ID)
		}
		if m, err := s.repo.JobScriptUseCounts(db, ids); err == nil {
			for _, sc := range list {
				sc.UseCount = int(m[sc.ID])
			}
		}
	}
	return list, nil
}

// GetScriptVersions 脚本历史版本
func (s *ScriptService) GetScriptVersions(scriptID uint) (list []*model.JobScriptVersion, err error) {
	list, err = s.repo.JobScriptVersionList(s.dbh(), scriptID)
	if err != nil {
		return list, errx.Wrap(ErrCodeJobStore, "查询脚本版本失败", err)
	}
	return list, nil
}

// VariableGroupService 变量组服务
type VariableGroupService struct{ serviceBase }

// validateVariableGroup 变量组校验（纯逻辑：名称必填、variables 为合法 JSON 数组）
func validateVariableGroup(vg *model.JobVariableGroup) error {
	if vg == nil || vg.Name == "" {
		return newJobErr(ErrCodeVarGroupRequired, "变量组名称不能为空")
	}
	if vg.Variables != "" {
		var arr []map[string]string
		if err := json.Unmarshal([]byte(vg.Variables), &arr); err != nil {
			return newJobErr(ErrCodeVariablesInvalid, "变量 JSON 格式不合法（应为 [{key,value}]）")
		}
	}
	return nil
}

// CreateVariableGroup 创建变量组（名称唯一）
func (s *VariableGroupService) CreateVariableGroup(vg *model.JobVariableGroup) error {
	if err := validateVariableGroup(vg); err != nil {
		return err
	}
	db := s.dbh()
	count, err := s.repo.CountVarGroupByName(db, vg.Name)
	if err != nil {
		return errx.Wrap(ErrCodeJobStore, "查询重名变量组失败", err)
	}
	if count > 0 {
		return newJobErr(ErrCodeVarGroupDuplicate, fmt.Sprintf("变量组已存在: %s", vg.Name))
	}
	if err := s.repo.CreateVarGroup(db, vg); err != nil {
		return errx.Wrap(ErrCodeJobStore, "创建变量组失败", err)
	}
	return nil
}

// DeleteVariableGroup 删除变量组（已被执行批次引用时拒绝，防误删破坏历史批次口径追溯）
func (s *VariableGroupService) DeleteVariableGroup(id uint) error {
	db := s.dbh()
	used, err := s.repo.CountJobRecordByVarGroup(db, id)
	if err != nil {
		return errx.Wrap(ErrCodeJobStore, "查询变量组引用失败", err)
	}
	if used > 0 {
		return newJobErr(ErrCodeVarGroupInUse, "该变量组已被执行批次引用，不能删除")
	}
	if err := s.repo.DeleteVarGroup(db, id); err != nil {
		return errx.Wrap(ErrCodeJobStore, "删除变量组失败", err)
	}
	return nil
}

// UpdateVariableGroup 更新变量组
func (s *VariableGroupService) UpdateVariableGroup(vg *model.JobVariableGroup) error {
	if vg == nil || vg.ID == 0 || vg.Name == "" {
		return newJobErr(ErrCodeVarGroupRequired, "变量组ID与名称不能为空")
	}
	if vg.Variables != "" {
		var arr []map[string]string
		if err := json.Unmarshal([]byte(vg.Variables), &arr); err != nil {
			return newJobErr(ErrCodeVariablesInvalid, "变量 JSON 格式不合法")
		}
	}
	db := s.dbh()
	count, err := s.repo.CountVarGroupByNameNotID(db, vg.Name, vg.ID)
	if err != nil {
		return errx.Wrap(ErrCodeJobStore, "查询重名变量组失败", err)
	}
	if count > 0 {
		return newJobErr(ErrCodeVarGroupDuplicate, fmt.Sprintf("变量组已存在: %s", vg.Name))
	}
	if err := s.repo.UpdateVarGroupColumns(db, vg.ID, map[string]any{
		"name": vg.Name, "variables": vg.Variables, "asset_group_id": vg.AssetGroupID, "notes": vg.Notes,
	}); err != nil {
		return errx.Wrap(ErrCodeJobStore, "更新变量组失败", err)
	}
	return nil
}

// GetVariableGroupList 变量组全量列表
func (s *VariableGroupService) GetVariableGroupList(keyword string) (list []*model.JobVariableGroup, err error) {
	list, err = s.repo.JobVarGroupList(s.dbh(), keyword)
	if err != nil {
		return list, errx.Wrap(ErrCodeJobStore, "查询变量组列表失败", err)
	}
	return list, nil
}

// RenderTemplate 变量渲染：把 content 中 {{key}} 占位替换为变量组对应值（纯逻辑，可单测）
func RenderTemplate(content string, variables string) (string, error) {
	if variables == "" {
		return content, nil
	}
	var arr []struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	if err := json.Unmarshal([]byte(variables), &arr); err != nil {
		return content, newJobErr(ErrCodeVariablesInvalid, "变量 JSON 格式不合法")
	}
	for _, kv := range arr {
		if kv.Key == "" {
			continue
		}
		content = strings.ReplaceAll(content, "{{"+kv.Key+"}}", kv.Value)
	}
	return content, nil
}
