// Package v1 llmops API：模型注册、调试与调用日志接口
package v1

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/hequan2017/new-ops/server/model/common/response"
	"github.com/hequan2017/new-ops/server/plugin/llmops/service"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// GetModels 模型注册列表
// @Tags Llmops
// @Summary 模型注册列表（密钥不回显）
// @Security ApiKeyAuth
// @Produce application/json
// @Success 200 {object} response.Response{data=[]model.LlmopsModel} "获取成功"
// @Router /llmops/model/list [get]
func (a *LlmopsApi) GetModels(c *gin.Context) {
	list, err := service.LlmopsService.GetModels()
	if err != nil {
		errx.Respond(c, err, "操作失败")
		return
	}
	response.OkWithDetailed(list, "获取成功", c)
}

// SaveModel 保存模型注册
// @Tags Llmops
// @Summary 新建/更新模型注册（API Key 留空不改；DefaultFor 同能力互斥）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.ModelIn true "模型"
// @Success 200 {object} response.Response{data=model.LlmopsModel} "保存成功"
// @Router /llmops/model [post]
func (a *LlmopsApi) SaveModel(c *gin.Context) {
	var in service.ModelIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	m, err := service.LlmopsService.SaveModel(&in)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(m, "保存成功", c)
}

// DeleteModel 删除模型注册
// @Tags Llmops
// @Summary 删除模型注册（软删除）
// @Security ApiKeyAuth
// @Param id query int true "模型ID"
// @Success 200 {object} response.Response{msg=string} "删除成功"
// @Router /llmops/model [delete]
func (a *LlmopsApi) DeleteModel(c *gin.Context) {
	id, err := strconv.ParseUint(c.Query("id"), 10, 64)
	if err != nil || id == 0 {
		response.FailWithMessage("id 不能为空", c)
		return
	}
	if err := service.LlmopsService.DeleteModel(uint(id)); err != nil {
		errx.Respond(c, err, "操作失败")
		return
	}
	response.OkWithMessage("删除成功", c)
}

// TestModel 在线测试
// @Tags Llmops
// @Summary 模型在线测试（chat/embed/rerank 三协议，成败均记调用日志）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.TestProtocolIn true "测试请求"
// @Success 200 {object} response.Response{data=map[string]any} "测试完成"
// @Router /llmops/model/test [post]
func (a *LlmopsApi) TestModel(c *gin.Context) {
	var in service.TestProtocolIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	result, err := service.LlmopsService.TestModelProtocol(&in)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(result, "测试完成", c)
}

// GetModelCallLogs 调用日志
// @Tags Llmops
// @Summary 模型调用日志（模型/成败过滤，倒序分页）
// @Security ApiKeyAuth
// @Produce application/json
// @Param modelId query int false "模型ID"
// @Param ok query string false "true/false"
// @Param page query int false "页码"
// @Param pageSize query int false "每页条数"
// @Success 200 {object} response.Response{data=map[string]any} "获取成功"
// @Router /llmops/model/callLogs [get]
func (a *LlmopsApi) GetModelCallLogs(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	modelId, _ := strconv.ParseUint(c.Query("modelId"), 10, 64)
	list, total, err := service.LlmopsService.GetModelCallLogs(page, pageSize, uint(modelId), c.Query("ok"))
	if err != nil {
		errx.Respond(c, err, "操作失败")
		return
	}
	response.OkWithDetailed(gin.H{"list": list, "total": total}, "获取成功", c)
}

// SelectModel 能力调度
// @Tags Llmops
// @Summary 按能力调度模型（DefaultFor 优先，其余按近 10 次成功调用时延均值）
// @Security ApiKeyAuth
// @Produce application/json
// @Param capability query string true "能力标签(chat/embed/rerank)"
// @Success 200 {object} response.Response{data=model.LlmopsModel} "获取成功"
// @Router /llmops/model/select [get]
func (a *LlmopsApi) SelectModel(c *gin.Context) {
	m, err := service.LlmopsService.SelectModel(c.Query("capability"))
	if err != nil {
		errx.Respond(c, err, "操作失败")
		return
	}
	response.OkWithDetailed(m, "获取成功", c)
}

// ExportModelCallLogs 调用日志导出
// @Tags Llmops
// @Summary 模型调用日志 CSV 导出（模型/成败过滤，倒序上限 1 万条）
// @Security ApiKeyAuth
// @Param modelId query int false "模型ID"
// @Param ok query string false "true/false"
// @Success 200 {object} response.Response{data=string} "导出成功"
// @Router /llmops/model/callLogs/export [get]
func (a *LlmopsApi) ExportModelCallLogs(c *gin.Context) {
	modelId, _ := strconv.ParseUint(c.Query("modelId"), 10, 64)
	csvText, err := service.LlmopsService.ExportModelCallLogs(uint(modelId), c.Query("ok"))
	if err != nil {
		errx.Respond(c, err, "操作失败")
		return
	}
	response.OkWithDetailed(csvText, "导出成功", c)
}
