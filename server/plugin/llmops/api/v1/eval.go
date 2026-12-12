// Package v1 llmops API：评估运行与训练产物接口
package v1

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/hequan2017/new-ops/server/model/common/response"
	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/llmops/service"
)

// GetEvalRuns 评估任务列表
// @Tags Llmops
// @Summary 模型评估任务列表（分页）
// @Security ApiKeyAuth
// @Param page query int false "页码"
// @Param pageSize query int false "每页条数"
// @Success 200 {object} response.Response{data=map[string]any} "获取成功"
// @Router /llmops/eval/list [get]
func (a *LlmopsApi) GetEvalRuns(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "10"))
	list, total, err := service.LlmopsService.GetEvalRuns(page, pageSize)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"list": list, "total": total}, "获取成功", c)
}

// SaveEvalRun 保存评估任务
// @Tags Llmops
// @Summary 新建/更新评估任务（指标/样本即检）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body model.LlmopsEvalRun true "评估任务"
// @Success 200 {object} response.Response{data=model.LlmopsEvalRun} "保存成功"
// @Router /llmops/eval [post]
func (a *LlmopsApi) SaveEvalRun(c *gin.Context) {
	var in model.LlmopsEvalRun
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	run, err := service.LlmopsService.SaveEvalRun(&in)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(run, "保存成功", c)
}

// RunEval 执行评估
// @Tags Llmops
// @Summary 执行模型评估（同步小批量 ≤50 样本，明细留档）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body idReq true "评估任务ID"
// @Success 200 {object} response.Response{data=model.LlmopsEvalRun} "评估完成"
// @Router /llmops/eval/run [post]
func (a *LlmopsApi) RunEval(c *gin.Context) {
	var req idReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	run, err := service.LlmopsService.RunEval(req.ID)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(run, "评估完成", c)
}

// GetEvalResults 评估明细
// @Tags Llmops
// @Summary 评估明细（按样本序号）
// @Security ApiKeyAuth
// @Param runId query int true "评估任务ID"
// @Success 200 {object} response.Response{data=[]model.LlmopsEvalResult} "获取成功"
// @Router /llmops/eval/results [get]
func (a *LlmopsApi) GetEvalResults(c *gin.Context) {
	runId, err := strconv.ParseUint(c.Query("runId"), 10, 64)
	if err != nil || runId == 0 {
		response.FailWithMessage("runId 不能为空", c)
		return
	}
	list, err := service.LlmopsService.GetEvalResults(uint(runId))
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(list, "获取成功", c)
}

// GetArtifacts 产物列表
// @Tags Llmops
// @Summary 训练/压缩产物列表
// @Security ApiKeyAuth
// @Success 200 {object} response.Response{data=[]model.LlmopsArtifact} "获取成功"
// @Router /llmops/artifact/list [get]
func (a *LlmopsApi) GetArtifacts(c *gin.Context) {
	list, err := service.LlmopsService.GetArtifacts()
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(list, "获取成功", c)
}

// RegisterArtifact 产物登记
// @Tags Llmops
// @Summary 登记训练/压缩产物（D07 预测服务注册对接面）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body model.LlmopsArtifact true "产物"
// @Success 200 {object} response.Response{data=model.LlmopsArtifact} "登记成功"
// @Router /llmops/artifact [post]
func (a *LlmopsApi) RegisterArtifact(c *gin.Context) {
	var in model.LlmopsArtifact
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	art, err := service.LlmopsService.RegisterArtifact(&in)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(art, "登记成功", c)
}

// DeleteArtifact 删除产物
// @Tags Llmops
// @Summary 删除产物
// @Security ApiKeyAuth
// @Param id query int true "产物ID"
// @Success 200 {object} response.Response{msg=string} "删除成功"
// @Router /llmops/artifact [delete]
func (a *LlmopsApi) DeleteArtifact(c *gin.Context) {
	id, err := strconv.ParseUint(c.Query("id"), 10, 64)
	if err != nil || id == 0 {
		response.FailWithMessage("id 不能为空", c)
		return
	}
	if err := service.LlmopsService.DeleteArtifact(uint(id)); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("删除成功", c)
}

// RegisterArtifactModel 产物注册为模型服务
// @Tags Llmops
// @Summary 训练/压缩产物一键注册为模型服务（走模型注册表全量校验）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.ArtifactModelIn true "注册请求"
// @Success 200 {object} response.Response{data=model.LlmopsModel} "注册成功"
// @Router /llmops/artifact/registerModel [post]
func (a *LlmopsApi) RegisterArtifactModel(c *gin.Context) {
	var in service.ArtifactModelIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	m, err := service.LlmopsService.RegisterArtifactAsModel(&in)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(m, "注册成功", c)
}
