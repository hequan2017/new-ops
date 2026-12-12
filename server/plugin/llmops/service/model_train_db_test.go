// Package service llmops：模型注册 / 提示词模板 / 技能与令牌 / 模型部署 / 训练任务 / 产物 DB 路径单测（内存库注入：
// 校验码、默认值回填、重名拦截、版本归档与事务回滚、状态机流转与守卫、RLHF 前置链路校验、数据集联动、分页；
// 各读写路径存储故障统一 2279）。带密钥的模型新建/更新依赖凭据主密钥环境变量，容器创建与真实训练后端为外部依赖，均不在此覆盖。
package service

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestModelRegistryDB 模型注册：校验码、重名、更新与默认调度互斥、调用日志过滤分页、删除存在性、存储故障
func TestModelRegistryDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsModel{}, &model.LlmopsModelCallLog{})
	s := &LlmopsServiceStruct{serviceBase: base}
	const apiURL = "https://api.example.com/v1"

	// 名称必填 → 2227；地址须为 http(s) → 2230；能力标签 → 2228
	if _, err := s.SaveModel(&ModelIn{Name: " "}); errx.CodeOf(err) != ErrCodeModelNotFound {
		t.Fatalf("空名称应 %d: %v", ErrCodeModelNotFound, err)
	}
	if _, err := s.SaveModel(&ModelIn{Name: "m", BaseUrl: "ftp://api.example.com/v1", Capability: "chat"}); errx.CodeOf(err) != ErrCodeModelURLBad {
		t.Fatalf("非 http(s) 地址应 %d: %v", ErrCodeModelURLBad, err)
	}
	if _, err := s.SaveModel(&ModelIn{Name: "m", BaseUrl: apiURL, Capability: "nope"}); errx.CodeOf(err) != ErrCodeModelCapBad {
		t.Fatalf("能力标签非法应 %d: %v", ErrCodeModelCapBad, err)
	}
	if _, err := s.SaveModel(&ModelIn{Name: "m", BaseUrl: apiURL, Capability: "chat", DefaultFor: "embed"}); errx.CodeOf(err) != ErrCodeModelCapBad {
		t.Fatalf("默认调度能力不在标签内应 %d: %v", ErrCodeModelCapBad, err)
	}
	// 新建缺 API Key → 2227（在密钥加密之前拦截）
	if _, err := s.SaveModel(&ModelIn{Name: "m", BaseUrl: apiURL, Capability: "chat"}); errx.CodeOf(err) != ErrCodeModelNotFound || !strings.Contains(err.Error(), "API Key") {
		t.Fatalf("新建缺密钥应 %d: %v", ErrCodeModelNotFound, err)
	}

	// 造两台已注册模型（绕开密钥加密）：A 为 chat 默认调度
	seed := []*model.LlmopsModel{
		{Name: "模型A", BaseUrl: "https://a.example.com/v1", Protocol: "openai", Capability: "chat", CtxLen: 4096, Status: "enabled", DefaultFor: "chat"},
		{Name: "模型B", BaseUrl: "https://b.example.com/v1", Protocol: "openai", Capability: "chat,embed", Status: "enabled"},
	}
	for _, m := range seed {
		if err := db.Create(m).Error; err != nil {
			t.Fatalf("造模型: %v", err)
		}
	}
	// 重名 → 2229
	if _, err := s.SaveModel(&ModelIn{Name: "模型A", BaseUrl: apiURL, Capability: "chat", ApiKey: "k"}); errx.CodeOf(err) != ErrCodeModelNameDup || !strings.Contains(err.Error(), "模型注册名已存在") {
		t.Fatalf("重名应拦截: %v", err)
	}
	// 更新（不带密钥）：字段落库；默认调度互斥——同能力其它模型清位
	got, err := s.SaveModel(&ModelIn{ID: seed[1].ID, Name: "模型B", BaseUrl: "https://b2.example.com/v1", Capability: "chat,embed",
		CtxLen: 2048, Status: "enabled", DefaultFor: "chat", Notes: "n"})
	if err != nil || got.ID != seed[1].ID || got.DefaultFor != "chat" || got.CtxLen != 2048 {
		t.Fatalf("更新模型: err=%v got=%+v", err, got)
	}
	var rowA, rowB model.LlmopsModel
	if err := db.First(&rowA, seed[0].ID).Error; err != nil || rowA.DefaultFor != "" {
		t.Fatalf("默认调度互斥应清位 A: err=%v row=%+v", err, rowA)
	}
	if err := db.First(&rowB, seed[1].ID).Error; err != nil || rowB.BaseUrl != "https://b2.example.com/v1" || rowB.DefaultFor != "chat" || rowB.Notes != "n" {
		t.Fatalf("更新应落库: err=%v row=%+v", err, rowB)
	}
	if m, err := s.GetModel(seed[1].ID); err != nil || m.ID != seed[1].ID {
		t.Fatalf("查询模型: err=%v m=%+v", err, m)
	}
	if _, err := s.GetModel(999); errx.CodeOf(err) != ErrCodeModelNotFound {
		t.Fatalf("模型不存在应 %d: %v", ErrCodeModelNotFound, err)
	}
	if list, err := s.GetModels(); err != nil || len(list) != 2 {
		t.Fatalf("模型列表: err=%v n=%d", err, len(list))
	}

	// 调用日志：按模型与成功与否过滤；pageSize 归一（超范围回 20）；非法 okFilter 不过滤
	logs := []model.LlmopsModelCallLog{
		{ModelId: seed[0].ID, Ok: true}, {ModelId: seed[0].ID, Ok: true}, {ModelId: seed[0].ID, Error: "timeout"},
		{ModelId: seed[1].ID, Ok: true},
	}
	for i := range logs {
		if err := db.Create(&logs[i]).Error; err != nil {
			t.Fatalf("造调用日志: %v", err)
		}
	}
	if list, total, err := s.GetModelCallLogs(1, 10, seed[0].ID, "true"); err != nil || total != 2 || len(list) != 2 {
		t.Fatalf("按模型与成功过滤: err=%v total=%d n=%d", err, total, len(list))
	}
	if list, total, err := s.GetModelCallLogs(0, 0, 0, ""); err != nil || total != 4 || len(list) != 4 {
		t.Fatalf("全量日志: err=%v total=%d n=%d", err, total, len(list))
	}
	if list, _, err := s.GetModelCallLogs(2, 2, 0, "bogus"); err != nil || len(list) != 2 {
		t.Fatalf("第 2 页应 2 条: err=%v n=%d", err, len(list))
	}

	// 删除；删不存在 / 删除后再查 → 2227
	if err := s.DeleteModel(999); errx.CodeOf(err) != ErrCodeModelNotFound {
		t.Fatalf("删除不存在应 %d: %v", ErrCodeModelNotFound, err)
	}
	if err := s.DeleteModel(seed[0].ID); err != nil {
		t.Fatalf("删除模型: %v", err)
	}
	if _, err := s.GetModel(seed[0].ID); errx.CodeOf(err) != ErrCodeModelNotFound {
		t.Fatalf("删除后应查不到: %v", err)
	}

	// 存储故障 → 2279
	if err := db.Migrator().DropTable(&model.LlmopsModelCallLog{}); err != nil {
		t.Fatalf("删调用日志表: %v", err)
	}
	_, _, err = s.GetModelCallLogs(1, 10, 0, "")
	wantLlmopsCode(t, "调用日志应 2279", err, ErrCodeLlmopsStore)
	if err := db.Migrator().DropTable(&model.LlmopsModel{}); err != nil {
		t.Fatalf("删模型表: %v", err)
	}
	_, err = s.GetModel(1)
	wantLlmopsCode(t, "查询模型应 2279", err, ErrCodeLlmopsStore)
	_, err = s.SaveModel(&ModelIn{Name: "m", BaseUrl: apiURL, Capability: "chat"})
	wantLlmopsCode(t, "新建（重名计数失败）应 2279", err, ErrCodeLlmopsStore)
	_, err = s.GetModels()
	wantLlmopsCode(t, "模型列表应 2279", err, ErrCodeLlmopsStore)
	err = s.DeleteModel(1)
	wantLlmopsCode(t, "删除模型应 2279", err, ErrCodeLlmopsStore)
}

