// Package service 白泽容器管理：应用模板化一键部署（M8 C3）
// 模板 = compose 内容 + {{参数}} 占位；部署 = 渲染 → 复用 Compose CreateComposeProject（校验+up）→ 实例留档。
package service

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/container/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码接续 1411（portforward）
const (
	ErrCodeTplInvalid  = 1412
	ErrCodeTplNotFound = 1413
)

// 模板占位符：{{key}}（key 字母数字下划线，容忍两侧空白）
var tplPlaceholderReg = regexp.MustCompile(`\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}`)

// ParamDef 参数定义（ParamsSchema JSON 数组元素）
type ParamDef struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Default  string `json:"default"`
	Required bool   `json:"required"`
}

// ParseParamsSchema 解析参数定义（纯函数；空 schema 合法）
func ParseParamsSchema(raw string) ([]ParamDef, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []ParamDef{}, nil
	}
	var defs []ParamDef
	if err := json.Unmarshal([]byte(raw), &defs); err != nil {
		return nil, fmt.Errorf("参数定义非合法 JSON 数组: %w", err)
	}
	seen := map[string]bool{}
	for _, d := range defs {
		if d.Key == "" || seen[d.Key] {
			return nil, fmt.Errorf("参数定义存在空 key 或重复 key: %q", d.Key)
		}
		if !tplPlaceholderReg.MatchString("{{" + d.Key + "}}") {
			return nil, fmt.Errorf("参数 key 非法（仅字母数字下划线，字母开头）: %q", d.Key)
		}
		seen[d.Key] = true
	}
	return defs, nil
}

// renderComposeTpl 参数渲染（纯函数）：全部占位符必须有对应参数值（default 兜底），多余参数报错防错配
func renderComposeTpl(tpl string, schema []ParamDef, params map[string]string) (string, error) {
	merged := map[string]string{}
	for _, d := range schema {
		v, ok := params[d.Key]
		if !ok || v == "" {
			v = d.Default
		}
		if v == "" {
			if d.Required {
				return "", fmt.Errorf("必填参数缺失: %s", d.Key)
			}
			continue
		}
		merged[d.Key] = v
	}
	// 参数集外键（模板里有占位但 schema 未定义/未传值）
	var unknown []string
	for _, m := range tplPlaceholderReg.FindAllStringSubmatch(tpl, -1) {
		key := m[1]
		if _, ok := merged[key]; !ok {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return "", fmt.Errorf("模板占位符缺少参数定义或取值: %s", strings.Join(unknown, ", "))
	}
	return tplPlaceholderReg.ReplaceAllStringFunc(tpl, func(m string) string {
		sub := tplPlaceholderReg.FindStringSubmatch(m)
		return merged[sub[1]]
	}), nil
}

// GetAppTemplates 模板列表
func (s *ComposeService) GetAppTemplates() ([]model.DockerAppTemplate, error) {
	list, err := s.repo.AppTemplateList(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeCtStore, "查询应用模板列表失败", err)
	}
	return list, nil
}

// SaveAppTemplate 保存模板（schema 校验 + compose 模板非空）
func (s *ComposeService) SaveAppTemplate(t *model.DockerAppTemplate) error {
	if t == nil || strings.TrimSpace(t.Name) == "" || strings.TrimSpace(t.ComposeTpl) == "" {
		return newCtErr(ErrCodeTplInvalid, "模板名与 compose 内容不能为空")
	}
	if _, err := ParseParamsSchema(t.ParamsSchema); err != nil {
		return newCtErr(ErrCodeTplInvalid, err.Error())
	}
	if t.ID > 0 {
		if err := s.repo.UpdateAppTemplateColumns(s.dbh(), t.ID, map[string]any{
			"name": t.Name, "category": t.Category, "description": t.Description,
			"compose_tpl": t.ComposeTpl, "params_schema": t.ParamsSchema, "notes": t.Notes,
		}); err != nil {
			return errx.Wrap(ErrCodeCtStore, "更新应用模板失败", err)
		}
		return nil
	}
	count, err := s.repo.CountAppTemplateByName(s.dbh(), t.Name)
	if err != nil {
		return errx.Wrap(ErrCodeCtStore, "查询应用模板重名失败", err)
	}
	if count > 0 {
		return newCtErr(ErrCodeEpDuplicate, "模板名已存在: "+t.Name)
	}
	if err := s.repo.CreateAppTemplate(s.dbh(), t); err != nil {
		return errx.Wrap(ErrCodeCtStore, "创建应用模板失败", err)
	}
	return nil
}

