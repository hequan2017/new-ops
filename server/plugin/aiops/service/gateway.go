// Package service aiops：LLM 网关（统一 OpenAI 兼容调用、密钥密文管理）
// 网关只认 chat/completions 协议；供应商密钥复用 asset/crypto AES-GCM 加密落库、解密即用即弃。
package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/aiops/model"
	"github.com/hequan2017/new-ops/server/plugin/asset/crypto"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// ---------- 供应商管理 ----------

// GetProviders 供应商列表（密钥永不回显）
func (s *AiopsServiceStruct) GetProviders() ([]model.AiopsLlmProvider, error) {
	list, err := s.repo.ProviderList(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeProviderStore, "查询供应商失败", err)
	}
	return list, nil
}

// SaveProvider 新建/更新供应商（密钥留空表示不改；isDefault=true 时清其它默认）
func (s *AiopsServiceStruct) SaveProvider(p *model.AiopsLlmProvider) error {
	if p == nil || p.Name == "" || p.BaseUrl == "" || p.Model == "" {
		return errx.New(ErrCodeProviderInvalid, "名称/地址/模型不能为空")
	}
	if err := validateLLMBaseURL(p.BaseUrl); err != nil {
		return err
	}
	if p.TimeoutSec <= 0 || p.TimeoutSec > 600 {
		p.TimeoutSec = 60
	}
	db := s.dbh()
	// 重名校验先于一切写库，且新建与更新同口径：原新建路径在清默认标记之后才查重名——
	// 重名保存失败却已清空既有默认标记，库内不再有默认供应商；原更新路径完全不查重名，
	// 撞库唯一索引时裸露 Duplicate entry 原文
	dup, err := s.repo.ProviderCountByNameExcept(db, p.Name, p.ID)
	if err != nil {
		return errx.Wrap(ErrCodeProviderStore, "查询供应商失败", err)
	}
	if dup > 0 {
		return errx.New(ErrCodeProviderNameDup, "供应商名称已存在")
	}
	if p.IsDefault {
		if err := s.repo.ClearDefault(db); err != nil {
			return errx.Wrap(ErrCodeProviderStore, "清除默认供应商失败", err)
		}
	}
	if p.ID > 0 {
		updates := map[string]any{
			"name": p.Name, "base_url": p.BaseUrl, "model": p.Model,
			"is_default": p.IsDefault, "timeout_sec": p.TimeoutSec, "notes": p.Notes,
		}
		if p.ApiKeyEnc != "" {
			enc, err := crypto.Encrypt(p.ApiKeyEnc)
			if err != nil {
				return errx.Wrap(ErrCodeProviderStore, "密钥加密失败", err)
			}
			updates["api_key_enc"] = enc
		}
		if err := s.repo.UpdateProviderColumns(db, p.ID, updates); err != nil {
			return errx.Wrap(ErrCodeProviderStore, "更新供应商失败", err)
		}
		return nil
	}
	if p.ApiKeyEnc != "" {
		enc, err := crypto.Encrypt(p.ApiKeyEnc)
		if err != nil {
			return errx.Wrap(ErrCodeProviderStore, "密钥加密失败", err)
		}
		p.ApiKeyEnc = enc
	}
	// 首个供应商自动设为默认
	if !p.IsDefault {
		total, err := s.repo.ProviderCount(db)
		if err != nil {
			return errx.Wrap(ErrCodeProviderStore, "查询供应商失败", err)
		}
		p.IsDefault = total == 0
	}
	if err := s.repo.CreateProvider(db, p); err != nil {
		return errx.Wrap(ErrCodeProviderStore, "创建供应商失败", err)
	}
	return nil
}

// DeleteProvider 删除供应商
func (s *AiopsServiceStruct) DeleteProvider(id uint) error {
	if err := s.repo.DeleteProvider(s.dbh(), id); err != nil {
		return errx.Wrap(ErrCodeProviderStore, "删除供应商失败", err)
	}
	return nil
}

// resolveProvider 解析供应商（id=0 取默认；密文解密即用即弃）
func (s *AiopsServiceStruct) resolveProvider(id uint) (*model.AiopsLlmProvider, string, error) {
	p, err := s.repo.FindProvider(s.dbh(), id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, "", errx.New(ErrCodeProviderNotFound, "未找到 LLM 供应商配置，请先在 AI 运维页登记")
		}
		return nil, "", errx.Wrap(ErrCodeProviderStore, "查询供应商失败", err)
	}
	key := ""
	if p.ApiKeyEnc != "" {
		plain, err := crypto.Decrypt(p.ApiKeyEnc)
		if err != nil {
			return nil, "", errx.Wrap(ErrCodeProviderStore, "密钥解密失败", err)
		}
		key = plain
	}
	return p, key, nil
}

