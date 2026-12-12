// Package service crossauth：四级权限矩阵（需求 3.7-7）
// 口径：校-部门-用户-场景 四级 grant（* 通配）；校验=命中授权里"非通配维度数"
// 最具体者优先（同级并列默认拒绝）；纯函数可测。
package service

import (
	"strings"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（crossauth 段 2900-2999）
const ErrCodeCaMatrixParam = 2911

// specificity 非通配维度数（纯函数辅助）
func specificity(g model.CaPermGrant) int {
	n := 0
	for _, v := range []string{g.School, g.Dept, g.UserName, g.Scene} {
		if v != "*" && v != "" {
			n++
		}
	}
	return n
}

// matrixMatches 授权是否命中请求（纯函数辅助）
func matrixMatches(g model.CaPermGrant, school, dept, user, scene string) bool {
	match := func(pattern, val string) bool {
		return pattern == "*" || pattern == "" || pattern == val
	}
	return match(g.School, school) && match(g.Dept, dept) && match(g.UserName, user) && match(g.Scene, scene)
}

// matrixCheck 权限校验（纯函数，测试锚点）：最具体优先，无命中默认拒绝
func matrixCheck(grants []model.CaPermGrant, school, dept, user, scene string) (bool, int) {
	best := -1
	allowed := false
	for _, g := range grants {
		if !matrixMatches(g, school, dept, user, scene) {
			continue
		}
		sp := specificity(g)
		if sp > best {
			best = sp
			allowed = g.Allowed
		}
	}
	return allowed, best
}

// CheckCaMatrix 权限校验
func (s *CaService) CheckCaMatrix(school, dept, user, scene string) (map[string]any, error) {
	if strings.TrimSpace(scene) == "" {
		return nil, errx.New(ErrCodeCaMatrixParam, "场景必填")
	}
	grants, err := s.repo.CaPermGrantAll(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询权限授权失败", err)
	}
	allowed, level := matrixCheck(grants, school, dept, user, scene)
	return map[string]any{
		"allowed": allowed, "specificity": level,
		"reason": map[bool]string{true: "命中授权放行", false: "无命中或最具体授权拒绝"}[allowed],
	}, nil
}

// SaveCaPermGrant 保存授权
func (s *CaService) SaveCaPermGrant(in *model.CaPermGrant) (*model.CaPermGrant, error) {
	if strings.TrimSpace(in.Scene) == "" {
		return nil, errx.New(ErrCodeCaMatrixParam, "场景必填")
	}
	for _, v := range []string{in.School, in.Dept, in.UserName, in.Scene} {
		if strings.TrimSpace(v) == "" {
			inSchoolDefaults(in)
			break
		}
	}
	if err := s.repo.CreateCaPermGrant(s.dbh(), in); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "创建权限授权失败", err)
	}
	return in, nil
}

// inSchoolDefaults 空维度归一为通配（就地修正）
func inSchoolDefaults(in *model.CaPermGrant) {
	if strings.TrimSpace(in.School) == "" {
		in.School = "*"
	}
	if strings.TrimSpace(in.Dept) == "" {
		in.Dept = "*"
	}
	if strings.TrimSpace(in.UserName) == "" {
		in.UserName = "*"
	}
}

// GetCaPermGrants 授权列表（院校过滤）
func (s *CaService) GetCaPermGrants(school string) ([]model.CaPermGrant, error) {
	list, err := s.repo.CaPermGrantList(s.dbh(), school)
	if err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询权限授权失败", err)
	}
	return list, nil
}

// DeleteCaPermGrant 删除授权
func (s *CaService) DeleteCaPermGrant(id uint) error {
	rows, err := s.repo.DeleteCaPermGrant(s.dbh(), id)
	if err != nil {
		return errx.Wrap(ErrCodeCaStore, "删除权限授权失败", err)
	}
	if rows == 0 {
		return errx.New(ErrCodeCaMatrixParam, "授权不存在")
	}
	return nil
}
