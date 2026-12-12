// Package service crossauth：SSO 单点登录（需求 3.7-4）
// 口径：一次性票据=SHA256(随机数|appKey|用户|时间戳) 64 位 hex，60s 有效；
// 换取防重放（已用/过期/应用不符/票据不存在 四路拒绝，成功即置 used）；
// 跳转 URL=回调地址拼接 ticket+appKey（纯函数）。
package service

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（crossauth 段 2900-2999）
const (
	ErrCodeCaSsoParam    = 2906
	ErrCodeCaSsoNotFound = 2907
)

// CaTicketTTL 票据有效期（秒）
const CaTicketTTL = 60

// ticketExpired 票据过期判定（纯函数，测试锚点）
func ticketExpired(now, expiredAt int64) bool {
	return now > expiredAt
}

// buildSsoRedirect 跳转 URL 组装（纯函数，测试锚点）
func buildSsoRedirect(callbackUrl, ticket, appKey string) (string, error) {
	u, err := url.Parse(callbackUrl)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", errx.New(ErrCodeCaSsoParam, "回调地址须为合法 http(s) URL")
	}
	q := u.Query()
	q.Set("ticket", ticket)
	q.Set("appKey", appKey)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// IssueCaSsoTicket 签发一次性票据
func (s *CaService) IssueCaSsoTicket(appKey, userName string) (*model.CaSsoTicket, string, error) {
	if strings.TrimSpace(appKey) == "" || strings.TrimSpace(userName) == "" {
		return nil, "", errx.New(ErrCodeCaSsoParam, "应用标识与用户必填")
	}
	app, err := s.repo.FindCaSsoAppByKey(s.dbh(), appKey)
	if err != nil {
		return nil, "", errx.New(ErrCodeCaSsoNotFound, fmt.Sprintf("应用未注册: %s", appKey))
	}
	if app.Status != "启用" {
		return nil, "", errx.New(ErrCodeCaSsoParam, fmt.Sprintf("应用已停用: %s", appKey))
	}
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return nil, "", errx.Wrap(ErrCodeCaStore, "生成票据随机数失败", err)
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%d", hex.EncodeToString(nonce), appKey, userName, time.Now().UnixNano())))
	ticket := &model.CaSsoTicket{
		Ticket: hex.EncodeToString(sum[:]), AppKey: appKey, UserName: userName,
		ExpiredAt: time.Now().Unix() + CaTicketTTL,
	}
	if err := s.repo.CreateCaSsoTicket(s.dbh(), ticket); err != nil {
		return nil, "", errx.Wrap(ErrCodeCaStore, "票据落库失败", err)
	}
	redirect, err := buildSsoRedirect(app.CallbackUrl, ticket.Ticket, appKey)
	if err != nil {
		return nil, "", err
	}
	return ticket, redirect, nil
}

// RedeemCaSsoTicket 换取票据（防重放）
func (s *CaService) RedeemCaSsoTicket(ticketStr, appKey string) (*model.CaSsoTicket, error) {
	if strings.TrimSpace(ticketStr) == "" {
		return nil, errx.New(ErrCodeCaSsoParam, "票据必填")
	}
	ticket, err := s.repo.FindCaSsoTicket(s.dbh(), ticketStr)
	if err != nil {
		return nil, errx.New(ErrCodeCaSsoNotFound, "票据不存在")
	}
	if ticket.Used {
		return nil, errx.New(ErrCodeCaSsoParam, "票据已使用（防重放拒绝）")
	}
	if ticketExpired(time.Now().Unix(), ticket.ExpiredAt) {
		return nil, errx.New(ErrCodeCaSsoParam, "票据已过期")
	}
	if appKey != "" && ticket.AppKey != appKey {
		return nil, errx.New(ErrCodeCaSsoParam, "票据与应用不符")
	}
	now := time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04:05")
	if err := s.repo.UpdateCaSsoTicketColumns(s.dbh(), ticket.ID, map[string]any{"used": true, "used_at": now}); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "票据换取落库失败", err)
	}
	ticket.Used = true
	ticket.UsedAt = now
	return ticket, nil
}

