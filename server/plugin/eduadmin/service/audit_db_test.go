// Package service eduadmin：审计知识语料 DB 路径单测（data.OpenMemory 内存库注入：
// 条目新建/更新、六域白名单校验、域过滤倒序分页与分页归一、bigram 检索；缺表自然触发存储码 2841）
package service

import (
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestEduAuditDB 审计知识主流程（内存库）
func TestEduAuditDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduAuditItem{})

	// 参数缺失 2844：标题/域白名单
	if _, err := s.SaveEduAuditItem(&model.EduAuditItem{Domain: "财务"}); errx.CodeOf(err) != ErrCodeEduAuditParam {
		t.Fatalf("标题缺失应 2844，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveEduAuditItem(&model.EduAuditItem{Title: "x", Domain: "后勤"}); errx.CodeOf(err) != ErrCodeEduAuditParam {
		t.Fatalf("域白名单外应 2844，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SearchEduAudit(" ", "财务", 5); errx.CodeOf(err) != ErrCodeEduAuditParam {
		t.Fatalf("检索词空白应 2844，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SearchEduAudit("报销", "后勤", 5); errx.CodeOf(err) != ErrCodeEduAuditParam {
		t.Fatalf("检索域白名单外应 2844，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, _, err := s.GetEduAuditItems("后勤", 1, 10); errx.CodeOf(err) != ErrCodeEduAuditParam {
		t.Fatalf("列表域白名单外应 2844，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 新建落库（3 财务 + 1 采购）
	items := []model.EduAuditItem{
		{Domain: "财务", Title: "费用报销审计要点", RiskPoints: "超标准报销、连号发票、重复报销", ControlAdvice: "事前审批"},
		{Domain: "财务", Title: "连号发票风险", RiskPoints: "连号发票、跨月入账"},
		{Domain: "财务", Title: "科研经费专项审计", RiskPoints: "横向经费私账、劳务费虚领"},
		{Domain: "采购", Title: "招标围标风险", RiskPoints: "围标串标、评标异常"},
	}
	for i := range items {
		if _, err := s.SaveEduAuditItem(&items[i]); err != nil {
			t.Fatalf("造条目 %d: %v", i, err)
		}
	}

	// 更新既有条目（仅改内控建议，风险要点原样保留）
	upd := &model.EduAuditItem{Domain: "财务", Title: "费用报销审计要点", RiskPoints: "超标准报销、连号发票、重复报销", ControlAdvice: "事前审批+报销复核"}
	upd.ID = items[0].ID
	if got, err := s.SaveEduAuditItem(upd); err != nil || got.ID != items[0].ID {
		t.Fatalf("更新条目: err=%v got=%+v", err, got)
	}
	var row model.EduAuditItem
	if err := db.First(&row, items[0].ID).Error; err != nil || row.ControlAdvice != "事前审批+报销复核" {
		t.Fatalf("更新应落库: err=%v row=%+v", err, row)
	}
	// 更新不存在条目 2845
	upd2 := &model.EduAuditItem{Domain: "财务", Title: "x"}
	upd2.ID = 999
	if _, err := s.SaveEduAuditItem(upd2); errx.CodeOf(err) != ErrCodeEduAuditNotFound {
		t.Fatalf("更新不存在条目应 2845，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 列表：域过滤 + 倒序分页 + 归一（page<1→1，pageSize<1 或 >200→20）
	if list, total, err := s.GetEduAuditItems("财务", 1, 2); err != nil || total != 3 || len(list) != 2 {
		t.Fatalf("财务域应 3 条取 2: err=%v total=%d n=%d", err, total, len(list))
	} else if list[0].ID <= list[1].ID {
		t.Fatalf("应 id 倒序: %+v", list)
	}
	if _, total, err := s.GetEduAuditItems("采购", 1, 10); err != nil || total != 1 {
		t.Fatalf("采购域应 1 条: err=%v total=%d", err, total)
	}
	if list, total, err := s.GetEduAuditItems("", 0, 2); err != nil || total != 4 || len(list) != 2 {
		t.Fatalf("page<1 归一第 1 页: err=%v total=%d n=%d", err, total, len(list))
	}
	if _, total, err := s.GetEduAuditItems("", 1, 0); err != nil || total != 4 {
		t.Fatalf("pageSize<1 归一 20 放行: err=%v total=%d", err, total)
	}
	if _, _, err := s.GetEduAuditItems("", 2, 1); err != nil {
		t.Fatalf("第 2 页放行: %v", err)
	}

	// 检索：bigram 命中（域过滤 + topK 截断）
	hits, err := s.SearchEduAudit("重复报销", "财务", 5)
	if err != nil || len(hits) != 1 || hits[0].Title != "费用报销审计要点" || hits[0].Score <= 0 {
		t.Fatalf("重复报销应仅命中费用报销条目: err=%v hits=%+v", err, hits)
	}
	if hits, err = s.SearchEduAudit("科研经费", "", 0); err != nil || len(hits) == 0 {
		t.Fatalf("topK 归一后应命中科研条目: err=%v hits=%+v", err, hits)
	}
	if hits, err = s.SearchEduAudit("云计算底层", "", 5); err != nil || len(hits) != 0 {
		t.Fatalf("无关词应零命中: err=%v hits=%+v", err, hits)
	}

	// 存储码 2841：未迁移 edu_audit_item 表，检索候选集查询失败自然触发
	s2, _ := newEduTestService(t)
	if _, err := s2.SearchEduAudit("报销", "", 5); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("缺表检索应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
