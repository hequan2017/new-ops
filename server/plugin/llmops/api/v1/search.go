// Package v1 llmops API：向量/全文/问答/图谱/摘要检索接口
package v1

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/hequan2017/new-ops/server/model/common/response"
	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/llmops/service"
)

// IndexVectorDoc 向量索引
// @Tags Llmops
// @Summary 文档向量索引（切块→embed 模型/哈希 fallback→落库）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.VectorIndexIn true "索引请求"
// @Success 200 {object} response.Response{data=service.IndexResult} "索引完成"
// @Router /llmops/kb/vector/index [post]
func (a *LlmopsApi) IndexVectorDoc(c *gin.Context) {
	var in service.VectorIndexIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	result, err := service.LlmopsService.IndexDocToVector(in.KbId, in.DocId)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(result, "索引完成", c)
}

// SearchVector 向量检索
// @Tags Llmops
// @Summary 向量语义检索（同 Source 余弦 top-k）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.VectorSearchIn true "检索请求"
// @Success 200 {object} response.Response{data=map[string]any} "检索完成"
// @Router /llmops/kb/vector/search [post]
func (a *LlmopsApi) SearchVector(c *gin.Context) {
	var in service.VectorSearchIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	hits, source, err := service.LlmopsService.SearchVector(in.KbId, in.Query, in.TopK)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"hits": hits, "source": source}, "检索完成", c)
}

// IndexFulltextDoc 全文索引
// @Tags Llmops
// @Summary 文档全文索引（切块→bigram 词元落库）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.VectorIndexIn true "索引请求"
// @Success 200 {object} response.Response{data=service.IndexResult} "索引完成"
// @Router /llmops/kb/fulltext/index [post]
func (a *LlmopsApi) IndexFulltextDoc(c *gin.Context) {
	var in service.VectorIndexIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	result, err := service.LlmopsService.IndexDocToFulltext(in.KbId, in.DocId)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(result, "索引完成", c)
}

// SearchFulltext 全文检索
// @Tags Llmops
// @Summary 全文检索（bigram + 简化 BM25 top-k）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.VectorSearchIn true "检索请求"
// @Success 200 {object} response.Response{data=map[string]any} "检索完成"
// @Router /llmops/kb/fulltext/search [post]
func (a *LlmopsApi) SearchFulltext(c *gin.Context) {
	var in service.VectorSearchIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	hits, err := service.LlmopsService.SearchFulltext(in.KbId, in.Query, in.TopK)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"hits": hits}, "检索完成", c)
}

// SearchQa 问答检索
// @Tags Llmops
// @Summary 问答对检索（精确归一命中优先→编辑相似度阈值）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.QaSearchIn true "检索请求"
// @Success 200 {object} response.Response{data=map[string]any} "检索完成"
// @Router /llmops/kb/qa/search [post]
func (a *LlmopsApi) SearchQa(c *gin.Context) {
	var in service.QaSearchIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	hits, err := service.LlmopsService.SearchQa(in.KbId, in.Query, in.TopK, in.MinScore)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"hits": hits}, "检索完成", c)
}

// SaveGraphNode 保存图谱节点
// @Tags Llmops
// @Summary 新建/更新图谱节点（库内同名去重）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body model.LlmopsGraphNode true "节点"
// @Success 200 {object} response.Response{msg=string} "保存成功"
// @Router /llmops/kb/graph/node [post]
func (a *LlmopsApi) SaveGraphNode(c *gin.Context) {
	var n model.LlmopsGraphNode
	if err := c.ShouldBindJSON(&n); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	if err := service.LlmopsService.SaveGraphNode(&n); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(n, "保存成功", c)
}

