// Package v1 llmops API：智能体、会话、记忆与运行监控接口
package v1

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/hequan2017/new-ops/server/model/common/response"
	"github.com/hequan2017/new-ops/server/plugin/llmops/service"
)

// GetAgents 智能体列表
// @Tags Llmops
// @Summary 智能体列表（五种构建模式）
// @Security ApiKeyAuth
// @Success 200 {object} response.Response{data=[]model.LlmopsAgent} "获取成功"
// @Router /llmops/agent/list [get]
func (a *LlmopsApi) GetAgents(c *gin.Context) {
	list, err := service.LlmopsService.GetAgents()
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(list, "获取成功", c)
}

// SaveAgent 保存智能体
// @Tags Llmops
// @Summary 新建/更新智能体（模式白名单/配置 JSON 对象即检）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.AgentIn true "智能体"
// @Success 200 {object} response.Response{data=model.LlmopsAgent} "保存成功"
// @Router /llmops/agent [post]
func (a *LlmopsApi) SaveAgent(c *gin.Context) {
	var in service.AgentIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	ag, err := service.LlmopsService.SaveAgent(&in)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(ag, "保存成功", c)
}

// SetAgentStage 生命周期阶段流转
// @Tags Llmops
// @Summary 智能体阶段流转（六阶段白名单）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.AgentStageIn true "阶段请求"
// @Success 200 {object} response.Response{data=model.LlmopsAgent} "流转成功"
// @Router /llmops/agent/stage [post]
func (a *LlmopsApi) SetAgentStage(c *gin.Context) {
	var in service.AgentStageIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	ag, err := service.LlmopsService.SetAgentStage(in.ID, in.Stage)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(ag, "流转成功", c)
}

// PublishAgent 发布智能体
// @Tags Llmops
// @Summary 发布智能体（配置快照落版本表，版本号自增）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.AgentPublishIn true "发布请求"
// @Success 200 {object} response.Response{data=model.LlmopsAgentVersion} "发布成功"
// @Router /llmops/agent/publish [post]
func (a *LlmopsApi) PublishAgent(c *gin.Context) {
	var in service.AgentPublishIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	ver, err := service.LlmopsService.PublishAgent(in.ID, in.Remark)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(ver, "发布成功", c)
}

// GetAgentVersions 版本列表
// @Tags Llmops
// @Summary 智能体版本快照列表（倒序）
// @Security ApiKeyAuth
// @Param agentId query int true "智能体ID"
// @Success 200 {object} response.Response{data=[]model.LlmopsAgentVersion} "获取成功"
// @Router /llmops/agent/versions [get]
func (a *LlmopsApi) GetAgentVersions(c *gin.Context) {
	agentId, err := strconv.ParseUint(c.Query("agentId"), 10, 64)
	if err != nil || agentId == 0 {
		response.FailWithMessage("agentId 不能为空", c)
		return
	}
	list, err := service.LlmopsService.GetAgentVersions(uint(agentId))
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(list, "获取成功", c)
}

// DeleteAgent 删除智能体
// @Tags Llmops
// @Summary 删除智能体（软删除）
// @Security ApiKeyAuth
// @Param id query int true "智能体ID"
// @Success 200 {object} response.Response{msg=string} "删除成功"
// @Router /llmops/agent [delete]
func (a *LlmopsApi) DeleteAgent(c *gin.Context) {
	id, err := strconv.ParseUint(c.Query("id"), 10, 64)
	if err != nil || id == 0 {
		response.FailWithMessage("id 不能为空", c)
		return
	}
	if err := service.LlmopsService.DeleteAgent(uint(id)); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("删除成功", c)
}

// CreateAgentSession 创建会话
// @Tags Llmops
// @Summary 创建智能体会话
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.SessionIn true "会话请求"
// @Success 200 {object} response.Response{data=model.LlmopsAgentSession} "创建成功"
// @Router /llmops/agent/session [post]
func (a *LlmopsApi) CreateAgentSession(c *gin.Context) {
	var in service.SessionIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	sess, err := service.LlmopsService.CreateSession(in.AgentId, in.UserKey, in.Title)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(sess, "创建成功", c)
}

// GetAgentMessages 会话消息
// @Tags Llmops
// @Summary 会话消息（正序，近 N 条）
// @Security ApiKeyAuth
// @Param sessionId query int true "会话ID"
// @Success 200 {object} response.Response{data=[]model.LlmopsAgentMessage} "获取成功"
// @Router /llmops/agent/messages [get]
func (a *LlmopsApi) GetAgentMessages(c *gin.Context) {
	sessionId, err := strconv.ParseUint(c.Query("sessionId"), 10, 64)
	if err != nil || sessionId == 0 {
		response.FailWithMessage("sessionId 不能为空", c)
		return
	}
	list, err := service.LlmopsService.GetSessionMessages(uint(sessionId), 50)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(list, "获取成功", c)
}

