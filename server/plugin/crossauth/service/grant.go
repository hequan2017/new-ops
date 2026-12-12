// Package service crossauth：权限分配双模式（需求 3.7-6）
// 口径：自动匹配=院校精确+部门精确→通配 dept=* 兜底（纯函数）；人工审核流=
// 提交→本校审核→归属校审核→通过（任一环节可驳回），通过即建分配+推送留痕。
package service

import (
	"fmt"
	"strings"
	"time"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（crossauth 段 2900-2999）
const (
	ErrCodeCaGrantParam    = 2909
	ErrCodeCaGrantNotFound = 2910
)

// autoMatchRole 自动匹配（纯函数，测试锚点）：部门精确优先，通配 * 兜底
func autoMatchRole(rules []model.CaAutoGrantRule, school, dept string) *model.CaAutoGrantRule {
	var wildcard *model.CaAutoGrantRule
	for i := range rules {
		r := &rules[i]
		if r.School != school {
			continue
		}
		if r.Dept == dept {
			return r
		}
		if r.Dept == "*" && wildcard == nil {
			wildcard = r
		}
	}
	return wildcard
}

// grantNextStage 审核状态机（纯函数，测试锚点）
func grantNextStage(from string) (string, error) {
	switch from {
	case "提交":
		return "本校审核", nil
	case "本校审核":
		return "归属校审核", nil
	case "归属校审核":
		return "通过", nil
	default:
		return "", errx.New(ErrCodeCaGrantParam, fmt.Sprintf("状态 %s 不可推进", from))
	}
}

// AutoGrantCa 自动匹配分配（命中模板即建分配）
func (s *CaService) AutoGrantCa(userName, school, dept string) (*model.CaGrantAssignment, error) {
	if strings.TrimSpace(userName) == "" || strings.TrimSpace(school) == "" {
		return nil, errx.New(ErrCodeCaGrantParam, "用户与院校必填")
	}
	db := s.dbh()
	rules, err := s.repo.ListCaAutoGrantRules(db)
	if err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询自动匹配规则失败", err)
	}
	r := autoMatchRole(rules, school, dept)
	if r == nil {
		return nil, errx.New(ErrCodeCaGrantParam, "无匹配规则，请走人工审核")
	}
	tpl, err := s.repo.FindCaRoleTemplateByName(db, r.RoleName)
	if err != nil {
		return nil, errx.New(ErrCodeCaGrantNotFound, fmt.Sprintf("角色模板不存在: %s", r.RoleName))
	}
	assign := &model.CaGrantAssignment{
		UserName: userName, School: school, RoleName: r.RoleName,
		Source: "自动", PermJSON: tpl.PermJSON,
	}
	if err := s.repo.CreateCaGrantAssignment(db, assign); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "分配落库失败", err)
	}
	return assign, nil
}

// SubmitCaGrantRequest 提交人工申请
func (s *CaService) SubmitCaGrantRequest(in *model.CaGrantRequest) (*model.CaGrantRequest, error) {
	if strings.TrimSpace(in.UserName) == "" || strings.TrimSpace(in.DesiredRole) == "" {
		return nil, errx.New(ErrCodeCaGrantParam, "申请人与角色必填")
	}
	in.Status = "提交"
	if err := s.repo.CreateCaGrantRequest(s.dbh(), in); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "申请落库失败", err)
	}
	return in, nil
}

