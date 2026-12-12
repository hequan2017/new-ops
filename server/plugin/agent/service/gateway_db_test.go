// Package service Agent 网关 DB 路径单测（data.OpenMemory 内存库注入）：
// 令牌签发落库/同资产重签重置/吊销后失效、实例列表联主机展示与状态计算、存储类错误统一 2006 码。
// WS 注册与心跳全链路不在此覆盖（需真实连接）。
package service

import (
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/agent/model"
	assetModel "github.com/hequan2017/new-ops/server/plugin/asset/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestAgentTokenIssueDB 接入令牌签发落库、重签重置、令牌校验与吊销失效
func TestAgentTokenIssueDB(t *testing.T) {
	base, db := newAgentTestBase(t, &model.AgentInstance{})
	s := &AgentService{base}

	// 首次签发：新行落库，明文 64 位 hex，库内仅哈希与末 4 位提示
	inst, token, err := s.IssueAgentToken(7, "edge,prod")
	if err != nil || inst.ID == 0 {
		t.Fatalf("首次签发: err=%v id=%d", err, inst.ID)
	}
	if len(token) != 64 {
		t.Fatalf("令牌应为 64 位 hex: %d", len(token))
	}
	var row model.AgentInstance
	if err := db.First(&row, inst.ID).Error; err != nil {
		t.Fatalf("签发应落库: %v", err)
	}
	if row.AssetID != 7 || row.TokenHash != HashAgentToken(token) || row.TokenHint != token[len(token)-4:] || row.Labels != "edge,prod" {
		t.Fatalf("令牌哈希/提示/标签不符: %+v", row)
	}

	// 同资产重签：复用同一行，令牌重置、标签更新、心跳与版本清空
	hb := time.Now()
	if err := db.Model(&model.AgentInstance{}).Where("id = ?", inst.ID).
		Updates(map[string]any{"last_heartbeat": &hb, "version": "0.9"}).Error; err != nil {
		t.Fatalf("造心跳数据: %v", err)
	}
	inst2, token2, err := s.IssueAgentToken(7, "edge2")
	if err != nil || inst2.ID != inst.ID {
		t.Fatalf("重签应复用同一行: err=%v id=%d", err, inst2.ID)
	}
	if token2 == token {
		t.Fatal("重签应生成新令牌")
	}
	if err := db.First(&row, inst.ID).Error; err != nil || row.TokenHash != HashAgentToken(token2) ||
		row.Labels != "edge2" || row.LastHeartbeat != nil || row.Version != "" {
		t.Fatalf("重签应重置令牌/标签/心跳/版本: err=%v row=%+v", err, row)
	}

	// labels 为空的重签：保留原标签（仍复用同一行）
	inst3, token3, err := s.IssueAgentToken(7, "")
	if err != nil || inst3.ID != inst.ID || token3 == token2 {
		t.Fatalf("空标签重签: err=%v id=%d", err, inst3.ID)
	}
	if err := db.First(&row, inst.ID).Error; err != nil || row.Labels != "edge2" || row.TokenHash != HashAgentToken(token3) {
		t.Fatalf("空标签重签应保留标签并重置令牌: err=%v row=%+v", err, row)
	}

	// 令牌校验（HandleWS 注册鉴权的同一 repo 查询路径）：合法命中、非法未命中
	var hit model.AgentInstance
	if err := s.repo.FindAgentInstanceByTokenHash(db, HashAgentToken(token3), &hit); err != nil || hit.ID != inst.ID {
		t.Fatalf("合法令牌应命中: err=%v id=%d", err, hit.ID)
	}
	if err := s.repo.FindAgentInstanceByTokenHash(db, HashAgentToken("bogus"), &hit); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("非法令牌应未命中: err=%v", err)
	}

	// 吊销后令牌即失效（软删除，注册查询不再命中）
	if err := s.RevokeAgentToken(inst.ID); err != nil {
		t.Fatalf("吊销: %v", err)
	}
	if err := s.repo.FindAgentInstanceByTokenHash(db, HashAgentToken(token3), &hit); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("吊销后令牌应未命中: err=%v", err)
	}

	// assetId=0 参数校验走业务码，不触库
	if _, _, err := s.IssueAgentToken(0, ""); errx.CodeOf(err) != ErrCodeAgentParamInvalid {
		t.Fatalf("assetId=0 应 2001，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}

// TestAgentInstanceListDB 实例列表：id 倒序、联资产主机名/IP（无主机记录留空）、状态按心跳时效计算
func TestAgentInstanceListDB(t *testing.T) {
	base, db := newAgentTestBase(t, &model.AgentInstance{}, &assetModel.AssetHost{})
	s := &AgentService{base}

	host := assetModel.AssetHost{Hostname: "h-11", IP: "10.0.0.11"}
	if err := db.Create(&host).Error; err != nil {
		t.Fatalf("造主机: %v", err)
	}
	fresh := time.Now().Add(-AgentHeartbeatInterval)
	stale := time.Now().Add(-AgentOnlineTTL - time.Second)
	rows := []model.AgentInstance{
		{AssetID: 12, TokenHash: "hash-b", LastHeartbeat: &stale},
		{AssetID: 13, TokenHash: "hash-c"},
		{AssetID: host.ID, TokenHash: "hash-a", LastHeartbeat: &fresh},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatalf("造实例: %v", err)
	}

	list, err := s.ListAgentInstances()
	if err != nil || len(list) != 3 {
		t.Fatalf("列表: err=%v n=%d", err, len(list))
	}
	if list[0].AssetID != host.ID || list[1].AssetID != 13 || list[2].AssetID != 12 {
		t.Fatalf("应 id 倒序: %+v", list)
	}
	if list[0].AssetHostname != "h-11" || list[0].AssetIP != "10.0.0.11" {
		t.Fatalf("主机信息应联出: %+v", list[0])
	}
	if list[1].AssetHostname != "" || list[1].AssetIP != "" {
		t.Fatalf("无主机记录的资产应留空: %+v", list[1])
	}
	if list[0].Status != "在线" || list[1].Status != "离线" || list[2].Status != "离线" {
		t.Fatalf("状态应按心跳时效计算: %s %s %s", list[0].Status, list[1].Status, list[2].Status)
	}
}

// TestAgentGatewayStoreErrorDB 存储类错误统一 2006 码：表移除后签发/列表/吊销均携带分段码
func TestAgentGatewayStoreErrorDB(t *testing.T) {
	base, db := newAgentTestBase(t, &model.AgentInstance{}, &assetModel.AssetHost{})
	s := &AgentService{base}
	if err := db.Migrator().DropTable(&model.AgentInstance{}); err != nil {
		t.Fatalf("删表: %v", err)
	}

	_, _, err := s.IssueAgentToken(7, "")
	wantAgentCode(t, "签发应 2006", err, ErrCodeAgentStore)

	_, err = s.ListAgentInstances()
	wantAgentCode(t, "实例列表应 2006", err, ErrCodeAgentStore)

	err = s.RevokeAgentToken(1)
	wantAgentCode(t, "吊销应 2006", err, ErrCodeAgentStore)
}

// TestAgentInstanceListHostBriefMissingDB 主机简表读不到时实例列表仍可用（内存库：不迁移资产主机表；
// 主机名/IP 仅用于回显，查询失败留空而不让列表失败——沿用原实现的忽略口径）
func TestAgentInstanceListHostBriefMissingDB(t *testing.T) {
	base, _ := newAgentTestBase(t, &model.AgentInstance{})
	s := &AgentService{base}
	if _, _, err := s.IssueAgentToken(7, ""); err != nil {
		t.Fatalf("签发接入令牌: %v", err)
	}
	list, err := s.ListAgentInstances()
	if err != nil || len(list) != 1 {
		t.Fatalf("主机表缺失不应影响实例列表: err=%v n=%d", err, len(list))
	}
	if list[0].AssetHostname != "" || list[0].AssetIP != "" {
		t.Fatalf("主机信息应留空: %+v", list[0])
	}
}
