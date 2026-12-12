// Package service oplib：算子执行引擎（简化 schema 校验 + 执行 + 留痕）
// 口径：schema 简化协议 {"字段":{"type":"string|number|bool","required":true,"enum":[...]}}；
// builtin 走注册表，script 执行器 H05 接入；成败均落 OplibRunLog（结果 2MB 截断）。
package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/hequan2017/new-ops/server/plugin/oplib/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/text"
)

// 错误码（oplib 段续用）
const (
	ErrCodeOpArgs  = 2308
	ErrCodeOpExec  = 2309
	runLogMaxBytes = 2 << 20
)

// fieldSchema 字段约束
type fieldSchema struct {
	Type     string `json:"type"`   // string/number/bool
	Required bool   `json:"required"`
	Enum     []any  `json:"enum"`
}

// ValidateArgsAgainstSchema 简化 schema 校验（纯函数，测试锚点）
func ValidateArgsAgainstSchema(schemaRaw string, args map[string]any) error {
	if strings.TrimSpace(schemaRaw) == "" {
		return nil
	}
	var schema map[string]fieldSchema
	if err := json.Unmarshal([]byte(schemaRaw), &schema); err != nil {
		return errx.Wrap(ErrCodeOpSchema, "schema 解析失败", err)
	}
	for field, fs := range schema {
		v, present := args[field]
		if !present || v == nil {
			if fs.Required {
				return errx.New(ErrCodeOpArgs, "缺少必填参数: "+field)
			}
			continue
		}
		switch fs.Type {
		case "string":
			if _, ok := v.(string); !ok {
				return errx.New(ErrCodeOpArgs, "参数 "+field+" 须为字符串")
			}
		case "number":
			if _, ok := v.(float64); !ok {
				return errx.New(ErrCodeOpArgs, "参数 "+field+" 须为数字")
			}
		case "bool":
			if _, ok := v.(bool); !ok {
				return errx.New(ErrCodeOpArgs, "参数 "+field+" 须为布尔")
			}
		}
		if len(fs.Enum) > 0 {
			ok := false
			for _, e := range fs.Enum {
				if fmt.Sprintf("%v", e) == fmt.Sprintf("%v", v) {
					ok = true
					break
				}
			}
			if !ok {
				return errx.New(ErrCodeOpArgs, "参数 "+field+" 不在枚举内")
			}
		}
	}
	return nil
}

// runBuiltin 执行内置算子（名称→注册表；argsJSON→map）
func runBuiltin(name, argsJSON string) (any, error) {
	fn, ok := GetBuiltin(name)
	if !ok {
		return nil, errx.New(ErrCodeOpExec, "内置算子未注册: "+name)
	}
	args := map[string]any{}
	if strings.TrimSpace(argsJSON) != "" {
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, errx.Wrap(ErrCodeOpArgs, "参数须为 JSON 对象", err)
		}
	}
	return fn(args)
}

// ExecuteOperator 执行算子（校验→执行→留痕，成败均落 OplibRunLog）
func (s *OplibService) ExecuteOperator(operatorId uint, argsJSON string) (*model.OplibRunLog, error) {
	db := s.dbh()
	op, err := s.repo.FindOperator(db, operatorId)
	if err != nil {
		return nil, errx.New(ErrCodeOpNotFound, "算子不存在")
	}
	// 参数预解析供 schema 校验
	args := map[string]any{}
	if strings.TrimSpace(argsJSON) != "" {
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return nil, errx.Wrap(ErrCodeOpArgs, "参数须为 JSON 对象", err)
		}
	}
	if err := ValidateArgsAgainstSchema(op.InputSchema, args); err != nil {
		return nil, err
	}
	log := &model.OplibRunLog{OperatorId: op.ID, Name: op.Name, ArgsJSON: argsJSON}
	started := time.Now()
	var result any
	var execErr error
	switch op.ImplType {
	case "builtin":
		// 结果缓存（P04）：同参数哈希命中跳过执行；script 有副作用不缓存
		if hit, cerr := executeWithCache(op.Name, args); cerr == nil {
			result, execErr = hit.Result, nil
			b, _ := json.Marshal(hit)
			log.ResultJSON = string(b)
			log.Ok = true
			log.LatencyMs = time.Since(started).Milliseconds()
			if err := s.repo.CreateRunLog(db, log); err != nil {
				return nil, errx.Wrap(ErrCodeOpStore, "执行留痕落库失败", err)
			}
			return log, nil
		}
		result, execErr = runBuiltin(op.Name, argsJSON)
	case "script":
		result, execErr = RunScriptOperator(op, argsJSON)
	default:
		execErr = errx.New(ErrCodeOpExec, "未知实现类型: "+op.ImplType)
	}
	log.LatencyMs = time.Since(started).Milliseconds()
	log.Ok = execErr == nil
	if execErr != nil {
		log.ErrMsg = text.Truncate(execErr.Error(), 64)
	} else {
		b, _ := json.Marshal(result)
		res := string(b)
		if len(res) > runLogMaxBytes {
			res = res[:runLogMaxBytes]
		}
		log.ResultJSON = res
	}
	if err := s.repo.CreateRunLog(db, log); err != nil {
		return nil, errx.Wrap(ErrCodeOpStore, "执行留痕落库失败", err)
	}
	if execErr != nil {
		return log, execErr
	}
	return log, nil
}

// GetRunLogs 执行留痕列表（算子过滤，倒序分页）
func (s *OplibService) GetRunLogs(operatorId uint, page, pageSize int) ([]model.OplibRunLog, int64, error) {
	// 分页口径冻结：page 下限 1、pageSize 钳位 [1,100] 缺省 20——归一后与 data.Page 语义等价
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	list, total, err := s.repo.RunLogList(s.dbh(), operatorId, page, pageSize)
	if err != nil {
		return nil, 0, errx.Wrap(ErrCodeOpStore, "查询执行留痕失败", err)
	}
	return list, total, nil
}
