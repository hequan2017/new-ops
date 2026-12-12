// Package service llmops：智能体运行时 DB 路径单测（会话创建默认标题、消息窗口正序、
// 接管前置与敏感词前置的 chat 短路、存储故障统一 2279）。
package service

import (
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestCreateSessionDB 会话创建：默认标题/去空白/校验/存储故障
func TestCreateSessionDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsAgent{}, &model.LlmopsAgentSession{})
	s := &LlmopsServiceStruct{serviceBase: base}
	ag, err := s.SaveAgent(&AgentIn{Name: "c", Mode: "qa"})
	if err != nil {
		t.Fatalf("创建智能体: %v", err)
	}

	// 智能体不存在 → 2264
	if _, err = s.CreateSession(999, "u1", ""); err == nil || !strings.HasPrefix(err.Error(), "[2264]") {
		t.Fatalf("智能体不存在应 [2264]，实际 %v", err)
	}
	// 默认标题 + userKey 去空白
	sess, err := s.CreateSession(ag.ID, "  u1  ", "")
	if err != nil || sess.ID == 0 || sess.UserKey != "u1" || !strings.HasPrefix(sess.Title, "会话 ") {
		t.Fatalf("默认会话: %v %+v", err, sess)
	}
	// 自定义标题保留
	sess2, err := s.CreateSession(ag.ID, "u1", "定制标题")
	if err != nil || sess2.Title != "定制标题" {
		t.Fatalf("自定义标题: %v %+v", err, sess2)
	}
	var row model.LlmopsAgentSession
	if err := db.First(&row, sess2.ID).Error; err != nil || row.AgentId != ag.ID || row.Title != "定制标题" {
		t.Fatalf("会话落库: %v %+v", err, row)
	}

	// 存储故障 → 2279
	if err := db.Migrator().DropTable(&model.LlmopsAgentSession{}); err != nil {
		t.Fatalf("DropTable: %v", err)
	}
	_, err = s.CreateSession(ag.ID, "u1", "x")
	wantLlmopsCode(t, "表被删后创建会话", err, ErrCodeLlmopsStore)
}

// TestGetSessionMessagesDB 消息窗口：id 倒序取近 N 条后反转为正序；限幅归一；存储故障
func TestGetSessionMessagesDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsAgentMessage{})
	s := &LlmopsServiceStruct{serviceBase: base}
	for i := 1; i <= 3; i++ {
		m := &model.LlmopsAgentMessage{SessionId: 7, Role: "user", Content: string(rune('a' + i - 1))}
		if err := db.Create(m).Error; err != nil {
			t.Fatalf("造数: %v", err)
		}
	}
	// limit 2 → 最近 2 条 b、c，正序
	msgs, err := s.GetSessionMessages(7, 2)
	if err != nil || len(msgs) != 2 || msgs[0].Content != "b" || msgs[1].Content != "c" {
		t.Fatalf("窗口正序不符: %v %+v", err, msgs)
	}
	// limit<=0 归一 50，全部返回
	msgs, err = s.GetSessionMessages(7, 0)
	if err != nil || len(msgs) != 3 || msgs[0].Content != "a" {
		t.Fatalf("缺省窗口: %v %+v", err, msgs)
	}
	// 其它会话隔离
	msgs, _ = s.GetSessionMessages(8, 10)
	if len(msgs) != 0 {
		t.Fatalf("会话隔离失效: %+v", msgs)
	}
	// 存储故障 → 2279
	if err := db.Migrator().DropTable(&model.LlmopsAgentMessage{}); err != nil {
		t.Fatalf("DropTable: %v", err)
	}
	_, err = s.GetSessionMessages(7, 5)
	wantLlmopsCode(t, "表被删后查消息", err, ErrCodeLlmopsStore)
}

// TestAgentChatShortCircuitDB chat 入口不触发模型调用的 DB 短路：人工接管返回接管文案；block 命中拦截
func TestAgentChatShortCircuitDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsAgent{}, &model.LlmopsAgentSession{}, &model.LlmopsAgentMessage{}, &model.LlmopsSensitiveWord{})
	s := &LlmopsServiceStruct{serviceBase: base}
	ag, _ := s.SaveAgent(&AgentIn{Name: "chat", Mode: "qa"})
	sess, _ := s.CreateSession(ag.ID, "u1", "t")

	// 接管中：直接返回接管提示，不落消息、不调模型
	if err := db.Model(&model.LlmopsAgentSession{}).Where("id = ?", sess.ID).
		Updates(map[string]any{"taken_over": true, "taken_over_by": "op"}).Error; err != nil {
		t.Fatalf("置接管: %v", err)
	}
	reply, plan, err := s.AgentChat(sess.ID, "你好")
	if err != nil || reply != takeoverNotice || plan != nil {
		t.Fatalf("接管中应返回接管提示: %v %q", err, reply)
	}
	var n int64
	db.Model(&model.LlmopsAgentMessage{}).Where("session_id = ?", sess.ID).Count(&n)
	if n != 0 {
		t.Fatalf("接管中不应落消息，实际 %d 条", n)
	}
	// 解除接管：之后进入敏感词前置检查
	if err := db.Model(&model.LlmopsAgentSession{}).Where("id = ?", sess.ID).
		Updates(map[string]any{"taken_over": false, "taken_over_by": ""}).Error; err != nil {
		t.Fatalf("解除接管: %v", err)
	}
	// block 词命中 → 拦截错误（仍在模型调用前）
	if err := db.Create(&model.LlmopsSensitiveWord{Word: "违禁", Action: "block", Enabled: true}).Error; err != nil {
		t.Fatalf("造词: %v", err)
	}
	if _, _, err := s.AgentChat(sess.ID, "含违禁词"); err == nil || errx.CodeOf(err) != ErrCodeIntervene {
		t.Fatalf("block 词应拦截 %d，实际 %v", ErrCodeIntervene, err)
	}
	// 消息仍未落库（拦截发生在双写之前）
	db.Model(&model.LlmopsAgentMessage{}).Where("session_id = ?", sess.ID).Count(&n)
	if n != 0 {
		t.Fatalf("拦截后不应落消息，实际 %d 条", n)
	}
}
