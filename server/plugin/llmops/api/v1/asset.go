// Package v1 llmops API：数据资产、分类与回收站接口
package v1

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/hequan2017/new-ops/server/model/common/response"
	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/llmops/service"
)

// categorizeReq 资产挂分类/打标签请求
type categorizeReq struct {
	AssetId    uint   `json:"assetId" binding:"required"`
	CategoryId uint   `json:"categoryId"`
	Tags       string `json:"tags"`
}

// GetAssets 数据资产列表
// @Tags Llmops
// @Summary 数据资产列表（类型/状态/关键字/标签/分类/时间范围多路组合检索）
// @Security ApiKeyAuth
// @Produce application/json
// @Param page query int false "页码"
// @Param pageSize query int false "每页条数"
// @Param dataType query string false "数据类型(doc/image/audio/video/webpage/qa/structured/semistructured)"
// @Param status query string false "状态(draft/parsed/cataloged/offline)"
// @Param keyword query string false "名称/标签关键字"
// @Param tags query string false "标签过滤"
// @Param categoryId query int false "分类ID"
// @Param begin query string false "创建时间起(RFC3339 或 2006-01-02)"
// @Param end query string false "创建时间止"
// @Success 200 {object} response.Response{data=map[string]any} "获取成功"
// @Router /llmops/asset/list [get]
func (a *LlmopsApi) GetAssets(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "10"))
	categoryId, _ := strconv.ParseUint(c.Query("categoryId"), 10, 64)
	list, total, err := service.LlmopsService.GetAssetList(page, pageSize,
		c.Query("dataType"), c.Query("status"), c.Query("keyword"), c.Query("tags"),
		uint(categoryId), c.Query("begin"), c.Query("end"))
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"list": list, "total": total}, "获取成功", c)
}

// GetAsset 数据资产详情
// @Tags Llmops
// @Summary 数据资产详情
// @Security ApiKeyAuth
// @Produce application/json
// @Param id query int true "资产ID"
// @Success 200 {object} response.Response{data=model.LlmopsDataAsset} "获取成功"
// @Router /llmops/asset [get]
func (a *LlmopsApi) GetAsset(c *gin.Context) {
	id, err := strconv.ParseUint(c.Query("id"), 10, 64)
	if err != nil || id == 0 {
		response.FailWithMessage("id 不能为空", c)
		return
	}
	asset, err := service.LlmopsService.GetAsset(uint(id))
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(asset, "获取成功", c)
}

// DeleteAsset 删除数据资产（软删除）
// @Tags Llmops
// @Summary 删除数据资产（软删除）
// @Security ApiKeyAuth
// @Param id query int true "资产ID"
// @Success 200 {object} response.Response{msg=string} "删除成功"
// @Router /llmops/asset [delete]
func (a *LlmopsApi) DeleteAsset(c *gin.Context) {
	id, err := strconv.ParseUint(c.Query("id"), 10, 64)
	if err != nil || id == 0 {
		response.FailWithMessage("id 不能为空", c)
		return
	}
	if err := service.LlmopsService.DeleteAsset(uint(id)); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("删除成功", c)
}

// SaveCategory 保存编目分类
// @Tags Llmops
// @Summary 新建/更新编目分类（父分类存在性+环检测）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body model.LlmopsCategory true "分类"
// @Success 200 {object} response.Response{msg=string} "保存成功"
// @Router /llmops/category [post]
func (a *LlmopsApi) SaveCategory(c *gin.Context) {
	var cat model.LlmopsCategory
	if err := c.ShouldBindJSON(&cat); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	if err := service.LlmopsService.SaveCategory(&cat); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(cat, "保存成功", c)
}

// GetCategoryTree 分类树
// @Tags Llmops
// @Summary 编目分类树（孤儿/环引用降级挂根）
// @Security ApiKeyAuth
// @Produce application/json
// @Success 200 {object} response.Response{data=[]service.CategoryNode} "获取成功"
// @Router /llmops/category/tree [get]
func (a *LlmopsApi) GetCategoryTree(c *gin.Context) {
	tree, err := service.LlmopsService.GetCategoryTree()
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(tree, "获取成功", c)
}