// TestPromptTemplateDB 提示词模板：必填校验、重名、更新升版并归档旧版、级联删除版本、存储故障与事务回滚
func TestPromptTemplateDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsPromptTemplate{}, &model.LlmopsPromptVersion{})
	s := &LlmopsServiceStruct{serviceBase: base}

	if _, err := s.SavePrompt(&model.LlmopsPromptTemplate{Name: "t", Content: " "}); errx.CodeOf(err) != ErrCodePromptNotFound {
		t.Fatalf("内容必填应 %d: %v", ErrCodePromptNotFound, err)
	}
	tpl, err := s.SavePrompt(&model.LlmopsPromptTemplate{Name: "摘要模板", Content: "v1 内容", Desc: "d"})
	if err != nil || tpl.ID == 0 || tpl.Version != 1 {
		t.Fatalf("创建模板: err=%v tpl=%+v", err, tpl)
	}
	var row model.LlmopsPromptTemplate
	if err := db.First(&row, tpl.ID).Error; err != nil || row.Name != "摘要模板" || row.Content != "v1 内容" || row.Version != 1 {
		t.Fatalf("模板落库: err=%v row=%+v", err, row)
	}
	if _, err := s.SavePrompt(&model.LlmopsPromptTemplate{Name: "摘要模板", Content: "另一份"}); errx.CodeOf(err) != ErrCodePromptNameDup || !strings.Contains(err.Error(), "模板名已存在") {
		t.Fatalf("重名应拦截: %v", err)
	}
	// 更新：版本 +1；旧版内容归档到版本表
	updIn := &model.LlmopsPromptTemplate{Name: "摘要模板", Content: "v2 内容", Desc: "d2"}
	updIn.ID = tpl.ID
	upd, err := s.SavePrompt(updIn)
	if err != nil || upd.ID != tpl.ID || upd.Version != 2 || upd.Content != "v2 内容" {
		t.Fatalf("更新模板: err=%v upd=%+v", err, upd)
	}
	if err := db.First(&row, tpl.ID).Error; err != nil || row.Content != "v2 内容" || row.Version != 2 || row.Desc != "d2" {
		t.Fatalf("更新应落库: err=%v row=%+v", err, row)
	}
	vers, err := s.GetPromptVersions(tpl.ID)
	if err != nil || len(vers) != 1 || vers[0].Version != 1 || vers[0].Content != "v1 内容" {
		t.Fatalf("旧版归档: err=%v vers=%+v", err, vers)
	}
	if list, err := s.GetPrompts(); err != nil || len(list) != 1 || list[0].ID != tpl.ID {
		t.Fatalf("模板列表: err=%v n=%d", err, len(list))
	}
	if err := s.DeletePrompt(999); errx.CodeOf(err) != ErrCodePromptNotFound {
		t.Fatalf("删除不存在应 %d: %v", ErrCodePromptNotFound, err)
	}
	// 删除：事务内先清版本再删模板
	other, err := s.SavePrompt(&model.LlmopsPromptTemplate{Name: "另一模板", Content: "c1"})
	if err != nil {
		t.Fatalf("创建另一模板: %v", err)
	}
	otherUpd := &model.LlmopsPromptTemplate{Name: "另一模板", Content: "c2"}
	otherUpd.ID = other.ID
	if _, err := s.SavePrompt(otherUpd); err != nil {
		t.Fatalf("另一模板升版: %v", err)
	}
	if err := s.DeletePrompt(other.ID); err != nil {
		t.Fatalf("删除模板: %v", err)
	}
	if vers, err = s.GetPromptVersions(other.ID); err != nil || len(vers) != 0 {
		t.Fatalf("删除应级联清版本: err=%v vers=%+v", err, vers)
	}

	// 版本表缺失：更新在事务内失败回滚（模板内容不变）；删除失败模板仍在；查询版本 → 2279
	if err := db.Migrator().DropTable(&model.LlmopsPromptVersion{}); err != nil {
		t.Fatalf("删版本表: %v", err)
	}
	verUpd := &model.LlmopsPromptTemplate{Name: "摘要模板", Content: "v3 内容"}
	verUpd.ID = tpl.ID
	if _, err := s.SavePrompt(verUpd); errx.CodeOf(err) != ErrCodeLlmopsStore || !strings.HasPrefix(err.Error(), "保存模板失败") {
		t.Fatalf("更新归档失败应 2279: %v", err)
	}
	if err := db.First(&row, tpl.ID).Error; err != nil || row.Content != "v2 内容" || row.Version != 2 {
		t.Fatalf("事务应回滚: err=%v row=%+v", err, row)
	}
	err = s.DeletePrompt(tpl.ID)
	wantLlmopsCode(t, "删除（清版本失败）应 2279", err, ErrCodeLlmopsStore)
	if err := db.First(&row, tpl.ID).Error; err != nil {
		t.Fatalf("删除失败的模板应仍在: %v", err)
	}
	_, err = s.GetPromptVersions(tpl.ID)
	wantLlmopsCode(t, "查询版本应 2279", err, ErrCodeLlmopsStore)

	// 模板表缺失 → 2279（删除为既有粗分支：读不到即报模板不存在 2294）
	if err := db.Migrator().DropTable(&model.LlmopsPromptTemplate{}); err != nil {
		t.Fatalf("删模板表: %v", err)
	}
	_, err = s.GetPrompts()
	wantLlmopsCode(t, "模板列表应 2279", err, ErrCodeLlmopsStore)
	_, err = s.SavePrompt(&model.LlmopsPromptTemplate{Name: "x", Content: "c"})
	wantLlmopsCode(t, "新建（重名计数失败）应 2279", err, ErrCodeLlmopsStore)
	if err := s.DeletePrompt(tpl.ID); errx.CodeOf(err) != ErrCodePromptNotFound {
		t.Fatalf("查库失败的既有粗分支保持：仍报模板不存在 2294，实际 %v", err)
	}
}

