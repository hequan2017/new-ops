// Package service crossauth：跨校联合运维（需求 3.7-15）
// 口径：工单状态机 提交→分配→处理→闭环（线性，非法跳转拒绝）；协同消息文字口径
// （CST 时间）；远程协助授权记录（范围 只读/操作级，可撤销）。
package service

import (
	"fmt"
	"strings"
	"time"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（crossauth 段 2900-2999）
const (
	ErrCodeCaOpsParam    = 2923
	ErrCodeCaOpsNotFound = 2924
)

// caOpsNext 状态机（纯函数，测试锚点）
func caOpsNext(from string) (string, error) {
	switch from {
	case "提交":
		return "分配", nil
	case "分配":
		return "处理", nil
	case "处理":
		return "闭环", nil
	default:
		return "", errx.New(ErrCodeCaOpsParam, "状态 "+from+" 不可推进")
	}
}

func caOpsNow() string {
	return time.Now().In(caCst).Format("2006-01-02 15:04:05")
}

// CreateCaOpsTicket 创建工单
func (s *CaService) CreateCaOpsTicket(school, title string) (*model.CaOpsTicket, error) {
	if strings.TrimSpace(school) == "" || strings.TrimSpace(title) == "" {
		return nil, errx.New(ErrCodeCaOpsParam, "院校与标题必填")
	}
	db := s.dbh()
	count, err := s.repo.CountOpsTickets(db)
	if err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询工单数失败", err)
	}
	ticket := &model.CaOpsTicket{
		TicketNo: fmt.Sprintf("CAOPS-%04d", count+1),
		School:   school, Title: title, Status: "提交",
	}
	if err := s.repo.CreateOpsTicket(db, ticket); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "创建工单失败", err)
	}
	return ticket, nil
}

// AdvanceCaOpsTicket 推进（分配需承接方）
func (s *CaService) AdvanceCaOpsTicket(id uint, assignee string) (*model.CaOpsTicket, error) {
	db := s.dbh()
	ticket, err := s.repo.FindOpsTicket(db, id)
	if err != nil {
		return nil, errx.New(ErrCodeCaOpsNotFound, "工单不存在")
	}
	next, err := caOpsNext(ticket.Status)
	if err != nil {
		return nil, err
	}
	updates := map[string]any{"status": next}
	if next == "分配" {
		if strings.TrimSpace(assignee) == "" {
			return nil, errx.New(ErrCodeCaOpsParam, "进入分配须指定承接运维方")
		}
		updates["assignee"] = assignee
	}
	if err := s.repo.UpdateOpsTicketColumns(db, ticket, updates); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "更新工单失败", err)
	}
	ticket.Status = next
	return ticket, nil
}

// PostCaOpsMessage 发协同消息
func (s *CaService) PostCaOpsMessage(ticketId uint, from, content string) (*model.CaOpsMessage, error) {
	db := s.dbh()
	if _, err := s.repo.FindOpsTicket(db, ticketId); err != nil {
		return nil, errx.New(ErrCodeCaOpsNotFound, "工单不存在")
	}
	if strings.TrimSpace(from) == "" || strings.TrimSpace(content) == "" {
		return nil, errx.New(ErrCodeCaOpsParam, "发送方与内容必填")
	}
	msg := &model.CaOpsMessage{
		TicketId: ticketId, From: from, Content: content, SentAt: caOpsNow(),
	}
	if err := s.repo.CreateOpsMessage(db, msg); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "发送消息失败", err)
	}
	return msg, nil
}

// GetCaOpsMessages 工单消息（升序）
func (s *CaService) GetCaOpsMessages(ticketId uint) ([]model.CaOpsMessage, error) {
	list, err := s.repo.FindOpsMessages(s.dbh(), ticketId)
	if err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询工单消息失败", err)
	}
	return list, nil
}

// GrantCaRemoteAssist 远程协助授权
func (s *CaService) GrantCaRemoteAssist(ticketId uint, requester, approver, scope string) (*model.CaRemoteAssist, error) {
	db := s.dbh()
	if _, err := s.repo.FindOpsTicket(db, ticketId); err != nil {
		return nil, errx.New(ErrCodeCaOpsNotFound, "工单不存在")
	}
	if strings.TrimSpace(requester) == "" || strings.TrimSpace(approver) == "" {
		return nil, errx.New(ErrCodeCaOpsParam, "申请方与授权方必填")
	}
	if scope != "只读" && scope != "操作级" {
		return nil, errx.New(ErrCodeCaOpsParam, "授权范围须为 只读/操作级")
	}
	assist := &model.CaRemoteAssist{
		TicketId: ticketId, Requester: requester, Approver: approver, Scope: scope,
		AuthorizedAt: caOpsNow(),
	}
	if err := s.repo.CreateRemoteAssist(db, assist); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "创建授权记录失败", err)
	}
	return assist, nil
}

// RevokeCaRemoteAssist 撤销授权
func (s *CaService) RevokeCaRemoteAssist(id uint) error {
	rows, err := s.repo.UpdateRemoteAssistIfActive(s.dbh(), id,
		map[string]any{"revoked": true, "authorized_at": caOpsNow()})
	if err != nil {
		return errx.Wrap(ErrCodeCaStore, "撤销授权失败", err)
	}
	if rows == 0 {
		return errx.New(ErrCodeCaOpsNotFound, "授权不存在或已撤销")
	}
	return nil
}

// GetCaOpsTickets 工单列表（状态/院校过滤）
func (s *CaService) GetCaOpsTickets(status, school string) ([]model.CaOpsTicket, error) {
	if status != "" && status != "提交" && status != "分配" && status != "处理" && status != "闭环" {
		return nil, errx.New(ErrCodeCaOpsParam, "状态须为 提交/分配/处理/闭环")
	}
	list, err := s.repo.FindOpsTickets(s.dbh(), status, school)
	if err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询工单列表失败", err)
	}
	return list, nil
}

// GetCaRemoteAssists 授权记录列表（工单过滤）
func (s *CaService) GetCaRemoteAssists(ticketId uint) ([]model.CaRemoteAssist, error) {
	list, err := s.repo.FindRemoteAssists(s.dbh(), ticketId)
	if err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询授权记录失败", err)
	}
	return list, nil
}
