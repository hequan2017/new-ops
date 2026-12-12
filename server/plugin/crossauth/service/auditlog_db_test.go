// Package service crossauth：三级审计 DB 路径单测（内存库：事件登记缺省时间、层级口径
// 约束、分层过滤 total、分页归一口径与分段错误码）
package service

import (
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
)

// TestCaAuditLogDB 审计事件登记与分层查询（内存库）
func TestCaAuditLogDB(t *testing.T) {
	s, _ := newCaTestService(t, &model.CaAuditEvent{})

	// 登记守卫：层级白名单 2922、动作必填 2922、OccurredAt 缺省补 CST 时间
	_, err := s.RecordCaAuditEvent(&model.CaAuditEvent{Level: "班级级", Action: "登录"})
	wantCaCode(t, "非法层级", err, ErrCodeCaAuditEventParam)
	_, err = s.RecordCaAuditEvent(&model.CaAuditEvent{Level: "校级", Action: " "})
	wantCaCode(t, "空动作", err, ErrCodeCaAuditEventParam)
	ev, err := s.RecordCaAuditEvent(&model.CaAuditEvent{Level: "校级", School: "甲校", Action: "登录"})
	if err != nil || ev.ID == 0 || ev.OccurredAt == "" {
		t.Fatalf("登记应成功且补时间: err=%v %+v", err, ev)
	}

	// 查询守卫：层级白名单与层级口径约束 2922
	_, _, err = s.GetCaAuditEvents("班组级", "", "", "", 1, 10)
	wantCaCode(t, "查询非法层级", err, ErrCodeCaAuditEventParam)
	_, _, err = s.GetCaAuditEvents("院系级", "甲校", "", "", 1, 10)
	wantCaCode(t, "院系级缺院系", err, ErrCodeCaAuditEventParam)
	_, _, err = s.GetCaAuditEvents("院系级", "", "信工", "", 1, 10)
	wantCaCode(t, "院系级缺院校", err, ErrCodeCaAuditEventParam)
	_, _, err = s.GetCaAuditEvents("用户级", "", "", " ", 1, 10)
	wantCaCode(t, "用户级缺用户", err, ErrCodeCaAuditEventParam)

	// 造数：校级 3 条（甲乙甲）、院系级 1 条、用户级 1 条
	seeds := []model.CaAuditEvent{
		{Level: "校级", School: "甲校", Action: "授权"},
		{Level: "校级", School: "乙校", Action: "授权"},
		{Level: "校级", School: "甲校", Action: "导出"},
		{Level: "院系级", School: "甲校", Dept: "信工", UserName: "张三", Action: "访问"},
		{Level: "用户级", School: "甲校", UserName: "张三", Action: "访问"},
	}
	for i := range seeds {
		if _, err := s.RecordCaAuditEvent(&seeds[i]); err != nil {
			t.Fatalf("造数 %d: %v", i, err)
		}
	}

	// 分层过滤 total
	if _, total, err := s.GetCaAuditEvents("校级", "", "", "", 1, 50); err != nil || total != 4 {
		t.Fatalf("校级应含首条共 4 条: err=%v total=%d", err, total)
	}
	if _, total, err := s.GetCaAuditEvents("校级", "甲校", "", "", 1, 50); err != nil || total != 3 {
		t.Fatalf("校级甲校应 3 条: err=%v total=%d", err, total)
	}
	if _, total, err := s.GetCaAuditEvents("院系级", "甲校", "信工", "", 1, 50); err != nil || total != 1 {
		t.Fatalf("院系级甲校信工应 1 条: err=%v total=%d", err, total)
	}
	if _, total, err := s.GetCaAuditEvents("用户级", "", "", "张三", 1, 50); err != nil || total != 1 {
		t.Fatalf("用户级张三应 1 条: err=%v total=%d", err, total)
	}

	// 分页：归一 page<1→第 1 页、pageSize<1 或 >200→50；id 倒序
	list, total, err := s.GetCaAuditEvents("校级", "", "", "", 1, 2)
	if err != nil || total != 4 || len(list) != 2 {
		t.Fatalf("第 1 页应 2 条 total 4: err=%v total=%d n=%d", err, total, len(list))
	}
	if list[0].Action != "导出" {
		t.Fatalf("倒序首条应为最新导出: %+v", list[0])
	}
	list, total, err = s.GetCaAuditEvents("校级", "", "", "", 2, 2)
	if err != nil || total != 4 || len(list) != 2 {
		t.Fatalf("第 2 页应 2 条: err=%v total=%d n=%d", err, total, len(list))
	}
	list, _, err = s.GetCaAuditEvents("校级", "", "", "", 0, 2)
	if err != nil || len(list) != 2 {
		t.Fatalf("page<1 应视为第 1 页: err=%v n=%d", err, len(list))
	}
	list, _, err = s.GetCaAuditEvents("校级", "", "", "", 1, 0)
	if err != nil || len(list) != 4 {
		t.Fatalf("pageSize<1 应归一 50 全量 4 条: err=%v n=%d", err, len(list))
	}
	list, _, err = s.GetCaAuditEvents("校级", "", "", "", 1, 999)
	if err != nil || len(list) != 4 {
		t.Fatalf("pageSize>200 应归一 50 全量 4 条: err=%v n=%d", err, len(list))
	}
}