// TestSkillTokenDB 技能与令牌：技能定义校验、重名、类型过滤、令牌哈希落库与限流归一、审计日志分页、吊销、存储故障
func TestSkillTokenDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsSkill{}, &model.LlmopsSkillToken{}, &model.LlmopsSkillCallLog{})
	s := &LlmopsServiceStruct{serviceBase: base}
	const def = `{"kind":"prompt","template":"总结：{{input}}"}`

	if _, err := s.SaveSkill(&model.LlmopsSkill{Name: " ", Type: "builtin", DefJSON: def}); errx.CodeOf(err) != ErrCodeSkillTypeBad {
		t.Fatalf("空名称应 %d: %v", ErrCodeSkillTypeBad, err)
	}
	if _, err := s.SaveSkill(&model.LlmopsSkill{Name: "s", Type: "nope", DefJSON: def}); errx.CodeOf(err) != ErrCodeSkillTypeBad {
		t.Fatalf("类型非法应 %d: %v", ErrCodeSkillTypeBad, err)
	}
	if _, err := s.SaveSkill(&model.LlmopsSkill{Name: "s", Type: "builtin", DefJSON: `{bad`}); errx.CodeOf(err) != ErrCodeSkillDef {
		t.Fatalf("定义非法应 %d: %v", ErrCodeSkillDef, err)
	}
	if _, err := s.SaveSkill(&model.LlmopsSkill{Name: "s", Type: "builtin", DefJSON: `{"kind":"tool"}`}); errx.CodeOf(err) != ErrCodeSkillDef {
		t.Fatalf("仅支持 prompt 型应 %d: %v", ErrCodeSkillDef, err)
	}

	sk, err := s.SaveSkill(&model.LlmopsSkill{Name: "摘要", Type: "builtin", DefJSON: def, Desc: "d"})
	if err != nil || sk.ID == 0 || sk.Status != "enabled" {
		t.Fatalf("创建技能: err=%v sk=%+v", err, sk)
	}
	var row model.LlmopsSkill
	if err := db.First(&row, sk.ID).Error; err != nil || row.Name != "摘要" || row.Type != "builtin" || row.DefJSON != def || row.Status != "enabled" {
		t.Fatalf("技能落库: err=%v row=%+v", err, row)
	}
	if _, err := s.SaveSkill(&model.LlmopsSkill{Name: "摘要", Type: "custom", DefJSON: def}); errx.CodeOf(err) != ErrCodeSkillNameDup || !strings.Contains(err.Error(), "技能名已存在") {
		t.Fatalf("重名应拦截: %v", err)
	}
	if list, err := s.GetSkills("builtin", ""); err != nil || len(list) != 1 || list[0].ID != sk.ID {
		t.Fatalf("按类型过滤: err=%v n=%d", err, len(list))
	}
	if list, err := s.GetSkills("custom", ""); err != nil || len(list) != 0 {
		t.Fatalf("其它类型应无数据: err=%v n=%d", err, len(list))
	}
	if _, err := s.GetSkills("nope", ""); errx.CodeOf(err) != ErrCodeSkillTypeBad {
		t.Fatalf("类型非法应 %d: %v", ErrCodeSkillTypeBad, err)
	}
	if err := s.DeleteSkill(999); errx.CodeOf(err) != ErrCodeSkillNotFound {
		t.Fatalf("删除不存在应 %d: %v", ErrCodeSkillNotFound, err)
	}

	// 令牌：名称必填 → 2292；限流超范围回 10；明文只在创建时返回，落库为 SHA-256 与前缀
	if _, _, err := s.CreateSkillToken(" ", 1); errx.CodeOf(err) != ErrCodeTokenBad {
		t.Fatalf("空令牌名应 %d: %v", ErrCodeTokenBad, err)
	}
	tok, plain, err := s.CreateSkillToken("ci-bot", 5000)
	if err != nil || tok.ID == 0 || tok.RateLimit != 10 || tok.Status != "enabled" || len(plain) != 32 ||
		tok.Prefix != plain[:4] || tok.TokenHash != HashToken(plain) {
		t.Fatalf("创建令牌: err=%v tok=%+v", err, tok)
	}
	var trow model.LlmopsSkillToken
	if err := db.First(&trow, tok.ID).Error; err != nil || trow.TokenHash != HashToken(plain) || trow.Prefix != plain[:4] || trow.RateLimit != 10 {
		t.Fatalf("令牌落库: err=%v row=%+v", err, trow)
	}
	if _, _, err := s.CreateSkillToken("ci-bot", 1); errx.CodeOf(err) != ErrCodeTokenBad || !strings.Contains(err.Error(), "令牌名已存在") {
		t.Fatalf("重名应拦截: %v", err)
	}
	if list, err := s.GetSkillTokens(); err != nil || len(list) != 1 || list[0].ID != tok.ID {
		t.Fatalf("令牌列表: err=%v n=%d", err, len(list))
	}
	logs := []model.LlmopsSkillCallLog{
		{TokenId: tok.ID, Skill: "摘要", Ok: true}, {TokenId: tok.ID, Skill: "摘要", Ok: true}, {TokenId: tok.ID, Skill: "摘要"},
		{TokenId: 999, Skill: "其它", Ok: true},
	}
	for i := range logs {
		if err := db.Create(&logs[i]).Error; err != nil {
			t.Fatalf("造审计日志: %v", err)
		}
	}
	if list, total, err := s.GetSkillCallLogs(1, 10, tok.ID); err != nil || total != 3 || len(list) != 3 {
		t.Fatalf("按令牌过滤: err=%v total=%d n=%d", err, total, len(list))
	}
	if _, total, err := s.GetSkillCallLogs(1, 10, 0); err != nil || total != 4 {
		t.Fatalf("全量审计日志: err=%v total=%d", err, total)
	}
	if err := s.RevokeSkillToken(tok.ID); err != nil {
		t.Fatalf("吊销令牌: %v", err)
	}
	if err := db.First(&trow, tok.ID).Error; err != nil || trow.Status != "revoked" {
		t.Fatalf("吊销应落库: err=%v row=%+v", err, trow)
	}
	if err := s.RevokeSkillToken(999); errx.CodeOf(err) != ErrCodeTokenBad {
		t.Fatalf("吊销不存在应 %d: %v", ErrCodeTokenBad, err)
	}

	// 存储故障 → 2279
	if err := db.Migrator().DropTable(&model.LlmopsSkillCallLog{}); err != nil {
		t.Fatalf("删审计日志表: %v", err)
	}
	_, _, err = s.GetSkillCallLogs(1, 10, 0)
	wantLlmopsCode(t, "审计日志应 2279", err, ErrCodeLlmopsStore)
	if err := db.Migrator().DropTable(&model.LlmopsSkillToken{}); err != nil {
		t.Fatalf("删令牌表: %v", err)
	}
	_, err = s.GetSkillTokens()
	wantLlmopsCode(t, "令牌列表应 2279", err, ErrCodeLlmopsStore)
	_, _, err = s.CreateSkillToken("x", 1)
	wantLlmopsCode(t, "创建令牌（重名计数失败）应 2279", err, ErrCodeLlmopsStore)
	err = s.RevokeSkillToken(1)
	wantLlmopsCode(t, "吊销令牌应 2279", err, ErrCodeLlmopsStore)
	if err := db.Migrator().DropTable(&model.LlmopsSkill{}); err != nil {
		t.Fatalf("删技能表: %v", err)
	}
	_, err = s.GetSkills("", "")
	wantLlmopsCode(t, "技能列表应 2279", err, ErrCodeLlmopsStore)
	_, err = s.SaveSkill(&model.LlmopsSkill{Name: "x", Type: "builtin", DefJSON: def})
	wantLlmopsCode(t, "新建技能（重名计数失败）应 2279", err, ErrCodeLlmopsStore)
	err = s.DeleteSkill(1)
	wantLlmopsCode(t, "删除技能应 2279", err, ErrCodeLlmopsStore)
}