// AgentChat 会话对话
// @Tags Llmops
// @Summary 智能体单轮对话（qa 直答；其余先意图拆解后作答）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.AgentChatIn true "对话请求"
// @Success 200 {object} response.Response{data=map[string]any} "对话完成"
// @Router /llmops/agent/chat [post]
func (a *LlmopsApi) AgentChat(c *gin.Context) {
	var in service.AgentChatIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	reply, plan, err := service.LlmopsService.AgentChat(in.SessionId, in.Message)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"reply": reply, "plan": plan}, "对话完成", c)
}

// SaveAgentMemory 保存记忆
// @Tags Llmops
// @Summary 保存智能体长期记忆
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.MemoryIn true "记忆"
// @Success 200 {object} response.Response{data=model.LlmopsAgentMemory} "保存成功"
// @Router /llmops/agent/memory [post]
func (a *LlmopsApi) SaveAgentMemory(c *gin.Context) {
	var in service.MemoryIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	m, err := service.LlmopsService.SaveMemory(in.AgentId, in.UserKey, in.Content, in.Source)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(m, "保存成功", c)
}

// ListAgentMemories 记忆列表
// @Tags Llmops
// @Summary 长期记忆列表（用户专属+全局）
// @Security ApiKeyAuth
// @Param agentId query int true "智能体ID"
// @Param userKey query string false "用户标识"
// @Success 200 {object} response.Response{data=[]model.LlmopsAgentMemory} "获取成功"
// @Router /llmops/agent/memory/list [get]
func (a *LlmopsApi) ListAgentMemories(c *gin.Context) {
	agentId, err := strconv.ParseUint(c.Query("agentId"), 10, 64)
	if err != nil || agentId == 0 {
		response.FailWithMessage("agentId 不能为空", c)
		return
	}
	list, err := service.LlmopsService.ListMemories(uint(agentId), c.Query("userKey"), 50)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(list, "获取成功", c)
}

// DeleteAgentMemory 删除记忆
// @Tags Llmops
// @Summary 删除长期记忆
// @Security ApiKeyAuth
// @Param id query int true "记忆ID"
// @Success 200 {object} response.Response{msg=string} "删除成功"
// @Router /llmops/agent/memory [delete]
func (a *LlmopsApi) DeleteAgentMemory(c *gin.Context) {
	id, err := strconv.ParseUint(c.Query("id"), 10, 64)
	if err != nil || id == 0 {
		response.FailWithMessage("id 不能为空", c)
		return
	}
	if err := service.LlmopsService.DeleteMemory(uint(id)); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("删除成功", c)
}

// InjectAgentMemories 记忆检索注入
// @Tags Llmops
// @Summary 按查询检索相关记忆（BM25 top-k 上下文块）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.MemoryInjectIn true "注入请求"
// @Success 200 {object} response.Response{data=map[string]any} "获取成功"
// @Router /llmops/agent/memory/inject [post]
func (a *LlmopsApi) InjectAgentMemories(c *gin.Context) {
	var in service.MemoryInjectIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	ctxText, err := service.LlmopsService.InjectMemories(in.AgentId, in.UserKey, in.Query, in.TopK)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"context": ctxText}, "获取成功", c)
}

// ExtractAgentMemory 自动记忆抽取
// @Tags Llmops
// @Summary LLM 抽取对话中的可记忆事实（无则不写）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.MemoryExtractIn true "抽取请求"
// @Success 200 {object} response.Response{data=map[string]any} "抽取完成"
// @Router /llmops/agent/memory/extract [post]
func (a *LlmopsApi) ExtractAgentMemory(c *gin.Context) {
	var in service.MemoryExtractIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	fact, err := service.LlmopsService.ExtractAutoMemory(in.AgentId, in.UserKey, in.UserMsg, in.Reply, in.ModelId)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"fact": fact}, "抽取完成", c)
}

// AgentMultiRun 多智能体运行
// @Tags Llmops
// @Summary 多智能体编排运行（sequential 串联/converge 并行汇聚）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.MultiRunIn true "运行请求"
// @Success 200 {object} response.Response{data=service.MultiRunResult} "运行完成"
// @Router /llmops/agent/multiRun [post]
func (a *LlmopsApi) AgentMultiRun(c *gin.Context) {
	var in service.MultiRunIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	res, err := service.LlmopsService.AgentMultiRun(in.AgentId, in.Input)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(res, "运行完成", c)
}