// GetGraphNodes 图谱节点列表
// @Tags Llmops
// @Summary 库内图谱节点列表
// @Security ApiKeyAuth
// @Param kbId query int true "知识库ID"
// @Success 200 {object} response.Response{data=[]model.LlmopsGraphNode} "获取成功"
// @Router /llmops/kb/graph/nodes [get]
func (a *LlmopsApi) GetGraphNodes(c *gin.Context) {
	kbId, err := strconv.ParseUint(c.Query("kbId"), 10, 64)
	if err != nil || kbId == 0 {
		response.FailWithMessage("kbId 不能为空", c)
		return
	}
	list, err := service.LlmopsService.GetGraphNodes(uint(kbId))
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(list, "获取成功", c)
}

// DeleteGraphNode 删除图谱节点
// @Tags Llmops
// @Summary 删除节点（级联删关联边）
// @Security ApiKeyAuth
// @Param id query int true "节点ID"
// @Success 200 {object} response.Response{msg=string} "删除成功"
// @Router /llmops/kb/graph/node [delete]
func (a *LlmopsApi) DeleteGraphNode(c *gin.Context) {
	id, err := strconv.ParseUint(c.Query("id"), 10, 64)
	if err != nil || id == 0 {
		response.FailWithMessage("id 不能为空", c)
		return
	}
	if err := service.LlmopsService.DeleteGraphNode(uint(id)); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("删除成功", c)
}

// SaveGraphEdge 保存图谱边
// @Tags Llmops
// @Summary 新建图谱边（起终点同库校验）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body model.LlmopsGraphEdge true "边"
// @Success 200 {object} response.Response{msg=string} "保存成功"
// @Router /llmops/kb/graph/edge [post]
func (a *LlmopsApi) SaveGraphEdge(c *gin.Context) {
	var e model.LlmopsGraphEdge
	if err := c.ShouldBindJSON(&e); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	if err := service.LlmopsService.SaveGraphEdge(&e); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(e, "保存成功", c)
}

// GetGraphEdges 图谱边列表
// @Tags Llmops
// @Summary 库内图谱边列表
// @Security ApiKeyAuth
// @Param kbId query int true "知识库ID"
// @Success 200 {object} response.Response{data=[]model.LlmopsGraphEdge} "获取成功"
// @Router /llmops/kb/graph/edges [get]
func (a *LlmopsApi) GetGraphEdges(c *gin.Context) {
	kbId, err := strconv.ParseUint(c.Query("kbId"), 10, 64)
	if err != nil || kbId == 0 {
		response.FailWithMessage("kbId 不能为空", c)
		return
	}
	list, err := service.LlmopsService.GetGraphEdges(uint(kbId))
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(list, "获取成功", c)
}

// DeleteGraphEdge 删除图谱边
// @Tags Llmops
// @Summary 删除图谱边
// @Security ApiKeyAuth
// @Param id query int true "边ID"
// @Success 200 {object} response.Response{msg=string} "删除成功"
// @Router /llmops/kb/graph/edge [delete]
func (a *LlmopsApi) DeleteGraphEdge(c *gin.Context) {
	id, err := strconv.ParseUint(c.Query("id"), 10, 64)
	if err != nil || id == 0 {
		response.FailWithMessage("id 不能为空", c)
		return
	}
	if err := service.LlmopsService.DeleteGraphEdge(uint(id)); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("删除成功", c)
}

// GraphMultiHopQuery 多跳推理
// @Tags Llmops
// @Summary 图谱多跳推理（BFS 路径枚举，hops 1-5，路径上限 100）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.GraphQueryIn true "推理请求"
// @Success 200 {object} response.Response{data=map[string]any} "推理完成"
// @Router /llmops/kb/graph/query [post]
func (a *LlmopsApi) GraphMultiHopQuery(c *gin.Context) {
	var in service.GraphQueryIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	paths, err := service.LlmopsService.GraphMultiHopQuery(in.KbId, in.StartNodeId, in.MaxHops, in.Relation)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"paths": paths}, "推理完成", c)
}

// GenerateDocSummary 生成文档摘要
// @Tags Llmops
// @Summary 创建摘要生成任务（异步，chat 模型；同文档覆盖旧任务）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.SummaryGenIn true "生成请求"
// @Success 200 {object} response.Response{data=model.LlmopsDocSummary} "任务已创建"
// @Router /llmops/kb/summary/generate [post]
func (a *LlmopsApi) GenerateDocSummary(c *gin.Context) {
	var in service.SummaryGenIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	task, err := service.LlmopsService.CreateSummaryTask(in.KbId, in.DocId, in.ModelId)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(task, "任务已创建", c)
}