// TestDeployPlanDB 模型部署：必填与端口校验、重名、更新、执行前置校验（不触发容器创建）、运行态删除守卫、存储故障
func TestDeployPlanDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsModelDeploy{})
	s := &LlmopsServiceStruct{serviceBase: base}

	if _, err := s.SaveDeployPlan(&DeployIn{Name: " ", Image: "img"}); errx.CodeOf(err) != ErrCodeDeployBad {
		t.Fatalf("部署名必填应 %d: %v", ErrCodeDeployBad, err)
	}
	if _, err := s.SaveDeployPlan(&DeployIn{Name: "d", Image: "img", Ports: "abc"}); errx.CodeOf(err) != ErrCodeDeployBad {
		t.Fatalf("端口格式非法应 %d: %v", ErrCodeDeployBad, err)
	}
	if _, err := s.SaveDeployPlan(&DeployIn{Name: "d", Image: "img", Ports: "70000:80"}); errx.CodeOf(err) != ErrCodeDeployBad || !strings.Contains(err.Error(), "宿主端口非法") {
		t.Fatalf("宿主端口非法应拦截: %v", err)
	}
	d, err := s.SaveDeployPlan(&DeployIn{Name: "推理-a", Image: "registry.example.com/llm:1", Ports: "8080:80", Envs: "A=1",
		BaseUrl: "http://127.0.0.1:8080/v1", Notes: "n"})
	if err != nil || d.ID == 0 || d.Status != "pending" {
		t.Fatalf("创建部署: err=%v d=%+v", err, d)
	}
	var row model.LlmopsModelDeploy
	if err := db.First(&row, d.ID).Error; err != nil || row.Name != "推理-a" || row.Image == "" || row.Ports != "8080:80" || row.Status != "pending" {
		t.Fatalf("部署落库: err=%v row=%+v", err, row)
	}
	if _, err := s.SaveDeployPlan(&DeployIn{Name: "推理-a", Image: "img"}); errx.CodeOf(err) != ErrCodeDeployBad || !strings.Contains(err.Error(), "部署名已存在") {
		t.Fatalf("重名应拦截: %v", err)
	}
	if _, err := s.SaveDeployPlan(&DeployIn{ID: d.ID, Name: "推理-a", Image: "registry.example.com/llm:2", Ports: "8081:80", Envs: "B=2", Notes: "n2"}); err != nil {
		t.Fatalf("更新部署: %v", err)
	}
	if err := db.First(&row, d.ID).Error; err != nil || row.Image != "registry.example.com/llm:2" || row.Ports != "8081:80" || row.Notes != "n2" || row.Envs != "B=2" {
		t.Fatalf("更新应落库: err=%v row=%+v", err, row)
	}

	// 执行：不存在 → 2235；未选容器接入点 → 2236（均不触发容器创建）
	if _, err := s.ExecuteDeploy(999); errx.CodeOf(err) != ErrCodeDeployNotFound {
		t.Fatalf("部署不存在应 %d: %v", ErrCodeDeployNotFound, err)
	}
	if _, err := s.ExecuteDeploy(d.ID); errx.CodeOf(err) != ErrCodeDeployBad || !strings.Contains(err.Error(), "接入点") {
		t.Fatalf("未选接入点应拦截: %v", err)
	}
	// 运行中 / 部署中不可删
	running := &model.LlmopsModelDeploy{Name: "推理-运行中", Image: "img", Status: "running"}
	if err := db.Create(running).Error; err != nil {
		t.Fatalf("造运行中部署: %v", err)
	}
	if err := s.DeleteDeploy(running.ID); errx.CodeOf(err) != ErrCodeDeployBad {
		t.Fatalf("运行中不可删应 %d: %v", ErrCodeDeployBad, err)
	}
	if list, err := s.GetDeploys(); err != nil || len(list) != 2 {
		t.Fatalf("部署列表: err=%v n=%d", err, len(list))
	}
	if err := s.DeleteDeploy(999); errx.CodeOf(err) != ErrCodeDeployNotFound {
		t.Fatalf("删除不存在应 %d: %v", ErrCodeDeployNotFound, err)
	}
	if err := s.DeleteDeploy(d.ID); err != nil {
		t.Fatalf("删除部署: %v", err)
	}
	if list, err := s.GetDeploys(); err != nil || len(list) != 1 || list[0].ID != running.ID {
		t.Fatalf("删除后列表: err=%v n=%d", err, len(list))
	}

	// 存储故障：列表 / 新建（重名计数失败）→ 2279；执行与删除为既有粗分支（读不到即报部署不存在 2235）
	if err := db.Migrator().DropTable(&model.LlmopsModelDeploy{}); err != nil {
		t.Fatalf("删部署表: %v", err)
	}
	_, err = s.GetDeploys()
	wantLlmopsCode(t, "部署列表应 2279", err, ErrCodeLlmopsStore)
	_, err = s.SaveDeployPlan(&DeployIn{Name: "x", Image: "img"})
	wantLlmopsCode(t, "新建部署（重名计数失败）应 2279", err, ErrCodeLlmopsStore)
	if _, err := s.ExecuteDeploy(1); errx.CodeOf(err) != ErrCodeDeployNotFound {
		t.Fatalf("查库失败的既有粗分支保持：仍报部署不存在 2235，实际 %v", err)
	}
	if err := s.DeleteDeploy(1); errx.CodeOf(err) != ErrCodeDeployNotFound {
		t.Fatalf("查库失败的既有粗分支保持：仍报部署不存在 2235，实际 %v", err)
	}
}

