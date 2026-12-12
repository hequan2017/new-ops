// Package service crossauth：五维监控 DB 路径单测（内存库：空库零值健康、各维计数、
// 24h 窗口过滤、SUM 汇总、未处置告警驱动健康判定）
package service

import (
	"testing"
	"time"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
)

// TestCaMonitorDB 五维聚合（内存库）
func TestCaMonitorDB(t *testing.T) {
	s, db := newCaTestService(t,
		&model.CaSyncUser{}, &model.CaSyncTask{}, &model.CaGrantAssignment{}, &model.CaPermGrant{},
		&model.CaFederation{}, &model.CaComputeUsage{}, &model.CaAlert{}, &model.CaComputeAlert{})

	// 空库：五维全零且健康
	dim, err := s.GetCaFiveDim()
	if err != nil {
		t.Fatalf("空库聚合: %v", err)
	}
	if !dim.Healthy || dim.IdentityAuth.SyncUsers != 0 || dim.DataTransfer.PulledTotal != 0 ||
		dim.ResourceUsage.CoreHours != 0 || dim.SecurityEvents.UnhandledAlerts != 0 {
		t.Fatalf("空库应全零且健康: %+v", dim)
	}

	// 造数：身份 1 用户 2 任务（其一回拨 48h 出窗）、权限 1 分配 1 授权、传输 1 对接
	seed := func(ptr any) {
		t.Helper()
		if err := db.Create(ptr).Error; err != nil {
			t.Fatalf("造数 %T: %v", ptr, err)
		}
	}
	seed(&model.CaSyncUser{Name: "张三", UserNo: "2024001", School: "甲校", IdentityStatus: "在读"})
	taskIn24 := &model.CaSyncTask{FederationId: 1, FreqMinutes: 5, Pulled: 3, OK: true}
	seed(taskIn24)
	taskStale := &model.CaSyncTask{FederationId: 1, FreqMinutes: 5, Pulled: 5, OK: true}
	seed(taskStale)
	if err := db.Model(taskStale).Update("created_at", time.Now().Add(-48*time.Hour)).Error; err != nil {
		t.Fatalf("回拨任务时间: %v", err)
	}
	seed(&model.CaGrantAssignment{UserName: "张三", School: "甲校", RoleName: "教师", Source: "自动"})
	seed(&model.CaPermGrant{School: "甲校", Dept: "*", UserName: "*", Scene: "资源X", Allowed: true})
	seed(&model.CaFederation{School: "甲校", Protocol: "OAuth2.0", Endpoint: "https://idp.jiaxiao.edu.cn", Status: "启用"})
	// 资源使用：2 窗口共 4 核时
	seed(&model.CaComputeUsage{UserName: "张三", WindowHour: "2026-12-12 10", CoreHours: 1.5})
	seed(&model.CaComputeUsage{UserName: "李四", WindowHour: "2026-12-12 11", CoreHours: 2.5})
	// 安全事件：阻断告警 2（1 未处置）+ 算力告警 1
	seed(&model.CaAlert{UserName: "张三", School: "甲校", Resource: "资源X", Handled: true})
	seed(&model.CaAlert{UserName: "李四", School: "乙校", Resource: "资源Y", Handled: false})
	seed(&model.CaComputeAlert{UserName: "张三", WindowHour: "2026-12-12 10", CoreHours: 1001, Action: "限流"})

	dim, err = s.GetCaFiveDim()
	if err != nil {
		t.Fatalf("聚合: %v", err)
	}
	if dim.IdentityAuth.SyncUsers != 1 || dim.IdentityAuth.SyncTasks24 != 1 {
		t.Fatalf("身份维应 1 用户 1 个 24h 内任务: %+v", dim.IdentityAuth)
	}
	if dim.PermChange.Assignments != 1 || dim.PermChange.MatrixGrants != 1 {
		t.Fatalf("权限维应 1/1: %+v", dim.PermChange)
	}
	if dim.DataTransfer.Federations != 1 || dim.DataTransfer.PulledTotal != 8 {
		t.Fatalf("传输维应 1 对接 拉取 8（含出窗任务）: %+v", dim.DataTransfer)
	}
	if dim.ResourceUsage.UsageWindows != 2 || dim.ResourceUsage.CoreHours != 4.0 {
		t.Fatalf("资源维应 2 窗口 4 核时: %+v", dim.ResourceUsage)
	}
	if dim.SecurityEvents.AccessAlerts != 2 || dim.SecurityEvents.UnhandledAlerts != 1 || dim.SecurityEvents.ComputeAlerts != 1 {
		t.Fatalf("安全维应 2/1/1: %+v", dim.SecurityEvents)
	}
	if dim.Healthy {
		t.Fatalf("存在未处置告警应不健康")
	}
}
