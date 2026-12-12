// Package service crossauth：角色模板 DB 路径单测（data.OpenMemory 内存库注入：
// 权限 JSON 三类非法/新建落库/按角色名幂等更新/分类过滤列表）
package service

import (
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestRoleServiceDB 角色模板主流程（内存库）
func TestRoleServiceDB(t *testing.T) {
	s, db := newCaTestService(t, &model.CaRoleTemplate{})

	// 权限 JSON 三类非法 → 2908
	if _, err := s.SaveCaRoleTemplate(&model.CaRoleTemplate{RoleName: "x", PermJSON: "not-json"}); errx.CodeOf(err) != ErrCodeCaRoleParam {
		t.Fatalf("非法 JSON 应 2908，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveCaRoleTemplate(&model.CaRoleTemplate{RoleName: "x", PermJSON: `{"foo":1}`}); errx.CodeOf(err) != ErrCodeCaRoleParam {
		t.Fatalf("缺 grants 应 2908，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveCaRoleTemplate(&model.CaRoleTemplate{RoleName: "x", PermJSON: `{"grants":"x"}`}); errx.CodeOf(err) != ErrCodeCaRoleParam {
		t.Fatalf("grants 非数组应 2908，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 新建落库
	perm := `{"grants":[{"resource":"教学资源库","actions":["read"]}]}`
	first, err := s.SaveCaRoleTemplate(&model.CaRoleTemplate{RoleName: "跨校教师", Category: "教学", PermJSON: perm, Description: "教师基础权限"})
	if err != nil || first.ID == 0 {
		t.Fatalf("新建模板: err=%v id=%d", err, first.ID)
	}
	var row model.CaRoleTemplate
	if err := db.First(&row, first.ID).Error; err != nil || row.PermJSON != perm {
		t.Fatalf("模板应落库: err=%v row=%+v", err, row)
	}

	// 同角色名再存 → 幂等更新既有行（ID 不变）
	again, err := s.SaveCaRoleTemplate(&model.CaRoleTemplate{RoleName: "跨校教师", Category: "科研", PermJSON: perm, Description: "更新说明"})
	if err != nil {
		t.Fatalf("同名再存: %v", err)
	}
	if again.ID != first.ID {
		t.Fatalf("同名再存应复用既有行: first=%d again=%d", first.ID, again.ID)
	}
	if err := db.First(&row, first.ID).Error; err != nil || row.Category != "科研" || row.Description != "更新说明" {
		t.Fatalf("同名更新应落库: err=%v row=%+v", err, row)
	}

	// 第二个模板（科研分类）
	if _, err := s.SaveCaRoleTemplate(&model.CaRoleTemplate{RoleName: "跨校科研", Category: "科研", PermJSON: perm}); err != nil {
		t.Fatalf("新建第二个模板: %v", err)
	}

	// 列表：分类过滤。上一步同名另存已把首个模板改到科研分类，故科研分类 2 条（id 升序）、
	// 教学分类 0 条
	list, err := s.GetCaRoleTemplates("科研")
	if err != nil || len(list) != 2 || list[0].ID != first.ID {
		t.Fatalf("科研分类应 2 条且 id 升序: err=%v list=%+v", err, list)
	}
	if list, err = s.GetCaRoleTemplates("教学"); err != nil || len(list) != 0 {
		t.Fatalf("教学分类应 0 条: err=%v n=%d", err, len(list))
	}
	if list, err = s.GetCaRoleTemplates(""); err != nil || len(list) != 2 {
		t.Fatalf("不过滤应 2 条: err=%v n=%d", err, len(list))
	}
}
