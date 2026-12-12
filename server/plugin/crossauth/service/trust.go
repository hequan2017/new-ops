// Package service crossauth：身份互认规则库（需求 3.7-2）
// 口径：校验=身份精确匹配 + 资源包含匹配（规则 TargetResource 含查询资源即命中）
// + allowed 判定；多条命中时任一 allowed=true 即放行（白名单并集）；种子 8 条幂等。
package service

import (
	"fmt"
	"strings"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（crossauth 段 2900-2999）
const (
	ErrCodeCaTrustParam   = 2902
	ErrCodeCaTrustNotFound = 2903
)

// trustVerdict 互认判定（纯函数，测试锚点）
func trustVerdict(rules []model.CaTrustRule, identity, resource string) (bool, string) {
	if strings.TrimSpace(identity) == "" || strings.TrimSpace(resource) == "" {
		return false, "身份与资源必填"
	}
	allowed := false
	matched := 0
	for _, r := range rules {
		if r.HomeIdentity != identity {
			continue
		}
		if !strings.Contains(r.TargetResource, resource) && !strings.Contains(resource, r.TargetResource) {
			continue
		}
		matched++
		if r.Allowed {
			allowed = true
		}
	}
	if matched == 0 {
		return false, fmt.Sprintf("无匹配规则（身份 %s × 资源 %s）", identity, resource)
	}
	if !allowed {
		return false, "命中规则均为拒绝"
	}
	return true, fmt.Sprintf("命中 %d 条规则，互认放行", matched)
}

// CheckCaTrust 互认校验
func (s *CaService) CheckCaTrust(identity, resource string) (map[string]any, error) {
	rules, err := s.repo.CaTrustRuleAll(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询互认规则失败", err)
	}
	allow, reason := trustVerdict(rules, identity, resource)
	return map[string]any{"allowed": allow, "reason": reason}, nil
}

// SaveCaTrustRule 新建/更新规则
func (s *CaService) SaveCaTrustRule(in *model.CaTrustRule) (*model.CaTrustRule, error) {
	if strings.TrimSpace(in.HomeIdentity) == "" || strings.TrimSpace(in.TargetResource) == "" {
		return nil, errx.New(ErrCodeCaTrustParam, "本校身份与目标资源必填")
	}
	if in.ID > 0 {
		exist, err := s.repo.FindCaTrustRuleByID(s.dbh(), in.ID)
		if err != nil {
			return nil, errx.New(ErrCodeCaTrustNotFound, "规则不存在")
		}
		if err := s.repo.UpdateCaTrustRuleColumns(s.dbh(), exist, map[string]any{
			"home_identity": in.HomeIdentity, "target_resource": in.TargetResource,
			"scope": in.Scope, "allowed": in.Allowed, "remark": in.Remark,
		}); err != nil {
			return nil, errx.Wrap(ErrCodeCaStore, "更新互认规则失败", err)
		}
		return exist, nil
	}
	if err := s.repo.CreateCaTrustRule(s.dbh(), in); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "创建互认规则失败", err)
	}
	return in, nil
}

// GetCaTrustRules 规则列表（身份过滤）
func (s *CaService) GetCaTrustRules(identity string) ([]model.CaTrustRule, error) {
	list, err := s.repo.CaTrustRuleList(s.dbh(), identity)
	if err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询互认规则失败", err)
	}
	return list, nil
}

// DeleteCaTrustRule 删除规则
func (s *CaService) DeleteCaTrustRule(id uint) error {
	rows, err := s.repo.DeleteCaTrustRule(s.dbh(), id)
	if err != nil {
		return errx.Wrap(ErrCodeCaStore, "删除互认规则失败", err)
	}
	if rows == 0 {
		return errx.New(ErrCodeCaTrustNotFound, "规则不存在")
	}
	return nil
}
