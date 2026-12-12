// Package service crossauth：SSO DB 路径单测（newCaTestService 内存库：票据签发/防重放换取/
// 应用注册与幂等更新/列表上限/清理与存量统计）
package service

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestCaSsoIssueRedeemDB 票据签发与防重放换取（内存库）
func TestCaSsoIssueRedeemDB(t *testing.T) {
	s, db := newCaTestService(t, &model.CaSsoApp{}, &model.CaSsoTicket{})

	// 入参缺失 2906
	if _, _, err := s.IssueCaSsoTicket("  ", "张三"); errx.CodeOf(err) != ErrCodeCaSsoParam {
		t.Fatalf("空应用标识应 2906，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	// 未注册应用 → 2907（含 % 的入参不当格式串）
	_, _, err := s.IssueCaSsoTicket("app%sx", "张三")
	wantCaCode(t, "未注册应用", err, ErrCodeCaSsoNotFound)

	// 回调非法拒绝注册 2906
	if _, err := s.SaveCaSsoApp(&model.CaSsoApp{AppName: "AI 平台", AppKey: "app-ai", CallbackUrl: "not-a-url"}); errx.CodeOf(err) != ErrCodeCaSsoParam {
		t.Fatalf("非法回调应 2906，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	app, err := s.SaveCaSsoApp(&model.CaSsoApp{AppName: "AI 平台", AppKey: "app-ai", CallbackUrl: "https://ai.example.com/cb"})
	if err != nil || app.ID == 0 || app.Status != "启用" {
		t.Fatalf("注册应用: err=%v app=%+v", err, app)
	}

	// 签发：64 位 hex 票据、60s 有效、跳转 URL 携带 ticket+appKey
	tk, redirect, err := s.IssueCaSsoTicket("app-ai", "张三")
	if err != nil {
		t.Fatalf("IssueCaSsoTicket: %v", err)
	}
	if len(tk.Ticket) != 64 || tk.Used || tk.ExpiredAt <= time.Now().Unix() || tk.ExpiredAt > time.Now().Unix()+CaTicketTTL {
		t.Fatalf("票据应未用且 60s 内有效: %+v", tk)
	}
	if !strings.Contains(redirect, "ticket="+tk.Ticket) || !strings.Contains(redirect, "appKey=app-ai") {
		t.Fatalf("跳转 URL 应带票据与应用标识: %s", redirect)
	}

	// 停用后拒绝签发 2906，恢复启用后可再次签发
	if _, err := s.SaveCaSsoApp(&model.CaSsoApp{AppName: "AI 平台", AppKey: "app-ai", CallbackUrl: "https://ai.example.com/cb", Status: "停用"}); err != nil {
		t.Fatalf("停用更新: %v", err)
	}
	_, _, err = s.IssueCaSsoTicket("app-ai", "张三")
	wantCaCode(t, "停用应用签发", err, ErrCodeCaSsoParam)
	if _, err := s.SaveCaSsoApp(&model.CaSsoApp{AppName: "AI 平台", AppKey: "app-ai", CallbackUrl: "https://ai.example.com/cb", Status: "启用"}); err != nil {
		t.Fatalf("恢复启用: %v", err)
	}
	tk2, _, err := s.IssueCaSsoTicket("app-ai", "张三")
	if err != nil || tk2.Ticket == tk.Ticket {
		t.Fatalf("恢复后应可再次签发: err=%v", err)
	}

	// 换取四路拒绝：空票据 2906 / 不存在 2907 / 应用不符 2906 / 过期 2906
	if _, err := s.RedeemCaSsoTicket(" ", ""); errx.CodeOf(err) != ErrCodeCaSsoParam {
		t.Fatalf("空票据应 2906，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	_, err = s.RedeemCaSsoTicket("deadbeef", "")
	wantCaCode(t, "不存在票据", err, ErrCodeCaSsoNotFound)
	_, err = s.RedeemCaSsoTicket(tk2.Ticket, "app-other")
	wantCaCode(t, "应用不符", err, ErrCodeCaSsoParam)
	exp := &model.CaSsoTicket{Ticket: strings.Repeat("f", 64), AppKey: "app-ai", UserName: "李四", ExpiredAt: time.Now().Unix() - 1}
	if err := db.Create(exp).Error; err != nil {
		t.Fatalf("造过期票据: %v", err)
	}
	_, err = s.RedeemCaSsoTicket(exp.Ticket, "")
	wantCaCode(t, "过期票据", err, ErrCodeCaSsoParam)

	// 首次换取成功置已用；重放拒绝 2906
	out, err := s.RedeemCaSsoTicket(tk.Ticket, "app-ai")
	if err != nil || !out.Used || out.UsedAt == "" {
		t.Fatalf("首次换取应成功置已用: err=%v out=%+v", err, out)
	}
	_, err = s.RedeemCaSsoTicket(tk.Ticket, "app-ai")
	wantCaCode(t, "重放换取", err, ErrCodeCaSsoParam)
	var row model.CaSsoTicket
	if err := db.Where("ticket = ?", tk.Ticket).First(&row).Error; err != nil || !row.Used || row.UsedAt == "" {
		t.Fatalf("换取置位应落库: err=%v row=%+v", err, row)
	}
}

// TestCaSsoAppListCleanupStatsDB 应用列表上限/幂等更新/清理与存量统计（内存库）
func TestCaSsoAppListCleanupStatsDB(t *testing.T) {
	s, db := newCaTestService(t, &model.CaSsoApp{}, &model.CaSsoTicket{})

	// 应用列表：id 升序，上限 100
	for i := 0; i < 101; i++ {
		in := &model.CaSsoApp{AppName: fmt.Sprintf("应用%03d", i), AppKey: fmt.Sprintf("key-%03d", i), CallbackUrl: "https://a.example.com/cb"}
		if _, err := s.SaveCaSsoApp(in); err != nil {
			t.Fatalf("注册应用 %d: %v", i, err)
		}
	}
	apps, err := s.GetCaSsoApps()
	if err != nil || len(apps) != 100 {
		t.Fatalf("应用列表应上限 100: err=%v len=%d", err, len(apps))
	}
	if apps[0].AppKey != "key-000" || apps[99].AppKey != "key-099" {
		t.Fatalf("应用列表应 id 升序: first=%s last=%s", apps[0].AppKey, apps[99].AppKey)
	}

	// 同 appKey 再保存走更新不新增（回调/名称落库）
	if _, err := s.SaveCaSsoApp(&model.CaSsoApp{AppName: "改名", AppKey: "key-000", CallbackUrl: "https://b.example.com/cb"}); err != nil {
		t.Fatalf("重复保存: %v", err)
	}
	var cnt int64
	if err := db.Model(&model.CaSsoApp{}).Where("app_key = ?", "key-000").Count(&cnt).Error; err != nil || cnt != 1 {
		t.Fatalf("同 key 应仍 1 行: err=%v cnt=%d", err, cnt)
	}
	var arow model.CaSsoApp
	if err := db.Where("app_key = ?", "key-000").First(&arow).Error; err != nil || arow.AppName != "改名" || arow.CallbackUrl != "https://b.example.com/cb" {
		t.Fatalf("应用更新未落库: err=%v row=%+v", err, arow)
	}

	// 造票据：有效 1 / 已用 1 / 过期未用 1（过期幅度大于 keepHours=1 的 cutoff）
	active := &model.CaSsoTicket{Ticket: strings.Repeat("a", 64), AppKey: "key-000", UserName: "u1", ExpiredAt: time.Now().Unix() + 60}
	used := &model.CaSsoTicket{Ticket: strings.Repeat("b", 64), AppKey: "key-000", UserName: "u1", Used: true, ExpiredAt: time.Now().Unix() + 60}
	expired := &model.CaSsoTicket{Ticket: strings.Repeat("c", 64), AppKey: "key-000", UserName: "u2", ExpiredAt: time.Now().Unix() - 7200}
	for _, tk := range []*model.CaSsoTicket{active, used, expired} {
		if err := db.Create(tk).Error; err != nil {
			t.Fatalf("造票据: %v", err)
		}
	}

	// 存量统计
	st, err := s.GetCaSsoTicketStats()
	if err != nil || st.Total != 3 || st.Used != 1 || st.Expired != 1 || st.Active != 1 {
		t.Fatalf("统计不符: err=%v %+v", err, st)
	}

	// 清理（keepHours=1）：删除 已用或过期 共 2 条，保留有效 1 条
	out, err := s.CleanupCaSsoTickets(1)
	if err != nil {
		t.Fatalf("CleanupCaSsoTickets: %v", err)
	}
	if out["deleted"].(int64) != 2 || out["usedRemoved"].(int64) != 1 || out["expiredRemoved"].(int64) != 1 || out["keepHours"].(int) != 1 {
		t.Fatalf("清理结果不符: %+v", out)
	}
	st, err = s.GetCaSsoTicketStats()
	if err != nil || st.Total != 1 || st.Active != 1 {
		t.Fatalf("清理后应仅剩有效 1 条: err=%v %+v", err, st)
	}

	// keepHours<1 缺省 24
	if out, err = s.CleanupCaSsoTickets(0); err != nil || out["keepHours"].(int) != 24 || out["deleted"].(int64) != 0 {
		t.Fatalf("keepHours 缺省应 24 且无可删: err=%v out=%+v", err, out)
	}
}
