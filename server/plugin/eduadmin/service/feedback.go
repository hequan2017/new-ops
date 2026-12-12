// Package service eduadmin：反馈闭环（需求 3.6-36）
// 口径：办结态可评价（好评/差评白名单）；差评自动回流——状态回退 办理 并写
// 时间线留痕（异议工单同口径）；评价态归档终态；评价结果纯函数可测。
package service

import (
	"fmt"
	"time"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（eduadmin 段 2800-2899）
const ErrCodeEduReviewParam = 2842

// reviewOutcome 评价结果（纯函数，测试锚点）：好评→评价态可归档；差评→回流办理
func reviewOutcome(score string) (string, error) {
	switch score {
	case "好评":
		return "评价", nil
	case "差评":
		return "办理", nil
	default:
		return "", errx.New(ErrCodeEduReviewParam, "评分须为 好评/差评")
	}
}

// ReviewEduTicket 评价工单（办结态；差评自动回流办理+时间线留痕）
func (s *EduadminService) ReviewEduTicket(ticketId uint, score, comment string) (*model.EduTicketReview, error) {
	ticket, err := s.repo.FindEduTicket(s.dbh(), ticketId)
	if err != nil {
		return nil, errx.New(ErrCodeEduReviewParam, "工单不存在")
	}
	if ticket.Status != "办结" {
		return nil, errx.New(ErrCodeEduReviewParam, fmt.Sprintf("仅办结工单可评价，当前 %s", ticket.Status))
	}
	next, err := reviewOutcome(score)
	if err != nil {
		return nil, err
	}
	review := &model.EduTicketReview{
		TicketId: ticketId, Score: score, Comment: comment,
		ReviewedAt: time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04"),
	}
	if err := s.repo.CreateEduTicketReview(s.dbh(), review); err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "落库评价失败", err)
	}
	if err := s.repo.UpdateEduTicketStatus(s.dbh(), ticket, next); err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "更新工单状态失败", err)
	}
	if score == "差评" {
		timeline := model.EduTicketTimeline{
			TicketId: ticketId, Dept: "12345 平台", Operator: "系统自动",
			Content:    fmt.Sprintf("差评自动回流：评语「%s」，请重新办理并再次提交办结", comment),
			OccurredAt: review.ReviewedAt,
		}
		if err := s.repo.CreateEduTicketTimeline(s.dbh(), &timeline); err != nil {
			return nil, errx.Wrap(ErrCodeEduStore, "落库回流时间线失败", err)
		}
	}
	return review, nil
}

// ArchiveEduTicket 归档（评价态→归档）
func (s *EduadminService) ArchiveEduTicket(ticketId uint) (*model.EduTicket, error) {
	ticket, err := s.repo.FindEduTicket(s.dbh(), ticketId)
	if err != nil {
		return nil, errx.New(ErrCodeEduReviewParam, "工单不存在")
	}
	if ticket.Status != "评价" {
		return nil, errx.New(ErrCodeEduReviewParam, fmt.Sprintf("仅评价态工单可归档，当前 %s", ticket.Status))
	}
	if err := s.repo.UpdateEduTicketStatus(s.dbh(), ticket, "归档"); err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "更新工单状态失败", err)
	}
	ticket.Status = "归档"
	return ticket, nil
}

// GetEduTicketReviews 评价列表（评分过滤，倒序分页）
func (s *EduadminService) GetEduTicketReviews(score string, page, pageSize int) ([]model.EduTicketReview, int64, error) {
	if score != "" && score != "好评" && score != "差评" {
		return nil, 0, errx.New(ErrCodeEduReviewParam, "评分须为 好评/差评")
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 20
	}
	list, total, err := s.repo.EduTicketReviewList(s.dbh(), score, page, pageSize)
	if err != nil {
		return nil, 0, errx.Wrap(ErrCodeEduStore, "查询评价失败", err)
	}
	return list, total, nil
}