// ---------- LLM 调用 ----------

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
	Stream      bool          `json:"stream"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// llmHTTPClient 共享连接池（每供应商超时经请求 ctx 派生，不走 client.Timeout）
var llmHTTPClient = &http.Client{}

// validateLLMBaseURL 供应商地址基础校验：必须 http(s) 且带主机名，拒绝查询串/锚点与其他
// scheme（收敛奇异 scheme 的请求面）。内网地址与明文 http 不拦截——自建内网 LLM 网关
// （ollama/vllm 等）是本平台核心用法，且配置面仅 888 超管
func validateLLMBaseURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return errx.Wrap(ErrCodeProviderInvalid, "地址解析失败", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errx.New(ErrCodeProviderInvalid, "地址必须为 http(s):// 开头")
	}
	if u.Hostname() == "" {
		return errx.New(ErrCodeProviderInvalid, "地址缺少主机名")
	}
	if u.User != nil {
		return errx.New(ErrCodeProviderInvalid, "地址不应携带 userinfo")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return errx.New(ErrCodeProviderInvalid, "地址不应包含查询串或锚点")
	}
	return nil
}

// Chat 统一 LLM 调用（OpenAI 兼容 chat/completions；system 可空）
func (s *AiopsServiceStruct) Chat(ctx context.Context, providerID uint, system, user string) (string, string, string, error) {
	p, key, err := s.resolveProvider(providerID)
	if err != nil {
		return "", "", "", err
	}
	messages := make([]chatMessage, 0, 2)
	if system != "" {
		messages = append(messages, chatMessage{Role: "system", Content: system})
	}
	messages = append(messages, chatMessage{Role: "user", Content: user})

	body, err := json.Marshal(chatRequest{
		Model: p.Model, Messages: messages, Temperature: 0.2, Stream: false,
	})
	if err != nil {
		return "", "", "", err
	}
	url := strings.TrimRight(p.BaseUrl, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	timeout := time.Duration(p.TimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	// 共享连接池客户端（原每次调用新建 client/Transport，TLS 握手与连接无法复用，
	// 批量诊断多 Pod 时延迟与 CPU 放大）；超时经 ctx 派生控制
	tctx, tcancel := context.WithTimeout(ctx, timeout)
	defer tcancel()
	req = req.WithContext(tctx)
	resp, err := llmHTTPClient.Do(req)
	if err != nil {
		return "", p.Name, p.Model, errx.Wrap(ErrCodeLLMCallFailed, "LLM 调用失败", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", p.Name, p.Model, errx.Wrap(ErrCodeLLMCallFailed, "LLM 响应读取失败", err)
	}
	var cr chatResponse
	if err := json.Unmarshal(raw, &cr); err != nil {
		return "", p.Name, p.Model, errx.New(ErrCodeLLMCallFailed,
			fmt.Sprintf("LLM 响应非 JSON(HTTP %d): %s", resp.StatusCode, errSnippet(raw)))
	}
	if cr.Error != nil && cr.Error.Message != "" {
		return "", p.Name, p.Model, errx.New(ErrCodeLLMCallFailed, "LLM 返回错误: "+cr.Error.Message)
	}
	if len(cr.Choices) == 0 {
		return "", p.Name, p.Model, errx.New(ErrCodeLLMCallFailed,
			fmt.Sprintf("LLM 响应无 choices(HTTP %d)", resp.StatusCode))
	}
	return cr.Choices[0].Message.Content, p.Name, p.Model, nil
}

// errSnippet 非 JSON 响应的错误快照（UTF-8 字符边界截断）——原实现对 TrimSpace 后的串按
// TrimSpace 前长度切片：纯空白响应体 ≥201 字节时 trimmed 为空串，[:200] 直接越界 panic
func errSnippet(raw []byte) string {
	const max = 200
	if len(raw) <= max {
		return strings.TrimSpace(string(raw))
	}
	i := max
	for i > 0 && !utf8.RuneStart(raw[i]) {
		i--
	}
	return strings.TrimSpace(string(raw[:i]))
}
