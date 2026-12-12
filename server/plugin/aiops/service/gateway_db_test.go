// Package service aiops：LLM 供应商管理 DB 路径单测（data.OpenMemory 内存库注入：
// 首个自动设默认 / 默认切换 / 重名拒绝 / 默认供应商解析 / 删除）
package service

import (
	"context"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/aiops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/data"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// newProviderService 内存库 + 注入构造的 aiops 服务
func newProviderService(t *testing.T) *AiopsServiceStruct {
	t.Helper()
	db, err := data.OpenMemory(&model.AiopsLlmProvider{}, &model.AiopsDiagnosis{})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	return NewAiopsService(db, nil)
}

// TestProviderServiceDB 供应商管理主流程（内存库）
func TestProviderServiceDB(t *testing.T) {
	s := newProviderService(t)

	// 空库：默认供应商解析失败 2010，Chat 透出同码
	if _, _, _, err := s.Chat(context.Background(), 0, "", "hi"); errx.CodeOf(err) != ErrCodeProviderNotFound {
		t.Fatalf("无供应商应 2010，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	// 入参缺失 2011
	if err := s.SaveProvider(&model.AiopsLlmProvider{Name: "x"}); errx.CodeOf(err) != ErrCodeProviderInvalid {
		t.Fatalf("地址/模型缺失应 2011，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 首个供应商未显式设默认 → 自动设为默认
	first := &model.AiopsLlmProvider{Name: "a", BaseUrl: "http://10.0.0.5:11434/v1", Model: "m1", TimeoutSec: 9999}
	if err := s.SaveProvider(first); err != nil {
		t.Fatalf("SaveProvider first: %v", err)
	}
	if !first.IsDefault || first.TimeoutSec != 60 {
		t.Fatalf("首个供应商应自动设默认且超时钳位 60: default=%v timeout=%d", first.IsDefault, first.TimeoutSec)
	}

	// 第二个显式设默认 → 首个默认标记被清，列表默认优先
	second := &model.AiopsLlmProvider{Name: "b", BaseUrl: "http://10.0.0.6:8000/v1", Model: "m2", IsDefault: true}
	if err := s.SaveProvider(second); err != nil {
		t.Fatalf("SaveProvider second: %v", err)
	}
	list, err := s.GetProviders()
	if err != nil || len(list) != 2 {
		t.Fatalf("供应商应 2 条: err=%v list=%d", err, len(list))
	}
	if list[0].Name != "b" || !list[0].IsDefault || list[1].Name != "a" || list[1].IsDefault {
		t.Fatalf("默认切换不符: %+v", list)
	}

	// 重名新建 → 2015，且不得改动既有默认标记（原实现在查重名前已清空默认标记）
	dup := &model.AiopsLlmProvider{Name: "a", BaseUrl: "http://10.0.0.7:8000/v1", Model: "m3", IsDefault: true}
	if err := s.SaveProvider(dup); errx.CodeOf(err) != ErrCodeProviderNameDup {
		t.Fatalf("重名新建应 2015，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if list, err = s.GetProviders(); err != nil || len(list) != 2 || list[0].Name != "b" || !list[0].IsDefault {
		t.Fatalf("重名保存失败后默认标记应原样保留: err=%v list=%+v", err, list)
	}

	// 更新改为他人名称 → 2015（原更新路径不查重名，撞库唯一索引裸露原文）
	second.Name = "a"
	if err := s.SaveProvider(second); errx.CodeOf(err) != ErrCodeProviderNameDup {
		t.Fatalf("更新撞他人名称应 2015，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	// 更新保留自身名称 → 放行（重名校验排除自身）
	second.Name = "b"
	if err := s.SaveProvider(second); err != nil {
		t.Fatalf("更新保留自身名称应放行: %v", err)
	}

	// 删除后列表为空
	if err := s.DeleteProvider(first.ID); err != nil {
		t.Fatalf("DeleteProvider: %v", err)
	}
	if err := s.DeleteProvider(second.ID); err != nil {
		t.Fatalf("DeleteProvider2: %v", err)
	}
	if list, err = s.GetProviders(); err != nil || len(list) != 0 {
		t.Fatalf("删除后供应商应为空: err=%v list=%d", err, len(list))
	}
}