// TestTrainJobDB 训练任务：名称/类型/超参校验、重名、仅草稿可编辑、状态机流转与原因落库、排队/运行不可删、分页过滤、存储故障
func TestTrainJobDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsTrainJob{})
	s := &LlmopsServiceStruct{serviceBase: base}

	if _, err := s.SaveTrainJob(&TrainIn{Name: " ", Type: "sft_lora"}); errx.CodeOf(err) != ErrCodeTrainTypeBad {
		t.Fatalf("空名称应 %d: %v", ErrCodeTrainTypeBad, err)
	}
	if _, err := s.SaveTrainJob(&TrainIn{Name: "t", Type: "nope"}); errx.CodeOf(err) != ErrCodeTrainTypeBad {
		t.Fatalf("类型非法应 %d: %v", ErrCodeTrainTypeBad, err)
	}
	if _, err := s.SaveTrainJob(&TrainIn{Name: "t", Type: "sft_lora", HyperJSON: `[1,2]`}); errx.CodeOf(err) != ErrCodeTrainHyper {
		t.Fatalf("超参非对象应 %d: %v", ErrCodeTrainHyper, err)
	}
	if _, err := s.SaveTrainJob(&TrainIn{Name: "t", Type: "sft_lora", HyperJSON: `{bad`}); errx.CodeOf(err) != ErrCodeTrainHyper {
		t.Fatalf("超参非法应 %d: %v", ErrCodeTrainHyper, err)
	}

	job, err := s.SaveTrainJob(&TrainIn{Name: "lora-1", Type: "sft_lora", BaseModel: "/data/models/base", HyperJSON: `{"lr":0.001,"epochs":3}`})
	if err != nil || job.ID == 0 || job.Status != "draft" {
		t.Fatalf("创建任务: err=%v job=%+v", err, job)
	}
	var row model.LlmopsTrainJob
	if err := db.First(&row, job.ID).Error; err != nil || row.Name != "lora-1" || row.Type != "sft_lora" || row.BaseModel != "/data/models/base" || row.Status != "draft" {
		t.Fatalf("任务落库: err=%v row=%+v", err, row)
	}
	if _, err := s.SaveTrainJob(&TrainIn{Name: "lora-1", Type: "sft_full"}); errx.CodeOf(err) != ErrCodeTrainNameDup || !strings.Contains(err.Error(), "任务名已存在") {
		t.Fatalf("重名应拦截: %v", err)
	}
	if _, err := s.SaveTrainJob(&TrainIn{ID: job.ID, Name: "lora-1", Type: "sft_lora", DatasetId: 7, BaseModel: "/data/models/base2", HyperJSON: `{}`}); err != nil {
		t.Fatalf("更新任务: %v", err)
	}
	if err := db.First(&row, job.ID).Error; err != nil || row.BaseModel != "/data/models/base2" || row.DatasetId != 7 {
		t.Fatalf("更新应落库: err=%v row=%+v", err, row)
	}

	// 流转：不存在 → 2252；draft → running 非法 → 2254；draft → queued 合法且原因落库
	if _, err := s.TransitionTrainJob(999, "queued", ""); errx.CodeOf(err) != ErrCodeTrainNotFound {
		t.Fatalf("任务不存在应 %d: %v", ErrCodeTrainNotFound, err)
	}
	if _, err := s.TransitionTrainJob(job.ID, "running", ""); errx.CodeOf(err) != ErrCodeTrainTrans {
		t.Fatalf("非法流转应 %d: %v", ErrCodeTrainTrans, err)
	}
	moved, err := s.TransitionTrainJob(job.ID, "queued", "启动入队")
	if err != nil || moved.Status != "queued" {
		t.Fatalf("流转到排队: err=%v moved=%+v", err, moved)
	}
	if err := db.First(&row, job.ID).Error; err != nil || row.Status != "queued" || row.ErrMsg != "启动入队" {
		t.Fatalf("流转应落库: err=%v row=%+v", err, row)
	}
	// 非草稿不可编辑；排队中不可删
	if _, err := s.SaveTrainJob(&TrainIn{ID: job.ID, Name: "lora-1", Type: "sft_lora", BaseModel: "/x"}); errx.CodeOf(err) != ErrCodeTrainTrans || !strings.Contains(err.Error(), "仅草稿态可编辑") {
		t.Fatalf("非草稿编辑应拦截: %v", err)
	}
	if err := s.DeleteTrainJob(job.ID); errx.CodeOf(err) != ErrCodeTrainTrans {
		t.Fatalf("排队中不可删应 %d: %v", ErrCodeTrainTrans, err)
	}
	if _, err := s.TransitionTrainJob(job.ID, "failed", "手动置败"); err != nil {
		t.Fatalf("流转置败: %v", err)
	}
	if err := s.DeleteTrainJob(job.ID); err != nil {
		t.Fatalf("删除任务: %v", err)
	}
	if err := s.DeleteTrainJob(job.ID); errx.CodeOf(err) != ErrCodeTrainNotFound {
		t.Fatalf("重复删除应 %d: %v", ErrCodeTrainNotFound, err)
	}

	// 列表：类型与状态过滤、分页归一；类型非法 → 2253
	for _, in := range []*TrainIn{
		{Name: "sft-a", Type: "sft_lora"}, {Name: "sft-b", Type: "sft_full"}, {Name: "rew-a", Type: "reward"},
	} {
		if _, err := s.SaveTrainJob(in); err != nil {
			t.Fatalf("批量造数 %s: %v", in.Name, err)
		}
	}
	if list, total, err := s.GetTrainJobs(1, 10, "sft_lora", ""); err != nil || total != 1 || len(list) != 1 || list[0].Name != "sft-a" {
		t.Fatalf("按类型过滤: err=%v total=%d n=%d", err, total, len(list))
	}
	if list, total, err := s.GetTrainJobs(0, 0, "", "draft"); err != nil || total != 3 || len(list) != 3 {
		t.Fatalf("全量草稿: err=%v total=%d n=%d", err, total, len(list))
	}
	if list, total, err := s.GetTrainJobs(2, 2, "", ""); err != nil || total != 3 || len(list) != 1 {
		t.Fatalf("第 2 页应 1 条: err=%v total=%d n=%d", err, total, len(list))
	}
	if _, _, err := s.GetTrainJobs(1, 10, "nope", ""); errx.CodeOf(err) != ErrCodeTrainTypeBad {
		t.Fatalf("类型非法应 %d: %v", ErrCodeTrainTypeBad, err)
	}

	// 存储故障：列表 / 新建（重名计数失败）→ 2279；流转与删除为既有粗分支（读不到即报任务不存在 2252）
	if err := db.Migrator().DropTable(&model.LlmopsTrainJob{}); err != nil {
		t.Fatalf("删任务表: %v", err)
	}
	_, _, err = s.GetTrainJobs(1, 10, "", "")
	wantLlmopsCode(t, "任务列表应 2279", err, ErrCodeLlmopsStore)
	_, err = s.SaveTrainJob(&TrainIn{Name: "x", Type: "sft_lora"})
	wantLlmopsCode(t, "新建任务（重名计数失败）应 2279", err, ErrCodeLlmopsStore)
	if _, err := s.TransitionTrainJob(1, "queued", ""); errx.CodeOf(err) != ErrCodeTrainNotFound {
		t.Fatalf("查库失败的既有粗分支保持：仍报任务不存在 2252，实际 %v", err)
	}
	if err := s.DeleteTrainJob(1); errx.CodeOf(err) != ErrCodeTrainNotFound {
		t.Fatalf("查库失败的既有粗分支保持：仍报任务不存在 2252，实际 %v", err)
	}
}

