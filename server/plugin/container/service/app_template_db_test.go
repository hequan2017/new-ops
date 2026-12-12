// Package service container：应用模板与部署实例 DB 路径单测（data.OpenMemory 内存库注入）：
// 模板列表排序、保存（创建/更新/重名/校验错误码）、删除、一键部署的前置查库与渲染段
// （CLI 调用之前，不触 docker）、实例列表联 compose 项目状态拼装；存储故障统一分段码；
// 被收紧的「原丢弃重名计数」路径。
// DeployFromTemplate 渲染成功后的建项目部署段会执行 docker compose，不在测试范围；
// 实例登记的旁路写与其 repo 方法以直调覆盖落库口径。
package service

import (
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/container/model"
	"github.com/hequan2017/new-ops/server/plugin/container/repo"
)

// TestAppTemplateListDB 模板列表：category,id 排序口径 / 表被删后分段码
func TestAppTemplateListDB(t *testing.T) {
	base, db := newCtTestBase(t, &model.DockerAppTemplate{})
	s := &ComposeService{base}

	tpls := []model.DockerAppTemplate{
		{Name: "b-web", Category: "web", ComposeTpl: "services: {}"},
		{Name: "a-web", Category: "web", ComposeTpl: "services: {}"},
		{Name: "z-db", Category: "db", ComposeTpl: "services: {}"},
	}
	if err := db.Create(&tpls).Error; err != nil {
		t.Fatalf("造模板: %v", err)
	}

	list, err := s.GetAppTemplates()
	if err != nil || len(list) != 3 {
		t.Fatalf("列表应 3 条: err=%v n=%d", err, len(list))
	}
	// category,id 排序：db 分组在前，组内按 id 升序
	if list[0].Name != "z-db" || list[1].Name != "b-web" || list[2].Name != "a-web" {
		t.Fatalf("排序口径不符: %s %s %s", list[0].Name, list[1].Name, list[2].Name)
	}

	if err := db.Migrator().DropTable(&model.DockerAppTemplate{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	_, err = s.GetAppTemplates()
	wantCtCode(t, "表被删后模板列表", err, ErrCodeCtStore)
}

// TestAppTemplateSaveDB 模板保存：创建落库 / 重名 / 校验错误码 / 更新白名单列 / 软删除 /
// 表被删后各路径分段码（含被收紧的原丢弃重名计数）
func TestAppTemplateSaveDB(t *testing.T) {
	base, db := newCtTestBase(t, &model.DockerAppTemplate{})
	s := &ComposeService{base}

	tpl := &model.DockerAppTemplate{
		Name: "nginx-web", Category: "web", ComposeTpl: "services:\n  web:\n    image: {{image}}",
		ParamsSchema: `[{"key":"image","label":"镜像","default":"nginx"}]`, Notes: "n",
	}
	if err := s.SaveAppTemplate(tpl); err != nil || tpl.ID == 0 {
		t.Fatalf("创建模板: err=%v id=%d", err, tpl.ID)
	}
	var row model.DockerAppTemplate
	if err := db.First(&row, tpl.ID).Error; err != nil || row.Name != "nginx-web" || row.ParamsSchema != tpl.ParamsSchema {
		t.Fatalf("创建未落库: err=%v row=%+v", err, row)
	}

	// 重名 → 业务码
	if err := s.SaveAppTemplate(&model.DockerAppTemplate{Name: "nginx-web", ComposeTpl: "services: {}"}); err == nil {
		t.Fatal("重名应报错")
	} else {
		wantCtCode(t, "重名保存模板", err, ErrCodeEpDuplicate)
	}

	// 校验错误码（业务校验一字不改）
	if err := s.SaveAppTemplate(nil); err == nil {
		t.Fatal("nil 模板应报错")
	} else {
		wantCtCode(t, "nil 模板", err, ErrCodeTplInvalid)
	}
	if err := s.SaveAppTemplate(&model.DockerAppTemplate{Name: " ", ComposeTpl: "services: {}"}); err == nil {
		t.Fatal("空名应报错")
	} else {
		wantCtCode(t, "空名模板", err, ErrCodeTplInvalid)
	}
	if err := s.SaveAppTemplate(&model.DockerAppTemplate{Name: "bad-schema", ComposeTpl: "services: {}", ParamsSchema: "not-json"}); err == nil {
		t.Fatal("非法 schema 应报错")
	} else {
		wantCtCode(t, "非法 schema", err, ErrCodeTplInvalid)
	}

	// 更新：指定列白名单落库
	row.Notes = "改过"
	row.Category = "middleware"
	row.ComposeTpl = "services: {}"
	if err := s.SaveAppTemplate(&row); err != nil {
		t.Fatalf("更新模板: %v", err)
	}
	var row2 model.DockerAppTemplate
	if err := db.First(&row2, row.ID).Error; err != nil || row2.Notes != "改过" || row2.Category != "middleware" || row2.ComposeTpl != "services: {}" {
		t.Fatalf("更新未落库: err=%v row=%+v", err, row2)
	}

	// 删除（软删除后查不到；删除不存在模板幂等成功为既有行为）
	if err := s.DeleteAppTemplate(row.ID); err != nil {
		t.Fatalf("删除模板: %v", err)
	}
	if err := db.First(&row2, row.ID).Error; !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("删除后应查不到: err=%v", err)
	}
	if err := s.DeleteAppTemplate(999); err != nil {
		t.Fatalf("删除不存在模板应幂等成功: %v", err)
	}

	// 存储故障：表被删后创建/更新/重名计数/删除统一分段码
	if err := db.Migrator().DropTable(&model.DockerAppTemplate{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	err := s.SaveAppTemplate(&model.DockerAppTemplate{Name: "t1", ComposeTpl: "services: {}"})
	wantCtCode(t, "表被删后创建模板", err, ErrCodeCtStore)
	tpl.Notes = "fault"
	err = s.SaveAppTemplate(tpl)
	wantCtCode(t, "表被删后更新模板", err, ErrCodeCtStore)
	err = s.SaveAppTemplate(&model.DockerAppTemplate{Name: "nginx-web", ComposeTpl: "services: {}"})
	wantCtCode(t, "表被删后重名计数", err, ErrCodeCtStore)
	err = s.DeleteAppTemplate(tpl.ID)
	wantCtCode(t, "表被删后删除模板", err, ErrCodeCtStore)

	// repo 层返回原始 gorm 错误（分段码由 service Wrap 加注）
	var r repo.Repo
	if err := r.CreateAppTemplate(db, &model.DockerAppTemplate{Name: "raw"}); err == nil {
		t.Fatal("表被删后 repo 创建应报错")
	}
}

// TestDeployFromTemplateGuardsDB 一键部署的前置查库与渲染段（均在 CLI 调用之前返回，不触 docker）：
// 模板不存在 / schema 非法 / 必填参数缺失 / 占位符无定义 → 业务码；表被删后查询段分段码
func TestDeployFromTemplateGuardsDB(t *testing.T) {
	base, db := newCtTestBase(t, &model.DockerAppTemplate{})
	s := &ComposeService{base}

	tpls := []model.DockerAppTemplate{
		{Name: "ok-tpl", ComposeTpl: "services:\n  web:\n    image: {{image}}", ParamsSchema: `[{"key":"image","default":"nginx"}]`},
		{Name: "bad-schema", ComposeTpl: "services: {}", ParamsSchema: "not-json"},
		{Name: "need-port", ComposeTpl: "p: {{port}}", ParamsSchema: `[{"key":"port","required":true}]`},
		{Name: "unknown-ph", ComposeTpl: "x: {{nope}}", ParamsSchema: `[]`},
	}
	if err := db.Create(&tpls).Error; err != nil {
		t.Fatalf("造模板: %v", err)
	}

	_, err := s.DeployFromTemplate(999, 1, "proj-a", nil, "op")
	wantCtCode(t, "模板不存在部署", err, ErrCodeTplNotFound)

	_, err = s.DeployFromTemplate(tpls[1].ID, 1, "proj-b", nil, "op")
	wantCtCode(t, "schema 非法部署", err, ErrCodeTplInvalid)

	// 必填参数缺失（渲染段）
	_, err = s.DeployFromTemplate(tpls[2].ID, 1, "proj-c", nil, "op")
	wantCtCode(t, "必填参数缺失部署", err, ErrCodeTplInvalid)

	// 占位符无定义（渲染段）
	_, err = s.DeployFromTemplate(tpls[3].ID, 1, "proj-d", nil, "op")
	wantCtCode(t, "占位符无定义部署", err, ErrCodeTplInvalid)

	// 表被删后查询段分段码
	if err := db.Migrator().DropTable(&model.DockerAppTemplate{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	_, err = s.DeployFromTemplate(tpls[0].ID, 1, "proj-e", nil, "op")
	wantCtCode(t, "表被删后部署查询", err, ErrCodeCtStore)
}

// TestAppInstancesDB 实例列表联 compose 项目状态拼装：命中行带状态与项目ID /
// 缺失行按「已删除」展示且不带项目ID / 实例表被删后分段码
func TestAppInstancesDB(t *testing.T) {
	base, db := newCtTestBase(t, &model.DockerComposeProject{}, &model.DockerAppInstance{})
	s := &ComposeService{base}

	proj := model.DockerComposeProject{Name: "inst-app", EndpointID: 1, Content: "services: {}", Status: model.ComposeStatusRunning}
	if err := db.Create(&proj).Error; err != nil {
		t.Fatalf("造项目: %v", err)
	}
	insts := []model.DockerAppInstance{
		{ProjectName: "inst-app", TemplateID: 7, TemplateName: "tpl", EndpointID: 1, Params: "{}", CreatedBy: "op"},
		{ProjectName: "gone-app", TemplateID: 8, TemplateName: "tpl2", EndpointID: 2, Params: "{}", CreatedBy: "op"},
	}
	if err := db.Create(&insts).Error; err != nil {
		t.Fatalf("造实例: %v", err)
	}

	list, err := s.GetAppInstances()
	if err != nil || len(list) != 2 {
		t.Fatalf("实例列表应 2 条: err=%v n=%d", err, len(list))
	}
	var matched, gone map[string]any
	for _, row := range list {
		if row["projectName"] == "inst-app" {
			matched = row
		} else if row["projectName"] == "gone-app" {
			gone = row
		}
	}
	if matched == nil || gone == nil {
		t.Fatalf("行拼装缺失: %+v %+v", matched, gone)
	}
	if matched["composeStatus"] != model.ComposeStatusRunning || matched["composeProjectId"] != proj.ID {
		t.Fatalf("联项目状态不符: %+v", matched)
	}
	if gone["composeStatus"] != "已删除" {
		t.Fatalf("缺失项目应显示已删除: %+v", gone)
	}
	if _, has := gone["composeProjectId"]; has {
		t.Fatalf("已删除项目不应带 composeProjectId: %+v", gone)
	}

	// 实例表被删 → 分段码
	if err := db.Migrator().DropTable(&model.DockerAppInstance{}); err != nil {
		t.Fatalf("删实例表: %v", err)
	}
	_, err = s.GetAppInstances()
	wantCtCode(t, "表被删后实例列表", err, ErrCodeCtStore)
}

// TestAppInstancesComposeFaultDB compose 项目按名联查的粗分支保持原样：
// compose 项目表故障按「已删除」展示，不中断实例列表
func TestAppInstancesComposeFaultDB(t *testing.T) {
	base, db := newCtTestBase(t, &model.DockerComposeProject{}, &model.DockerAppInstance{})
	s := &ComposeService{base}

	if err := db.Create(&model.DockerAppInstance{
		ProjectName: "inst-app", TemplateID: 1, EndpointID: 1, CreatedBy: "op",
	}).Error; err != nil {
		t.Fatalf("造实例: %v", err)
	}
	if err := db.Migrator().DropTable(&model.DockerComposeProject{}); err != nil {
		t.Fatalf("删项目表: %v", err)
	}
	list, err := s.GetAppInstances()
	if err != nil || len(list) != 1 {
		t.Fatalf("项目表故障不中断实例列表: err=%v n=%d", err, len(list))
	}
	if list[0]["composeStatus"] != "已删除" {
		t.Fatalf("项目表故障应按已删除展示: %+v", list[0])
	}
}

// TestAppInstanceRepoDirectDB 实例登记旁路写的 repo 方法直调（服务路径被 CLI 依赖阻断）：
// 创建/按名查询/列回写/列表落库口径 + 表被删后返回原始错误
func TestAppInstanceRepoDirectDB(t *testing.T) {
	_, db := newCtTestBase(t, &model.DockerAppInstance{})
	var r repo.Repo

	now := time.Now()
	inst := &model.DockerAppInstance{
		ProjectName: "repo-inst", TemplateID: 3, TemplateName: "tpl", EndpointID: 4,
		Params: "{}", CreatedBy: "op", DeployedAt: &now,
	}
	if err := r.CreateAppInstance(db, inst); err != nil || inst.ID == 0 {
		t.Fatalf("repo 创建实例: err=%v id=%d", err, inst.ID)
	}

	found, err := r.FindAppInstanceByProjectName(db, "repo-inst")
	if err != nil || found.TemplateID != 3 {
		t.Fatalf("按项目名查实例: err=%v found=%+v", err, found)
	}
	if _, err := r.FindAppInstanceByProjectName(db, "nope"); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("不存在实例应 ErrRecordNotFound: err=%v", err)
	}

	if err := r.UpdateAppInstanceColumns(db, found, map[string]any{"params": `{"a":"b"}`, "template_name": "tpl2"}); err != nil {
		t.Fatalf("回写实例列: %v", err)
	}
	var row model.DockerAppInstance
	if err := db.First(&row, inst.ID).Error; err != nil || row.Params != `{"a":"b"}` || row.TemplateName != "tpl2" {
		t.Fatalf("实例回写未落库: err=%v row=%+v", err, row)
	}

	if list, err := r.AppInstanceList(db); err != nil || len(list) != 1 {
		t.Fatalf("实例列表: err=%v n=%d", err, len(list))
	}

	if err := db.Migrator().DropTable(&model.DockerAppInstance{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	if err := r.CreateAppInstance(db, &model.DockerAppInstance{ProjectName: "x"}); err == nil {
		t.Fatal("表被删后 repo 创建应报错")
	}
	if _, err := r.FindAppInstanceByProjectName(db, "repo-inst"); err == nil {
		t.Fatal("表被删后 repo 查询应报错")
	}
}
