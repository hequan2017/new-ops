// Package service llmops：数据资产管理（列表/详情/软删除，采集解析随后续条目扩展）
package service

import (
	"strings"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/llmops/repo"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（llmops 段 2200-2299）
const (
	ErrCodeAssetNotFound = 2200
	ErrCodeAssetTypeBad  = 2201
)

// DataAssetTypes 数据类型白名单（要求(1)：文档/图片/音频/视频/网页/问答对 + 结构化/半结构化）
var DataAssetTypes = []string{"doc", "image", "audio", "video", "webpage", "qa", "structured", "semistructured"}

// DataAssetStatuses 资产生命周期状态白名单
var DataAssetStatuses = []string{"draft", "parsed", "cataloged", "offline"}

var LlmopsService = new(LlmopsServiceStruct)

type LlmopsServiceStruct struct{ serviceBase }

// ValidDataType 数据类型是否在白名单内
func ValidDataType(t string) bool {
	for _, v := range DataAssetTypes {
		if v == t {
			return true
		}
	}
	return false
}

// ValidAssetStatus 生命周期状态是否在白名单内
func ValidAssetStatus(s string) bool {
	for _, v := range DataAssetStatuses {
		if v == s {
			return true
		}
	}
	return false
}

// EscapeLike 转义 LIKE 通配符，保证关键字按字面匹配
func EscapeLike(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "%", "\\%")
	s = strings.ReplaceAll(s, "_", "\\_")
	return s
}

// GetAssetList 数据资产列表（多路组合检索：分页 + 类型/状态/关键字/标签/分类/时间范围，全参数白名单校验）
func (s *LlmopsServiceStruct) GetAssetList(page, pageSize int, dataType, status, keyword, tags string, categoryId uint, begin, end string) ([]model.LlmopsDataAsset, int64, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 10
	}
	var f repo.DataAssetFilter
	if dataType != "" {
		if !ValidDataType(dataType) {
			return nil, 0, codeErrf(ErrCodeAssetTypeBad, "不支持的数据类型: %s", dataType)
		}
		f.DataType = dataType
	}
	if status != "" {
		if !ValidAssetStatus(status) {
			return nil, 0, codeErrf(ErrCodeAssetTypeBad, "不支持的状态: %s", status)
		}
		f.Status = status
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		f.Keyword = "%" + EscapeLike(kw) + "%"
	}
	if tag := strings.TrimSpace(tags); tag != "" {
		f.Tags = "%" + EscapeLike(tag) + "%"
	}
	f.CategoryId = categoryId
	bt, et, err := ParseTimeRange(begin, end)
	if err != nil {
		return nil, 0, err
	}
	f.BeginAt, f.EndAt = bt, et
	list, total, err := s.repo.DataAssetPage(s.dbh(), f, (page-1)*pageSize, pageSize)
	if err != nil {
		return nil, 0, errx.Wrap(ErrCodeLlmopsStore, "查询数据资产列表失败", err)
	}
	return list, total, nil
}

// GetAsset 数据资产详情
func (s *LlmopsServiceStruct) GetAsset(id uint) (*model.LlmopsDataAsset, error) {
	asset, err := s.repo.FindDataAssetByID(s.dbh(), id)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, codeErr(ErrCodeAssetNotFound, "数据资产不存在")
		}
		return nil, errx.Wrap(ErrCodeLlmopsStore, "查询数据资产失败", err)
	}
	return asset, nil
}

// DeleteAsset 数据资产软删除（删除类接口软删除红线；删除记事件流水）
func (s *LlmopsServiceStruct) DeleteAsset(id uint) error {
	asset, err := s.repo.FindDataAssetByID(s.dbh(), id)
	if err != nil {
		return codeErr(ErrCodeAssetNotFound, "数据资产不存在")
	}
	if err := s.repo.DeleteDataAsset(s.dbh(), asset); err != nil {
		return errx.Wrap(ErrCodeLlmopsStore, "删除数据资产失败", err)
	}
	recordAssetEvent(s.dbh(), id, "delete", "软删除:"+asset.Name)
	return nil
}

// GetRecycleBin 回收站列表（软删除资产，倒序分页）
func (s *LlmopsServiceStruct) GetRecycleBin(page, pageSize int) ([]model.LlmopsDataAsset, int64, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	list, total, err := s.repo.DataAssetRecycleBinPage(s.dbh(), (page-1)*pageSize, pageSize)
	if err != nil {
		return nil, 0, errx.Wrap(ErrCodeLlmopsStore, "查询回收站失败", err)
	}
	return list, total, nil
}

// RestoreAsset 从回收站恢复（含标签/分类原样）
func (s *LlmopsServiceStruct) RestoreAsset(id uint) error {
	asset, err := s.repo.FindDeletedDataAssetByID(s.dbh(), id)
	if err != nil {
		return codeErr(ErrCodeAssetNotFound, "回收站中不存在该资产")
	}
	if err := s.repo.RestoreDataAsset(s.dbh(), asset); err != nil {
		return errx.Wrap(ErrCodeLlmopsStore, "恢复数据资产失败", err)
	}
	return nil
}

// PurgeAsset 彻底清除（回收站硬删；事件流水保留审计）
func (s *LlmopsServiceStruct) PurgeAsset(id uint) error {
	asset, err := s.repo.FindDeletedDataAssetByID(s.dbh(), id)
	if err != nil {
		return codeErr(ErrCodeAssetNotFound, "回收站中不存在该资产（仅已软删可清除）")
	}
	if err := s.repo.PurgeDataAsset(s.dbh(), asset); err != nil {
		return errx.Wrap(ErrCodeLlmopsStore, "彻底清除数据资产失败", err)
	}
	// 附随清理（尽力而为）：主写入（资产硬删）已成功，问答对级联失败不回滚主流程
	_ = s.repo.DeleteQaPairByAssetId(s.dbh(), id)
	return nil
}