// GetDocSummary 查询文档摘要
// @Tags Llmops
// @Summary 查询摘要任务状态与结果
// @Security ApiKeyAuth
// @Param kbId query int true "知识库ID"
// @Param docId query int true "文档ID"
// @Success 200 {object} response.Response{data=model.LlmopsDocSummary} "获取成功"
// @Router /llmops/kb/summary [get]
func (a *LlmopsApi) GetDocSummary(c *gin.Context) {
	kbId, err1 := strconv.ParseUint(c.Query("kbId"), 10, 64)
	docId, err2 := strconv.ParseUint(c.Query("docId"), 10, 64)
	if err1 != nil || err2 != nil || kbId == 0 || docId == 0 {
		response.FailWithMessage("kbId/docId 不能为空", c)
		return
	}
	task, err := service.LlmopsService.GetDocSummary(uint(kbId), uint(docId))
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(task, "获取成功", c)
}

// SearchSummaries 摘要检索
// @Tags Llmops
// @Summary 摘要检索（bigram+BM25，仅已完成摘要）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.VectorSearchIn true "检索请求"
// @Success 200 {object} response.Response{data=map[string]any} "检索完成"
// @Router /llmops/kb/summary/search [post]
func (a *LlmopsApi) SearchSummaries(c *gin.Context) {
	var in service.VectorSearchIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	hits, err := service.LlmopsService.SearchSummaries(in.KbId, in.Query, in.TopK)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"hits": hits}, "检索完成", c)
}

// UnifiedSearch 统一检索入口
// @Tags Llmops
// @Summary 统一检索（多库 hybrid/单路由模式，成败均留痕）
// @Security ApiKeyAuth
// @Accept application/json
// @Param data body service.UnifiedSearchIn true "检索请求"
// @Success 200 {object} response.Response{data=map[string]any} "检索完成"
// @Router /llmops/knowledge/search [post]
func (a *LlmopsApi) UnifiedSearch(c *gin.Context) {
	var in service.UnifiedSearchIn
	if err := c.ShouldBindJSON(&in); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	hits, report, err := service.LlmopsService.UnifiedSearch(&in)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"hits": hits, "report": report}, "检索完成", c)
}

// GetSearchLogs 检索日志
// @Tags Llmops
// @Summary 统一检索调用日志（倒序分页）
// @Security ApiKeyAuth
// @Param page query int false "页码"
// @Param pageSize query int false "每页条数"
// @Success 200 {object} response.Response{data=map[string]any} "获取成功"
// @Router /llmops/knowledge/searchLogs [get]
func (a *LlmopsApi) GetSearchLogs(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	list, total, err := service.LlmopsService.GetSearchLogs(page, pageSize)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"list": list, "total": total}, "获取成功", c)
}

// DetectDocDuplicate 文档重复检测
// @Tags Llmops
// @Summary 知识库文档重复检测（simhash 海明距离 ≤3 判疑似重复）
// @Security ApiKeyAuth
// @Param kbId query int true "知识库ID"
// @Param docId query int true "文档ID"
// @Success 200 {object} response.Response{data=[]service.DupHit} "检测完成"
// @Router /llmops/kb/duplicate [get]
func (a *LlmopsApi) DetectDocDuplicate(c *gin.Context) {
	kbId, err1 := strconv.ParseUint(c.Query("kbId"), 10, 64)
	docId, err2 := strconv.ParseUint(c.Query("docId"), 10, 64)
	if err1 != nil || err2 != nil || kbId == 0 || docId == 0 {
		response.FailWithMessage("kbId/docId 不能为空", c)
		return
	}
	hits, err := service.LlmopsService.DetectDocDuplicate(uint(kbId), uint(docId))
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(hits, "检测完成", c)
}
