// Package service llmops：资源配额（要求(8)）——Token/调用双维日配额 + 行锁扣减
// 口径：计数跨日自动重置（ResetDate 非当日先清零再扣）；扣减事务行锁防并发超限；
// 上限 -1 表示不限；行锁口径对齐 I04/I05。
package service

import (
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// ErrCodeQuota 配额域错误码。原为 2299，与数据集域通用码 ErrCodeDatasetBad 撞号——后者有既有测试按码断言、
// 保留 2299，本码让位到段内腾出的空号（原占用者 ErrCodeArtifactReg 从未被引用，已移除）
const ErrCodeQuota = 2263

// ValidQuotaScope 配额维度白名单
func ValidQuotaScope(scope string) bool {
	return scope == "user" || scope == "agent"
}

// shouldReset 跨日重置判定（纯函数，测试锚点）
func shouldReset(resetDate, today string) bool {
	return resetDate != today
}

// checkQuota 余量校验（纯函数：-1 不限）
func checkQuota(q *model.LlmopsQuota) error {
	if q.DailyTokenLimit >= 0 && q.UsedTokens >= q.DailyTokenLimit {
		return codeErrf(ErrCodeQuota, "Token 日配额已用尽（%d/%d）", q.UsedTokens, q.DailyTokenLimit)
	}
	if q.DailyCallLimit >= 0 && q.UsedCalls >= q.DailyCallLimit {
		return codeErrf(ErrCodeQuota, "调用日配额已用尽（%d/%d）", q.UsedCalls, q.DailyCallLimit)
	}
	return nil
}

// today 計數归属日
func today() string { return time.Now().Format("2006-01-02") }

// SetQuota 设置配额（管理面 upsert）
func (s *LlmopsServiceStruct) SetQuota(scope, scopeKey string, tokenLimit, callLimit int64) (*model.LlmopsQuota, error) {
	if !ValidQuotaScope(scope) || strings.TrimSpace(scopeKey) == "" {
		return nil, codeErr(ErrCodeQuota, "维度须为 user/agent 且键必填")
	}
	if tokenLimit < -1 || callLimit < -1 {
		return nil, codeErr(ErrCodeQuota, "上限非法（-1 表示不限）")
	}
	q, err := s.repo.FindQuotaByScope(s.dbh(), scope, scopeKey)
	if err == gorm.ErrRecordNotFound {
		q = &model.LlmopsQuota{Scope: scope, ScopeKey: scopeKey,
			DailyTokenLimit: tokenLimit, DailyCallLimit: callLimit, ResetDate: today()}
		if err := s.repo.CreateQuota(s.dbh(), q); err != nil {
			return nil, errx.Wrap(ErrCodeLlmopsStore, "创建配额失败", err)
		}
		return q, nil
	}
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "查询配额失败", err)
	}
	if err := s.repo.UpdateQuotaColumns(s.dbh(), q, map[string]any{
		"daily_token_limit": tokenLimit, "daily_call_limit": callLimit,
	}); err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "更新配额失败", err)
	}
	q.DailyTokenLimit, q.DailyCallLimit = tokenLimit, callLimit
	return q, nil
}

// GetQuotas 配额列表
func (s *LlmopsServiceStruct) GetQuotas(scope string) ([]model.LlmopsQuota, error) {
	if scope != "" && !ValidQuotaScope(scope) {
		return nil, codeErrf(ErrCodeQuota, "不支持的维度: %s", scope)
	}
	list, err := s.repo.QuotaList(s.dbh(), scope)
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "查询配额列表失败", err)
	}
	return list, nil
}

// ConsumeQuota 扣减（行锁事务：跨日先重置；超限拒并回滚）
func (s *LlmopsServiceStruct) ConsumeQuota(scope, scopeKey string, tokens, calls int64) (*model.LlmopsQuota, error) {
	if !ValidQuotaScope(scope) {
		return nil, codeErr(ErrCodeQuota, "维度须为 user/agent")
	}
	var q model.LlmopsQuota
	err := s.dbh().Transaction(func(tx *gorm.DB) error {
		// 行锁取行（无则建默认档）
		locked, err := s.repo.LockQuotaByScope(tx, scope, scopeKey)
		if err == gorm.ErrRecordNotFound {
			q = model.LlmopsQuota{Scope: scope, ScopeKey: scopeKey,
				DailyTokenLimit: 1000000, DailyCallLimit: 1000, ResetDate: today()}
			if err := s.repo.CreateQuota(tx, &q); err != nil {
				return err
			}
		} else if err != nil {
			return err
		} else {
			q = *locked
		}
		// 跨日重置
		if shouldReset(q.ResetDate, today()) {
			q.UsedTokens, q.UsedCalls, q.ResetDate = 0, 0, today()
		}
		if err := checkQuota(&q); err != nil {
			return err
		}
		q.UsedTokens += tokens
		q.UsedCalls += calls
		return s.repo.UpdateQuotaColumns(tx, &q, map[string]any{
			"used_tokens": q.UsedTokens, "used_calls": q.UsedCalls, "reset_date": q.ResetDate,
		})
	})
	if err != nil {
		// 事务内业务错误（配额用尽 2263）保持原码上抛；裸存储错误统一携带存储码
		if errx.CodeOf(err) != 0 {
			return nil, err
		}
		return nil, errx.Wrap(ErrCodeLlmopsStore, "扣减配额失败", err)
	}
	return &q, nil
}

// QuotaIn 配额设置请求
type QuotaIn struct {
	Scope           string `json:"scope" binding:"required"`
	ScopeKey        string `json:"scopeKey" binding:"required"`
	DailyTokenLimit int64  `json:"dailyTokenLimit"`
	DailyCallLimit  int64  `json:"dailyCallLimit"`
}

// QuotaConsumeIn 配额扣减请求
type QuotaConsumeIn struct {
	Scope    string `json:"scope" binding:"required"`
	ScopeKey string `json:"scopeKey" binding:"required"`
	Tokens   int64  `json:"tokens"`
	Calls    int64  `json:"calls"`
}
