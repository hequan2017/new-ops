// Package service llmops：数据集管理（采购件⑤ AI 开发数据集）
package service

import (
	"encoding/csv"
	"strings"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（llmops 段末位 2299，数据集域通用）
const ErrCodeDatasetBad = 2299

// DatasetPurposes 用途白名单（要求(5) AI 开发数据集四用途）
var DatasetPurposes = []string{"sft", "rlhf", "eval", "exam"}

// ValidDatasetPurpose 用途白名单
func ValidDatasetPurpose(p string) bool {
	for _, v := range DatasetPurposes {
		if v == p {
			return true
		}
	}
	return false
}

// ValidDatasetFormat 格式白名单
func ValidDatasetFormat(f string) bool {
	return f == "jsonl" || f == "csv"
}

// CountDatasetSamples 样本计数（纯函数，测试锚点）：jsonl 非空行；csv 行-表头
func CountDatasetSamples(content, format string) int {
	if strings.TrimSpace(content) == "" {
		return 0
	}
	if format == "csv" {
		r := csv.NewReader(strings.NewReader(content))
		rows, err := r.ReadAll()
		if err != nil || len(rows) <= 1 {
			return 0
		}
		return len(rows) - 1
	}
	n := 0
	for _, line := range strings.Split(content, "\n") {
		if strings.TrimSpace(line) != "" {
			n++
		}
	}
	return n
}

// GetDatasets 数据集列表（用途过滤）
func (s *LlmopsServiceStruct) GetDatasets(purpose string) ([]model.LlmopsDataset, error) {
	if purpose != "" && !ValidDatasetPurpose(purpose) {
		return nil, codeErrf(ErrCodeDatasetBad, "不支持的用途: %s", purpose)
	}
	list, err := s.repo.DatasetList(s.dbh(), purpose)
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "查询数据集列表失败", err)
	}
	return list, nil
}

// SaveDataset 新建/更新数据集（样本数自动计数）
func (s *LlmopsServiceStruct) SaveDataset(in *model.LlmopsDataset) (*model.LlmopsDataset, error) {
	if in == nil || strings.TrimSpace(in.Name) == "" || !ValidDatasetPurpose(in.Purpose) {
		return nil, codeErr(ErrCodeDatasetBad, "名称必填且用途须为 sft/rlhf/eval/exam")
	}
	if in.Format == "" {
		in.Format = "jsonl"
	}
	if !ValidDatasetFormat(in.Format) {
		return nil, codeErr(ErrCodeDatasetBad, "格式须为 jsonl/csv")
	}
	if strings.TrimSpace(in.Version) == "" {
		in.Version = "v1"
	}
	in.SampleCount = CountDatasetSamples(in.Content, in.Format)
	count, err := s.repo.CountDatasetByName(s.dbh(), in.Name, in.ID)
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "统计数据集重名失败", err)
	}
	if count > 0 {
		return nil, codeErr(ErrCodeDatasetBad, "数据集名已存在")
	}
	if in.ID > 0 {
		d, err := s.repo.FindDatasetByID(s.dbh(), in.ID)
		if err != nil {
			return nil, codeErr(ErrCodeDatasetBad, "数据集不存在")
		}
		if err := s.repo.UpdateDatasetColumns(s.dbh(), d, map[string]any{
			"name": in.Name, "purpose": in.Purpose, "format": in.Format,
			"version": in.Version, "license": in.License,
			"sample_count": in.SampleCount, "content": in.Content, "desc": in.Desc,
		}); err != nil {
			return nil, errx.Wrap(ErrCodeLlmopsStore, "更新数据集失败", err)
		}
		return d, nil
	}
	if err := s.repo.CreateDataset(s.dbh(), in); err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "创建数据集失败", err)
	}
	return in, nil
}

// DeleteDataset 删除数据集（软删除）
func (s *LlmopsServiceStruct) DeleteDataset(id uint) error {
	rows, err := s.repo.DeleteDataset(s.dbh(), id)
	if err != nil {
		return errx.Wrap(ErrCodeLlmopsStore, "删除数据集失败", err)
	}
	if rows == 0 {
		return codeErr(ErrCodeDatasetBad, "数据集不存在")
	}
	return nil
}
