// Package v1 llmops API：文档/网页/问答对/音视频/半结构化采集导入接口
package v1

import (
	"io"

	"github.com/gin-gonic/gin"

	"github.com/hequan2017/new-ops/server/model/common/response"
	"github.com/hequan2017/new-ops/server/plugin/llmops/service"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// ImportQaMaxBytes 问答对文件上传上限（10MB）
const ImportQaMaxBytes int64 = 10 << 20

// webImportReq 网页采集请求
type webImportReq struct {
	URL  string `json:"url" binding:"required"`
	Name string `json:"name"`
	Tags string `json:"tags"`
}

// transcribeReq 媒体转写请求
type transcribeReq struct {
	AssetId uint `json:"assetId" binding:"required"`
}

// ImportDoc 文档采集上传
// @Tags Llmops
// @Summary 文档采集（文本类直读正文 parsed，二进制仅编目 draft）
// @Security ApiKeyAuth
// @Accept multipart/form-data
// @Produce application/json
// @Param file formData file true "文档文件"
// @Param name formData string false "资产名（默认取文件名）"
// @Param tags formData string false "标签(逗号分隔)"
// @Success 200 {object} response.Response{data=model.LlmopsDataAsset} "采集成功"
// @Router /llmops/asset/importDoc [post]
func (a *LlmopsApi) ImportDoc(c *gin.Context) {
	fh, err := c.FormFile("file")
	if err != nil {
		response.FailWithMessage("缺少 file 文件字段", c)
		return
	}
	asset, err := service.LlmopsService.ImportDoc(fh, c.PostForm("name"), c.PostForm("tags"))
	if err != nil {
		errx.Respond(c, err, "操作失败")
		return
	}
	response.OkWithDetailed(asset, "采集成功", c)
}

// ImportWeb 网页采集
// @Tags Llmops
// @Summary 网页采集（URL 拉取→HTML 正文抽取→落库 parsed）
// @Security ApiKeyAuth
// @Accept application/json
// @Produce application/json
// @Param data body webImportReq true "采集请求"
// @Success 200 {object} response.Response{data=model.LlmopsDataAsset} "采集成功"
// @Router /llmops/asset/importWeb [post]
func (a *LlmopsApi) ImportWeb(c *gin.Context) {
	var req webImportReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	asset, err := service.LlmopsService.ImportWebPage(req.URL, req.Name, req.Tags)
	if err != nil {
		errx.Respond(c, err, "操作失败")
		return
	}
	response.OkWithDetailed(asset, "采集成功", c)
}

// ImportQa 问答对采集
// @Tags Llmops
// @Summary 问答对采集（JSON/CSV 自动探测，同题去重）
// @Security ApiKeyAuth
// @Accept multipart/form-data
// @Produce application/json
// @Param file formData file true "问答对文件(.json 数组或 .csv 表头 question/answer)"
// @Param name formData string false "资产名"
// @Param tags formData string false "标签(逗号分隔)"
// @Success 200 {object} response.Response{data=map[string]any} "采集成功"
// @Router /llmops/asset/importQa [post]
func (a *LlmopsApi) ImportQa(c *gin.Context) {
	fh, err := c.FormFile("file")
	if err != nil {
		response.FailWithMessage("缺少 file 文件字段", c)
		return
	}
	if fh.Size > ImportQaMaxBytes {
		response.FailWithMessage("文件超过 10MB 上限", c)
		return
	}
	f, err := fh.Open()
	if err != nil {
		response.FailWithMessage("读取上传文件失败", c)
		return
	}
	defer f.Close()
	content, err := io.ReadAll(io.LimitReader(f, ImportQaMaxBytes+1))
	if err != nil {
		response.FailWithMessage("读取上传文件失败", c)
		return
	}
	asset, imported, skipped, dup, err := service.LlmopsService.ImportQaPairs(c.PostForm("name"), content, c.PostForm("tags"))
	if err != nil {
		errx.Respond(c, err, "操作失败")
		return
	}
	response.OkWithDetailed(gin.H{"asset": asset, "imported": imported, "skipped": skipped, "dup": dup}, "采集成功", c)
}

// ImportMedia 媒体编目
// @Tags Llmops
// @Summary 音视频/图片元数据编目（转写待 ASR 适配器）
// @Security ApiKeyAuth
// @Accept multipart/form-data
// @Produce application/json
// @Param file formData file true "媒体文件"
// @Param name formData string false "资产名"
// @Param tags formData string false "标签(逗号分隔)"
// @Success 200 {object} response.Response{data=model.LlmopsDataAsset} "编目成功"
// @Router /llmops/asset/importMedia [post]
func (a *LlmopsApi) ImportMedia(c *gin.Context) {
	fh, err := c.FormFile("file")
	if err != nil {
		response.FailWithMessage("缺少 file 文件字段", c)
		return
	}
	asset, err := service.LlmopsService.ImportMedia(fh, c.PostForm("name"), c.PostForm("tags"))
	if err != nil {
		errx.Respond(c, err, "操作失败")
		return
	}
	response.OkWithDetailed(asset, "编目成功", c)
}

// TranscribeMedia 媒体转写
// @Tags Llmops
// @Summary 音频/视频 ASR 转写（适配器未配置则明确报错）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body transcribeReq true "转写请求"
// @Success 200 {object} response.Response{data=model.LlmopsDataAsset} "转写成功"
// @Router /llmops/asset/transcribe [post]
func (a *LlmopsApi) TranscribeMedia(c *gin.Context) {
	var req transcribeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	asset, err := service.LlmopsService.TranscribeMedia(req.AssetId)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(asset, "转写成功", c)
}

// ImportSemi 半结构化数据编目
// @Tags Llmops
// @Summary 半结构化编目（JSON/YAML/XML 自动探测，顶层字段抽取入 metaJSON）
// @Security ApiKeyAuth
// @Accept multipart/form-data
// @Produce application/json
// @Param file formData file true "半结构化文件(.json/.yaml/.xml)"
// @Param name formData string false "资产名"
// @Param tags formData string false "标签(逗号分隔)"
// @Success 200 {object} response.Response{data=model.LlmopsDataAsset} "编目成功"
// @Router /llmops/asset/importSemi [post]
func (a *LlmopsApi) ImportSemi(c *gin.Context) {
	fh, err := c.FormFile("file")
	if err != nil {
		response.FailWithMessage("缺少 file 文件字段", c)
		return
	}
	if fh.Size > 10<<20 {
		response.FailWithMessage("文件超过 10MB 上限", c)
		return
	}
	f, err := fh.Open()
	if err != nil {
		response.FailWithMessage("读取上传文件失败", c)
		return
	}
	defer f.Close()
	content, err := io.ReadAll(io.LimitReader(f, 10<<20+1))
	if err != nil {
		response.FailWithMessage("读取上传文件失败", c)
		return
	}
	asset, err := service.LlmopsService.ImportSemiStruct(c.PostForm("name"), content, c.PostForm("tags"))
	if err != nil {
		errx.Respond(c, err, "操作失败")
		return
	}
	response.OkWithDetailed(asset, "编目成功", c)
}
