// Package service eduadmin：反馈闭环 DB 路径单测（data.OpenMemory 内存库注入：
// 评价门槛/好评归档链路/差评自动回流+时间线/评价列表分页/存储码 2841）
package service

import (
	"testing"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// eduFeedbackTicket 造指定编号/状态的工单
func eduFeedbackTicket(t *testing.T, db *gorm.DB, ticketNo, status string) model.EduTicket {
	t.Helper()
	ticket := model.EduTicket{TicketNo: ticketNo, Channel: "网页", Content: "诉求内容", Status: status}
	if err := db.Create(&ticket).Error; err != nil {
		t.Fatalf("造工单 %s: %v", ticketNo, err)
	}
	return ticket
}

// eduFeedbackTicketStatus 重读工单当前状态
func eduFeedbackTicketStatus(t *testing.T, db *gorm.DB, id uint) string {
	t.Helper()
	var ticket model.EduTicket
	if err := db.First(&ticket, id).Error; err != nil {
		t.Fatalf("重读工单: %v", err)
	}
	return ticket.Status
}

// TestEduFeedbackDB 反馈闭环主流程（内存库）
func TestEduFeedbackDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduTicket{}, &model.EduTicketReview{}, &model.EduTicketTimeline{})

	// 工单不存在 → 2842；非办结态 → 2842；评分白名单外 → 2842
	if _, err := s.ReviewEduTicket(9999, "好评", ""); errx.CodeOf(err) != ErrCodeEduReviewParam {
		t.Fatalf("工单不存在应 2842，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	working := eduFeedbackTicket(t, db, "T-F-1", "办理")
	if _, err := s.ReviewEduTicket(working.ID, "好评", ""); errx.CodeOf(err) != ErrCodeEduReviewParam {
		t.Fatalf("非办结应 2842，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	done := eduFeedbackTicket(t, db, "T-F-2", "办结")
	if _, err := s.ReviewEduTicket(done.ID, "中评", ""); errx.CodeOf(err) != ErrCodeEduReviewParam {
		t.Fatalf("评分白名单外应 2842，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 好评：评价落库，工单推进 评价
	good, err := s.ReviewEduTicket(done.ID, "好评", "非常满意")
	if err != nil || good.Score != "好评" || good.TicketId != done.ID {
		t.Fatalf("好评应落库: err=%v review=%+v", err, good)
	}
	if st := eduFeedbackTicketStatus(t, db, done.ID); st != "评价" {
		t.Fatalf("好评后工单应 评价，实际 %s", st)
	}

	// 归档：仅评价态可归档；非评价态 → 2842
	archived, err := s.ArchiveEduTicket(done.ID)
	if err != nil || archived.Status != "归档" {
		t.Fatalf("归档应成功: err=%v ticket=%+v", err, archived)
	}
	if st := eduFeedbackTicketStatus(t, db, done.ID); st != "归档" {
		t.Fatalf("归档后库内应 归档，实际 %s", st)
	}
	if _, err := s.ArchiveEduTicket(working.ID); errx.CodeOf(err) != ErrCodeEduReviewParam {
		t.Fatalf("非评价态归档应 2842，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.ArchiveEduTicket(9999); errx.CodeOf(err) != ErrCodeEduReviewParam {
		t.Fatalf("归档不存在应 2842，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 差评：工单回流 办理 + 时间线留痕（12345 平台/系统自动）
	bad := eduFeedbackTicket(t, db, "T-F-3", "办结")
	badReview, err := s.ReviewEduTicket(bad.ID, "差评", "处理太慢")
	if err != nil || badReview.Score != "差评" {
		t.Fatalf("差评应落库: err=%v review=%+v", err, badReview)
	}
	if st := eduFeedbackTicketStatus(t, db, bad.ID); st != "办理" {
		t.Fatalf("差评后工单应回流 办理，实际 %s", st)
	}
	var timeline model.EduTicketTimeline
	if err := db.Where("ticket_id = ?", bad.ID).First(&timeline).Error; err != nil ||
		timeline.Dept != "12345 平台" || timeline.Operator != "系统自动" {
		t.Fatalf("差评应留时间线: err=%v timeline=%+v", err, timeline)
	}

	// 评价列表：评分白名单外 → 2842；好评过滤 1 条；全量 2 条；倒序+钳位
	if _, _, err := s.GetEduTicketReviews("中评", 1, 20); errx.CodeOf(err) != ErrCodeEduReviewParam {
		t.Fatalf("评分白名单外应 2842，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	list, total, err := s.GetEduTicketReviews("好评", 1, 20)
	if err != nil || total != 1 || len(list) != 1 || list[0].TicketId != done.ID {
		t.Fatalf("好评过滤应 1 条: err=%v total=%d list=%+v", err, total, list)
	}
	if _, total, err = s.GetEduTicketReviews("", 0, 999); err != nil || total != 2 {
		t.Fatalf("不过滤应 2 条（page/pageSize 钳位）: err=%v total=%d", err, total)
	}

	// 存储码 2841：评价表未迁移 → 评价落库失败
	s2, db2 := newEduTestService(t, &model.EduTicket{}, &model.EduTicketTimeline{})
	tk2 := eduFeedbackTicket(t, db2, "T-F-9", "办结")
	if _, err := s2.ReviewEduTicket(tk2.ID, "好评", ""); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("评价表缺失应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 存储码 2841：时间线表未迁移 → 差评回流留痕落库失败（评价与状态更新已先行成功）
	s3, db3 := newEduTestService(t, &model.EduTicket{}, &model.EduTicketReview{})
	tk3 := eduFeedbackTicket(t, db3, "T-F-8", "办结")
	if _, err := s3.ReviewEduTicket(tk3.ID, "差评", "再次不满意"); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("时间线表缺失应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
