// Package service eduadmin：智能分派 DB 路径单测（data.OpenMemory 内存库注入：
// 规则保存/命中分派/零命中兜底/人工分派/待派池与分派记录分页/状态机门槛/存储码 2841）
package service

import (
	"fmt"
	"testing"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/global"
	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// eduDispatchSeedRule 造分派规则
func eduDispatchSeedRule(t *testing.T, s *EduadminService, keywords, dept string, priority int) model.EduDispatchRule {
	t.Helper()
	rule, err := s.SaveEduDispatchRule(&model.EduDispatchRule{Keywords: keywords, Dept: dept, Priority: priority})
	if err != nil {
		t.Fatalf("SaveEduDispatchRule(%s): %v", keywords, err)
	}
	return *rule
}

// eduDispatchSeedTicket 造指定编号/状态/内容的工单
func eduDispatchSeedTicket(t *testing.T, db *gorm.DB, ticketNo, status, content string) model.EduTicket {
	t.Helper()
	ticket := model.EduTicket{TicketNo: ticketNo, Channel: "网页", Content: content, Status: status}
	if err := db.Create(&ticket).Error; err != nil {
		t.Fatalf("造工单 %s: %v", ticketNo, err)
	}
	return ticket
}

// eduDispatchTicketStatus 重读工单当前状态
func eduDispatchTicketStatus(t *testing.T, db *gorm.DB, id uint) string {
	t.Helper()
	var ticket model.EduTicket
	if err := db.First(&ticket, id).Error; err != nil {
		t.Fatalf("重读工单: %v", err)
	}
	return ticket.Status
}

// TestEduDispatchDB 智能分派主流程（内存库）
func TestEduDispatchDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduTicket{}, &model.EduDispatchRule{}, &model.EduDispatchLog{})

	// 规则保存：关键词/部门缺失 → 2838
	if _, err := s.SaveEduDispatchRule(&model.EduDispatchRule{Keywords: " ", Dept: "教务处"}); errx.CodeOf(err) != ErrCodeEduDispatchParam {
		t.Fatalf("关键词空白应 2838，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 新建两条规则并更新其一（更新列应落库）
	rule := eduDispatchSeedRule(t, s, "成绩,选课", "教务处", 10)
	eduDispatchSeedRule(t, s, "宿舍,空调", "后勤保障处", 5)
	rule.Keywords = "成绩,选课,转专业"
	rule.Priority = 20
	updated, err := s.SaveEduDispatchRule(&rule)
	if err != nil || updated.ID != rule.ID || updated.Keywords != "成绩,选课,转专业" || updated.Priority != 20 {
		t.Fatalf("规则更新应生效: err=%v out=%+v", err, updated)
	}

	// 更新不存在的规则 → 2839
	if _, err := s.SaveEduDispatchRule(&model.EduDispatchRule{
		GVA_MODEL: global.GVA_MODEL{ID: 9999}, Keywords: "x", Dept: "y",
	}); errx.CodeOf(err) != ErrCodeEduDispatchNotFound {
		t.Fatalf("更新不存在规则应 2839，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 非受理态工单不可分派 → 2838；不存在工单 → 2839
	working := eduDispatchSeedTicket(t, db, "T-D-1", "办理", "我的选课成绩有问题")
	if _, err := s.AutoDispatchEduTicket(working.ID); errx.CodeOf(err) != ErrCodeEduDispatchParam {
		t.Fatalf("非受理态应 2838，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.AutoDispatchEduTicket(9999); errx.CodeOf(err) != ErrCodeEduDispatchNotFound {
		t.Fatalf("工单不存在应 2839，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 命中分派：受理态命中「选课/成绩」→ 教务处规则，分派记录落库，工单推进分派
	ticket := eduDispatchSeedTicket(t, db, "T-D-2", "受理", "我的选课成绩有问题")
	log, err := s.AutoDispatchEduTicket(ticket.ID)
	if err != nil || log.RuleId != rule.ID || log.Dept != "教务处" || !log.Auto {
		t.Fatalf("命中分派应落教务处规则: err=%v log=%+v", err, log)
	}
	if st := eduDispatchTicketStatus(t, db, ticket.ID); st != "分派" {
		t.Fatalf("命中分派后工单应 分派，实际 %s", st)
	}

	// 零命中：工单留待派池（保持受理），记录 RuleId=0
	zero := eduDispatchSeedTicket(t, db, "T-D-3", "受理", "咨询天空为什么是蓝的")
	zlog, err := s.AutoDispatchEduTicket(zero.ID)
	if err != nil || zlog.RuleId != 0 || zlog.Dept != "" {
		t.Fatalf("零命中应兜底记录: err=%v log=%+v", err, zlog)
	}
	if st := eduDispatchTicketStatus(t, db, zero.ID); st != "受理" {
		t.Fatalf("零命中工单应保持 受理，实际 %s", st)
	}

	// 人工兜底：部门空白 → 2838；正常分派 → 记录落库+工单推进分派
	if _, err := s.ManualDispatchEduTicket(zero.ID, "  "); errx.CodeOf(err) != ErrCodeEduDispatchParam {
		t.Fatalf("部门空白应 2838，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	man, err := s.ManualDispatchEduTicket(zero.ID, "后勤保障处")
	if err != nil || man.Auto || man.Dept != "后勤保障处" {
		t.Fatalf("人工分派应落库: err=%v log=%+v", err, man)
	}
	if st := eduDispatchTicketStatus(t, db, zero.ID); st != "分派" {
		t.Fatalf("人工分派后工单应 分派，实际 %s", st)
	}

	// 待派池：仅受理态、id 升序；分页参数越界钳位（page<1→1，pageSize>200→20）
	for i := 0; i < 3; i++ {
		eduDispatchSeedTicket(t, db, fmt.Sprintf("T-D-P%d", i), "受理", fmt.Sprintf("待派事项%d", i))
	}
	eduDispatchSeedTicket(t, db, "T-D-X", "分派", "已分派不进待派池")
	list, total, err := s.GetEduPendingTickets(1, 2)
	if err != nil || total != 3 || len(list) != 2 || list[0].ID >= list[1].ID {
		t.Fatalf("待派池应 3 总数/2 每页且升序: err=%v total=%d list=%+v", err, total, list)
	}
	if _, total, err = s.GetEduPendingTickets(0, 999); err != nil || total != 3 {
		t.Fatalf("分页钳位后仍应 3 条: err=%v total=%d", err, total)
	}

	// 分派记录：按工单过滤（命中工单 1 条），不过滤共 3 条（命中/零命中/人工）
	logs, total, err := s.GetEduDispatchLogs(ticket.ID, 1, 20)
	if err != nil || total != 1 || len(logs) != 1 {
		t.Fatalf("按工单过滤应 1 条: err=%v total=%d logs=%+v", err, total, logs)
	}
	if _, total, err = s.GetEduDispatchLogs(0, 1, 20); err != nil || total != 3 {
		t.Fatalf("不过滤应 3 条: err=%v total=%d", err, total)
	}

	// 存储码 2841：规则表未迁移 → 规则查询失败
	s3, db3 := newEduTestService(t, &model.EduTicket{})
	tk3 := eduDispatchSeedTicket(t, db3, "T-D-9", "受理", "任意内容")
	if _, err := s3.AutoDispatchEduTicket(tk3.ID); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("规则表缺失应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 存储码 2841：分派记录表未迁移 → 落库失败
	s2, db2 := newEduTestService(t, &model.EduTicket{}, &model.EduDispatchRule{})
	tk2 := eduDispatchSeedTicket(t, db2, "T-D-8", "受理", "宿舍空调坏了")
	if _, err := s2.AutoDispatchEduTicket(tk2.ID); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("分派记录表缺失应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s2.ManualDispatchEduTicket(tk2.ID, "后勤保障处"); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("人工分派落库失败应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
