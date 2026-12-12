// Package service oplib：算子编排（采购件② DAG 管道）
// 口径：def = {"nodes":[{id,operator,args}],"edges":[[from,to]]}；Kahn 拓扑排序校验环与边引用；
// 简化约束——每节点至多一个父（多入边拒绝）；执行按拓扑序，节点 args 模板 {input} 占位父输出，
// 无 args 时默认 {"text": 父输出}；全程节点级 trace。
package service

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/hequan2017/new-ops/server/plugin/oplib/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/text"
)

// 错误码（oplib 段续用）
const ErrCodePipe = 2310

// PipeNode 管道节点
type PipeNode struct {
	ID       string         `json:"id"`
	Operator string         `json:"operator"`
	Args     map[string]any `json:"args"`
}

// PipeDef 管道定义
type PipeDef struct {
	Nodes []PipeNode  `json:"nodes"`
	Edges [][2]string `json:"edges"`
}

// ParsePipelineDef 定义解析 + 拓扑校验（纯函数，测试锚点）：返回拓扑序
func ParsePipelineDef(raw string) (*PipeDef, []string, error) {
	var def PipeDef
	if err := json.Unmarshal([]byte(raw), &def); err != nil {
		return nil, nil, errx.Wrap(ErrCodePipe, "管道定义解析失败", err)
	}
	if len(def.Nodes) == 0 {
		return nil, nil, errx.New(ErrCodePipe, "管道至少一个节点")
	}
	idx := make(map[string]int, len(def.Nodes))
	for i := range def.Nodes {
		n := &def.Nodes[i]
		if n.ID == "" {
			return nil, nil, errx.New(ErrCodePipe, "节点 ID 为空")
		}
		if _, dup := idx[n.ID]; dup {
			return nil, nil, errx.New(ErrCodePipe, "节点 ID 重复: "+n.ID)
		}
		if strings.TrimSpace(n.Operator) == "" {
			return nil, nil, errx.New(ErrCodePipe, "节点 "+n.ID+" 缺算子名")
		}
		idx[n.ID] = i
	}
	indegree := make(map[string]int, len(def.Nodes))
	parentOf := make(map[string]string, len(def.Nodes))
	for _, e := range def.Edges {
		from, to := e[0], e[1]
		if _, ok := idx[from]; !ok {
			return nil, nil, errx.New(ErrCodePipe, "边引用不存在节点: "+from)
		}
		if _, ok := idx[to]; !ok {
			return nil, nil, errx.New(ErrCodePipe, "边引用不存在节点: "+to)
		}
		if _, dup := parentOf[to]; dup {
			return nil, nil, errx.New(ErrCodePipe, "节点 "+to+" 存在多个父节点（简化约束：至多一父）")
		}
		parentOf[to] = from
		indegree[to]++
	}
	// Kahn 拓扑排序
	var order []string
	queue := make([]string, 0, len(def.Nodes))
	for _, n := range def.Nodes {
		if indegree[n.ID] == 0 {
			queue = append(queue, n.ID)
		}
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		order = append(order, cur)
		for _, e := range def.Edges {
			if e[0] == cur {
				indegree[e[1]]--
				if indegree[e[1]] == 0 {
					queue = append(queue, e[1])
				}
			}
		}
	}
	if len(order) != len(def.Nodes) {
		return nil, nil, errx.New(ErrCodePipe, "管道存在环")
	}
	return &def, order, nil
}

// PipeStepTrace 节点执行留痕
type PipeStepTrace struct {
	NodeId string `json:"nodeId"`
	In     string `json:"in"`
	Out    string `json:"out"`
}

// PipeResult 管道执行结果
type PipeResult struct {
	Status string          `json:"status"`
	Output string          `json:"output"`
	Steps  []PipeStepTrace `json:"steps"`
}

// pipeExecutor 节点执行注入点（算子名+参数模板渲染后 JSON → 输出）
type pipeExecutor func(operator string, argsJSON string) (any, error)

// RunPipelineDef 管道执行核心（executor 注入，测试锚点）
func RunPipelineDef(def *PipeDef, order []string, executor pipeExecutor, input string) (*PipeResult, error) {
	res := &PipeResult{Status: "done"}
	byId := make(map[string]*PipeNode, len(def.Nodes))
	for i := range def.Nodes {
		byId[def.Nodes[i].ID] = &def.Nodes[i]
	}
	nodeOut := make(map[string]string, len(def.Nodes))
	parentOf := map[string]string{}
	for _, e := range def.Edges {
		parentOf[e[1]] = e[0]
	}
	for _, nodeId := range order {
		n := byId[nodeId]
		parentInput, hasParent := nodeOut[parentOf[nodeId]]
		var callArgs map[string]any
		if len(n.Args) > 0 {
			callArgs = make(map[string]any, len(n.Args))
			for k, v := range n.Args {
				if s, ok := v.(string); ok && strings.Contains(s, "{input}") {
					prev := input
					if hasParent {
						prev = parentInput
					}
					callArgs[k] = strings.ReplaceAll(s, "{input}", prev)
				} else {
					callArgs[k] = v
				}
			}
		} else {
			prev := input
			if hasParent {
				prev = parentInput
			}
			callArgs = map[string]any{"text": prev}
		}
		b, _ := json.Marshal(callArgs)
		out, err := executor(n.Operator, string(b))
		if err != nil {
			res.Status = "failed"
			res.Steps = append(res.Steps, PipeStepTrace{NodeId: nodeId, In: string(b), Out: err.Error()})
			return res, errx.Wrap(ErrCodePipe, "节点 "+nodeId+" 执行失败", err)
		}
		outStr := fmt.Sprintf("%v", out)
		nodeOut[nodeId] = outStr
		res.Steps = append(res.Steps, PipeStepTrace{NodeId: nodeId, In: string(b), Out: outStr})
		res.Output = outStr
	}
	return res, nil
}

