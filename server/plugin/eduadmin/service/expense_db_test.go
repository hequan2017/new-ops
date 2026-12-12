// Package service eduadmin：自动报销 DB 路径单测（data.OpenMemory 内存库注入：
// 规则审核聚合拒绝/重复报销自动驳回/支付与驳回状态机/列表过滤分页/存储码 2841）
package service

import (
	"testing"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// eduExpenseInvoice 造报销单（默认财务处/固定日期）
func eduExpenseInvoice(no, dept, applicant, category string, amount float64) *model.EduInvoice {
	return &model.EduInvoice{
		InvoiceNo: no, Dept: dept, Applicant: applicant, Category: category,
		Amount: amount, InvoiceDate: "2026-11-01",
	}
}

// eduExpenseStatus 重读报销单当前状态
func eduExpenseStatus(t *testing.T, db *gorm.DB, id uint) model.EduInvoice {
	t.Helper()
	var inv model.EduInvoice
	if err := db.First(&inv, id).Error; err != nil {
		t.Fatalf("重读报销单: %v", err)
	}
	return inv
}

// TestEduExpenseDB 自动报销主流程（内存库）
func TestEduExpenseDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduInvoice{})

	// 规则审核聚合拒绝（白名单外/金额非法/缺发票号/缺日期）→ 2813
	if _, err := s.SubmitEduExpense(eduExpenseInvoice("FP-BAD", "财务处", "张三", "礼品", 0)); errx.CodeOf(err) != ErrCodeEduExpenseParam {
		t.Fatalf("多规则不合规应 2813，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 合规提交 → 审核中并落库
	inv, err := s.SubmitEduExpense(eduExpenseInvoice("FP-001", "财务处", "张三", "差旅", 3000))
	if err != nil || inv.Status != "审核中" || inv.ID == 0 {
		t.Fatalf("合规提交应审核中: err=%v inv=%+v", err, inv)
	}
	if row := eduExpenseStatus(t, db, inv.ID); row.Status != "审核中" {
		t.Fatalf("报销单应落库审核中: %+v", row)
	}

	// 同发票号重复 → 判重命中，但落库撞 invoice_no 唯一索引（既有缺陷）→ 2841
	if _, err := s.SubmitEduExpense(eduExpenseInvoice("FP-001", "财务处", "李四", "办公", 100)); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("同发票号重复应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 同人同金额同日期（不同发票号）→ 自动驳回并落库
	same, err := s.SubmitEduExpense(eduExpenseInvoice("FP-002", "财务处", "张三", "差旅", 3000))
	if err != nil || same.Status != "驳回" || same.RejectReason != "同人同金额同日期已报销" {
		t.Fatalf("同人同额同日应自动驳回: err=%v inv=%+v", err, same)
	}
	if row := eduExpenseStatus(t, db, same.ID); row.Status != "驳回" || row.RejectReason != "同人同金额同日期已报销" {
		t.Fatalf("驳回单应落库: %+v", row)
	}

	// 支付：审核中 → 支付（库内状态）
	if _, err := s.PayEduExpense(inv.ID); err != nil {
		t.Fatalf("PayEduExpense: %v", err)
	}
	if row := eduExpenseStatus(t, db, inv.ID); row.Status != "支付" {
		t.Fatalf("支付后库内应 支付，实际 %s", row.Status)
	}
	// 非审核中再支付 → 2813；不存在 → 2814
	if _, err := s.PayEduExpense(inv.ID); errx.CodeOf(err) != ErrCodeEduExpenseParam {
		t.Fatalf("已支付单再支付应 2813，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.PayEduExpense(9999); errx.CodeOf(err) != ErrCodeEduExpenseNotFound {
		t.Fatalf("支付不存在应 2814，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 驳回：原因空白 → 2813；不存在 → 2814
	if _, err := s.RejectEduExpense(same.ID, " "); errx.CodeOf(err) != ErrCodeEduExpenseParam {
		t.Fatalf("驳回原因空白应 2813，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.RejectEduExpense(9999, "理由"); errx.CodeOf(err) != ErrCodeEduExpenseNotFound {
		t.Fatalf("驳回不存在应 2814，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	// 正常驳回：库内 驳回+原因
	rej, err := s.SubmitEduExpense(eduExpenseInvoice("FP-003", "后勤处", "王五", "招待", 800))
	if err != nil {
		t.Fatalf("再造审核中单: %v", err)
	}
	if _, err := s.RejectEduExpense(rej.ID, "票据模糊"); err != nil {
		t.Fatalf("RejectEduExpense: %v", err)
	}
	if row := eduExpenseStatus(t, db, rej.ID); row.Status != "驳回" || row.RejectReason != "票据模糊" {
		t.Fatalf("驳回应落库: %+v", row)
	}

	// 再造一条凑列表
	if _, err := s.SubmitEduExpense(eduExpenseInvoice("FP-004", "后勤处", "赵六", "办公", 500)); err != nil {
		t.Fatalf("再造审核中单2: %v", err)
	}

	// 列表：状态白名单外 → 2813
	if _, _, err := s.GetEduInvoices("已结题", "", 1, 20); errx.CodeOf(err) != ErrCodeEduExpenseParam {
		t.Fatalf("状态白名单外应 2813，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	// 全量 4 条，pageSize=2 截取 2 条、id 倒序
	list, total, err := s.GetEduInvoices("", "", 1, 2)
	if err != nil || total != 4 || len(list) != 2 || list[0].ID <= list[1].ID {
		t.Fatalf("全量应 4 总数/2 每页且倒序: err=%v total=%d list=%+v", err, total, list)
	}
	// 状态过滤：审核中 2 条（FP-004、无——FP-003 已驳回，FP-001 已支付）
	if _, total, err = s.GetEduInvoices("审核中", "", 1, 20); err != nil || total != 1 {
		t.Fatalf("审核中应 1 条: err=%v total=%d", err, total)
	}
	// 部门模糊过滤：后勤处 2 条；分页钳位 pageSize>200→20
	if _, total, err = s.GetEduInvoices("", "后勤", 1, 999); err != nil || total != 2 {
		t.Fatalf("后勤处应 2 条: err=%v total=%d", err, total)
	}

	// 存储码 2841：报销表未迁移 → 判重计数失败（审核先通过）
	s2, _ := newEduTestService(t)
	if _, err := s2.SubmitEduExpense(eduExpenseInvoice("FP-X", "财务处", "张三", "差旅", 100)); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("报销表缺失应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