// TestTrainFlowDB 训练执行链：dry-run 渲染落日志、压缩任务独立渲染、RLHF 前置链路校验、启动推进状态、停止与再排队、成功态守卫
func TestTrainFlowDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsTrainJob{})
	s := &LlmopsServiceStruct{serviceBase: base}

	if _, err := s.RunTrainDryRun(999); errx.CodeOf(err) != ErrCodeTrainNotFound {
		t.Fatalf("任务不存在应 %d: %v", ErrCodeTrainNotFound, err)
	}
	nobase, err := s.SaveTrainJob(&TrainIn{Name: "无基座", Type: "sft_lora"})
	if err != nil {
		t.Fatalf("创建无基座任务: %v", err)
	}
	if _, err := s.RunTrainDryRun(nobase.ID); errx.CodeOf(err) != ErrCodeTrainRender {
		t.Fatalf("基座必填应 %d: %v", ErrCodeTrainRender, err)
	}

	// dry-run：渲染命令写入日志并落库
	job, err := s.SaveTrainJob(&TrainIn{Name: "lora-1", Type: "sft_lora", BaseModel: "/data/models/base", HyperJSON: `{"lr":0.001}`})
	if err != nil {
		t.Fatalf("创建任务: %v", err)
	}
	dry, err := s.RunTrainDryRun(job.ID)
	if err != nil || !strings.HasPrefix(dry.LogText, "# dry-run 渲染") || !strings.Contains(dry.LogText, "train_sft_lora.py") ||
		!strings.Contains(dry.LogText, "--model_name_or_path /data/models/base") {
		t.Fatalf("dry-run 渲染: err=%v log=%+v", err, dry)
	}
	var row model.LlmopsTrainJob
	if err := db.First(&row, job.ID).Error; err != nil || row.LogText != dry.LogText {
		t.Fatalf("渲染日志应落库: err=%v row=%+v", err, row)
	}
	// 压缩任务走独立渲染（无需基座与数据集）
	comp, err := s.SaveTrainJob(&TrainIn{Name: "压缩-1", Type: "compress", HyperJSON: `{"compressSpec":{"method":"quantize","bits":8}}`})
	if err != nil {
		t.Fatalf("创建压缩任务: %v", err)
	}
	if dry, err = s.RunTrainDryRun(comp.ID); err != nil || !strings.HasPrefix(dry.LogText, "# dry-run 渲染（压缩") || !strings.Contains(dry.LogText, "--method quantize") || !strings.Contains(dry.LogText, "--bits 8") {
		t.Fatalf("压缩 dry-run 渲染: err=%v log=%+v", err, dry)
	}

	// RLHF 链路：未挂前置 / 前置非 reward / 前置未完成 → 2258；满足则渲染奖励模型路径（= 前置任务输出目录）
	pre, err := s.SaveTrainJob(&TrainIn{Name: "rew-1", Type: "reward", BaseModel: "/data/models/base", HyperJSON: `{"outputDir":"/data/outputs/rew-1"}`})
	if err != nil {
		t.Fatalf("创建奖励任务: %v", err)
	}
	for _, tc := range []struct {
		name    string
		preJob  uint
		wantMsg string
	}{
		{"未挂前置", 0, "必须挂前置奖励模型任务"},
		{"前置非 reward", job.ID, "须为 reward 类型"},
		{"前置未完成", pre.ID, "前置奖励任务未完成"},
	} {
		rl, err := s.SaveTrainJob(&TrainIn{Name: "rl-" + tc.name, Type: "rl", BaseModel: "/data/models/base", PreJobId: tc.preJob})
		if err != nil {
			t.Fatalf("创建 RL 任务（%s）: %v", tc.name, err)
		}
		if _, err := s.RunTrainDryRun(rl.ID); errx.CodeOf(err) != ErrCodeRlhfChain || !strings.Contains(err.Error(), tc.wantMsg) {
			t.Fatalf("%s 应 %d: %v", tc.name, ErrCodeRlhfChain, err)
		}
		if tc.preJob == pre.ID {
			for _, to := range []string{"queued", "running", "succeeded"} {
				if _, err := s.TransitionTrainJob(pre.ID, to, ""); err != nil {
					t.Fatalf("奖励任务流转 %s: %v", to, err)
				}
			}
			if dry, err = s.RunTrainDryRun(rl.ID); err != nil || !strings.Contains(dry.LogText, "--reward_model_path /data/outputs/rew-1") {
				t.Fatalf("前置就绪后 RL dry-run: err=%v log=%+v", err, dry)
			}
		}
	}

	// 启动：draft → queued → running，日志追加 START；运行中再启动 → 2254
	started, err := s.StartTrainJob(job.ID)
	if err != nil || started.Status != "running" || !strings.Contains(started.LogText, "START") {
		t.Fatalf("启动任务: err=%v started=%+v", err, started)
	}
	if err := db.First(&row, job.ID).Error; err != nil || row.Status != "running" || row.LogText != started.LogText {
		t.Fatalf("启动应落库: err=%v row=%+v", err, row)
	}
	if _, err := s.StartTrainJob(job.ID); errx.CodeOf(err) != ErrCodeTrainTrans {
		t.Fatalf("运行中再启动应 %d: %v", ErrCodeTrainTrans, err)
	}
	// 停止：非运行中 → 2254；停止后状态、原因与日志落库；停止态可再排队
	if _, err := s.StopTrainJob(comp.ID, "误停"); errx.CodeOf(err) != ErrCodeTrainTrans {
		t.Fatalf("非运行中停止应 %d: %v", ErrCodeTrainTrans, err)
	}
	stopped, err := s.StopTrainJob(job.ID, "手动停止")
	if err != nil || stopped.Status != "stopped" || !strings.Contains(stopped.LogText, "STOP") {
		t.Fatalf("停止任务: err=%v stopped=%+v", err, stopped)
	}
	if err := db.First(&row, job.ID).Error; err != nil || row.Status != "stopped" || row.ErrMsg != "手动停止" || row.LogText != stopped.LogText {
		t.Fatalf("停止应落库: err=%v row=%+v", err, row)
	}
	if requeued, err := s.TransitionTrainJob(job.ID, "queued", ""); err != nil || requeued.Status != "queued" {
		t.Fatalf("停止态再排队: err=%v job=%+v", err, requeued)
	}
	if log, status, err := s.GetTrainJobLog(job.ID); err != nil || status != "queued" || !strings.Contains(log, "STOP") {
		t.Fatalf("任务日志: err=%v status=%s log=%q", err, status, log)
	}
	if _, _, err := s.GetTrainJobLog(999); errx.CodeOf(err) != ErrCodeTrainNotFound {
		t.Fatalf("任务不存在应 %d: %v", ErrCodeTrainNotFound, err)
	}
	// 成功态不可再启动
	if err := db.Model(&model.LlmopsTrainJob{}).Where("id = ?", comp.ID).Update("status", "succeeded").Error; err != nil {
		t.Fatalf("置成功态: %v", err)
	}
	if _, err := s.StartTrainJob(comp.ID); errx.CodeOf(err) != ErrCodeTrainTrans || !strings.Contains(err.Error(), "已成功任务不可再启动") {
		t.Fatalf("成功态再启动应拦截: %v", err)
	}
}