// DeleteCategory 删除分类
// @Tags Llmops
// @Summary 删除编目分类（有子分类/有资产引用拒绝）
// @Security ApiKeyAuth
// @Param id query int true "分类ID"
// @Success 200 {object} response.Response{msg=string} "删除成功"
// @Router /llmops/category [delete]
func (a *LlmopsApi) DeleteCategory(c *gin.Context) {
	id, err := strconv.ParseUint(c.Query("id"), 10, 64)
	if err != nil || id == 0 {
		response.FailWithMessage("id 不能为空", c)
		return
	}
	if err := service.LlmopsService.DeleteCategory(uint(id)); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("删除成功", c)
}

// CategorizeAsset 资产挂分类/打标签
// @Tags Llmops
// @Summary 资产挂分类/打标签（记事件流水）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body categorizeReq true "挂载请求"
// @Success 200 {object} response.Response{msg=string} "操作成功"
// @Router /llmops/asset/categorize [post]
func (a *LlmopsApi) CategorizeAsset(c *gin.Context) {
	var req categorizeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	if err := service.LlmopsService.AssignAssetCategory(req.AssetId, req.CategoryId, req.Tags); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("操作成功", c)
}

// GetAssetEvents 资产事件流水
// @Tags Llmops
// @Summary 资产生命周期事件流水（倒序分页）
// @Security ApiKeyAuth
// @Param assetId query int true "资产ID"
// @Param page query int false "页码"
// @Param pageSize query int false "每页条数"
// @Success 200 {object} response.Response{data=map[string]any} "获取成功"
// @Router /llmops/asset/events [get]
func (a *LlmopsApi) GetAssetEvents(c *gin.Context) {
	assetId, err := strconv.ParseUint(c.Query("assetId"), 10, 64)
	if err != nil || assetId == 0 {
		response.FailWithMessage("assetId 不能为空", c)
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	list, total, err := service.LlmopsService.GetAssetEvents(uint(assetId), page, pageSize)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"list": list, "total": total}, "获取成功", c)
}

// GetRecycleBin 回收站列表
// @Tags Llmops
// @Summary 数据资产回收站（软删除资产，倒序分页）
// @Security ApiKeyAuth
// @Param page query int false "页码"
// @Param pageSize query int false "每页条数"
// @Success 200 {object} response.Response{data=map[string]any} "获取成功"
// @Router /llmops/asset/recycle [get]
func (a *LlmopsApi) GetRecycleBin(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	list, total, err := service.LlmopsService.GetRecycleBin(page, pageSize)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"list": list, "total": total}, "获取成功", c)
}

// RestoreAsset 恢复资产
// @Tags Llmops
// @Summary 从回收站恢复资产
// @Security ApiKeyAuth
// @Param id query int true "资产ID"
// @Success 200 {object} response.Response{msg=string} "恢复成功"
// @Router /llmops/asset/restore [put]
func (a *LlmopsApi) RestoreAsset(c *gin.Context) {
	id, err := strconv.ParseUint(c.Query("id"), 10, 64)
	if err != nil || id == 0 {
		response.FailWithMessage("id 不能为空", c)
		return
	}
	if err := service.LlmopsService.RestoreAsset(uint(id)); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("恢复成功", c)
}

// PurgeAsset 彻底清除
// @Tags Llmops
// @Summary 彻底清除回收站资产（硬删，事件流水保留）
// @Security ApiKeyAuth
// @Param id query int true "资产ID"
// @Success 200 {object} response.Response{msg=string} "清除成功"
// @Router /llmops/asset/purge [delete]
func (a *LlmopsApi) PurgeAsset(c *gin.Context) {
	id, err := strconv.ParseUint(c.Query("id"), 10, 64)
	if err != nil || id == 0 {
		response.FailWithMessage("id 不能为空", c)
		return
	}
	if err := service.LlmopsService.PurgeAsset(uint(id)); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("清除成功", c)
}
