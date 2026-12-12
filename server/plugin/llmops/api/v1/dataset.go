// Package v1 llmops API：数据集接口
package v1

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/hequan2017/new-ops/server/model/common/response"
	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/llmops/service"
)

// GetDatasets 数据集列表
// @Tags Llmops
// @Summary 数据集列表（用途过滤）
// @Security ApiKeyAuth
// @Param purpose query string false "sft/rlhf/eval/exam"
// @Success 200 {object} response.Response{data=[]model.LlmopsDataset} "获取成功"
// @Router /llmops/dataset/list [get]
func (a *LlmopsApi) GetDatasets(c *gin.Context) {
	list, err := service.LlmopsService.GetDatasets(c.Query("purpose"))
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(list, "获取成功", c)
}

// SaveDataset 保存数据集
// @Tags Llmops
// @Summary 新建/更新数据集（样本数自动计数）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body model.LlmopsDataset true "数据集"
// @Success 200 {object} response.Response{data=model.LlmopsDataset} "保存成功"
// @Router /llmops/dataset [post]
func (a *LlmopsApi) SaveDataset(c *gin.Context) {
	var in model.LlmopsDataset
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	d, err := service.LlmopsService.SaveDataset(&in)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(d, "保存成功", c)
}

// DeleteDataset 删除数据集
// @Tags Llmops
// @Summary 删除数据集（软删除）
// @Security ApiKeyAuth
// @Param id query int true "数据集ID"
// @Success 200 {object} response.Response{msg=string} "删除成功"
// @Router /llmops/dataset [delete]
func (a *LlmopsApi) DeleteDataset(c *gin.Context) {
	id, err := strconv.ParseUint(c.Query("id"), 10, 64)
	if err != nil || id == 0 {
		response.FailWithMessage("id 不能为空", c)
		return
	}
	if err := service.LlmopsService.DeleteDataset(uint(id)); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("删除成功", c)
}

// ImportDatasetContent 数据集导入
// @Tags Llmops
// @Summary 数据集内容导入（JSONL 逐行校验，仅有效行入库，坏行报告）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.DatasetImportIn true "导入请求"
// @Success 200 {object} response.Response{data=map[string]any} "导入完成"
// @Router /llmops/dataset/import [post]
func (a *LlmopsApi) ImportDatasetContent(c *gin.Context) {
	var in service.DatasetImportIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	valid, errs, err := service.LlmopsService.ImportDatasetContent(in.ID, in.Content, in.Purpose)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"valid": valid, "errors": errs}, "导入完成", c)
}

// ExportDataset 数据集导出
// @Tags Llmops
// @Summary 数据集内容导出（原样返回供下载）
// @Security ApiKeyAuth
// @Param id query int true "数据集ID"
// @Success 200 {object} response.Response{data=map[string]any} "导出成功"
// @Router /llmops/dataset/export [get]
func (a *LlmopsApi) ExportDataset(c *gin.Context) {
	id, err := strconv.ParseUint(c.Query("id"), 10, 64)
	if err != nil || id == 0 {
		response.FailWithMessage("id 不能为空", c)
		return
	}
	content, filename, err := service.LlmopsService.ExportDataset(uint(id))
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"content": content, "filename": filename}, "导出成功", c)
}

// GetDatasetRefs 数据集引用计数
// @Tags Llmops
// @Summary 数据集被任务引用计数（训练任务/评估任务）
// @Security ApiKeyAuth
// @Param id query int true "数据集ID"
// @Success 200 {object} response.Response{data=service.DatasetRefs} "获取成功"
// @Router /llmops/dataset/refs [get]
func (a *LlmopsApi) GetDatasetRefs(c *gin.Context) {
	id, err := strconv.ParseUint(c.Query("id"), 10, 64)
	if err != nil || id == 0 {
		response.FailWithMessage("id 不能为空", c)
		return
	}
	refs, err := service.LlmopsService.GetDatasetRefs(uint(id))
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(refs, "获取成功", c)
}
