// Package service aiops：Pod 诊断 DB 路径单测（data.OpenMemory 内存库注入 + 假 k8s 采集器
// （PodCollector 缝）+ httptest 假 LLM 网关：采集 → prompt → 网关 → 留档全链路）
package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/aiops/model"
	k8sSvc "github.com/hequan2017/new-ops/server/plugin/k8s/service"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// fakeCollector 假 k8s 采集器：固定 Pod 详情；logs 命中的容器返回对应日志，未命中报采集失败
type fakeCollector struct {
	detail *k8sSvc.PodDetail
	logs   map[string]string
}

func (f *fakeCollector) GetPodDetail(clusterID uint, namespace, pod string) (*k8sSvc.PodDetail, error) {
	if f.detail == nil {
		return nil, errors.New("pod not found")
	}
	return f.detail, nil
}

func (f *fakeCollector) GetPodLogs(clusterID uint, namespace, pod, container string, tailLines int64) (string, error) {
	if l, ok := f.logs[container]; ok {
		return l, nil
	}
	return "", errors.New("logs unavailable")
}

// llmCapture 假网关捕获到的一次请求
type llmCapture struct {
	Path string
	Auth string
	Body chatRequest
}

// newFakeLLM 假 LLM 网关：固定回包，请求经 captured 通道送出供断言
func newFakeLLM(t *testing.T) (*httptest.Server, <-chan llmCapture) {
	t.Helper()
	captured := make(chan llmCapture, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cap := llmCapture{Path: r.URL.Path, Auth: r.Header.Get("Authorization")}
		_ = json.NewDecoder(r.Body).Decode(&cap.Body)
		captured <- cap
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"根因：镜像拉取失败"}}]}`))
	}))
	t.Cleanup(srv.Close)
	return srv, captured
}

// TestDiagnosePodServiceDB 诊断全链路（内存库）：采集 → prompt → 网关 → 留档；历史列表不回传快照
func TestDiagnosePodServiceDB(t *testing.T) {
	s := newProviderService(t)
	llm, captured := newFakeLLM(t)
	if err := s.SaveProvider(&model.AiopsLlmProvider{
		Name: "gw", BaseUrl: llm.URL + "/v1", Model: "m1", TimeoutSec: 5,
	}); err != nil {
		t.Fatalf("SaveProvider: %v", err)
	}
	collector := &fakeCollector{
		detail: &k8sSvc.PodDetail{
			Name: "bad-pod", Namespace: "demo", Phase: "Pending",
			Containers: []k8sSvc.PodContainerInfo{{Name: "app"}, {Name: "sidecar"}},
		},
		logs: map[string]string{"app": "ErrImagePull: pull access denied"},
	}
	s.collector = collector

	rec, err := s.DiagnosePod(context.Background(), 7, "prod", "demo", "bad-pod")
	if err != nil {
		t.Fatalf("DiagnosePod: %v", err)
	}
	// 留档：结论取网关回包，快照含隔离标签 / 正常容器日志 / 失败容器标注，集群与 Pod 信息齐
	if rec.ID == 0 || rec.Analysis != "根因：镜像拉取失败" || rec.Provider != "gw" || rec.Model != "m1" {
		t.Fatalf("留档结论不符: %+v", rec)
	}
	if rec.ClusterID != 7 || rec.Cluster != "prod" || rec.Namespace != "demo" || rec.Pod != "bad-pod" {
		t.Fatalf("留档定位信息不符: %+v", rec)
	}
	for _, want := range []string{"<snapshot>", "ErrImagePull: pull access denied", "sidecar", "日志采集失败"} {
		if !strings.Contains(rec.Snapshot, want) {
			t.Fatalf("快照缺 %q:\n%s", want, rec.Snapshot)
		}
	}

	// 网关请求：OpenAI 兼容路径、system+user 两段、无密钥不带 Authorization
	got := <-captured
	if got.Path != "/v1/chat/completions" || got.Body.Model != "m1" {
		t.Fatalf("网关请求不符: %+v", got)
	}
	if got.Auth != "" {
		t.Fatalf("无密钥供应商不应携带 Authorization: %q", got.Auth)
	}
	if len(got.Body.Messages) != 2 || got.Body.Messages[0].Role != "system" || got.Body.Messages[1].Role != "user" {
		t.Fatalf("网关消息应为 system+user 两段: %+v", got.Body.Messages)
	}
	if !strings.Contains(got.Body.Messages[0].Content, "<snapshot>") || !strings.Contains(got.Body.Messages[1].Content, "bad-pod") {
		t.Fatalf("网关消息内容不符: %+v", got.Body.Messages)
	}

	// 历史列表：total 正确，快照大字段不回传；详情含快照
	list, total, err := s.GetDiagnosisList(1, 10)
	if err != nil || total != 1 || len(list) != 1 {
		t.Fatalf("诊断历史应 1 条: err=%v total=%d len=%d", err, total, len(list))
	}
	if list[0].Snapshot != "" || list[0].Analysis != "根因：镜像拉取失败" || list[0].ID != rec.ID {
		t.Fatalf("列表应回传结论但不回传快照: %+v", list[0])
	}
	full, err := s.GetDiagnosis(rec.ID)
	if err != nil || full.Snapshot == "" {
		t.Fatalf("详情应含快照: err=%v", err)
	}
	// 不存在的记录 → 2014
	if _, err := s.GetDiagnosis(9999); errx.CodeOf(err) != ErrCodeDiagnosisNotFound {
		t.Fatalf("不存在记录应 2014，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 采集失败 → 2013，且不留档
	s.collector = &fakeCollector{}
	if _, err := s.DiagnosePod(context.Background(), 7, "prod", "demo", "gone"); errx.CodeOf(err) != ErrCodeDiagnosisFailed {
		t.Fatalf("采集失败应 2013，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, total, err = s.GetDiagnosisList(1, 10); err != nil || total != 1 {
		t.Fatalf("采集失败不应留档: err=%v total=%d", err, total)
	}
}

// TestChatLLMErrorDB 网关错误路径（内存库）：非 JSON 响应 → 2012；指定 id 不存在 → 2010
func TestChatLLMErrorDB(t *testing.T) {
	s := newProviderService(t)
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("<html>502 Bad Gateway</html>"))
	}))
	defer bad.Close()
	p := &model.AiopsLlmProvider{Name: "bad", BaseUrl: bad.URL + "/v1", Model: "m1"}
	if err := s.SaveProvider(p); err != nil {
		t.Fatalf("SaveProvider: %v", err)
	}
	if _, _, _, err := s.Chat(context.Background(), p.ID, "", "hi"); errx.CodeOf(err) != ErrCodeLLMCallFailed {
		t.Fatalf("非 JSON 响应应 2012，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, _, _, err := s.Chat(context.Background(), 9999, "", "hi"); errx.CodeOf(err) != ErrCodeProviderNotFound {
		t.Fatalf("指定 id 不存在应 2010，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