// TestTrainDatasetLinkDB 训练数据集联动：不存在 / 内容为空 → 2299；用途不匹配仅 dry-run 拦截（估算不看用途）；用途匹配则渲染通过
func TestTrainDatasetLinkDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsTrainJob{}, &model.LlmopsDataset{})
	s := &LlmopsServiceStruct{serviceBase: base}

	seed := []*model.LlmopsDataset{
		{Name: "评测集", Purpose: "eval", Content: "{}\n"},
		{Name: "空集", Purpose: "sft"},
		{Name: "训练集", Purpose: "sft", Content: "{\"q\":1,\"a\":1}\n{\"q\":2,\"a\":2}\n"},
	}
	for _, d := range seed {
		if err := db.Create(d).Error; err != nil {
			t.Fatalf("造数据集: %v", err)
		}
	}
	job, err := s.SaveTrainJob(&TrainIn{Name: "lora-ds", Type: "sft_lora", BaseModel: "/data/models/base", DatasetId: seed[0].ID})
	if err != nil {
		t.Fatalf("创建任务: %v", err)
	}
	if _, err := s.GetTrainEstimate(999); errx.CodeOf(err) != ErrCodeTrainNotFound {
		t.Fatalf("任务不存在应 %d: %v", ErrCodeTrainNotFound, err)
	}
	// 用途不匹配：dry-run → 2299（估算不校验用途，只按数据集内容统计）
	if _, err := s.RunTrainDryRun(job.ID); errx.CodeOf(err) != ErrCodeDatasetBad || !strings.Contains(err.Error(), "数据集用途不匹配") {
		t.Fatalf("dry-run 用途不匹配应 2299: %v", err)
	}
	if est, err := s.GetTrainEstimate(job.ID); err != nil || est.SampleCount != 1 {
		t.Fatalf("估算不校验用途: err=%v est=%+v", err, est)
	}
	// 不存在 / 内容为空：dry-run 与估算同口径 2299
	for i, wantMsg := range []string{"数据集不存在", "数据集内容为空"} {
		datasetId := []uint{999, seed[1].ID}[i]
		if _, err := s.SaveTrainJob(&TrainIn{ID: job.ID, Name: "lora-ds", Type: "sft_lora", BaseModel: "/data/models/base", DatasetId: datasetId}); err != nil {
			t.Fatalf("改挂数据集 %d: %v", datasetId, err)
		}
		if _, err := s.RunTrainDryRun(job.ID); errx.CodeOf(err) != ErrCodeDatasetBad || !strings.Contains(err.Error(), wantMsg) {
			t.Fatalf("dry-run 应 2299（%s）: %v", wantMsg, err)
		}
		if _, err := s.GetTrainEstimate(job.ID); errx.CodeOf(err) != ErrCodeDatasetBad || !strings.Contains(err.Error(), wantMsg) {
			t.Fatalf("估算应 2299（%s）: %v", wantMsg, err)
		}
	}
	// 未挂数据集：dry-run 不做数据集校验（可渲染），估算 → 2299
	if _, err := s.SaveTrainJob(&TrainIn{ID: job.ID, Name: "lora-ds", Type: "sft_lora", BaseModel: "/data/models/base"}); err != nil {
		t.Fatalf("摘除数据集: %v", err)
	}
	if dry, err := s.RunTrainDryRun(job.ID); err != nil || !strings.Contains(dry.LogText, "--dataset_path /data/datasets/0") {
		t.Fatalf("未挂数据集的 dry-run: err=%v log=%+v", err, dry)
	}
	if _, err := s.GetTrainEstimate(job.ID); errx.CodeOf(err) != ErrCodeDatasetBad || !strings.Contains(err.Error(), "任务未挂数据集") {
		t.Fatalf("未挂数据集的估算应 2299: %v", err)
	}
	// 用途匹配：渲染带数据集路径；估算样本数按数据集行数
	if _, err := s.SaveTrainJob(&TrainIn{ID: job.ID, Name: "lora-ds", Type: "sft_lora", BaseModel: "/data/models/base", DatasetId: seed[2].ID}); err != nil {
		t.Fatalf("改挂训练集: %v", err)
	}
	if dry, err := s.RunTrainDryRun(job.ID); err != nil || !strings.Contains(dry.LogText, fmt.Sprintf("--dataset_path /data/datasets/%d", seed[2].ID)) {
		t.Fatalf("挂数据集的 dry-run: err=%v log=%+v", err, dry)
	}
	est, err := s.GetTrainEstimate(job.ID)
	if err != nil || est.SampleCount != 2 || est.Tokens <= 0 || est.Hours <= 0 {
		t.Fatalf("估算: err=%v est=%+v", err, est)
	}
}

