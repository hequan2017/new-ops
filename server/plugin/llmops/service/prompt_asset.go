// Package service llmops：Prompt 配套资产（要求(7)）——业务规则/行业术语库/专家思维链统一管理
// 口径：三类资产统一表 kind 区分（rule/term/cot）；可挂引用模板（联动展示）。
package service

import (
	"strings"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（llmops 段续用）
const ErrCodePromptAssetKind = 2298

// PromptAssetKinds 资产类型白名单
var PromptAssetKinds = []string{"rule", "term", "cot"}

// ValidPromptAssetKind 类型白名单
func ValidPromptAssetKind(k string) bool {
	for _, v := range PromptAssetKinds {
		if v == k {
			return true
		}
	}
	return false
}

// GetPromptAssets 资产列表（类型过滤）
func (s *LlmopsServiceStruct) GetPromptAssets(kind string) ([]model.LlmopsPromptAsset, error) {
	if kind != "" && !ValidPromptAssetKind(kind) {
		return nil, codeErrf(ErrCodePromptAssetKind, "不支持的资产类型: %s", kind)
	}
	list, err := s.repo.FindPromptAssetList(s.dbh(), kind)
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "查询资产失败", err)
	}
	return list, nil
}

// SavePromptAsset 新建/更新资产
func (s *LlmopsServiceStruct) SavePromptAsset(in *model.LlmopsPromptAsset) (*model.LlmopsPromptAsset, error) {
	if in == nil || strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.Content) == "" || !ValidPromptAssetKind(in.Kind) {
		return nil, codeErr(ErrCodePromptAssetKind, "名称/内容必填且类型须为 rule/term/cot")
	}
	if in.ID > 0 {
		var a model.LlmopsPromptAsset
		if err := s.repo.FindPromptAssetById(s.dbh(), in.ID, &a); err != nil {
			return nil, codeErr(ErrCodePromptNotFound, "资产不存在")
		}
		if err := s.repo.UpdatePromptAssetColumns(s.dbh(), &a, map[string]any{
			"name": in.Name, "kind": in.Kind, "content": in.Content, "template_id": in.TemplateId,
		}); err != nil {
			return nil, errx.Wrap(ErrCodeLlmopsStore, "保存资产失败", err)
		}
		return &a, nil
	}
	if err := s.repo.CreatePromptAsset(s.dbh(), in); err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "创建资产失败", err)
	}
	return in, nil
}

// DeletePromptAsset 删除资产
func (s *LlmopsServiceStruct) DeletePromptAsset(id uint) error {
	rows, err := s.repo.DeletePromptAsset(s.dbh(), id)
	if err != nil {
		return errx.Wrap(ErrCodeLlmopsStore, "删除资产失败", err)
	}
	if rows == 0 {
		return codeErr(ErrCodePromptNotFound, "资产不存在")
	}
	return nil
}
