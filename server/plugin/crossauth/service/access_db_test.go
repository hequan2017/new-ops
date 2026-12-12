// Package service crossauth：访问校验 DB 路径单测（内存库：双门判定落日志/落告警、
// 告警处置守卫、日志与告警分页口径与分段错误码）。双门（CheckCaMatrix/CheckCaTrust）
// 与落库同走注入会话，无需改写底座全局库。
package service

import (
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
)

// TestCaAccessDB 访问校验与告警主流程（内存库）
func TestCaAccessDB(t *testing.T) {
	s, db := newCaTestService(t,
		&model.CaAccessLog{}, &model.CaAlert{}, &model.CaPermGrant{}, &model.CaTrustRule{})

	// 资源必填 2919
	_, err := s.CheckCaAccess(AccessCheckReq{Resource: " "})
	wantCaCode(t, "空资源", err, ErrCodeCaAccessParam)

	// 双门皆拒：空库无授权无规则 → 拒绝并落日志+告警
	out, err := s.CheckCaAccess(AccessCheckReq{
		UserName: "张三", School: "甲校", Dept: "信工", Identity: "张三", Resource: "资源X",
	})
	if err != nil {
		t.Fatalf("拒绝路径: %v", err)
	}
	if out["allowed"].(bool) || out["logId"].(uint) == 0 || out["alertId"].(uint) == 0 {
		t.Fatalf("双拒应落日志与告警: %+v", out)
	}

	// 双门皆放：命中授权（校-部门-用户-场景全配）+ 互认规则 → 放行仅落日志不告警
	if err := db.Create(&model.CaPermGrant{
		School: "甲校", Dept: "信工", UserName: "张三", Scene: "资源X", Allowed: true,
	}).Error; err != nil {
		t.Fatalf("造授权: %v", err)
	}
	if err := db.Create(&model.CaTrustRule{
		HomeIdentity: "甲校教师", TargetResource: "资源X", Allowed: true,
	}).Error; err != nil {
		t.Fatalf("造互认规则: %v", err)
	}
	out, err = s.CheckCaAccess(AccessCheckReq{
		UserName: "张三", School: "甲校", Dept: "信工", Identity: "甲校教师", Resource: "资源X",
	})
	if err != nil {
		t.Fatalf("放行路径: %v", err)
	}
	if !out["allowed"].(bool) {
		t.Fatalf("双过应放行: %+v", out)
	}
	if _, has := out["alertId"]; has {
		t.Fatalf("放行不应产生告警: %+v", out)
	}

	// 访问日志：用户过滤 + 分页归一（page<1→1，pageSize<1 或 >200→20）
	if _, total, err := s.GetCaAccessLogs("张三", 1, 10); err != nil || total != 2 {
		t.Fatalf("张三日志应 2 条: err=%v total=%d", err, total)
	}
	if _, total, err := s.GetCaAccessLogs("李四", 1, 10); err != nil || total != 0 {
		t.Fatalf("李四日志应 0 条: err=%v total=%d", err, total)
	}
	list, total, err := s.GetCaAccessLogs("", 0, 1)
	if err != nil || total != 2 || len(list) != 1 {
		t.Fatalf("page<1 视为第 1 页 pageSize 1: err=%v total=%d n=%d", err, total, len(list))
	}
	if _, _, err = s.GetCaAccessLogs("", 1, 0); err != nil {
		t.Fatalf("pageSize<1 应归一 20 放行: %v", err)
	}

	// 告警列表：处置状态过滤 + 分页
	if _, total, err := s.GetCaAlerts("no", 1, 10); err != nil || total != 1 {
		t.Fatalf("未处置告警应 1 条: err=%v total=%d", err, total)
	}
	if _, total, err := s.GetCaAlerts("yes", 1, 10); err != nil || total != 0 {
		t.Fatalf("已处置告警应 0 条: err=%v total=%d", err, total)
	}
	if _, total, err := s.GetCaAlerts("", 1, 300); err != nil || total != 1 {
		t.Fatalf("pageSize>200 应归一 20 全量 1 条: err=%v total=%d", err, total)
	}

	// 处置：成功后转入已处置；不存在 2919
	alertId := caAccessFirstUnhandledAlertID(t, s)
	if err := s.HandleCaAlert(alertId); err != nil {
		t.Fatalf("处置: %v", err)
	}
	if _, total, err := s.GetCaAlerts("yes", 1, 10); err != nil || total != 1 {
		t.Fatalf("处置后已处置应 1 条: err=%v total=%d", err, total)
	}
	err = s.HandleCaAlert(999)
	wantCaCode(t, "处置不存在告警", err, ErrCodeCaAccessParam)
}

// caAccessFirstUnhandledAlertID 取首条未处置告警 ID
func caAccessFirstUnhandledAlertID(t *testing.T, s *CaService) uint {
	t.Helper()
	list, _, err := s.GetCaAlerts("no", 1, 10)
	if err != nil || len(list) == 0 {
		t.Fatalf("应存在未处置告警: err=%v n=%d", err, len(list))
	}
	return list[0].ID
}