// GetPipelines 管道列表
func (s *OplibService) GetPipelines() ([]model.OplibPipeline, error) {
	list, err := s.repo.PipelineList(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeOpStore, "查询管道列表失败", err)
	}
	return list, nil
}

// SavePipeline 保存管道（定义即解析校验）
func (s *OplibService) SavePipeline(in *model.OplibPipeline) (*model.OplibPipeline, error) {
	if in == nil || strings.TrimSpace(in.Name) == "" {
		return nil, errx.New(ErrCodePipe, "管道名必填")
	}
	if _, _, err := ParsePipelineDef(in.DefJSON); err != nil {
		return nil, err
	}
	db := s.dbh()
	count, err := s.repo.PipelineCountByNameExcept(db, in.Name, in.ID)
	if err != nil {
		return nil, errx.Wrap(ErrCodeOpStore, "查询管道失败", err)
	}
	if count > 0 {
		return nil, errx.New(ErrCodePipe, "管道名已存在")
	}
	if in.ID > 0 {
		p, err := s.repo.FindPipeline(db, in.ID)
		if err != nil {
			return nil, errx.New(ErrCodePipe, "管道不存在")
		}
		err = s.repo.UpdatePipelineColumns(db, in.ID, map[string]any{
			"name": in.Name, "desc": in.Desc, "def_json": in.DefJSON, "status": in.Status,
		})
		if err != nil {
			return nil, errx.Wrap(ErrCodeOpStore, "更新管道失败", err)
		}
		return p, nil
	}
	if in.Status == "" {
		in.Status = "draft"
	}
	if err := s.repo.CreatePipeline(db, in); err != nil {
		return nil, errx.Wrap(ErrCodeOpStore, "创建管道失败", err)
	}
	return in, nil
}

// RunPipeline 执行管道（节点走 schema 校验+内置执行，整体留痕）
func (s *OplibService) RunPipeline(pipelineId uint, input string) (*PipeResult, error) {
	db := s.dbh()
	p, err := s.repo.FindPipeline(db, pipelineId)
	if err != nil {
		return nil, errx.New(ErrCodePipe, "管道不存在")
	}
	def, order, err := ParsePipelineDef(p.DefJSON)
	if err != nil {
		return nil, err
	}
	// 节点执行器：算子存在性 + schema 校验 + 内置执行
	opCache := map[string]model.OplibOperator{}
	executor := func(operator, argsJSON string) (any, error) {
		op, ok := opCache[operator]
		if !ok {
			found, ferr := s.repo.FindOperatorByName(db, operator)
			if ferr != nil {
				return nil, errx.New(ErrCodeOpNotFound, "算子 "+operator+" 不存在")
			}
			op = *found
			opCache[operator] = op
		}
		args := map[string]any{}
		if strings.TrimSpace(argsJSON) != "" {
			if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
				return nil, errx.Wrap(ErrCodeOpArgs, "节点参数非法", err)
			}
		}
		if err := ValidateArgsAgainstSchema(op.InputSchema, args); err != nil {
			return nil, err
		}
		return runBuiltin(op.Name, argsJSON)
	}
	result, err := RunPipelineDef(def, order, executor, input)
	// 整体留痕（成败均记；留痕为旁路，落库失败不改变执行结果——与原口径一致）
	b, _ := json.Marshal(result)
	_ = s.repo.CreateRunLog(db, &model.OplibRunLog{
		OperatorId: 0, Name: "pipeline:" + p.Name, ArgsJSON: input,
		ResultJSON: string(b), Ok: err == nil,
		LatencyMs: 0, ErrMsg: errSummary(err),
	})
	return result, err
}

// DeletePipeline 删除管道
func (s *OplibService) DeletePipeline(id uint) error {
	affected, err := s.repo.DeletePipeline(s.dbh(), id)
	if err != nil {
		return errx.Wrap(ErrCodeOpStore, "删除管道失败", err)
	}
	if affected == 0 {
		return errx.New(ErrCodePipe, "管道不存在")
	}
	return nil
}

// errSummary 错误摘要（64 rune 截断）
func errSummary(err error) string {
	if err == nil {
		return ""
	}
	return text.Truncate(err.Error(), 64)
}