// SaveCaSsoApp 注册/更新应用
func (s *CaService) SaveCaSsoApp(in *model.CaSsoApp) (*model.CaSsoApp, error) {
	if strings.TrimSpace(in.AppName) == "" || strings.TrimSpace(in.AppKey) == "" {
		return nil, errx.New(ErrCodeCaSsoParam, "应用名与标识必填")
	}
	if _, err := buildSsoRedirect(in.CallbackUrl, "t", in.AppKey); err != nil {
		return nil, err
	}
	if in.Status == "" {
		in.Status = "启用"
	}
	db := s.dbh()
	exist, err := s.repo.FindCaSsoAppByKey(db, in.AppKey)
	if err == nil {
		if err := s.repo.UpdateCaSsoAppColumns(db, exist.ID, map[string]any{
			"app_name": in.AppName, "callback_url": in.CallbackUrl, "status": in.Status,
		}); err != nil {
			return nil, errx.Wrap(ErrCodeCaStore, "应用更新失败", err)
		}
		return exist, nil
	}
	if err := s.repo.CreateCaSsoApp(db, in); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "应用创建失败", err)
	}
	return in, nil
}

// GetCaSsoApps 应用列表
func (s *CaService) GetCaSsoApps() ([]model.CaSsoApp, error) {
	list, err := s.repo.ListCaSsoApps(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询应用列表失败", err)
	}
	return list, nil
}

// CleanupCaSsoTickets 过期票据清理（纯决策复用 ticketExpired，删除 已用或过期 票据）
func (s *CaService) CleanupCaSsoTickets(keepHours int) (map[string]any, error) {
	if keepHours < 1 {
		keepHours = 24 // 已用票据默认保留 24h 供审计
	}
	cutoff := time.Now().Unix() - int64(keepHours)*3600
	db := s.dbh()
	var usedCnt, expiredCnt int64
	usedCnt, _ = s.repo.CountCaSsoTicketsUsed(db)               // 旁路：计数仅回显，失败按 0 计不阻断清理
	expiredCnt, _ = s.repo.CountCaSsoTicketsExpired(db, cutoff) // 旁路：计数仅回显，失败按 0 计不阻断清理
	deleted, err := s.repo.DeleteCaSsoTicketsUsedOrExpired(db, cutoff)
	if err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "票据清理失败", err)
	}
	return map[string]any{
		"deleted": deleted, "usedRemoved": usedCnt, "expiredRemoved": expiredCnt,
		"keepHours": keepHours,
	}, nil
}

// CaSsoTicketStats 票据存量统计
type CaSsoTicketStats struct {
	Total  int64 `json:"total"`
	Active int64 `json:"active"` // 未用未过期
	Used   int64 `json:"used"`
	Expired int64 `json:"expired"`
}

// CaSsoTicketInventory 票据存量（纯函数，测试锚点）
func CaSsoTicketInventory(total, used, expired int64) CaSsoTicketStats {
	active := total - used - expired
	if active < 0 {
		active = 0
	}
	return CaSsoTicketStats{Total: total, Active: active, Used: used, Expired: expired}
}

// GetCaSsoTicketStats 票据存量统计
func (s *CaService) GetCaSsoTicketStats() (*CaSsoTicketStats, error) {
	now := time.Now().Unix()
	db := s.dbh()
	total, err := s.repo.CountCaSsoTickets(db)
	if err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询票据统计失败", err)
	}
	var used, expired int64
	used, _ = s.repo.CountCaSsoTicketsUsed(db)            // 旁路：计数仅回显，失败按 0 计
	expired, _ = s.repo.CountCaSsoTicketsExpired(db, now) // 旁路：计数仅回显，失败按 0 计
	out := CaSsoTicketInventory(total, used, expired)
	return &out, nil
}
