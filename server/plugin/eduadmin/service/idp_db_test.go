// Package service eduadmin：跨校身份认证 DB 路径单测（data.OpenMemory 内存库注入：
// 适配器保存校验/按高校幂等更新/跳转组装门槛/列表/同步任务留痕/存储码 2841）
package service

import (
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// eduIdpAdapter 造适配器模板
func eduIdpAdapter(school, status string) *model.EduIdpAdapter {
	return &model.EduIdpAdapter{
		School: school, Protocol: "SAML2.0",
		MetadataEndpoint: "https://idp." + school + ".edu.cn/saml/sso",
		MutualScope:      "教学资源,图书馆", Status: status,
	}
}

// eduIdpAdapterStatus 重读适配器当前状态
func eduIdpAdapterStatus(t *testing.T, db *gorm.DB, id uint) model.EduIdpAdapter {
	t.Helper()
	var adapter model.EduIdpAdapter
	if err := db.First(&adapter, id).Error; err != nil {
		t.Fatalf("重读适配器: %v", err)
	}
	return adapter
}

// TestEduIdpDB 跨校身份认证主流程（内存库）
func TestEduIdpDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduIdpAdapter{}, &model.EduIdpUserSync{})

	// 保存校验四连：高校空白/协议白名单外/互认范围白名单外/端点非法 → 2832
	if _, err := s.SaveEduIdpAdapter(eduIdpAdapter("  ", "启用")); errx.CodeOf(err) != ErrCodeEduIdpParam {
		t.Fatalf("高校空白应 2832，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	bad := eduIdpAdapter("上海大学", "启用")
	bad.Protocol = "CAS"
	if _, err := s.SaveEduIdpAdapter(bad); errx.CodeOf(err) != ErrCodeEduIdpParam {
		t.Fatalf("协议白名单外应 2832，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	bad = eduIdpAdapter("上海大学", "启用")
	bad.MutualScope = "教学资源,宿舍"
	if _, err := s.SaveEduIdpAdapter(bad); errx.CodeOf(err) != ErrCodeEduIdpParam {
		t.Fatalf("互认范围白名单外应 2832，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	bad = eduIdpAdapter("上海大学", "启用")
	bad.MetadataEndpoint = "not-a-url"
	if _, err := s.SaveEduIdpAdapter(bad); errx.CodeOf(err) != ErrCodeEduIdpParam {
		t.Fatalf("端点非法应 2832，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 新建：状态缺省补 启用，落库
	first, err := s.SaveEduIdpAdapter(eduIdpAdapter("上海大学", ""))
	if err != nil || first.ID == 0 || first.Status != "启用" {
		t.Fatalf("新建适配器应启用: err=%v out=%+v", err, first)
	}
	if row := eduIdpAdapterStatus(t, db, first.ID); row.School != "上海大学" || row.Status != "启用" {
		t.Fatalf("适配器应落库: %+v", row)
	}

	// 再存同校 → 更新既有行（ID 不变，协议/端点更新）
	again := eduIdpAdapter("上海大学", "停用")
	again.Protocol = "OAuth2.0"
	again.ClientId = "eduadmin-gateway"
	updated, err := s.SaveEduIdpAdapter(again)
	if err != nil || updated.ID != first.ID || updated.Protocol != "OAuth2.0" {
		t.Fatalf("同校再存应更新既有行: err=%v out=%+v", err, updated)
	}
	if row := eduIdpAdapterStatus(t, db, first.ID); row.Protocol != "OAuth2.0" || row.Status != "停用" {
		t.Fatalf("更新列应落库: %+v", row)
	}

	// 第二所高校（启用）
	if _, err := s.SaveEduIdpAdapter(eduIdpAdapter("华东师范大学", "启用")); err != nil {
		t.Fatalf("新建第二适配器: %v", err)
	}

	// 跳转：高校不存在 → 2833；停用 → 2832；state 空白 → 2832
	if _, err := s.BuildEduIdpRedirect("复旦大学", "s1"); errx.CodeOf(err) != ErrCodeEduIdpNotFound {
		t.Fatalf("适配器不存在应 2833，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.BuildEduIdpRedirect("上海大学", "s1"); errx.CodeOf(err) != ErrCodeEduIdpParam {
		t.Fatalf("停用适配器应 2832，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.BuildEduIdpRedirect("华东师范大学", "  "); errx.CodeOf(err) != ErrCodeEduIdpParam {
		t.Fatalf("state 空白应 2832，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	redirect, err := s.BuildEduIdpRedirect("华东师范大学", "state-xyz")
	if err != nil || !strings.Contains(redirect, "RelayState=state-xyz") {
		t.Fatalf("启用适配器应组装跳转: err=%v url=%s", err, redirect)
	}

	// 列表：2 条
	list, err := s.GetEduIdpAdapters()
	if err != nil || len(list) != 2 {
		t.Fatalf("适配器应 2 条: err=%v n=%d", err, len(list))
	}

	// 同步任务：高校不存在 → 2833；启用 → OK=true；停用 → OK=false，任务落库
	if _, err := s.RunEduIdpUserSync("复旦大学"); errx.CodeOf(err) != ErrCodeEduIdpNotFound {
		t.Fatalf("高校不存在应 2833，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	task, err := s.RunEduIdpUserSync("华东师范大学")
	if err != nil || !task.OK || task.SyncFreqMinutes != 5 {
		t.Fatalf("启用高校同步任务应 OK: err=%v task=%+v", err, task)
	}
	task2, err := s.RunEduIdpUserSync("上海大学")
	if err != nil || task2.OK {
		t.Fatalf("停用高校同步任务应 OK=false: err=%v task=%+v", err, task2)
	}
	var syncCount int64
	if err := db.Model(&model.EduIdpUserSync{}).Count(&syncCount).Error; err != nil || syncCount != 2 {
		t.Fatalf("同步任务应落库 2 条: err=%v n=%d", err, syncCount)
	}

	// 存储码 2841：同步任务表未迁移 → 任务落库失败
	s2, _ := newEduTestService(t, &model.EduIdpAdapter{})
	if _, err := s2.SaveEduIdpAdapter(eduIdpAdapter("同济大学", "启用")); err != nil {
		t.Fatalf("s2 造适配器: %v", err)
	}
	if _, err := s2.RunEduIdpUserSync("同济大学"); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("同步任务表缺失应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
