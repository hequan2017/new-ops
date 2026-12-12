// Package service oplib：算子管理（注册/分类/schema 校验；执行引擎与编排由后续条目接入）
package service

import (
	"encoding/json"
	"strings"

	"github.com/hequan2017/new-ops/server/plugin/oplib/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（oplib 段 2300-2399）
const (
	ErrCodeOpNotFound = 2300
	ErrCodeOpCatBad   = 2301
	ErrCodeOpImplBad  = 2302
	ErrCodeOpSchema   = 2303
	ErrCodeOpNameDup  = 2304
)

// OperatorCategories 算子分类白名单
var OperatorCategories = []string{"数据处理", "特征", "检索", "后处理", "评估"}

// ValidCategory 分类白名单
func ValidCategory(c string) bool {
	for _, v := range OperatorCategories {
		if v == c {
			return true
		}
	}
	return false
}

// ValidImplType 实现类型白名单
func ValidImplType(t string) bool {
	return t == "builtin" || t == "script"
}

// ValidateSchema schema 须为 JSON 对象（字段→类型/说明）
func ValidateSchema(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return errx.Wrap(ErrCodeOpSchema, "schema 须为 JSON 对象", err)
	}
	return nil
}

// GetOperators 算子列表（分类/实现过滤）
func (s *OplibService) GetOperators(category, implType string) ([]model.OplibOperator, error) {
	if category != "" && !ValidCategory(category) {
		return nil, errx.New(ErrCodeOpCatBad, "不支持的算子分类: "+category)
	}
	if implType != "" && !ValidImplType(implType) {
		return nil, errx.New(ErrCodeOpImplBad, "不支持的实现类型: "+implType)
	}
	list, err := s.repo.OperatorList(s.dbh(), category, implType)
	if err != nil {
		return nil, errx.Wrap(ErrCodeOpStore, "查询算子列表失败", err)
	}
	return list, nil
}

// SaveOperator 新建/更新算子
func (s *OplibService) SaveOperator(in *model.OplibOperator) (*model.OplibOperator, error) {
	if in == nil || strings.TrimSpace(in.Name) == "" || !ValidCategory(in.Category) || !ValidImplType(in.ImplType) {
		return nil, errx.New(ErrCodeOpCatBad, "名称必填且分类/实现类型须在白名单内")
	}
	if err := ValidateSchema(in.InputSchema); err != nil {
		return nil, err
	}
	if err := ValidateSchema(in.OutputSchema); err != nil {
		return nil, err
	}
	if err := saveScriptFields(in); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Version) == "" {
		in.Version = "v1"
	}
	db := s.dbh()
	count, err := s.repo.OperatorCountByNameExcept(db, in.Name, in.ID)
	if err != nil {
		return nil, errx.Wrap(ErrCodeOpStore, "查询算子失败", err)
	}
	if count > 0 {
		return nil, errx.New(ErrCodeOpNameDup, "算子名已存在")
	}
	if in.ID > 0 {
		op, err := s.repo.FindOperator(db, in.ID)
		if err != nil {
			return nil, errx.New(ErrCodeOpNotFound, "算子不存在")
		}
		err = s.repo.UpdateOperatorColumns(db, in.ID, map[string]any{
			"name": in.Name, "category": in.Category, "impl_type": in.ImplType,
			"input_schema": in.InputSchema, "output_schema": in.OutputSchema,
			"script_lang": in.ScriptLang, "script_code": in.ScriptCode,
			"version": in.Version, "desc": in.Desc,
		})
		if err != nil {
			return nil, errx.Wrap(ErrCodeOpStore, "更新算子失败", err)
		}
		return op, nil
	}
	if err := s.repo.CreateOperator(db, in); err != nil {
		return nil, errx.Wrap(ErrCodeOpStore, "创建算子失败", err)
	}
	return in, nil
}

// DeleteOperator 删除算子（软删除）
func (s *OplibService) DeleteOperator(id uint) error {
	affected, err := s.repo.DeleteOperator(s.dbh(), id)
	if err != nil {
		return errx.Wrap(ErrCodeOpStore, "删除算子失败", err)
	}
	if affected == 0 {
		return errx.New(ErrCodeOpNotFound, "算子不存在")
	}
	return nil
}
