// Package service crossauth：联合运维 DB 路径单测（内存库：工单创建与编号、状态机推进守卫、
// 协同消息、远程协助授权与撤销、列表过滤与分段错误码）
package service

import (
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
)

// TestCaOpsTicketDB 工单主流程（内存库）
func TestCaOpsTicketDB(t *testing.T) {
	s, _ := newCaTestService(t, &model.CaOpsTicket{}, &model.CaOpsMessage{}, &model.CaRemoteAssist{})

	// 入参缺失 2923
	_, err := s.CreateCaOpsTicket(" ", "标题")
	wantCaCode(t, "创建空院校", err, ErrCodeCaOpsParam)

	// 创建：编号按库内计数递增，初始态 提交
	a, err := s.CreateCaOpsTicket("甲校", "投影仪故障")
	if err != nil {
		t.Fatalf("创建工单A: %v", err)
	}
	if a.TicketNo != "CAOPS-0001" || a.Status != "提交" || a.ID == 0 {
		t.Fatalf("工单A不符: %+v", a)
	}
	b, err := s.CreateCaOpsTicket("乙校", "门禁失灵")
	if err != nil {
		t.Fatalf("创建工单B: %v", err)
	}
	if b.TicketNo != "CAOPS-0002" {
		t.Fatalf("工单B编号应递增: %+v", b)
	}

	// 推进：工单不存在 2924
	_, err = s.AdvanceCaOpsTicket(999, "x")
	wantCaCode(t, "推进不存在工单", err, ErrCodeCaOpsNotFound)
	// 推进：进入分配缺承接方 2923，且状态不得被改动
	_, err = s.AdvanceCaOpsTicket(a.ID, "  ")
	wantCaCode(t, "分配缺承接方", err, ErrCodeCaOpsParam)
	tickets, err := s.GetCaOpsTickets("提交", "")
	if err != nil || len(tickets) != 2 {
		t.Fatalf("缺承接方拒绝后两单应仍为提交: err=%v n=%d", err, len(tickets))
	}
	// 线性推进 提交→分配→处理→闭环
	if _, err := s.AdvanceCaOpsTicket(a.ID, "乙校运维"); err != nil {
		t.Fatalf("提交→分配: %v", err)
	}
	if _, err := s.AdvanceCaOpsTicket(a.ID, ""); err != nil {
		t.Fatalf("分配→处理: %v", err)
	}
	if _, err := s.AdvanceCaOpsTicket(a.ID, ""); err != nil {
		t.Fatalf("处理→闭环: %v", err)
	}
	got, err := s.GetCaOpsTickets("闭环", "甲校")
	if err != nil || len(got) != 1 || got[0].ID != a.ID || got[0].Assignee != "乙校运维" {
		t.Fatalf("A 应闭环且承接方已记: err=%v got=%+v", err, got)
	}
	// 终态不可推进 2923
	_, err = s.AdvanceCaOpsTicket(a.ID, "")
	wantCaCode(t, "终态推进", err, ErrCodeCaOpsParam)

	// 协同消息：工单不存在 2924、入参 2923、成功后升序回读
	_, err = s.PostCaOpsMessage(999, "甲校", "您好")
	wantCaCode(t, "消息工单不存在", err, ErrCodeCaOpsNotFound)
	_, err = s.PostCaOpsMessage(b.ID, " ", "您好")
	wantCaCode(t, "消息空发送方", err, ErrCodeCaOpsParam)
	if _, err := s.PostCaOpsMessage(b.ID, "甲校", "第一"); err != nil {
		t.Fatalf("消息1: %v", err)
	}
	if _, err := s.PostCaOpsMessage(b.ID, "乙校", "第二"); err != nil {
		t.Fatalf("消息2: %v", err)
	}
	msgs, err := s.GetCaOpsMessages(b.ID)
	if err != nil || len(msgs) != 2 || msgs[0].Content != "第一" || msgs[1].Content != "第二" {
		t.Fatalf("消息应升序两条: err=%v %+v", err, msgs)
	}

	// 远程协助：范围白名单 2923、成功授权、工单过滤、撤销与重复撤销
	_, err = s.GrantCaRemoteAssist(b.ID, "乙校运维", "甲校", "完全控制")
	wantCaCode(t, "非法范围", err, ErrCodeCaOpsParam)
	assist, err := s.GrantCaRemoteAssist(b.ID, "乙校运维", "甲校", "只读")
	if err != nil || assist.Scope != "只读" || assist.Revoked {
		t.Fatalf("授权应成功: err=%v %+v", err, assist)
	}
	if list, err := s.GetCaRemoteAssists(0); err != nil || len(list) != 1 {
		t.Fatalf("全量授权记录应 1 条: err=%v n=%d", err, len(list))
	}
	if list, err := s.GetCaRemoteAssists(a.ID); err != nil || len(list) != 0 {
		t.Fatalf("A 工单授权记录应为空: err=%v n=%d", err, len(list))
	}
	if err := s.RevokeCaRemoteAssist(assist.ID); err != nil {
		t.Fatalf("撤销: %v", err)
	}
	err = s.RevokeCaRemoteAssist(assist.ID)
	wantCaCode(t, "重复撤销", err, ErrCodeCaOpsNotFound)

	// 列表：状态白名单 2923
	_, err = s.GetCaOpsTickets("已完成", "")
	wantCaCode(t, "非法状态过滤", err, ErrCodeCaOpsParam)
}
