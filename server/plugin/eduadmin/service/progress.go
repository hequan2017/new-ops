// Package service eduadmin：工单进度与督办（需求 3.6-36）
// 口径：时限=受理（创建）时间+时限类别小时数（复用 P25 TicketDeadlineHours）；
// 超时扫描三档——超时限=超时自动督办、剩余<6h=临近提醒、其余正常；
// 督办记录按 工单+等级 幂等（同一等级只督办一次）。
package service

import (
	"strings"
	"time"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（eduadmin 段 2800-2899）
const ErrCodeEduProgressParam = 2840

// urgeLevel 督办等级（纯函数，测试锚点）：超时/临近/空
func urgeLevel(now, deadline time.Time) string {
	switch {
	case now.After(deadline):
		return "超时"
	case deadline.Sub(now) < 6*time.Hour:
		return "临近"
	default:
		return ""
	}
}

// ticketDeadlineTime 工单时限时点（纯函数，测试锚点）：创建时间+时限小时
func ticketDeadlineTime(createdAt time.Time, deadlineClass string) (time.Time, error) {
	hours, err := TicketDeadlineHours(deadlineClass)
	if err != nil {
		return time.Time{}, err
	}
	return createdAt.Add(time.Duration(hours) * time.Hour), nil
}

// AddEduTicketTimeline 新增时间线
func (s *EduadminService) AddEduTicketTimeline(in *model.EduTicketTimeline) (*model.EduTicketTimeline, error) {
	if _, err := s.repo.FindEduTicket(s.dbh(), in.TicketId); err != nil {
		return nil, errx.New(ErrCodeEduProgressParam, "工单不存在")
	}
	if strings.TrimSpace(in.Content) == "" || strings.TrimSpace(in.Dept) == "" {
		return nil, errx.New(ErrCodeEduProgressParam, "办理单位与进展说明必填")
	}
	if in.OccurredAt == "" {
		in.OccurredAt = time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04")
	}
	if err := s.repo.CreateEduTicketTimeline(s.dbh(), in); err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "创建工单时间线失败", err)
	}
	return in, nil
}

// GetEduTicketTimelines 时间线列表（工单过滤，倒序）
func (s *EduadminService) GetEduTicketTimelines(ticketId uint) ([]model.EduTicketTimeline, error) {
	list, err := s.repo.EduTicketTimelineList(s.dbh(), ticketId)
	if err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "查询工单时间线失败", err)
	}
	return list, nil
}

// ScanEduTicketOverdue 超时扫描（分派/办理态工单，临近/超时幂等督办落库）
func (s *EduadminService) ScanEduTicketOverdue() ([]model.EduTicketUrge, error) {
	tickets, err := s.repo.EduTicketScanList(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "查询工单失败", err)
	}
	now := time.Now()
	cst := time.FixedZone("CST", 8*3600)
	created := make([]model.EduTicketUrge, 0)
	for _, t := range tickets {
		deadline, err := ticketDeadlineTime(t.CreatedAt, t.DeadlineClass)
		if err != nil {
			continue
		}
		level := urgeLevel(now, deadline)
		if level == "" {
			continue
		}
		count, err := s.repo.CountEduTicketUrge(s.dbh(), t.ID, level)
		if err != nil {
			return nil, errx.Wrap(ErrCodeEduStore, "查询督办记录失败", err)
		}
		if count > 0 {
			continue
		}
		urge := model.EduTicketUrge{
			TicketId: t.ID, Level: level,
			DeadlineAt: deadline.In(cst).Format("2006-01-02 15:04"),
			UrgedAt:    now.In(cst).Format("2006-01-02 15:04"),
		}
		if err := s.repo.CreateEduTicketUrge(s.dbh(), &urge); err != nil {
			return nil, errx.Wrap(ErrCodeEduStore, "落库督办记录失败", err)
		}
		created = append(created, urge)
	}
	return created, nil
}

// GetEduTicketUrges 督办记录列表
func (s *EduadminService) GetEduTicketUrges(level string) ([]model.EduTicketUrge, error) {
	if level != "" && level != "临近" && level != "超时" {
		return nil, errx.New(ErrCodeEduProgressParam, "等级须为 临近/超时")
	}
	list, err := s.repo.EduTicketUrgeList(s.dbh(), level)
	if err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "查询督办记录失败", err)
	}
	return list, nil
}
