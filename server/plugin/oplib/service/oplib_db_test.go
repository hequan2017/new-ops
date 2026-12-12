// Package service oplib：算子/执行引擎/管道编排 DB 路径单测（data.OpenMemory 内存库注入：
// 算子白名单与重名/列表过滤/更新排除自身/执行留痕成败均落库/结果缓存命中/留痕分页/管道保存与执行）
package service

import (
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/oplib/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/data"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// newOplibService 内存库 + 注入构造的 oplib 服务（同时返回库句柄供断言与造数）
func newOplibService(t *testing.T) (*OplibService, *gorm.DB) {
	t.Helper()
	db, err := data.OpenMemory(&model.OplibOperator{}, &model.OplibRunLog{}, &model.OplibPipeline{})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	return NewOplibService(db), db
}

// mkBuiltin 新建一个无 schema 的内置算子并返回落库后的行
func mkBuiltin(t *testing.T, s *OplibService, name string) *model.OplibOperator {
	t.Helper()
	op, err := s.SaveOperator(&model.OplibOperator{Name: name, Category: "数据处理", ImplType: "builtin"})
	if err != nil {
		t.Fatalf("SaveOperator %s: %v", name, err)
	}
	return op
}

// runLogNamed 按留痕名取最新一条执行留痕
func runLogNamed(t *testing.T, s *OplibService, name string) *model.OplibRunLog {
	t.Helper()
	logs, _, err := s.GetRunLogs(0, 1, 100)
	if err != nil {
		t.Fatalf("GetRunLogs: %v", err)
	}
	for i := range logs { // id 倒序：首条命中即最新
		if logs[i].Name == name {
			return &logs[i]
		}
	}
	t.Fatalf("未找到留痕 %q（共 %d 条）", name, len(logs))
	return nil
}

// TestOperatorServiceDB 算子管理主流程（内存库）
func TestOperatorServiceDB(t *testing.T) {
	s, _ := newOplibService(t)

	// 入参：空/分类非法/实现类型非法/坏 schema/脚本解释器非法
	if _, err := s.SaveOperator(nil); errx.CodeOf(err) != ErrCodeOpCatBad {
		t.Fatalf("空算子应 2301，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveOperator(&model.OplibOperator{Name: "x", Category: "坏分类", ImplType: "builtin"}); errx.CodeOf(err) != ErrCodeOpCatBad {
		t.Fatalf("分类非法应 2301，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveOperator(&model.OplibOperator{Name: "x", Category: "数据处理", ImplType: "weird"}); errx.CodeOf(err) != ErrCodeOpCatBad {
		t.Fatalf("实现类型非法应 2301，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveOperator(&model.OplibOperator{
		Name: "x", Category: "数据处理", ImplType: "builtin", InputSchema: "[1]",
	}); errx.CodeOf(err) != ErrCodeOpSchema {
		t.Fatalf("坏 schema 应 2303，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveOperator(&model.OplibOperator{
		Name: "x", Category: "数据处理", ImplType: "script", ScriptLang: "sh", ScriptCode: "x",
	}); errx.CodeOf(err) != ErrCodeScriptLang {
		t.Fatalf("脚本解释器非法应 2311，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	clean := mkBuiltin(t, s, "text_clean")
	if clean.ID == 0 || clean.Version != "v1" {
		t.Fatalf("新建算子应落库且版本缺省 v1: %+v", clean)
	}
	if _, err := s.SaveOperator(&model.OplibOperator{Name: "text_clean", Category: "数据处理", ImplType: "builtin"}); errx.CodeOf(err) != ErrCodeOpNameDup {
		t.Fatalf("重名应 2304，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	count := mkBuiltin(t, s, "count_stats")
	if _, err := s.SaveOperator(&model.OplibOperator{Name: "case_normalize", Category: "后处理", ImplType: "builtin"}); err != nil {
		t.Fatalf("SaveOperator case_normalize: %v", err)
	}

	// 列表过滤：非法过滤值报错；分类/实现类型精确；同分类按 id 升序
	if _, err := s.GetOperators("不存在", ""); errx.CodeOf(err) != ErrCodeOpCatBad {
		t.Fatalf("非法分类过滤应 2301，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.GetOperators("", "weird"); errx.CodeOf(err) != ErrCodeOpImplBad {
		t.Fatalf("非法实现类型过滤应 2302，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if list, err := s.GetOperators("", ""); err != nil || len(list) != 3 {
		t.Fatalf("全量应 3 个: err=%v len=%d", err, len(list))
	}
	list, err := s.GetOperators("数据处理", "builtin")
	if err != nil || len(list) != 2 || list[0].ID != clean.ID || list[1].ID != count.ID {
		t.Fatalf("数据处理分类应按 id 升序 2 个: err=%v list=%+v", err, list)
	}

	// 更新：保留自身名称放行、回写生效；改成他人名称 2304
	upd := &model.OplibOperator{Name: "text_clean", Category: "数据处理", ImplType: "builtin", Desc: "d2"}
	upd.ID = clean.ID
	if _, err := s.SaveOperator(upd); err != nil {
		t.Fatalf("更新保留自身名称应放行: %v", err)
	}
	if list, err = s.GetOperators("数据处理", ""); err != nil || len(list) != 2 || list[0].Desc != "d2" {
		t.Fatalf("更新应回写: err=%v list=%+v", err, list)
	}
	rename := &model.OplibOperator{Name: "count_stats", Category: "数据处理", ImplType: "builtin"}
	rename.ID = clean.ID
	if _, err := s.SaveOperator(rename); errx.CodeOf(err) != ErrCodeOpNameDup {
		t.Fatalf("更新撞他人名称应 2304，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 删除：软删除；不存在 2300
	if err := s.DeleteOperator(clean.ID); err != nil {
		t.Fatalf("DeleteOperator: %v", err)
	}
	if list, err = s.GetOperators("数据处理", ""); err != nil || len(list) != 1 {
		t.Fatalf("删除后数据处理应余 1 个: err=%v len=%d", err, len(list))
	}
	if err := s.DeleteOperator(clean.ID); errx.CodeOf(err) != ErrCodeOpNotFound {
		t.Fatalf("重复删除应 2300，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}

// TestExecuteOperatorServiceDB 执行引擎（内存库）：失败不留痕的三类前置拒绝、成败均留痕、结果缓存命中、留痕分页
func TestExecuteOperatorServiceDB(t *testing.T) {
	s, _ := newOplibService(t)

	if _, err := s.ExecuteOperator(9999, `{}`); errx.CodeOf(err) != ErrCodeOpNotFound {
		t.Fatalf("算子不存在应 2300，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	clean := mkBuiltin(t, s, "text_clean")
	if _, err := s.ExecuteOperator(clean.ID, "bad-json"); errx.CodeOf(err) != ErrCodeOpArgs {
		t.Fatalf("坏参数 JSON 应 2308，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveOperator(&model.OplibOperator{
		Name: "case_normalize", Category: "后处理", ImplType: "builtin",
		InputSchema: `{"mode":{"type":"string","enum":["lower","upper","title"]}}`,
	}); err != nil {
		t.Fatalf("SaveOperator case_normalize: %v", err)
	}
	norm, _ := s.repo.FindOperatorByName(s.dbh(), "case_normalize")
	if _, err := s.ExecuteOperator(norm.ID, `{"mode":"weird"}`); errx.CodeOf(err) != ErrCodeOpArgs {
		t.Fatalf("枚举外应 2308，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 内置执行成功：留痕成功且结果为缓存包装；同参数再执行命中缓存
	args := `{"text":"  留痕  测试  "}`
	log1, err := s.ExecuteOperator(clean.ID, args)
	if err != nil || log1 == nil || !log1.Ok || log1.Name != "text_clean" || log1.OperatorId != clean.ID ||
		!strings.Contains(log1.ResultJSON, `"result":"留痕 测试"`) || !strings.Contains(log1.ResultJSON, `"fromCache":false`) ||
		log1.ErrMsg != "" {
		t.Fatalf("内置执行留痕不符: err=%v log=%+v", err, log1)
	}
	log2, err := s.ExecuteOperator(clean.ID, args)
	if err != nil || log2 == nil || !strings.Contains(log2.ResultJSON, `"fromCache":true`) {
		t.Fatalf("同参数再执行应命中缓存: err=%v log=%+v", err, log2)
	}

	// 未知实现类型：返回留痕与 2309，留痕标记失败（成败均落库）
	ghost := mkBuiltin(t, s, "ghost")
	if err := s.dbh().Model(&model.OplibOperator{}).Where("id = ?", ghost.ID).Update("impl_type", "other").Error; err != nil {
		t.Fatalf("造数改实现类型: %v", err)
	}
	log3, err := s.ExecuteOperator(ghost.ID, `{}`)
	if errx.CodeOf(err) != ErrCodeOpExec || log3 == nil || log3.Ok || log3.ErrMsg != "未知实现类型: other" {
		t.Fatalf("未知实现类型应 2309 且留痕失败: code=%d log=%+v", errx.CodeOf(err), log3)
	}
	// 内置算子自身失败：携带入参分段码，留痕记录错误摘要（无 "[码]" 前缀，码在 code 字段）
	regex := mkBuiltin(t, s, "regex_extract")
	log4, err := s.ExecuteOperator(regex.ID, `{"text":"x"}`)
	if errx.CodeOf(err) != ErrCodeOpRegex || log4 == nil || log4.Ok || log4.ErrMsg != "pattern 不能为空" {
		t.Fatalf("内置算子失败应 2306 且留痕错误摘要: code=%d log=%+v", errx.CodeOf(err), log4)
	}

	// 留痕分页：全量 4 条、按算子过滤 2 条、id 倒序分页、缺省归一
	if _, total, err := s.GetRunLogs(0, 1, 100); err != nil || total != 4 {
		t.Fatalf("留痕应 4 条: err=%v total=%d", err, total)
	}
	if mine, total, err := s.GetRunLogs(clean.ID, 1, 100); err != nil || total != 2 || len(mine) != 2 {
		t.Fatalf("按算子过滤应 2 条: err=%v total=%d len=%d", err, total, len(mine))
	}
	page, total, err := s.GetRunLogs(0, 1, 2)
	if err != nil || total != 4 || len(page) != 2 || page[0].Name != "regex_extract" {
		t.Fatalf("分页应最新在前: err=%v total=%d page=%+v", err, total, page)
	}
	if all, _, err := s.GetRunLogs(0, 0, 0); err != nil || len(all) != 4 {
		t.Fatalf("缺省分页应回第一页 20 条内全部: err=%v len=%d", err, len(all))
	}
}

// TestPipelineServiceDB 管道编排（内存库）：定义即校验/重名/更新排除自身/执行留痕成败均记/删除
func TestPipelineServiceDB(t *testing.T) {
	s, _ := newOplibService(t)
	const def = `{"nodes":[{"id":"a","operator":"text_clean","args":{"text":"{input}"}},{"id":"b","operator":"count_stats"}],"edges":[["a","b"]]}`

	if _, err := s.SavePipeline(nil); errx.CodeOf(err) != ErrCodePipe {
		t.Fatalf("空管道应 2310，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SavePipeline(&model.OplibPipeline{Name: ""}); errx.CodeOf(err) != ErrCodePipe {
		t.Fatalf("空名应 2310，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SavePipeline(&model.OplibPipeline{Name: "p0", DefJSON: `{"nodes":[]}`}); errx.CodeOf(err) != ErrCodePipe {
		t.Fatalf("空节点定义应 2310，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	p1, err := s.SavePipeline(&model.OplibPipeline{Name: "p1", DefJSON: def})
	if err != nil || p1.ID == 0 || p1.Status != "draft" {
		t.Fatalf("新建管道应落库且状态缺省 draft: err=%v p=%+v", err, p1)
	}
	if _, err := s.SavePipeline(&model.OplibPipeline{Name: "p1", DefJSON: def}); errx.CodeOf(err) != ErrCodePipe {
		t.Fatalf("重名应 2310，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	p2, err := s.SavePipeline(&model.OplibPipeline{
		Name: "p2", DefJSON: `{"nodes":[{"id":"a","operator":"ghost"}]}`, // 定义合法，算子存在性在执行时才校验
	})
	if err != nil {
		t.Fatalf("SavePipeline p2: %v", err)
	}

	// 更新：保留自身名称放行并回写；改成他人名称 2310；不存在 2310
	upd := &model.OplibPipeline{Name: "p1", DefJSON: def, Status: "ready"}
	upd.ID = p1.ID
	if _, err := s.SavePipeline(upd); err != nil {
		t.Fatalf("更新保留自身名称应放行: %v", err)
	}
	if list, err := s.GetPipelines(); err != nil || len(list) != 2 || list[0].Status != "ready" {
		t.Fatalf("更新应回写状态: err=%v list=%+v", err, list)
	}
	rename := &model.OplibPipeline{Name: "p2", DefJSON: def}
	rename.ID = p1.ID
	if _, err := s.SavePipeline(rename); errx.CodeOf(err) != ErrCodePipe {
		t.Fatalf("更新撞他人名称应 2310，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	missing := &model.OplibPipeline{Name: "p9", DefJSON: def}
	missing.ID = p1.ID + 1000
	if _, err := s.SavePipeline(missing); errx.CodeOf(err) != ErrCodePipe {
		t.Fatalf("更新不存在管道应 2310，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	if _, err := s.RunPipeline(9999, "x"); errx.CodeOf(err) != ErrCodePipe {
		t.Fatalf("执行不存在管道应 2310，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	mkBuiltin(t, s, "text_clean")
	mkBuiltin(t, s, "count_stats")

	// 执行成功：拓扑序两步、首节点清洗输出透传给次节点；整体留痕成功
	res, err := s.RunPipeline(p1.ID, "  你好  世界  ")
	if err != nil || res.Status != "done" || len(res.Steps) != 2 || res.Steps[0].Out != "你好 世界" ||
		!strings.Contains(res.Steps[1].In, `"text":"你好 世界"`) {
		t.Fatalf("管道执行不符: err=%v res=%+v", err, res)
	}
	if rec := runLogNamed(t, s, "pipeline:p1"); !rec.Ok || rec.OperatorId != 0 || !strings.Contains(rec.ResultJSON, `"status":"done"`) {
		t.Fatalf("管道执行留痕应成功: %+v", rec)
	}
	// 节点算子不存在：执行失败并留痕失败摘要
	res2, err := s.RunPipeline(p2.ID, "x")
	if errx.CodeOf(err) != ErrCodePipe || res2 == nil || res2.Status != "failed" {
		t.Fatalf("算子不存在应 2310 且 failed: code=%d res=%+v", errx.CodeOf(err), res2)
	}
	if rec := runLogNamed(t, s, "pipeline:p2"); rec.Ok || !strings.Contains(rec.ErrMsg, "不存在") {
		t.Fatalf("管道失败留痕不符: %+v", rec)
	}

	if err := s.DeletePipeline(9999); errx.CodeOf(err) != ErrCodePipe {
		t.Fatalf("删除不存在管道应 2310，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if err := s.DeletePipeline(p2.ID); err != nil {
		t.Fatalf("DeletePipeline: %v", err)
	}
	if list, err := s.GetPipelines(); err != nil || len(list) != 1 || list[0].ID != p1.ID {
		t.Fatalf("删除后应余 p1: err=%v list=%+v", err, list)
	}
}
