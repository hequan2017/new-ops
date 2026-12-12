// Package service crossauth：角色模板（需求 3.7-5）
// 口径：内置基础权限 JSON 结构校验（纯函数：须为对象且含 grants 数组）；
// 模板 8 条种子按角色名幂等；查询 API（分类过滤）。
package service

import (
	"encoding/json"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（crossauth 段 2900-2999）
const ErrCodeCaRoleParam = 2908

// validatePermJSON 权限 JSON 校验（纯函数，测试锚点）：对象且显式含 grants 数组
func validatePermJSON(s string) error {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal([]byte(s), &probe); err != nil {
		return errx.Wrap(ErrCodeCaRoleParam, "权限须为 JSON 对象", err)
	}
	raw, ok := probe["grants"]
	if !ok {
		return errx.New(ErrCodeCaRoleParam, "权限 JSON 须显式含 grants 数组")
	}
	var grants []struct {
		Resource string   `json:"resource"`
		Actions  []string `json:"actions"`
	}
	if err := json.Unmarshal(raw, &grants); err != nil {
		return errx.Wrap(ErrCodeCaRoleParam, "grants 须为数组", err)
	}
	return nil
}

// SaveCaRoleTemplate 新建/更新模板（权限 JSON 校验）
func (s *CaService) SaveCaRoleTemplate(in *model.CaRoleTemplate) (*model.CaRoleTemplate, error) {
	if err := validatePermJSON(in.PermJSON); err != nil {
		return nil, err
	}
	exist, err := s.repo.FindCaRoleTemplateByName(s.dbh(), in.RoleName)
	if err == nil {
		if err := s.repo.UpdateCaRoleTemplateColumns(s.dbh(), exist, map[string]any{
			"category": in.Category, "perm_json": in.PermJSON, "description": in.Description,
		}); err != nil {
			return nil, errx.Wrap(ErrCodeCaStore, "更新角色模板失败", err)
		}
		return exist, nil
	}
	if err := s.repo.CreateCaRoleTemplate(s.dbh(), in); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "创建角色模板失败", err)
	}
	return in, nil
}

// GetCaRoleTemplates 模板列表（分类过滤）
func (s *CaService) GetCaRoleTemplates(category string) ([]model.CaRoleTemplate, error) {
	list, err := s.repo.CaRoleTemplateList(s.dbh(), category)
	if err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询角色模板失败", err)
	}
	return list, nil
}
