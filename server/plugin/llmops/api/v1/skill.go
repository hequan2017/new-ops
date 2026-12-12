// Package v1 llmops API：技能、技能令牌与调用日志接口
package v1

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/hequan2017/new-ops/server/model/common/response"
	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/llmops/service"
)

// GetSkills 技能列表
// @Tags Llmops
// @Summary 技能列表（类型/状态过滤）
// @Security ApiKeyAuth
// @Param type query string false "builtin/extended/custom"
// @Param status query string false "enabled/disabled"
// @Success 200 {object} response.Response{data=[]model.LlmopsSkill} "获取成功"
// @Router /llmops/skill/list [get]
func (a *LlmopsApi) GetSkills(c *gin.Context) {
	list, err := service.LlmopsService.GetSkills(c.Query("type"), c.Query("status"))
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(list, "获取成功", c)
}

// SaveSkill 保存技能
// @Tags Llmops
// @Summary 新建/更新技能（定义即检，prompt 型协议）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body model.LlmopsSkill true "技能"
// @Success 200 {object} response.Response{data=model.LlmopsSkill} "保存成功"
// @Router /llmops/skill [post]
func (a *LlmopsApi) SaveSkill(c *gin.Context) {
	var in model.LlmopsSkill
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	sk, err := service.LlmopsService.SaveSkill(&in)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(sk, "保存成功", c)
}

// DeleteSkill 删除技能
// @Tags Llmops
// @Summary 删除技能（软删除）
// @Security ApiKeyAuth
// @Param id query int true "技能ID"
// @Success 200 {object} response.Response{msg=string} "删除成功"
// @Router /llmops/skill [delete]
func (a *LlmopsApi) DeleteSkill(c *gin.Context) {
	id, err := strconv.ParseUint(c.Query("id"), 10, 64)
	if err != nil || id == 0 {
		response.FailWithMessage("id 不能为空", c)
		return
	}
	if err := service.LlmopsService.DeleteSkill(uint(id)); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("删除成功", c)
}

// GenerateSkill 零代码创建技能
// @Tags Llmops
// @Summary 自然语言零代码创建技能（LLM 生成定义，校验后 custom 入库）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.SkillGenIn true "生成请求"
// @Success 200 {object} response.Response{data=model.LlmopsSkill} "生成成功"
// @Router /llmops/skill/generate [post]
func (a *LlmopsApi) GenerateSkill(c *gin.Context) {
	var in service.SkillGenIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	sk, err := service.LlmopsService.CreateSkillFromDescription(in.Desc)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(sk, "生成成功", c)
}

// ExportSkillPackage 技能包导出
// @Tags Llmops
// @Summary 按 ID 列表导出技能包 JSON
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.SkillExportIn true "导出请求"
// @Success 200 {object} response.Response{data=string} "导出成功"
// @Router /llmops/skill/export [post]
func (a *LlmopsApi) ExportSkillPackage(c *gin.Context) {
	var in service.SkillExportIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	pkg, err := service.LlmopsService.ExportSkillPackage(in.Ids)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(pkg, "导出成功", c)
}

// ImportSkillPackage 技能包导入
// @Tags Llmops
// @Summary 一键安装技能包（默认冲突跳过并报告，overwrite 覆盖）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.SkillImportIn true "导入请求"
// @Success 200 {object} response.Response{data=map[string]any} "导入完成"
// @Router /llmops/skill/import [post]
func (a *LlmopsApi) ImportSkillPackage(c *gin.Context) {
	var in service.SkillImportIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	imported, conflicts, err := service.LlmopsService.ImportSkillPackage(in.Raw, in.Overwrite)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"imported": imported, "conflicts": conflicts}, "导入完成", c)
}

// GetSkillTokens 令牌列表
// @Tags Llmops
// @Summary 技能调用令牌列表（哈希不回显）
// @Security ApiKeyAuth
// @Success 200 {object} response.Response{data=[]model.LlmopsSkillToken} "获取成功"
// @Router /llmops/skill/token/list [get]
func (a *LlmopsApi) GetSkillTokens(c *gin.Context) {
	list, err := service.LlmopsService.GetSkillTokens()
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(list, "获取成功", c)
}

// CreateSkillToken 创建令牌
// @Tags Llmops
// @Summary 创建调用令牌（明文仅本次返回）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.TokenIn true "令牌"
// @Success 200 {object} response.Response{data=map[string]any} "创建成功"
// @Router /llmops/skill/token [post]
func (a *LlmopsApi) CreateSkillToken(c *gin.Context) {
	var in service.TokenIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	t, plain, err := service.LlmopsService.CreateSkillToken(in.Name, in.RateLimit)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"token": t, "plain": plain}, "创建成功（明文仅此一次，请妥善保存）", c)
}

// RevokeSkillToken 吊销令牌
// @Tags Llmops
// @Summary 吊销调用令牌
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body idReq true "令牌ID"
// @Success 200 {object} response.Response{msg=string} "已吊销"
// @Router /llmops/skill/token/revoke [post]
func (a *LlmopsApi) RevokeSkillToken(c *gin.Context) {
	var req idReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	if err := service.LlmopsService.RevokeSkillToken(req.ID); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("已吊销", c)
}

// SkillCall 开放调用入口
// @Tags Llmops
// @Summary 技能开放调用（令牌+限流+沙箱+审计）
// @Accept application/json
// @Param data body service.SkillCallIn true "调用请求"
// @Success 200 {object} response.Response{data=string} "调用成功"
// @Router /llmops/skill/call [post]
func (a *LlmopsApi) SkillCall(c *gin.Context) {
	var in service.SkillCallIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	result, err := service.LlmopsService.SkillCallWithAuth(in.Token, in.Tool, in.Args)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(result, "调用成功", c)
}

// GetSkillCallLogs 审计日志
// @Tags Llmops
// @Summary 技能调用审计日志（令牌过滤，倒序分页）
// @Security ApiKeyAuth
// @Param tokenId query int false "令牌ID"
// @Param page query int false "页码"
// @Param pageSize query int false "每页条数"
// @Success 200 {object} response.Response{data=map[string]any} "获取成功"
// @Router /llmops/skill/callLogs [get]
func (a *LlmopsApi) GetSkillCallLogs(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	tokenId, _ := strconv.ParseUint(c.Query("tokenId"), 10, 64)
	list, total, err := service.LlmopsService.GetSkillCallLogs(page, pageSize, uint(tokenId))
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"list": list, "total": total}, "获取成功", c)
}
