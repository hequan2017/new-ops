// Package service crossauth：互认规则 DB 路径单测（data.OpenMemory 内存库注入：
// 参数校验/新建/更新守卫/身份过滤列表/删除存在性守卫/判定读库）
package service

import (
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestTrustServiceDB 互认规则主流程（内存库）
func TestTrustServiceDB(t *testing.T) {
	s, _ := newCaTestService(t, &model.CaTrustRule{})

	// 空库校验：无匹配默认拒绝
	out, err := s.CheckCaTrust("上海大学教师", "教学资源库")
	if err != nil {
		t.Fatalf("空库校验: %v", err)
	}
	if out["allowed"] != false {
		t.Fatalf("空库应默认拒绝: %v", out)
	}

	// 参数缺失 → 2902
	if _, err := s.SaveCaTrustRule(&model.CaTrustRule{HomeIdentity: "  ", TargetResource: "x"}); errx.CodeOf(err) != ErrCodeCaTrustParam {
		t.Fatalf("身份缺失应 2902，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 新建两条规则（放行 + 拒绝）
	allow, err := s.SaveCaTrustRule(&model.CaTrustRule{HomeIdentity: "上海大学教师", TargetResource: "合作高校教学资源库", Scope: "教学", Allowed: true})
	if err != nil || allow.ID == 0 {
		t.Fatalf("新建放行规则: err=%v id=%d", err, allow.ID)
	}
	deny, err := s.SaveCaTrustRule(&model.CaTrustRule{HomeIdentity: "上海大学学生", TargetResource: "合作高校算力平台", Allowed: false})
	if err != nil || deny.ID == 0 {
		t.Fatalf("新建拒绝规则: err=%v id=%d", err, deny.ID)
	}

	// 判定：教师放行（资源包含命中）、学生拒绝
	if out, err = s.CheckCaTrust("上海大学教师", "教学资源库"); err != nil || out["allowed"] != true {
		t.Fatalf("教师应放行: err=%v out=%v", err, out)
	}
	if out, err = s.CheckCaTrust("上海大学学生", "算力平台"); err != nil || out["allowed"] != false {
		t.Fatalf("学生应拒绝: err=%v out=%v", err, out)
	}

	// 更新不存在的规则 → 2903
	miss := &model.CaTrustRule{HomeIdentity: "校外身份", TargetResource: "x"}
	miss.ID = 999
	if _, err := s.SaveCaTrustRule(miss); errx.CodeOf(err) != ErrCodeCaTrustNotFound {
		t.Fatalf("更新不存在规则应 2903，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 更新既有规则（改为放行算力）
	upd := &model.CaTrustRule{HomeIdentity: "上海大学学生", TargetResource: "合作高校算力平台", Allowed: true, Remark: "互认扩面"}
	upd.ID = deny.ID
	if _, err := s.SaveCaTrustRule(upd); err != nil {
		t.Fatalf("更新既有规则: %v", err)
	}

	// 列表：身份过滤
	list, err := s.GetCaTrustRules("上海大学学生")
	if err != nil || len(list) != 1 {
		t.Fatalf("身份过滤应 1 条: err=%v n=%d", err, len(list))
	}
	if list[0].Allowed != true || list[0].Remark != "互认扩面" {
		t.Fatalf("更新应落库: %+v", list[0])
	}
	if list, err = s.GetCaTrustRules(""); err != nil || len(list) != 2 {
		t.Fatalf("不过滤应 2 条: err=%v n=%d", err, len(list))
	}

	// 删除：成功后再删 → 2903
	if err := s.DeleteCaTrustRule(allow.ID); err != nil {
		t.Fatalf("删除规则: %v", err)
	}
	if err := s.DeleteCaTrustRule(allow.ID); errx.CodeOf(err) != ErrCodeCaTrustNotFound {
		t.Fatalf("重复删除应 2903，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if list, err = s.GetCaTrustRules(""); err != nil || len(list) != 1 {
		t.Fatalf("删除后应剩 1 条: err=%v n=%d", err, len(list))
	}
}
