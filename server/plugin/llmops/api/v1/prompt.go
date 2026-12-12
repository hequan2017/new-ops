// Package v1 llmops API：提示词与提示词资产接口
package v1

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/hequan2017/new-ops/server/model/common/response"
	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/llmops/service"
)

// GetPrompts 模板列表
// @Tags Llmops
// @Summary Prompt 模板列表
// @Security ApiKeyAuth
// @Success 200 {object} response.Response{data=[]model.LlmopsPromptTemplate} "获取成功"
// @Router /llmops/prompt/list [get]
func (a *LlmopsApi) GetPrompts(c *gin.Context) {
	list, err := service.LlmopsService.GetPrompts()
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(list, "获取成功", c)
}

// SavePrompt 保存模板
// @Tags Llmops
// @Summary 新建/更新 Prompt 模板（更新版本自增+旧版快照）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body model.LlmopsPromptTemplate true "模板"
// @Success 200 {object} response.Response{data=model.LlmopsPromptTemplate} "保存成功"
// @Router /llmops/prompt [post]
func (a *LlmopsApi) SavePrompt(c *gin.Context) {
	var in model.LlmopsPromptTemplate
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	tpl, err := service.LlmopsService.SavePrompt(&in)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(tpl, "保存成功", c)
}

// DeletePrompt 删除模板
// @Tags Llmops
// @Summary 删除 Prompt 模板（级联删版本快照）
// @Security ApiKeyAuth
// @Param id query int true "模板ID"
// @Success 200 {object} response.Response{msg=string} "删除成功"
// @Router /llmops/prompt [delete]
func (a *LlmopsApi) DeletePrompt(c *gin.Context) {
	id, err := strconv.ParseUint(c.Query("id"), 10, 64)
	if err != nil || id == 0 {
		response.FailWithMessage("id 不能为空", c)
		return
	}
	if err := service.LlmopsService.DeletePrompt(uint(id)); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("删除成功", c)
}

// GetPromptVersions 模板版本列表
// @Tags Llmops
// @Summary Prompt 模板版本快照列表
// @Security ApiKeyAuth
// @Param templateId query int true "模板ID"
// @Success 200 {object} response.Response{data=[]model.LlmopsPromptVersion} "获取成功"
// @Router /llmops/prompt/versions [get]
func (a *LlmopsApi) GetPromptVersions(c *gin.Context) {
	templateId, err := strconv.ParseUint(c.Query("templateId"), 10, 64)
	if err != nil || templateId == 0 {
		response.FailWithMessage("templateId 不能为空", c)
		return
	}
	list, err := service.LlmopsService.GetPromptVersions(uint(templateId))
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(list, "获取成功", c)
}

// RenderPrompt 模板渲染
// @Tags Llmops
// @Summary Prompt 模板渲染（templateId 或内联 content，缺失变量报错列清单）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.RenderPromptIn true "渲染请求"
// @Success 200 {object} response.Response{data=map[string]any} "渲染完成"
// @Router /llmops/prompt/render [post]
func (a *LlmopsApi) RenderPrompt(c *gin.Context) {
	var in service.RenderPromptIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	rendered, usedVars, err := service.LlmopsService.RenderPrompt(&in)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"rendered": rendered, "vars": usedVars}, "渲染完成", c)
}

// OptimizePrompts Prompt 优化
// @Tags Llmops
// @Summary Prompt 在线/批量优化（≤10 条，逐条结果带原版对比，单条失败不中断）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.OptimizeIn true "优化请求"
// @Success 200 {object} response.Response{data=[]service.OptimizeResult} "优化完成"
// @Router /llmops/prompt/optimize [post]
func (a *LlmopsApi) OptimizePrompts(c *gin.Context) {
	var in service.OptimizeIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	results, err := service.LlmopsService.OptimizePrompts(in.Items, in.ModelId)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(results, "优化完成", c)
}

// GetPromptAssets 配套资产列表
// @Tags Llmops
// @Summary Prompt 配套资产列表（业务规则/术语/思维链，类型过滤）
// @Security ApiKeyAuth
// @Param kind query string false "rule/term/cot"
// @Success 200 {object} response.Response{data=[]model.LlmopsPromptAsset} "获取成功"
// @Router /llmops/prompt/asset/list [get]
func (a *LlmopsApi) GetPromptAssets(c *gin.Context) {
	list, err := service.LlmopsService.GetPromptAssets(c.Query("kind"))
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(list, "获取成功", c)
}

// SavePromptAsset 保存配套资产
// @Tags Llmops
// @Summary 新建/更新 Prompt 配套资产
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body model.LlmopsPromptAsset true "资产"
// @Success 200 {object} response.Response{data=model.LlmopsPromptAsset} "保存成功"
// @Router /llmops/prompt/asset [post]
func (a *LlmopsApi) SavePromptAsset(c *gin.Context) {
	var in model.LlmopsPromptAsset
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	asset, err := service.LlmopsService.SavePromptAsset(&in)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(asset, "保存成功", c)
}

// DeletePromptAsset 删除配套资产
// @Tags Llmops
// @Summary 删除 Prompt 配套资产
// @Security ApiKeyAuth
// @Param id query int true "资产ID"
// @Success 200 {object} response.Response{msg=string} "删除成功"
// @Router /llmops/prompt/asset [delete]
func (a *LlmopsApi) DeletePromptAsset(c *gin.Context) {
	id, err := strconv.ParseUint(c.Query("id"), 10, 64)
	if err != nil || id == 0 {
		response.FailWithMessage("id 不能为空", c)
		return
	}
	if err := service.LlmopsService.DeletePromptAsset(uint(id)); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("删除成功", c)
}
