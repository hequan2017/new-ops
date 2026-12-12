// Package service eduadmin：自动报销（需求 3.6-16）
// 口径：类别限额（差旅 5000/办公 2000/设备 20000/招待 1000）；自动审核规则=
// 类别白名单+限额+重复报销（同发票号或同人同金额同日期）；提交即自动审核，
// 审核中可人工支付/驳回；状态机提交→审核中→支付/驳回（纯函数可测）。
package service

import (
	"fmt"
	"strings"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（eduadmin 段 2800-2899）
const (
	ErrCodeEduExpenseParam    = 2813
	ErrCodeEduExpenseNotFound = 2814
)

// ExpenseCategoryLimits 类别限额（元）
var ExpenseCategoryLimits = map[string]float64{
	"差旅": 5000,
	"办公": 2000,
	"设备": 20000,
	"招待": 1000,
}

// ExpenseStatuses 状态机节点
var ExpenseStatuses = []string{"提交", "审核中", "支付", "驳回"}

// auditResult 审核结论
type auditResult struct {
	Pass    bool     `json:"pass"`
	Reasons []string `json:"reasons"`
}

// auditInvoice 规则审核（纯函数，测试锚点）：全部规则通过才放行
func auditInvoice(in *model.EduInvoice) auditResult {
	reasons := make([]string, 0)
	limit, ok := ExpenseCategoryLimits[in.Category]
	if !ok {
		reasons = append(reasons, fmt.Sprintf("类别不在白名单: %s", in.Category))
	} else if in.Amount > limit {
		reasons = append(reasons, fmt.Sprintf("超类别限额: %g > %g 元", in.Amount, limit))
	}
	if in.Amount <= 0 {
		reasons = append(reasons, "金额须为正数")
	}
	if strings.TrimSpace(in.InvoiceNo) == "" {
		reasons = append(reasons, "发票号必填")
	}
	if strings.TrimSpace(in.InvoiceDate) == "" {
		reasons = append(reasons, "发票日期必填")
	}
	return auditResult{Pass: len(reasons) == 0, Reasons: reasons}
}

// dupCheck 重复报销检测（库内比对；计数失败按存储类错误上抛，避免误判为无重复）
func (s *EduadminService) dupCheck(in *model.EduInvoice) (string, bool, error) {
	count, err := s.repo.EduInvoiceCountByNo(s.dbh(), in.InvoiceNo)
	if err != nil {
		return "", false, errx.Wrap(ErrCodeEduStore, "重复报销检测失败", err)
	}
	if count > 0 {
		return "发票号已存在（重复报销）", true, nil
	}
	count, err = s.repo.EduInvoiceCountSamePersonDay(s.dbh(), in.Applicant, in.Amount, in.InvoiceDate)
	if err != nil {
		return "", false, errx.Wrap(ErrCodeEduStore, "重复报销检测失败", err)
	}
	if count > 0 {
		return "同人同金额同日期已报销", true, nil
	}
	return "", false, nil
}

// SubmitEduExpense 提交报销（登记+自动规则审核）
func (s *EduadminService) SubmitEduExpense(in *model.EduInvoice) (*model.EduInvoice, error) {
	in.Status = "提交"
	in.RejectReason = ""
	if res := auditInvoice(in); !res.Pass {
		return nil, errx.New(ErrCodeEduExpenseParam, strings.Join(res.Reasons, "；"))
	}
	reason, dup, err := s.dupCheck(in)
	if err != nil {
		return nil, err
	}
	if dup {
		in.Status = "驳回"
		in.RejectReason = reason
		if err := s.repo.CreateEduInvoice(s.dbh(), in); err != nil {
			return nil, errx.Wrap(ErrCodeEduStore, "落库报销单失败", err)
		}
		return in, nil
	}
	in.Status = "审核中"
	if err := s.repo.CreateEduInvoice(s.dbh(), in); err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "落库报销单失败", err)
	}
	return in, nil
}

// PayEduExpense 支付（审核中→支付）
func (s *EduadminService) PayEduExpense(id uint) (*model.EduInvoice, error) {
	inv, err := s.repo.FindEduInvoice(s.dbh(), id)
	if err != nil {
		return nil, errx.New(ErrCodeEduExpenseNotFound, "报销单不存在")
	}
	if inv.Status != "审核中" {
		return nil, errx.New(ErrCodeEduExpenseParam, fmt.Sprintf("仅审核中单据可支付，当前 %s", inv.Status))
	}
	if err := s.repo.UpdateEduInvoiceColumns(s.dbh(), inv, map[string]any{"status": "支付"}); err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "更新报销单状态失败", err)
	}
	return inv, nil
}

// RejectEduExpense 人工驳回（审核中→驳回）
func (s *EduadminService) RejectEduExpense(id uint, reason string) (*model.EduInvoice, error) {
	if strings.TrimSpace(reason) == "" {
		return nil, errx.New(ErrCodeEduExpenseParam, "驳回原因必填")
	}
	inv, err := s.repo.FindEduInvoice(s.dbh(), id)
	if err != nil {
		return nil, errx.New(ErrCodeEduExpenseNotFound, "报销单不存在")
	}
	if inv.Status != "审核中" {
		return nil, errx.New(ErrCodeEduExpenseParam, fmt.Sprintf("仅审核中单据可驳回，当前 %s", inv.Status))
	}
	if err := s.repo.UpdateEduInvoiceColumns(s.dbh(), inv, map[string]any{"status": "驳回", "reject_reason": reason}); err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "更新报销单状态失败", err)
	}
	return inv, nil
}

// GetEduInvoices 报销列表（状态/部门过滤，倒序分页）
func (s *EduadminService) GetEduInvoices(status, dept string, page, pageSize int) ([]model.EduInvoice, int64, error) {
	if status != "" {
		valid := false
		for _, st := range ExpenseStatuses {
			if st == status {
				valid = true
			}
		}
		if !valid {
			return nil, 0, errx.New(ErrCodeEduExpenseParam, "状态须为 提交/审核中/支付/驳回")
		}
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 20
	}
	list, total, err := s.repo.EduInvoiceList(s.dbh(), status, dept, page, pageSize)
	if err != nil {
		return nil, 0, errx.Wrap(ErrCodeEduStore, "查询报销单失败", err)
	}
	return list, total, nil
}
