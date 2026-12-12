// Package service eduadmin：财务风险预警 DB 路径单测（data.OpenMemory 内存库注入：
// 支出 3σ 异常检出与幂等、现金流三档与去重、参数校验 2815、列表过滤、标记处理、存储码 2841 透出）
package service

import (
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestEduRiskDB 财务风险预警主流程（内存库）
func TestEduRiskDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduInvoice{}, &model.EduRiskAlert{})

	// 造数：10 张 100 元 + 1 张 1100 元（3σ 口径下仅 1100 元偏离超 3σ）
	invoices := []*model.EduInvoice{
		{InvoiceNo: "IN-001", Dept: "财务处", Amount: 100, Status: "支付"},
		{InvoiceNo: "IN-002", Dept: "财务处", Amount: 100, Status: "支付"},
		{InvoiceNo: "IN-003", Dept: "财务处", Amount: 100, Status: "支付"},
		{InvoiceNo: "IN-004", Dept: "财务处", Amount: 100, Status: "支付"},
		{InvoiceNo: "IN-005", Dept: "财务处", Amount: 100, Status: "支付"},
		{InvoiceNo: "IN-006", Dept: "财务处", Amount: 100, Status: "支付"},
		{InvoiceNo: "IN-007", Dept: "财务处", Amount: 100, Status: "支付"},
		{InvoiceNo: "IN-008", Dept: "财务处", Amount: 100, Status: "支付"},
		{InvoiceNo: "IN-009", Dept: "财务处", Amount: 100, Status: "支付"},
		{InvoiceNo: "IN-010", Dept: "财务处", Amount: 100, Status: "支付"},
		{InvoiceNo: "OUT-001", Dept: "后勤处", Amount: 1100, Status: "支付"},
		// 未支付发票不参与
		{InvoiceNo: "DRAFT-1", Dept: "后勤处", Amount: 99999, Status: "提交"},
	}
	for _, inv := range invoices {
		if err := db.Create(inv).Error; err != nil {
			t.Fatalf("造发票 %s: %v", inv.InvoiceNo, err)
		}
	}

	// ①支出扫描：仅 OUT-001 触发，等级高
	created, err := s.ScanEduRisk(RiskScanReq{})
	if err != nil || len(created) != 1 {
		t.Fatalf("支出扫描应产生 1 条预警: err=%v n=%d", err, len(created))
	}
	if created[0].Type != "支出异常" || created[0].RefKey != "invoice:OUT-001" || created[0].Level != "高" {
		t.Fatalf("预警口径不符: %+v", created[0])
	}
	// 幂等：二轮不再落库
	if created, err = s.ScanEduRisk(RiskScanReq{}); err != nil || len(created) != 0 {
		t.Fatalf("支出扫描应幂等: err=%v n=%d", err, len(created))
	}

	// ②现金流：余额/下限=0.5 → 高；重复键不再落库；1100/1000=1.1 → 中
	if created, err = s.ScanEduRisk(RiskScanReq{CashBalance: 500, CashFloor: 1000}); err != nil || len(created) != 1 || created[0].Level != "高" {
		t.Fatalf("现金流高应 1 条: err=%v %+v", err, created)
	}
	if created, err = s.ScanEduRisk(RiskScanReq{CashBalance: 500, CashFloor: 1000}); err != nil || len(created) != 0 {
		t.Fatalf("现金流应幂等: err=%v n=%d", err, len(created))
	}
	if created, err = s.ScanEduRisk(RiskScanReq{CashBalance: 1100, CashFloor: 1000}); err != nil || len(created) != 1 || created[0].Level != "中" {
		t.Fatalf("现金流中应 1 条: err=%v %+v", err, created)
	}
	// 余额/下限≥1.2 → 低，不落库；下限<=0 整段跳过（余额为负也不校验，既有口径）
	if created, err = s.ScanEduRisk(RiskScanReq{CashBalance: 1200, CashFloor: 1000}); err != nil || len(created) != 0 {
		t.Fatalf("低风险不应落库: err=%v n=%d", err, len(created))
	}
	if created, err = s.ScanEduRisk(RiskScanReq{CashBalance: -5, CashFloor: 0}); err != nil || len(created) != 0 {
		t.Fatalf("下限 0 应跳过现金流段: err=%v n=%d", err, len(created))
	}
	// 下限>0 且余额为负 → 2815
	if _, err = s.ScanEduRisk(RiskScanReq{CashBalance: -1, CashFloor: 100}); errx.CodeOf(err) != ErrCodeEduRiskParam {
		t.Fatalf("现金余额为负应 2815，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 列表：类型白名单外 → 2815；类型/处理状态过滤 + 分页
	if _, _, err := s.GetEduRiskAlerts("设备异常", "", 1, 20); errx.CodeOf(err) != ErrCodeEduRiskParam {
		t.Fatalf("类型白名单外应 2815，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	list, total, err := s.GetEduRiskAlerts("现金流不足", "", 1, 20)
	if err != nil || total != 2 {
		t.Fatalf("现金流预警应 2 条: err=%v total=%d", err, total)
	}
	if list, total, err = s.GetEduRiskAlerts("", "no", 0, 999); err != nil || total != 3 {
		t.Fatalf("未处理应 3 条: err=%v total=%d", err, total)
	}

	// 标记处理：不存在 → 2815；存在 → handled 落库，handled=yes 过滤生效
	if err := s.HandleEduRiskAlert(9999); errx.CodeOf(err) != ErrCodeEduRiskParam {
		t.Fatalf("标记不存在预警应 2815，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	first := list[0]
	if err := s.HandleEduRiskAlert(first.ID); err != nil {
		t.Fatalf("标记处理: %v", err)
	}
	var handledRow model.EduRiskAlert
	if err := db.First(&handledRow, first.ID).Error; err != nil || !handledRow.Handled {
		t.Fatalf("handled 应落库: err=%v row=%+v", err, handledRow)
	}
	if _, total, err = s.GetEduRiskAlerts("", "yes", 1, 20); err != nil || total != 1 {
		t.Fatalf("已处理应 1 条: err=%v total=%d", err, total)
	}
	// handled 取值不在 yes/true/no/false → 既不报错也不过滤（既有口径）
	if _, total, err = s.GetEduRiskAlerts("", "bogus", 1, 20); err != nil || total != 3 {
		t.Fatalf("非法 handled 应不过滤: err=%v total=%d", err, total)
	}

	// 存储码 2841 自然触发：不迁移表
	s2, _ := newEduTestService(t)
	if _, err := s2.ScanEduRisk(RiskScanReq{}); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("发票查表失败应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if err := s2.HandleEduRiskAlert(1); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("更新查表失败应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
