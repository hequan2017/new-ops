// Package v1 llmops API：训练任务接口
package v1

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/hequan2017/new-ops/server/model/common/response"
	"github.com/hequan2017/new-ops/server/plugin/llmops/service"
)

// GetTrainJobs 训练任务列表
// @Tags Llmops
// @Summary 训练/调优任务列表（类型/状态过滤，分页）
// @Security ApiKeyAuth
// @Param page query int false "页码"
// @Param pageSize query int false "每页条数"
// @Param type query string false "sft_full/sft_lora/reward/rl/eval/compress"
// @Param status query string false "状态"
// @Success 200 {object} response.Response{data=map[string]any} "获取成功"
// @Router /llmops/train/list [get]
func (a *LlmopsApi) GetTrainJobs(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "10"))
	list, total, err := service.LlmopsService.GetTrainJobs(page, pageSize, c.Query("type"), c.Query("status"))
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"list": list, "total": total}, "获取成功", c)
}

// SaveTrainJob 保存训练任务
// @Tags Llmops
// @Summary 新建/更新训练任务（草稿态可编辑，超参 JSON 即检）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.TrainIn true "任务"
// @Success 200 {object} response.Response{data=model.LlmopsTrainJob} "保存成功"
// @Router /llmops/train [post]
func (a *LlmopsApi) SaveTrainJob(c *gin.Context) {
	var in service.TrainIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	job, err := service.LlmopsService.SaveTrainJob(&in)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(job, "保存成功", c)
}

// TransitionTrainJob 任务状态流转
// @Tags Llmops
// @Summary 训练任务状态流转（状态机校验）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.TrainTransitionIn true "流转请求"
// @Success 200 {object} response.Response{data=model.LlmopsTrainJob} "流转成功"
// @Router /llmops/train/transition [post]
func (a *LlmopsApi) TransitionTrainJob(c *gin.Context) {
	var in service.TrainTransitionIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	job, err := service.LlmopsService.TransitionTrainJob(in.ID, in.To, in.Reason)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(job, "流转成功", c)
}

// DeleteTrainJob 删除训练任务
// @Tags Llmops
// @Summary 删除训练任务（运行/排队中拒绝）
// @Security ApiKeyAuth
// @Param id query int true "任务ID"
// @Success 200 {object} response.Response{msg=string} "删除成功"
// @Router /llmops/train [delete]
func (a *LlmopsApi) DeleteTrainJob(c *gin.Context) {
	id, err := strconv.ParseUint(c.Query("id"), 10, 64)
	if err != nil || id == 0 {
		response.FailWithMessage("id 不能为空", c)
		return
	}
	if err := service.LlmopsService.DeleteTrainJob(uint(id)); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("删除成功", c)
}

// DryRunTrain 任务 dry-run
// @Tags Llmops
// @Summary 训练任务 dry-run（渲染命令落日志，不执行）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body idReq true "任务ID"
// @Success 200 {object} response.Response{data=model.LlmopsTrainJob} "渲染完成"
// @Router /llmops/train/dryRun [post]
func (a *LlmopsApi) DryRunTrain(c *gin.Context) {
	var req idReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	job, err := service.LlmopsService.RunTrainDryRun(req.ID)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(job, "渲染完成", c)
}

// StartTrainJob 启动任务
// @Tags Llmops
// @Summary 启动训练任务（dry-run 执行器：渲染+置 running，真实后端待接入）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body idReq true "任务ID"
// @Success 200 {object} response.Response{data=model.LlmopsTrainJob} "已启动"
// @Router /llmops/train/start [post]
func (a *LlmopsApi) StartTrainJob(c *gin.Context) {
	var req idReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	job, err := service.LlmopsService.StartTrainJob(req.ID)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(job, "已启动", c)
}

// StopTrainJob 停止任务
// @Tags Llmops
// @Summary 停止训练任务（running→stopped）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.TrainStopIn true "停止请求"
// @Success 200 {object} response.Response{data=model.LlmopsTrainJob} "已停止"
// @Router /llmops/train/stop [post]
func (a *LlmopsApi) StopTrainJob(c *gin.Context) {
	var in service.TrainStopIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	job, err := service.LlmopsService.StopTrainJob(in.ID, in.Reason)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(job, "已停止", c)
}

// GetTrainJobLog 任务日志
// @Tags Llmops
// @Summary 训练任务执行日志
// @Security ApiKeyAuth
// @Param id query int true "任务ID"
// @Success 200 {object} response.Response{data=map[string]any} "获取成功"
// @Router /llmops/train/log [get]
func (a *LlmopsApi) GetTrainJobLog(c *gin.Context) {
	id, err := strconv.ParseUint(c.Query("id"), 10, 64)
	if err != nil || id == 0 {
		response.FailWithMessage("id 不能为空", c)
		return
	}
	logText, status, err := service.LlmopsService.GetTrainJobLog(uint(id))
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"log": logText, "status": status}, "获取成功", c)
}

// GetTrainEstimate 训练估算
// @Tags Llmops
// @Summary 训练任务费用/时长估算（按数据集实际内容统计，经验模型）
// @Security ApiKeyAuth
// @Param id query int true "任务ID"
// @Success 200 {object} response.Response{data=service.TrainEstimate} "估算完成"
// @Router /llmops/train/estimate [get]
func (a *LlmopsApi) GetTrainEstimate(c *gin.Context) {
	id, err := strconv.ParseUint(c.Query("id"), 10, 64)
	if err != nil || id == 0 {
		response.FailWithMessage("id 不能为空", c)
		return
	}
	est, err := service.LlmopsService.GetTrainEstimate(uint(id))
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(est, "估算完成", c)
}
