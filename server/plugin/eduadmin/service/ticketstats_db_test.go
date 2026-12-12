// Package service eduadmin：工单统计 DB 路径单测（data.OpenMemory 内存库：
// 四表聚合口径数值锚点/CSV 导出/空库全零/存储码 2841）
package service

import (
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestEduTicketstatsDB 工单统计主流程（内存库）
func TestEduTicketstatsDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduTicket{}, &model.EduTicketUrge{}, &model.EduTicketReview{}, &model.EduDispatchLog{})

	// 造数：3 闭环 + 1 受理；督办临近+超时；评价 2 好 1 差；分派教务处×2、后勤×1
	tickets := []model.EduTicket{
		{TicketNo: "S-1", Status: "办结", Channel: "网页", DemandType: "教务"},
		{TicketNo: "S-2", Status: "评价", Channel: "网页", DemandType: "教务"},
		{TicketNo: "S-3", Status: "归档", Channel: "企微", DemandType: "后勤"},
		{TicketNo: "S-4", Status: "受理", Channel: "小程序", DemandType: "信息化"},
	}
	for i := range tickets {
		if err := db.Create(&tickets[i]).Error; err != nil {
			t.Fatalf("造工单: %v", err)
		}
	}
	seeds := []any{
		&model.EduTicketUrge{TicketId: tickets[0].ID, Level: "临近"},
		&model.EduTicketUrge{TicketId: tickets[1].ID, Level: "超时"},
		&model.EduTicketReview{TicketId: tickets[0].ID, Score: "好评"},
		&model.EduTicketReview{TicketId: tickets[1].ID, Score: "好评"},
		&model.EduTicketReview{TicketId: tickets[2].ID, Score: "差评"},
		&model.EduDispatchLog{TicketId: tickets[0].ID, Dept: "教务处"},
		&model.EduDispatchLog{TicketId: tickets[1].ID, Dept: "教务处"},
		&model.EduDispatchLog{TicketId: tickets[2].ID, Dept: "后勤保障处"},
	}
	for _, seed := range seeds {
		if err := db.Create(seed).Error; err != nil {
			t.Fatalf("造数: %v", err)
		}
	}

	// 聚合口径数值锚点
	st, err := s.GetEduTicketStats()
	if err != nil {
		t.Fatalf("统计: %v", err)
	}
	if st.Total != 4 || st.Closed != 3 || st.CloseRate != 0.75 {
		t.Fatalf("总量/办结/办结率不符: %+v", st)
	}
	if st.UrgedNear != 1 || st.UrgedOver != 1 || st.OverdueRate != 0.25 {
		t.Fatalf("督办计数不符: %+v", st)
	}
	if st.Reviews != 3 || st.GoodRate != 0.67 {
		t.Fatalf("满意率应 2/3=0.67: %+v", st)
	}
	if st.ChannelCounts["网页"] != 2 || st.ChannelCounts["企微"] != 1 || st.ChannelCounts["小程序"] != 1 {
		t.Fatalf("渠道计数不符: %+v", st.ChannelCounts)
	}
	if len(st.TopTypes) != 3 || st.TopTypes[0].Type != "教务" || st.TopTypes[0].Count != 2 {
		t.Fatalf("高频诉求 Top3 不符: %+v", st.TopTypes)
	}
	if len(st.DeptEffList) != 2 || st.DeptEffList[0].Dept != "教务处" || st.DeptEffList[0].Dispatch != 2 {
		t.Fatalf("部门效率不符: %+v", st.DeptEffList)
	}

	// CSV 导出（I07 口径）
	csv, err := s.ExportEduTicketStats()
	if err != nil || !strings.HasPrefix(csv, "指标,数值\n") || !strings.Contains(csv, "工单总量,4") || !strings.Contains(csv, "办结率,75%") {
		t.Fatalf("CSV 导出不符: err=%v csv=%s", err, csv)
	}

	// 空库 → 全零口径不报错
	s2, _ := newEduTestService(t, &model.EduTicket{}, &model.EduTicketUrge{}, &model.EduTicketReview{}, &model.EduDispatchLog{})
	st2, err := s2.GetEduTicketStats()
	if err != nil || st2.Total != 0 || st2.CloseRate != 0 || st2.GoodRate != 0 {
		t.Fatalf("空库应全零: err=%v st=%+v", err, st2)
	}

	// 存储码 2841：督办表缺失 → 统计失败
	s3, _ := newEduTestService(t, &model.EduTicket{})
	if _, err := s3.GetEduTicketStats(); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("缺 edu_ticket_urge 表应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