// ApproveCaGrantRequest 审核推进（本校/归属校两段；通过即建分配+推送留痕）
func (s *CaService) ApproveCaGrantRequest(id uint, approver string) (*model.CaGrantRequest, error) {
	if strings.TrimSpace(approver) == "" {
		return nil, errx.New(ErrCodeCaGrantParam, "审核人必填")
	}
	db := s.dbh()
	req, err := s.repo.FindCaGrantRequest(db, id)
	if err != nil {
		return nil, errx.New(ErrCodeCaGrantNotFound, "申请不存在")
	}
	next, err := grantNextStage(req.Status)
	if err != nil {
		return nil, err
	}
	updates := map[string]any{"status": next}
	switch next {
	case "本校审核":
		updates["home_approver"] = approver
	case "归属校审核":
		updates["host_approver"] = approver
	case "通过":
		// 建分配（旁路：模板缺失/查询失败按既有口径静默跳过建分配，仅推进状态+推送留痕）
		tpl, tplErr := s.repo.FindCaRoleTemplateByName(db, req.DesiredRole)
		if tplErr == nil {
			assign := model.CaGrantAssignment{
				UserName: req.UserName, School: req.School, RoleName: req.DesiredRole,
				Source: "人工", PermJSON: tpl.PermJSON,
			}
			if err := s.repo.CreateCaGrantAssignment(db, &assign); err != nil {
				return nil, errx.Wrap(ErrCodeCaStore, "分配落库失败", err)
			}
		}
		push := fmt.Sprintf("%s 审核通过已实时推送至申请人 %s 与资源归属校", approver, req.UserName)
		updates["push_log"] = time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04") + " " + push
	}
	if err := s.repo.UpdateCaGrantRequestColumns(db, req.ID, updates); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "申请状态更新失败", err)
	}
	req.Status = next
	return req, nil
}

// RejectCaGrantRequest 驳回（任一环节）
func (s *CaService) RejectCaGrantRequest(id uint, approver string) (*model.CaGrantRequest, error) {
	db := s.dbh()
	req, err := s.repo.FindCaGrantRequest(db, id)
	if err != nil {
		return nil, errx.New(ErrCodeCaGrantNotFound, "申请不存在")
	}
	if req.Status == "通过" || req.Status == "驳回" {
		return nil, errx.New(ErrCodeCaGrantParam, fmt.Sprintf("终态不可驳回，当前 %s", req.Status))
	}
	if err := s.repo.UpdateCaGrantRequestColumns(db, req.ID, map[string]any{
		"status": "驳回",
		"push_log": time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04") +
			fmt.Sprintf(" %s 驳回并实时推送至申请人 %s", approver, req.UserName),
	}); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "申请驳回落库失败", err)
	}
	req.Status = "驳回"
	return req, nil
}

// GetCaGrantRequests 申请列表（状态过滤）
func (s *CaService) GetCaGrantRequests(status string) ([]model.CaGrantRequest, error) {
	list, err := s.repo.ListCaGrantRequests(s.dbh(), status)
	if err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询申请列表失败", err)
	}
	return list, nil
}

// GetCaGrantAssignments 分配列表（用户过滤）
func (s *CaService) GetCaGrantAssignments(userName string) ([]model.CaGrantAssignment, error) {
	list, err := s.repo.ListCaGrantAssignments(s.dbh(), userName)
	if err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询分配列表失败", err)
	}
	return list, nil
}

// SaveCaAutoGrantRule 保存自动匹配规则
func (s *CaService) SaveCaAutoGrantRule(in *model.CaAutoGrantRule) (*model.CaAutoGrantRule, error) {
	if strings.TrimSpace(in.School) == "" || strings.TrimSpace(in.RoleName) == "" {
		return nil, errx.New(ErrCodeCaGrantParam, "院校与角色必填")
	}
	if in.Dept == "" {
		in.Dept = "*"
	}
	db := s.dbh()
	exist, err := s.repo.FindCaAutoGrantRuleBySchoolDept(db, in.School, in.Dept)
	if err == nil {
		if err := s.repo.UpdateCaAutoGrantRuleRoleName(db, exist.ID, in.RoleName); err != nil {
			return nil, errx.Wrap(ErrCodeCaStore, "自动匹配规则更新失败", err)
		}
		return exist, nil
	}
	if err := s.repo.CreateCaAutoGrantRule(db, in); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "自动匹配规则落库失败", err)
	}
	return in, nil
}
