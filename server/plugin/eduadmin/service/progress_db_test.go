// Package service eduadmin：工单进度与督办 DB 路径单测（data.OpenMemory 内存库注入：
// 工单不存在 2840/时间线落库与列表/超时扫描三档与幂等督办/等级过滤/存储码 2841 透出）
package service

import (
	"testing"
	"time"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestEduProgressDB 工单进度与督办主流程（内存库）
func TestEduProgressDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduTicket{}, &model.EduTicketTimeline{}, &model.EduTicketUrge{})
	now := time.Now()

	// 造数：A=分派态已超时限；B=办理态临近（剩 4h）；C=办理态充裕；D=受理态不参与扫描；E=时限类别非法
	// （CreatedAt 为内嵌字段，字面量按语言版本限制不可直接赋值，落库前逐张设置过去时点，gorm 保留非零值）
	tickets := []*model.EduTicket{
		{TicketNo: "T-A", Channel: "网页", DeadlineClass: "简单24h", Status: "分派"},
		{TicketNo: "T-B", Channel: "网页", DeadlineClass: "简单24h", Status: "办理"},
		{TicketNo: "T-C", Channel: "网页", DeadlineClass: "复杂7工作日", Status: "办理"},
		{TicketNo: "T-D", Channel: "网页", DeadlineClass: "简单24h", Status: "受理"},
		{TicketNo: "T-E", Channel: "网页", DeadlineClass: "特急", Status: "办理"},
	}
	ages := []time.Duration{-30 * time.Hour, -20 * time.Hour, -1 * time.Hour, -30 * time.Hour, -30 * time.Hour}
	for i, tk := range tickets {
		tk.CreatedAt = now.Add(ages[i])
	}
	for _, tk := range tickets {
		if err := db.Create(tk).Error; err != nil {
			t.Fatalf("造工单 %s: %v", tk.TicketNo, err)
		}
	}
	a, b := tickets[0], tickets[1]

	// 时间线：工单不存在 → 2840（既有口径：任意查找错误都当工单不存在）
	if _, err := s.AddEduTicketTimeline(&model.EduTicketTimeline{TicketId: 9999, Dept: "后勤处", Content: "x"}); errx.CodeOf(err) != ErrCodeEduProgressParam {
		t.Fatalf("工单不存在应 2840，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	// 工单存在但内容/单位缺失 → 2840
	if _, err := s.AddEduTicketTimeline(&model.EduTicketTimeline{TicketId: a.ID, Dept: " ", Content: ""}); errx.CodeOf(err) != ErrCodeEduProgressParam {
		t.Fatalf("办理单位与进展说明缺失应 2840，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	// 正常新增：OccurredAt 缺省自动补当前时点
	tl := &model.EduTicketTimeline{TicketId: a.ID, Dept: "后勤处", Operator: "王五", Content: "已派单维修"}
	if _, err := s.AddEduTicketTimeline(tl); err != nil || tl.ID == 0 || tl.OccurredAt == "" {
		t.Fatalf("新增时间线: err=%v id=%d occurredAt=%q", err, tl.ID, tl.OccurredAt)
	}
	var tlRow model.EduTicketTimeline
	if err := db.First(&tlRow, tl.ID).Error; err != nil || tlRow.Dept != "后勤处" {
		t.Fatalf("时间线应落库: err=%v row=%+v", err, tlRow)
	}

	// 超时扫描首轮：A 超时、B 临近，C/D/E 不产生
	created, err := s.ScanEduTicketOverdue()
	if err != nil || len(created) != 2 {
		t.Fatalf("首轮扫描应产生 2 条督办: err=%v n=%d", err, len(created))
	}
	var urgeRows []model.EduTicketUrge
	if err := db.Order("id ASC").Find(&urgeRows).Error; err != nil || len(urgeRows) != 2 {
		t.Fatalf("督办应落库 2 条: err=%v n=%d", err, len(urgeRows))
	}
	if urgeRows[0].TicketId != a.ID || urgeRows[0].Level != "超时" {
		t.Fatalf("A 应超时督办: %+v", urgeRows[0])
	}
	if urgeRows[1].TicketId != b.ID || urgeRows[1].Level != "临近" {
		t.Fatalf("B 应临近提醒: %+v", urgeRows[1])
	}
	// 二轮扫描：按 工单+等级 幂等，不重复落库
	if created, err = s.ScanEduTicketOverdue(); err != nil || len(created) != 0 {
		t.Fatalf("二轮扫描应幂等: err=%v n=%d", err, len(created))
	}

	// 督办记录列表：等级白名单外 → 2840；等级过滤生效
	if _, err := s.GetEduTicketUrges("全部"); errx.CodeOf(err) != ErrCodeEduProgressParam {
		t.Fatalf("等级白名单外应 2840，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	list, err := s.GetEduTicketUrges("超时")
	if err != nil || len(list) != 1 || list[0].TicketId != a.ID {
		t.Fatalf("超时过滤应 1 条: err=%v n=%d", err, len(list))
	}
	if list, err = s.GetEduTicketUrges(""); err != nil || len(list) != 2 {
		t.Fatalf("不过滤应 2 条: err=%v n=%d", err, len(list))
	}

	// 时间线列表：按工单过滤、id 倒序
	if _, err := s.AddEduTicketTimeline(&model.EduTicketTimeline{TicketId: a.ID, Dept: "维修班", Content: "已更换灯管"}); err != nil {
		t.Fatalf("新增第二条时间线: %v", err)
	}
	tls, err := s.GetEduTicketTimelines(a.ID)
	if err != nil || len(tls) != 2 || tls[0].ID < tls[1].ID {
		t.Fatalf("A 时间线应 2 条且倒序: err=%v n=%d", err, len(tls))
	}
	if tls, err = s.GetEduTicketTimelines(b.ID); err != nil || len(tls) != 0 {
		t.Fatalf("B 时间线应为空: err=%v n=%d", err, len(tls))
	}

	// 存储码 2841 自然触发：不迁移表
	s2, _ := newEduTestService(t)
	if _, err := s2.ScanEduTicketOverdue(); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("扫描查表失败应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s2.GetEduTicketTimelines(1); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("时间线查表失败应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