// TestArtifactDB 产物：必填与路径字符校验、压缩方法校验、登记与列表、删除存在性、存储故障
func TestArtifactDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsArtifact{})
	s := &LlmopsServiceStruct{serviceBase: base}

	if _, err := s.RegisterArtifact(&model.LlmopsArtifact{Name: " ", Path: "/data/outputs/a"}); errx.CodeOf(err) != ErrCodeCompress {
		t.Fatalf("产物名必填应 %d: %v", ErrCodeCompress, err)
	}
	if _, err := s.RegisterArtifact(&model.LlmopsArtifact{Name: "a", Path: "/data/out;rm -rf"}); errx.CodeOf(err) != ErrCodeTrainRender {
		t.Fatalf("路径含非法字符应 %d: %v", ErrCodeTrainRender, err)
	}
	if _, err := s.RegisterArtifact(&model.LlmopsArtifact{Name: "a", Path: "/data/outputs/a", JobType: "compress", Method: "nope"}); errx.CodeOf(err) != ErrCodeCompress {
		t.Fatalf("压缩方法非法应 %d: %v", ErrCodeCompress, err)
	}
	art, err := s.RegisterArtifact(&model.LlmopsArtifact{Name: "lora-权重", Path: "/data/outputs/lora-1", JobId: 3, JobType: "sft_lora"})
	if err != nil || art.ID == 0 {
		t.Fatalf("登记产物: err=%v art=%+v", err, art)
	}
	var row model.LlmopsArtifact
	if err := db.First(&row, art.ID).Error; err != nil || row.Name != "lora-权重" || row.Path != "/data/outputs/lora-1" || row.JobId != 3 || row.JobType != "sft_lora" {
		t.Fatalf("产物落库: err=%v row=%+v", err, row)
	}
	if list, err := s.GetArtifacts(); err != nil || len(list) != 1 || list[0].ID != art.ID {
		t.Fatalf("产物列表: err=%v n=%d", err, len(list))
	}
	if err := s.DeleteArtifact(999); errx.CodeOf(err) != ErrCodeCompress {
		t.Fatalf("删除不存在应 %d: %v", ErrCodeCompress, err)
	}
	if err := s.DeleteArtifact(art.ID); err != nil {
		t.Fatalf("删除产物: %v", err)
	}
	if list, err := s.GetArtifacts(); err != nil || len(list) != 0 {
		t.Fatalf("删除后列表: err=%v n=%d", err, len(list))
	}

	// 存储故障 → 2279
	if err := db.Migrator().DropTable(&model.LlmopsArtifact{}); err != nil {
		t.Fatalf("删产物表: %v", err)
	}
	_, err = s.GetArtifacts()
	wantLlmopsCode(t, "产物列表应 2279", err, ErrCodeLlmopsStore)
	_, err = s.RegisterArtifact(&model.LlmopsArtifact{Name: "x", Path: "/data/outputs/x"})
	wantLlmopsCode(t, "登记产物应 2279", err, ErrCodeLlmopsStore)
	err = s.DeleteArtifact(1)
	wantLlmopsCode(t, "删除产物应 2279", err, ErrCodeLlmopsStore)
}
