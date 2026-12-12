// Package service eduadmin：AI-12345 工单（需求 3.6-36）
// 口径：唯一编号 T-yyyyMMdd-序号；渠道白名单（网页/企微/小程序）；时限类别
// （简单24h=24h/一般3工作日=72h/复杂7工作日=168h，纯函数）；状态机线性流转
// 受理→分派→办理→办结→评价→归档（非法跳转拒绝）。
package service

import (
	"fmt"
	"strings"
	"time"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（eduadmin 段 2800-2899）
const (
	ErrCodeEduTicketParam    = 2836
	ErrCodeEduTicketNotFound = 2837
)

// EduTicketChannels 渠道白名单
var EduTicketChannels = []string{"网页", "企微", "小程序"}

// EduTicketStatuses 状态机节点（线性）
var EduTicketStatuses = []string{"受理", "分派", "办理", "办结", "评价", "归档"}

// EduDeadlineClasses 时限类别白名单
var EduDeadlineClasses = []string{"简单24h", "一般3工作日", "复杂7工作日"}

// TicketDeadlineHours 时限类别→时限小时（纯函数，测试锚点）
func TicketDeadlineHours(class string) (int, error) {
	switch class {
	case "简单24h":
		return 24, nil
	case "一般3工作日":
		return 72, nil
	case "复杂7工作日":
		return 168, nil
	default:
		return 0, errx.New(ErrCodeEduTicketParam, "时限类别须为 简单24h/一般3工作日/复杂7工作日")
	}
}

// nextTicketStatus 状态机下一节点（纯函数，测试锚点）
func nextTicketStatus(from string) (string, error) {
	for i, st := range EduTicketStatuses {
		if st == from {
			if i+1 >= len(EduTicketStatuses) {
				return "", errx.New(ErrCodeEduTicketParam, fmt.Sprintf("已处于终态 %s", from))
			}
			return EduTicketStatuses[i+1], nil
		}
	}
	return "", errx.New(ErrCodeEduTicketParam, fmt.Sprintf("未知状态: %s", from))
}

func validTicketStatus(st string) bool {
	for _, s := range EduTicketStatuses {
		if s == st {
			return true
		}
	}
	return false
}

// genEduTicketNo 工单号：T-yyyyMMdd-序号
func (s *EduadminService) genEduTicketNo() (string, error) {
	today := time.Now().Format("20060102")
	count, err := s.repo.CountEduTicketByNoPrefix(s.dbh(), "T-"+today+"-")
	if err != nil {
		return "", errx.Wrap(ErrCodeEduStore, "查询工单序号失败", err)
	}
	return fmt.Sprintf("T-%s-%04d", today, count+1), nil
}

// CreateEduTicket 创建工单（受理）
func (s *EduadminService) CreateEduTicket(in *model.EduTicket) (*model.EduTicket, error) {
	validChannel := false
	for _, c := range EduTicketChannels {
		if c == in.Channel {
			validChannel = true
		}
	}
	if !validChannel {
		return nil, errx.New(ErrCodeEduTicketParam, "渠道须为 网页/企微/小程序")
	}
	if strings.TrimSpace(in.Content) == "" || strings.TrimSpace(in.DemandType) == "" {
		return nil, errx.New(ErrCodeEduTicketParam, "诉求类型与内容必填")
	}
	if _, err := TicketDeadlineHours(in.DeadlineClass); err != nil {
		return nil, err
	}
	in.Status = "受理"
	no, err := s.genEduTicketNo()
	if err != nil {
		return nil, err
	}
	in.TicketNo = no
	if err := s.repo.CreateEduTicket(s.dbh(), in); err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "创建工单失败", err)
	}
	return in, nil
}

// AdvanceEduTicket 状态推进（线性下一节点）
func (s *EduadminService) AdvanceEduTicket(id uint) (*model.EduTicket, error) {
	ticket, err := s.repo.FindEduTicket(s.dbh(), id)
	if err != nil {
		return nil, errx.New(ErrCodeEduTicketNotFound, "工单不存在")
	}
	next, err := nextTicketStatus(ticket.Status)
	if err != nil {
		return nil, err
	}
	if err := s.repo.UpdateEduTicketStatus(s.dbh(), ticket, next); err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "更新工单状态失败", err)
	}
	ticket.Status = next
	return ticket, nil
}

// GetEduTickets 工单列表（渠道/状态过滤，倒序分页）
func (s *EduadminService) GetEduTickets(channel, status, demandType string, page, pageSize int) ([]model.EduTicket, int64, error) {
	if channel != "" {
		valid := false
		for _, c := range EduTicketChannels {
			if c == channel {
				valid = true
			}
		}
		if !valid {
			return nil, 0, errx.New(ErrCodeEduTicketParam, "渠道须为 网页/企微/小程序")
		}
	}
	if status != "" && !validTicketStatus(status) {
		return nil, 0, errx.New(ErrCodeEduTicketParam, "状态须在状态机内")
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 20
	}
	list, total, err := s.repo.EduTicketPage(s.dbh(), channel, status, demandType, page, pageSize)
	if err != nil {
		return nil, 0, errx.Wrap(ErrCodeEduStore, "查询工单列表失败", err)
	}
	return list, total, nil
}

// GetEduTicket 工单详情
func (s *EduadminService) GetEduTicket(id uint) (*model.EduTicket, error) {
	ticket, err := s.repo.FindEduTicket(s.dbh(), id)
	if err != nil {
		return nil, errx.New(ErrCodeEduTicketNotFound, "工单不存在")
	}
	return ticket, nil
}
