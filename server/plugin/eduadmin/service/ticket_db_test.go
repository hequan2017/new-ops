// Package service eduadmin：AI-12345 工单 DB 路径单测（data.OpenMemory 内存库：
// 参数校验/当日序号生成/状态机推进落库/列表过滤分页钳位/存储码 2841）
package service

import (
	"fmt"
	"testing"
	"time"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestEduTicketDB 工单主流程（内存库）
func TestEduTicketDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduTicket{})

	// 参数校验 → 2836
	if _, err := s.CreateEduTicket(&model.EduTicket{Channel: "电话", Content: "x", DemandType: "教务", DeadlineClass: "简单24h"}); errx.CodeOf(err) != ErrCodeEduTicketParam {
		t.Fatalf("白名单外渠道应 2836，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.CreateEduTicket(&model.EduTicket{Channel: "网页", Content: "  ", DemandType: "教务", DeadlineClass: "简单24h"}); errx.CodeOf(err) != ErrCodeEduTicketParam {
		t.Fatalf("内容缺失应 2836，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.CreateEduTicket(&model.EduTicket{Channel: "网页", Content: "x", DemandType: "", DeadlineClass: "简单24h"}); errx.CodeOf(err) != ErrCodeEduTicketParam {
		t.Fatalf("诉求类型缺失应 2836，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.CreateEduTicket(&model.EduTicket{Channel: "网页", Content: "x", DemandType: "教务", DeadlineClass: "即时"}); errx.CodeOf(err) != ErrCodeEduTicketParam {
		t.Fatalf("时限类别非法应 2836，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 创建 → 受理 + 当日唯一序号
	today := time.Now().Format("20060102")
	t1, err := s.CreateEduTicket(&model.EduTicket{Channel: "网页", Content: "选课异常", DemandType: "教务", DeadlineClass: "简单24h"})
	if err != nil || t1.ID == 0 || t1.Status != "受理" || t1.TicketNo != "T-"+today+"-0001" {
		t.Fatalf("创建工单不符: err=%v out=%+v", err, t1)
	}
	t2, err := s.CreateEduTicket(&model.EduTicket{Channel: "企微", Content: "宿舍报修", DemandType: "后勤", DeadlineClass: "一般3工作日"})
	if err != nil || t2.TicketNo != "T-"+today+"-0002" {
		t.Fatalf("第二单序号应累加: err=%v out=%+v", err, t2)
	}

	// 详情/不存在
	if got, err := s.GetEduTicket(t1.ID); err != nil || got.ID != t1.ID {
		t.Fatalf("详情应取回: err=%v got=%+v", err, got)
	}
	if _, err := s.GetEduTicket(999); errx.CodeOf(err) != ErrCodeEduTicketNotFound {
		t.Fatalf("详情不存在应 2837，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.AdvanceEduTicket(999); errx.CodeOf(err) != ErrCodeEduTicketNotFound {
		t.Fatalf("推进不存在应 2837，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 推进：受理→分派→办理→办结→评价→归档，归档后再推 2836
	t2, err = s.AdvanceEduTicket(t2.ID)
	if err != nil || t2.Status != "分派" {
		t.Fatalf("推进 t2 应到分派: err=%v got=%s", err, t2.Status)
	}
	cur := t1
	for _, want := range []string{"分派", "办理", "办结", "评价", "归档"} {
		cur, err = s.AdvanceEduTicket(cur.ID)
		if err != nil || cur.Status != want {
			t.Fatalf("应推进到 %s: err=%v got=%s", want, err, cur.Status)
		}
	}
	if _, err := s.AdvanceEduTicket(cur.ID); errx.CodeOf(err) != ErrCodeEduTicketParam {
		t.Fatalf("终态再推进应 2836，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	var row model.EduTicket
	if err := db.First(&row, cur.ID).Error; err != nil || row.Status != "归档" {
		t.Fatalf("推进应落库: err=%v row=%+v", err, row)
	}

	// 列表过滤
	if list, total, err := s.GetEduTickets("企微", "", "", 1, 10); err != nil || total != 1 || len(list) != 1 || list[0].ID != t2.ID {
		t.Fatalf("渠道过滤不符: err=%v total=%d list=%+v", err, total, list)
	}
	if _, total, err := s.GetEduTickets("", "分派", "", 1, 10); err != nil || total != 1 {
		t.Fatalf("状态过滤不符: err=%v total=%d", err, total)
	}
	if list, total, err := s.GetEduTickets("", "", "后", 1, 10); err != nil || total != 1 || len(list) != 1 || list[0].ID != t2.ID {
		t.Fatalf("诉求类型关键字过滤不符: err=%v total=%d list=%+v", err, total, list)
	}
	if _, _, err := s.GetEduTickets("电话", "", "", 1, 10); errx.CodeOf(err) != ErrCodeEduTicketParam {
		t.Fatalf("列表渠道白名单应 2836，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, _, err := s.GetEduTickets("", "未知", "", 1, 10); errx.CodeOf(err) != ErrCodeEduTicketParam {
		t.Fatalf("列表状态白名单应 2836，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 分页与钳位：批量补足到 25 条
	for i := 0; i < 23; i++ {
		seed := &model.EduTicket{TicketNo: fmt.Sprintf("T-seed-%03d", i), Channel: "小程序", DemandType: "信息化", Content: "批量", DeadlineClass: "简单24h", Status: "受理"}
		if err := db.Create(seed).Error; err != nil {
			t.Fatalf("造数: %v", err)
		}
	}
	if page1, total, err := s.GetEduTickets("", "", "", 1, 20); err != nil || total != 25 || len(page1) != 20 {
		t.Fatalf("第一页应 total=25 取 20 条: err=%v total=%d n=%d", err, total, len(page1))
	}
	if page2, total, err := s.GetEduTickets("", "", "", 2, 20); err != nil || total != 25 || len(page2) != 5 {
		t.Fatalf("第二页应取 5 条: err=%v total=%d n=%d", err, total, len(page2))
	}
	if list2, total, err := s.GetEduTickets("", "", "", 0, 500); err != nil || total != 25 || len(list2) != 20 {
		t.Fatalf("page<1→1、pageSize>200→20: err=%v total=%d n=%d", err, total, len(list2))
	}

	// 存储码 2841：工单表缺失 → 序号计数失败
	s2, _ := newEduTestService(t)
	_, err = s2.CreateEduTicket(&model.EduTicket{Channel: "网页", Content: "x", DemandType: "教务", DeadlineClass: "简单24h"})
	wantEduCode(t, "缺 edu_ticket 表的序号计数", err, ErrCodeEduStore)
}