// AgentDebugChat 调试对话
// @Tags Llmops
// @Summary 智能体调试对话（非 qa 走工具回路，trace 留档）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.AgentChatIn true "对话请求"
// @Success 200 {object} response.Response{data=map[string]any} "对话完成"
// @Router /llmops/agent/debugChat [post]
func (a *LlmopsApi) AgentDebugChat(c *gin.Context) {
	var in service.AgentChatIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	reply, plan, traces, err := service.LlmopsService.AgentDebugChat(in.SessionId, in.Message)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"reply": reply, "plan": plan, "traces": traces}, "对话完成", c)
}

// ListAgentSessions 会话列表
// @Tags Llmops
// @Summary 智能体会话列表（调试历史）
// @Security ApiKeyAuth
// @Param agentId query int true "智能体ID"
// @Param userKey query string false "用户标识"
// @Param page query int false "页码"
// @Param pageSize query int false "每页条数"
// @Success 200 {object} response.Response{data=map[string]any} "获取成功"
// @Router /llmops/agent/sessions [get]
func (a *LlmopsApi) ListAgentSessions(c *gin.Context) {
	agentId, err := strconv.ParseUint(c.Query("agentId"), 10, 64)
	if err != nil || agentId == 0 {
		response.FailWithMessage("agentId 不能为空", c)
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	list, total, err := service.LlmopsService.ListAgentSessions(uint(agentId), c.Query("userKey"), page, pageSize)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"list": list, "total": total}, "获取成功", c)
}

// RollbackAgent 回滚版本
// @Tags Llmops
// @Summary 智能体回滚到指定版本（快照回写）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.AgentRollbackIn true "回滚请求"
// @Success 200 {object} response.Response{data=model.LlmopsAgent} "回滚成功"
// @Router /llmops/agent/rollback [post]
func (a *LlmopsApi) RollbackAgent(c *gin.Context) {
	var in service.AgentRollbackIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	ag, err := service.LlmopsService.RollbackAgent(in.AgentId, in.Version)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(ag, "回滚成功", c)
}

// GetAgentCallStats 调用统计
// @Tags Llmops
// @Summary 智能体调用统计（次数/成功失败/平均与 P95 时延，近 N 小时）
// @Security ApiKeyAuth
// @Param agentId query int true "智能体ID"
// @Param hours query int false "统计窗口小时数(默认 24)"
// @Success 200 {object} response.Response{data=service.AgentCallStat} "获取成功"
// @Router /llmops/agent/stats [get]
func (a *LlmopsApi) GetAgentCallStats(c *gin.Context) {
	agentId, err := strconv.ParseUint(c.Query("agentId"), 10, 64)
	if err != nil || agentId == 0 {
		response.FailWithMessage("agentId 不能为空", c)
		return
	}
	hours, _ := strconv.Atoi(c.DefaultQuery("hours", "24"))
	stat, err := service.LlmopsService.GetAgentCallStats(uint(agentId), hours)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(stat, "获取成功", c)
}

// GetAgentMonitor 监控聚合
// @Tags Llmops
// @Summary 智能体运行监控（统计+时延四桶分布+异常会话数）
// @Security ApiKeyAuth
// @Param agentId query int true "智能体ID"
// @Param hours query int false "窗口小时数(默认 24)"
// @Success 200 {object} response.Response{data=service.AgentMonitorView} "获取成功"
// @Router /llmops/agent/monitor [get]
func (a *LlmopsApi) GetAgentMonitor(c *gin.Context) {
	agentId, err := strconv.ParseUint(c.Query("agentId"), 10, 64)
	if err != nil || agentId == 0 {
		response.FailWithMessage("agentId 不能为空", c)
		return
	}
	hours, _ := strconv.Atoi(c.DefaultQuery("hours", "24"))
	view, err := service.LlmopsService.GetAgentMonitor(uint(agentId), hours)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(view, "获取成功", c)
}

// GetAgentAbnormalSessions 异常会话列表
// @Tags Llmops
// @Summary 异常会话列表（窗口内存在失败调用的会话，按失败次数降序）
// @Security ApiKeyAuth
// @Param agentId query int true "智能体ID"
// @Param hours query int false "窗口小时数(默认 24)"
// @Param page query int false "页码"
// @Param pageSize query int false "每页条数"
// @Success 200 {object} response.Response{data=map[string]any} "获取成功"
// @Router /llmops/agent/abnormalSessions [get]
func (a *LlmopsApi) GetAgentAbnormalSessions(c *gin.Context) {
	agentId, err := strconv.ParseUint(c.Query("agentId"), 10, 64)
	if err != nil || agentId == 0 {
		response.FailWithMessage("agentId 不能为空", c)
		return
	}
	hours, _ := strconv.Atoi(c.DefaultQuery("hours", "24"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	list, total, err := service.LlmopsService.GetAgentAbnormalSessions(uint(agentId), hours, page, pageSize)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"list": list, "total": total}, "获取成功", c)
}
