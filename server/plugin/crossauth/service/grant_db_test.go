// Package service crossauth：权限分配 DB 路径单测（newCaTestService 内存库：规则保存幂等/
// 自动匹配与模板缺失/审核推进状态机/通过建分配/驳回守卫/列表过滤）
package service

import (
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestCaGrantAutoDB 自动匹配分配（内存库）
func TestCaGrantAutoDB(t *testing.T) {
	s, db := newCaTestService(t, &model.CaAutoGrantRule{}, &model.CaRoleTemplate{}, &model.CaGrantRequest{}, &model.CaGrantAssignment{})

	// 规则保存：必填 2909 / dept 缺省通配 * / 同键幂等更新
	if _, err := s.SaveCaAutoGrantRule(&model.CaAutoGrantRule{School: " ", RoleName: "跨校教师"}); errx.CodeOf(err) != ErrCodeCaGrantParam {
		t.Fatalf("空院校应 2909，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveCaAutoGrantRule(&model.CaAutoGrantRule{School: "上海大学", RoleName: " "}); errx.CodeOf(err) != ErrCodeCaGrantParam {
		t.Fatalf("空角色应 2909，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveCaAutoGrantRule(&model.CaAutoGrantRule{School: "上海大学", Dept: "计算机学院", RoleName: "跨校科研人员"}); err != nil {
		t.Fatalf("保存精确规则: %v", err)
	}
	w, err := s.SaveCaAutoGrantRule(&model.CaAutoGrantRule{School: "上海大学", RoleName: "跨校教师(教学)"})
	if err != nil || w.Dept != "*" {
		t.Fatalf("dept 缺省应通配 *: err=%v rule=%+v", err, w)
	}
	if _, err := s.SaveCaAutoGrantRule(&model.CaAutoGrantRule{School: "上海大学", Dept: "计算机学院", RoleName: "跨校科研人员(改)"}); err != nil {
		t.Fatalf("同键更新: %v", err)
	}
	var cnt int64
	if err := db.Model(&model.CaAutoGrantRule{}).Where("school = ? AND dept = ?", "上海大学", "计算机学院").Count(&cnt).Error; err != nil || cnt != 1 {
		t.Fatalf("同键规则应仍 1 行: err=%v cnt=%d", err, cnt)
	}
	var rrow model.CaAutoGrantRule
	if err := db.Where("school = ? AND dept = ?", "上海大学", "计算机学院").First(&rrow).Error; err != nil || rrow.RoleName != "跨校科研人员(改)" {
		t.Fatalf("规则更新未落库: err=%v row=%+v", err, rrow)
	}

	// 自动分配：必填 2909 / 无匹配 2909 / 模板缺失 2910
	if _, err := s.AutoGrantCa(" ", "上海大学", "计算机学院"); errx.CodeOf(err) != ErrCodeCaGrantParam {
		t.Fatalf("空用户应 2909，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	_, err = s.AutoGrantCa("张三", "复旦大学", "计算机学院")
	wantCaCode(t, "无匹配规则", err, ErrCodeCaGrantParam)
	_, err = s.AutoGrantCa("张三", "上海大学", "计算机学院")
	wantCaCode(t, "模板缺失", err, ErrCodeCaGrantNotFound)

	// 建模板后命中精确规则；dept 未命中走通配兜底
	tpl := &model.CaRoleTemplate{RoleName: "跨校科研人员(改)", Category: "科研", PermJSON: `{"perm":"research"}`}
	if err := db.Create(tpl).Error; err != nil {
		t.Fatalf("造模板: %v", err)
	}
	if err := db.Create(&model.CaRoleTemplate{RoleName: "跨校教师(教学)", Category: "教学", PermJSON: `{"perm":"teach"}`}).Error; err != nil {
		t.Fatalf("造通配模板: %v", err)
	}
	assign, err := s.AutoGrantCa("张三", "上海大学", "计算机学院")
	if err != nil || assign.ID == 0 || assign.Source != "自动" || assign.RoleName != "跨校科研人员(改)" || assign.PermJSON != `{"perm":"research"}` {
		t.Fatalf("精确部门分配不符: err=%v assign=%+v", err, assign)
	}
	wild, err := s.AutoGrantCa("李四", "上海大学", "外国语学院")
	if err != nil || wild.RoleName != "跨校教师(教学)" || wild.PermJSON != `{"perm":"teach"}` {
		t.Fatalf("通配兜底分配不符: err=%v assign=%+v", err, wild)
	}
}

// TestCaGrantApproveDB 人工审核流（内存库）：推进状态机/通过建分配/驳回守卫/列表过滤
func TestCaGrantApproveDB(t *testing.T) {
	s, db := newCaTestService(t, &model.CaAutoGrantRule{}, &model.CaRoleTemplate{}, &model.CaGrantRequest{}, &model.CaGrantAssignment{})

	// 提交：必填 2909 / 落库置「提交」
	if _, err := s.SubmitCaGrantRequest(&model.CaGrantRequest{UserName: " ", DesiredRole: "跨校教师(教学)"}); errx.CodeOf(err) != ErrCodeCaGrantParam {
		t.Fatalf("空申请人应 2909，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	req1, err := s.SubmitCaGrantRequest(&model.CaGrantRequest{UserName: "王五", School: "上海大学", DesiredRole: "跨校教师(教学)"})
	if err != nil || req1.ID == 0 || req1.Status != "提交" {
		t.Fatalf("提交申请: err=%v req=%+v", err, req1)
	}

	// 审核：必填 2909 / 不存在 2910
	if _, err := s.ApproveCaGrantRequest(req1.ID, " "); errx.CodeOf(err) != ErrCodeCaGrantParam {
		t.Fatalf("空审核人应 2909，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.ApproveCaGrantRequest(9999, "审核员"); errx.CodeOf(err) != ErrCodeCaGrantNotFound {
		t.Fatalf("申请不存在应 2910，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 推进链：提交→本校审核→归属校审核→通过（通过即建分配+推送留痕）
	ar1, err := s.ApproveCaGrantRequest(req1.ID, "甲")
	if err != nil || ar1.Status != "本校审核" {
		t.Fatalf("推进本校审核: err=%v req=%+v", err, ar1)
	}
	ar2, err := s.ApproveCaGrantRequest(req1.ID, "乙")
	if err != nil || ar2.Status != "归属校审核" {
		t.Fatalf("推进归属校审核: err=%v req=%+v", err, ar2)
	}
	tpl := &model.CaRoleTemplate{RoleName: "跨校教师(教学)", PermJSON: `{"perm":"teach"}`}
	if err := db.Create(tpl).Error; err != nil {
		t.Fatalf("造模板: %v", err)
	}
	ar3, err := s.ApproveCaGrantRequest(req1.ID, "丙")
	if err != nil || ar3.Status != "通过" {
		t.Fatalf("推进通过: err=%v req=%+v", err, ar3)
	}
	var assign model.CaGrantAssignment
	if err := db.Where("user_name = ? AND source = ?", "王五", "人工").First(&assign).Error; err != nil ||
		assign.RoleName != "跨校教师(教学)" || assign.PermJSON != `{"perm":"teach"}` {
		t.Fatalf("通过应建人工分配: err=%v assign=%+v", err, assign)
	}
	var frow model.CaGrantRequest
	if err := db.First(&frow, req1.ID).Error; err != nil || frow.Status != "通过" ||
		frow.HomeApprover != "甲" || frow.HostApprover != "乙" ||
		!strings.Contains(frow.PushLog, "丙") || !strings.Contains(frow.PushLog, "王五") {
		t.Fatalf("审核人与推送留痕应落库: err=%v row=%+v", err, frow)
	}

	// 终态不可再推进 2909
	if _, err := s.ApproveCaGrantRequest(req1.ID, "丁"); errx.CodeOf(err) != ErrCodeCaGrantParam {
		t.Fatalf("终态推进应 2909，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 既有行为留档（疑似缺陷，未改）：模板缺失时通过不报错、跳过建分配、仅推进状态+留痕，
	// 即状态置「通过」但权限未落地；若日后修复此处需同步调整本段
	reqX, err := s.SubmitCaGrantRequest(&model.CaGrantRequest{UserName: "孙七", School: "上海大学", DesiredRole: "不存在的角色"})
	if err != nil {
		t.Fatalf("提交无模板申请: %v", err)
	}
	for i := 0; i < 3; i++ {
		if _, err = s.ApproveCaGrantRequest(reqX.ID, "戊"); err != nil {
			t.Fatalf("模板缺失推进应放行: %v", err)
		}
	}
	var xCnt int64
	if err := db.Model(&model.CaGrantAssignment{}).Where("user_name = ?", "孙七").Count(&xCnt).Error; err != nil || xCnt != 0 {
		t.Fatalf("模板缺失应跳过建分配: err=%v cnt=%d", err, xCnt)
	}

	// 驳回：不存在 2910 / 终态不可驳回 2909 / 正常驳回落推送留痕
	if _, err := s.RejectCaGrantRequest(9999, "审核员"); errx.CodeOf(err) != ErrCodeCaGrantNotFound {
		t.Fatalf("驳回不存在应 2910，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	req2, err := s.SubmitCaGrantRequest(&model.CaGrantRequest{UserName: "赵六", School: "同济大学", DesiredRole: "跨校教师(教学)"})
	if err != nil {
		t.Fatalf("提交驳回样例: %v", err)
	}
	rj, err := s.RejectCaGrantRequest(req2.ID, "己")
	if err != nil || rj.Status != "驳回" {
		t.Fatalf("驳回: err=%v req=%+v", err, rj)
	}
	if _, err := s.RejectCaGrantRequest(req2.ID, "庚"); errx.CodeOf(err) != ErrCodeCaGrantParam {
		t.Fatalf("终态驳回应 2909，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	var rrow model.CaGrantRequest
	if err := db.First(&rrow, req2.ID).Error; err != nil || rrow.Status != "驳回" || !strings.Contains(rrow.PushLog, "己") {
		t.Fatalf("驳回留痕应落库: err=%v row=%+v", err, rrow)
	}

	// 列表：状态过滤 / 用户过滤 / id 倒序
	reqs, err := s.GetCaGrantRequests("驳回")
	if err != nil || len(reqs) != 1 || reqs[0].UserName != "赵六" {
		t.Fatalf("驳回过滤应 1 条: err=%v list=%+v", err, reqs)
	}
	if reqs, err = s.GetCaGrantRequests(""); err != nil || len(reqs) != 3 || reqs[0].ID < reqs[2].ID {
		t.Fatalf("全量应 3 条且 id 倒序: err=%v len=%d", err, len(reqs))
	}
	assigns, err := s.GetCaGrantAssignments("王五")
	if err != nil || len(assigns) != 1 {
		t.Fatalf("王五分配应 1 条: err=%v len=%d", err, len(assigns))
	}
	if _, err = s.GetCaGrantAssignments("张三"); err != nil {
		t.Fatalf("无分配用户应返回空列表: %v", err)
	}
}
