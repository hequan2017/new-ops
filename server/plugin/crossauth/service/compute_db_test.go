// Package service crossauth：算力防护 DB 路径单测（data.OpenMemory 内存库注入：
// 参数校验/窗口累计/阈值三档与告警留痕/列表过滤/处置与不存在分支）
package service

import (
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
)

// TestRecordCaComputeUsageDB 用量累计与阈值决策（内存库）
func TestRecordCaComputeUsageDB(t *testing.T) {
	s, _ := newCaTestService(t, &model.CaComputeUsage{}, &model.CaComputeAlert{})

	// 参数校验 2921
	_, err := s.RecordCaComputeUsage("  ", 1, 1)
	wantCaCode(t, "空白用户", err, ErrCodeCaComputeParam)
	_, err = s.RecordCaComputeUsage("alice", -0.5, 0)
	wantCaCode(t, "负 GPU 卡时", err, ErrCodeCaComputeParam)

	// 首次记录：新建行，500 核时放行不告警
	out, err := s.RecordCaComputeUsage("alice", 2, 500)
	if err != nil {
		t.Fatalf("首次记录: %v", err)
	}
	if out["decision"] != "放行" || out["coreHours"] != 500.0 {
		t.Fatalf("首次 500 核时应放行: %v", out)
	}
	if _, ok := out["alerted"]; ok {
		t.Fatalf("放行不应告警: %v", out)
	}

	// 同窗口再次记录：累计 1100 核时 → 限流 + 告警留痕
	out, err = s.RecordCaComputeUsage("alice", 1, 600)
	if err != nil {
		t.Fatalf("累计记录: %v", err)
	}
	if out["decision"] != "限流" || out["alerted"] != true {
		t.Fatalf("累计 1100 核时应限流并告警: %v", out)
	}

	// 库内累计值核对（2+1 卡时 / 500+600 核时）
	list, err := s.GetCaComputeUsages("alice")
	if err != nil || len(list) != 1 {
		t.Fatalf("alice 用量应 1 行: err=%v n=%d", err, len(list))
	}
	if list[0].GpuHours != 3 || list[0].CoreHours != 1100 {
		t.Fatalf("累计不符: gpu=%v core=%v", list[0].GpuHours, list[0].CoreHours)
	}

	// 降优先级档：800.5 核时越软限
	out, err = s.RecordCaComputeUsage("bob", 0, 800.5)
	if err != nil || out["decision"] != "降优先级" || out["alerted"] != true {
		t.Fatalf("800.5 核时应降优先级并告警: %v %v", out, err)
	}

	// 列表过滤：bob 只见自己；全量 2 行且 id 倒序
	if list, err = s.GetCaComputeUsages("bob"); err != nil || len(list) != 1 || list[0].UserName != "bob" {
		t.Fatalf("bob 过滤应 1 行: err=%v %+v", err, list)
	}
	if list, err = s.GetCaComputeUsages(""); err != nil || len(list) != 2 || list[0].UserName != "bob" {
		t.Fatalf("全量应 2 行且 id 倒序: err=%v %+v", err, list)
	}
}

// TestCaComputeAlertsDB 告警列表过滤与处置（内存库）
func TestCaComputeAlertsDB(t *testing.T) {
	s, _ := newCaTestService(t, &model.CaComputeUsage{}, &model.CaComputeAlert{})

	// 造一条越阈告警（1000.1 核时 → 限流）
	if _, err := s.RecordCaComputeUsage("carol", 0, 1000.1); err != nil {
		t.Fatalf("造告警: %v", err)
	}
	list, err := s.GetCaComputeAlerts("")
	if err != nil || len(list) != 1 {
		t.Fatalf("全量告警应 1 条: err=%v n=%d", err, len(list))
	}
	if list[0].Action != "限流" || list[0].Reason == "" || list[0].UserName != "carol" {
		t.Fatalf("告警内容不符: %+v", list[0])
	}

	// 处置状态过滤口径
	if list, err = s.GetCaComputeAlerts("no"); err != nil || len(list) != 1 || list[0].Handled {
		t.Fatalf("no 过滤应 1 条未处置: err=%v %+v", err, list)
	}
	if list, err = s.GetCaComputeAlerts("false"); err != nil || len(list) != 1 {
		t.Fatalf("false 过滤应 1 条: err=%v n=%d", err, len(list))
	}
	if list, err = s.GetCaComputeAlerts("yes"); err != nil || len(list) != 0 {
		t.Fatalf("yes 过滤应为空: err=%v n=%d", err, len(list))
	}
	if list, err = s.GetCaComputeAlerts("other"); err != nil || len(list) != 1 {
		t.Fatalf("其余取值不过滤应 1 条: err=%v n=%d", err, len(list))
	}

	// 处置不存在的告警 → 2921
	err = s.HandleCaComputeAlert(9999)
	wantCaCode(t, "处置不存在", err, ErrCodeCaComputeParam)

	// 处置后 yes 口径可见、no 口径为空
	if err = s.HandleCaComputeAlert(list[0].ID); err != nil {
		t.Fatalf("处置: %v", err)
	}
	if list, err = s.GetCaComputeAlerts("yes"); err != nil || len(list) != 1 || !list[0].Handled {
		t.Fatalf("处置后 yes 应 1 条: err=%v %+v", err, list)
	}
	if list, err = s.GetCaComputeAlerts("no"); err != nil || len(list) != 0 {
		t.Fatalf("处置后 no 应为空: err=%v n=%d", err, len(list))
	}
}
