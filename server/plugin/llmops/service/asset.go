// Package service llmops：数据资产管理（列表/详情/软删除，采集解析随后续条目扩展）
package service

import (
	"fmt"
	"strings"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/global"
	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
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
	db := global.GVA_DB.Model(&model.LlmopsDataAsset{})
	if dataType != "" {
		if !ValidDataType(dataType) {
			return nil, 0, fmt.Errorf("[%d]不支持的数据类型: %s", ErrCodeAssetTypeBad, dataType)
		}
		db = db.Where("data_type = ?", dataType)
	}
	if status != "" {
		if !ValidAssetStatus(status) {
			return nil, 0, fmt.Errorf("[%d]不支持的状态: %s", ErrCodeAssetTypeBad, status)
		}
		db = db.Where("status = ?", status)
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + EscapeLike(kw) + "%"
		db = db.Where("name LIKE ? OR tags LIKE ?", like, like)
	}
	if tag := strings.TrimSpace(tags); tag != "" {
		db = db.Where("tags LIKE ?", "%"+EscapeLike(tag)+"%")
	}
	if categoryId > 0 {
		db = db.Where("category_id = ?", categoryId)
	}
	if bt, et, err := ParseTimeRange(begin, end); err != nil {
		return nil, 0, err
	} else {
		if !bt.IsZero() {
			db = db.Where("created_at >= ?", bt)
		}
		if !et.IsZero() {
			db = db.Where("created_at <= ?", et)
		}
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.LlmopsDataAsset
	err := db.Order("id desc").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}

// GetAsset 数据资产详情
func (s *LlmopsServiceStruct) GetAsset(id uint) (*model.LlmopsDataAsset, error) {
	var asset model.LlmopsDataAsset
	err := global.GVA_DB.First(&asset, id).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("[%d]数据资产不存在", ErrCodeAssetNotFound)
		}
		return nil, err
	}
	return &asset, nil
}

// DeleteAsset 数据资产软删除（删除类接口软删除红线；删除记事件流水）
func (s *LlmopsServiceStruct) DeleteAsset(id uint) error {
	var asset model.LlmopsDataAsset
	if err := global.GVA_DB.First(&asset, id).Error; err != nil {
		return fmt.Errorf("[%d]数据资产不存在", ErrCodeAssetNotFound)
	}
	if err := global.GVA_DB.Delete(&asset).Error; err != nil {
		return err
	}
	recordAssetEvent(global.GVA_DB, id, "delete", "软删除:"+asset.Name)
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
	db := global.GVA_DB.Unscoped().Model(&model.LlmopsDataAsset{}).Where("deleted_at IS NOT NULL")
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.LlmopsDataAsset
	err := db.Order("deleted_at desc").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}

// RestoreAsset 从回收站恢复（含标签/分类原样）
func (s *LlmopsServiceStruct) RestoreAsset(id uint) error {
	var asset model.LlmopsDataAsset
	if err := global.GVA_DB.Unscoped().Where("id = ? AND deleted_at IS NOT NULL", id).First(&asset).Error; err != nil {
		return fmt.Errorf("[%d]回收站中不存在该资产", ErrCodeAssetNotFound)
	}
	return global.GVA_DB.Unscoped().Model(&asset).Update("deleted_at", nil).Error
}

// PurgeAsset 彻底清除（回收站硬删；事件流水保留审计）
func (s *LlmopsServiceStruct) PurgeAsset(id uint) error {
	var asset model.LlmopsDataAsset
	if err := global.GVA_DB.Unscoped().Where("id = ? AND deleted_at IS NOT NULL", id).First(&asset).Error; err != nil {
		return fmt.Errorf("[%d]回收站中不存在该资产（仅已软删可清除）", ErrCodeAssetNotFound)
	}
	if err := global.GVA_DB.Unscoped().Delete(&asset).Error; err != nil {
		return err
	}
	global.GVA_DB.Where("asset_id = ?", id).Delete(&model.LlmopsQaPair{})
	return nil
}
