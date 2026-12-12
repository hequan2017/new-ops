// Package service llmops：Prompt 工程（要求(7)）——模板管理 + 变量占位符解析
// 口径：占位符 {{var}}（名称须为字母/下划线开头，容忍空白）；版本自增快照（G02 渲染面）。
package service

import (
	"regexp"
	"strings"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（llmops 段续用）
const (
	ErrCodePromptNotFound = 2294
	ErrCodePromptNameDup  = 2295
	ErrCodePromptVarMiss  = 2296
)

var reTemplateVar = regexp.MustCompile(`\{\{\s*([a-zA-Z_][a-zA-Z0-9_]*)\s*\}\}`)

// ExtractTemplateVars 抽取模板变量（去重保序，纯函数，测试锚点）
func ExtractTemplateVars(content string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range reTemplateVar.FindAllStringSubmatch(content, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	return out
}

// ValidateTemplateVars 变量齐备校验（纯函数：缺失列清单）
func ValidateTemplateVars(content string, vars map[string]string) error {
	var missing []string
	for _, v := range ExtractTemplateVars(content) {
		if _, ok := vars[v]; !ok {
			missing = append(missing, v)
		}
	}
	if len(missing) > 0 {
		return codeErrf(ErrCodePromptVarMiss, "缺少变量: %s", strings.Join(missing, ","))
	}
	return nil
}

// GetPrompts 模板列表
func (s *LlmopsServiceStruct) GetPrompts() ([]model.LlmopsPromptTemplate, error) {
	list, err := s.repo.FindPromptTemplateList(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "查询模板列表失败", err)
	}
	return list, nil
}

// SavePrompt 新建/更新模板（更新版本自增并快照旧内容）
func (s *LlmopsServiceStruct) SavePrompt(in *model.LlmopsPromptTemplate) (*model.LlmopsPromptTemplate, error) {
	if in == nil || strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.Content) == "" {
		return nil, codeErr(ErrCodePromptNotFound, "模板名与内容必填")
	}
	count, err := s.repo.CountPromptTemplateByName(s.dbh(), in.Name, in.ID)
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "查询模板重名失败", err)
	}
	if count > 0 {
		return nil, codeErr(ErrCodePromptNameDup, "模板名已存在")
	}
	if in.ID > 0 {
		var tpl model.LlmopsPromptTemplate
		if err := s.repo.FindPromptTemplateById(s.dbh(), in.ID, &tpl); err != nil {
			return nil, codeErr(ErrCodePromptNotFound, "模板不存在")
		}
		newVer := tpl.Version + 1
		// 旧版须在更新前留存：Updates 会把新值回写到 tpl，更新后再取归档到的就是新版
		oldVer, oldContent := tpl.Version, tpl.Content
		err := s.dbh().Transaction(func(tx *gorm.DB) error {
			if err := s.repo.UpdatePromptTemplateColumns(tx, &tpl, map[string]any{
				"name": in.Name, "content": in.Content, "desc": in.Desc, "version": newVer,
			}); err != nil {
				return err
			}
			return s.repo.CreatePromptVersion(tx, &model.LlmopsPromptVersion{TemplateId: tpl.ID, Version: oldVer, Content: oldContent})
		})
		if err != nil {
			return nil, errx.Wrap(ErrCodeLlmopsStore, "保存模板失败", err)
		}
		tpl.Content, tpl.Version = in.Content, newVer
		return &tpl, nil
	}
	in.Version = 1
	if err := s.repo.CreatePromptTemplate(s.dbh(), in); err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "创建模板失败", err)
	}
	return in, nil
}

// DeletePrompt 删除模板（级联删版本快照）
func (s *LlmopsServiceStruct) DeletePrompt(id uint) error {
	var tpl model.LlmopsPromptTemplate
	if err := s.repo.FindPromptTemplateById(s.dbh(), id, &tpl); err != nil {
		return codeErr(ErrCodePromptNotFound, "模板不存在")
	}
	err := s.dbh().Transaction(func(tx *gorm.DB) error {
		if err := s.repo.DeletePromptVersionByTemplateId(tx, id); err != nil {
			return err
		}
		return s.repo.DeletePromptTemplate(tx, &tpl)
	})
	if err != nil {
		return errx.Wrap(ErrCodeLlmopsStore, "删除模板失败", err)
	}
	return nil
}

// GetPromptVersions 版本快照列表
func (s *LlmopsServiceStruct) GetPromptVersions(templateId uint) ([]model.LlmopsPromptVersion, error) {
	list, err := s.repo.FindPromptVersionListByTemplate(s.dbh(), templateId)
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "查询模板版本失败", err)
	}
	return list, nil
}