// DeleteAppTemplate 删除模板（实例留快照不受影响）
func (s *ComposeService) DeleteAppTemplate(id uint) error {
	if err := s.repo.DeleteAppTemplate(s.dbh(), id); err != nil {
		return errx.Wrap(ErrCodeCtStore, "删除应用模板失败", err)
	}
	return nil
}

// DeployFromTemplate 一键部署：渲染 → 建 compose 项目（校验+up）→ 实例留档
func (s *ComposeService) DeployFromTemplate(templateID, endpointID uint, projectName string,
	params map[string]string, operator string) (*model.DockerComposeProject, error) {
	tpl, err := s.repo.FindAppTemplate(s.dbh(), templateID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, newCtErr(ErrCodeTplNotFound, "应用模板不存在")
		}
		return nil, errx.Wrap(ErrCodeCtStore, "查询应用模板失败", err)
	}
	schema, err := ParseParamsSchema(tpl.ParamsSchema)
	if err != nil {
		return nil, newCtErr(ErrCodeTplInvalid, err.Error())
	}
	content, rerr := renderComposeTpl(tpl.ComposeTpl, schema, params)
	if rerr != nil {
		return nil, newCtErr(ErrCodeTplInvalid, "模板渲染失败: "+rerr.Error())
	}
	proj, err := s.CreateComposeProject(projectName, endpointID, content, operator, "来自模板: "+tpl.Name)
	if err != nil {
		return nil, err
	}
	paramsJSON, _ := json.Marshal(params)
	now := time.Now()
	inst := &model.DockerAppInstance{
		ProjectName: projectName, TemplateID: tpl.ID, TemplateName: tpl.Name,
		EndpointID: endpointID, Params: string(paramsJSON), CreatedBy: operator, DeployedAt: &now,
	}
	// 旁路登记：部署实例留档为尽力而为，失败不影响部署结果返回
	if exist, ierr := s.repo.FindAppInstanceByProjectName(s.dbh(), projectName); ierr == nil {
		_ = s.repo.UpdateAppInstanceColumns(s.dbh(), exist, map[string]any{
			"template_id": inst.TemplateID, "template_name": inst.TemplateName,
			"endpoint_id": inst.EndpointID, "params": inst.Params, "deployed_at": now,
		})
	} else {
		_ = s.repo.CreateAppInstance(s.dbh(), inst)
	}
	return proj, nil
}

// GetAppInstances 模板部署实例列表（联 compose 项目状态）
func (s *ComposeService) GetAppInstances() ([]map[string]any, error) {
	list, err := s.repo.AppInstanceList(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeCtStore, "查询应用实例列表失败", err)
	}
	out := make([]map[string]any, 0, len(list))
	for _, it := range list {
		row := map[string]any{
			"ID": it.ID, "projectName": it.ProjectName, "templateId": it.TemplateID,
			"templateName": it.TemplateName, "endpointId": it.EndpointID,
			"params": it.Params, "createdBy": it.CreatedBy, "deployedAt": it.DeployedAt,
			"composeStatus": "已删除",
		}
		// 粗分支保持原样：任何读库错误都按项目已删除展示（既有问题，未改）
		if proj, perr := s.repo.FindComposeProjectByName(s.dbh(), it.ProjectName); perr == nil {
			row["composeStatus"] = proj.Status
			row["composeProjectId"] = proj.ID
		}
		out = append(out, row)
	}
	return out, nil
}
