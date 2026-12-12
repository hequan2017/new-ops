// Package v1 llmops API：模型部署接口
package v1

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/hequan2017/new-ops/server/model/common/response"
	"github.com/hequan2017/new-ops/server/plugin/llmops/service"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// GetDeploys 部署列表
// @Tags Llmops
// @Summary 模型服务部署列表
// @Security ApiKeyAuth
// @Produce application/json
// @Success 200 {object} response.Response{data=[]model.LlmopsModelDeploy} "获取成功"
// @Router /llmops/deploy/list [get]
func (a *LlmopsApi) GetDeploys(c *gin.Context) {
	list, err := service.LlmopsService.GetDeploys()
	if err != nil {
		errx.Respond(c, err, "操作失败")
		return
	}
	response.OkWithDetailed(list, "获取成功", c)
}

// SaveDeployPlan 保存部署计划
// @Tags Llmops
// @Summary 新建/更新部署计划（镜像必填，端口/环境即检）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.DeployIn true "部署计划"
// @Success 200 {object} response.Response{data=model.LlmopsModelDeploy} "保存成功"
// @Router /llmops/deploy [post]
func (a *LlmopsApi) SaveDeployPlan(c *gin.Context) {
	var in service.DeployIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	d, err := service.LlmopsService.SaveDeployPlan(&in)
	if err != nil {
		errx.Respond(c, err, "操作失败")
		return
	}
	response.OkWithDetailed(d, "保存成功", c)
}

// ExecuteDeploy 执行部署
// @Tags Llmops
// @Summary 一键部署（建容器+健康探测）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body idReq true "部署ID"
// @Success 200 {object} response.Response{data=model.LlmopsModelDeploy} "部署完成"
// @Router /llmops/deploy/execute [post]
func (a *LlmopsApi) ExecuteDeploy(c *gin.Context) {
	var req idReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	d, err := service.LlmopsService.ExecuteDeploy(req.ID)
	if err != nil {
		errx.Respond(c, err, "操作失败")
		return
	}
	response.OkWithDetailed(d, "部署完成", c)
}

// DestroyDeploy 销毁部署
// @Tags Llmops
// @Summary 销毁部署（强删容器回置 stopped）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body idReq true "部署ID"
// @Success 200 {object} response.Response{data=model.LlmopsModelDeploy} "销毁完成"
// @Router /llmops/deploy/destroy [post]
func (a *LlmopsApi) DestroyDeploy(c *gin.Context) {
	var req idReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	d, err := service.LlmopsService.DestroyDeploy(req.ID)
	if err != nil {
		errx.Respond(c, err, "操作失败")
		return
	}
	response.OkWithDetailed(d, "销毁完成", c)
}

// DeleteDeploy 删除部署计划
// @Tags Llmops
// @Summary 删除部署计划（运行中拒绝）
// @Security ApiKeyAuth
// @Param id query int true "部署ID"
// @Success 200 {object} response.Response{msg=string} "删除成功"
// @Router /llmops/deploy [delete]
func (a *LlmopsApi) DeleteDeploy(c *gin.Context) {
	id, err := strconv.ParseUint(c.Query("id"), 10, 64)
	if err != nil || id == 0 {
		response.FailWithMessage("id 不能为空", c)
		return
	}
	if err := service.LlmopsService.DeleteDeploy(uint(id)); err != nil {
		errx.Respond(c, err, "操作失败")
		return
	}
	response.OkWithMessage("删除成功", c)
}
