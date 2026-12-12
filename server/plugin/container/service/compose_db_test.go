// Package service container：Compose 编排 DB 路径单测（data.OpenMemory 内存库注入）：
// 项目列表（keyword 过滤 / id 倒序 / 接入点名拼装）、详情、创建前置守卫（重名/接入点缺失）、
// 动作与 ps 的查库段、projectContent、删除登记；存储故障统一分段码（ErrCodeCtStore）；
// 被收紧的「原丢弃重名计数」路径；旁路回写保持忽略的口径。
// 依赖 docker/compose CLI 的路径（validateComposeFile、runCompose 及 CreateComposeProject
// 落库后的部署段）不在测试范围——会真正执行外部命令，对应 repo 方法以直调覆盖落库口径。
package service

import (
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/container/model"
	"github.com/hequan2017/new-ops/server/plugin/container/repo"
)

// TestComposeProjectListDB 项目列表：id 倒序 / keyword 命中名称与备注 / 接入点名拼装 / 表被删后分段码
func TestComposeProjectListDB(t *testing.T) {
	base, db := newCtTestBase(t, &model.DockerComposeProject{}, &model.DockerEndpoint{})
	s := &ComposeService{base}

	eps := []model.DockerEndpoint{
		{Name: "ep-a", Addr: "unix:///var/run/docker.sock"},
		{Name: "ep-b", Addr: "tcp://10.0.0.2:2375"},
	}
	if err := db.Create(&eps).Error; err != nil {
		t.Fatalf("造接入点: %v", err)
	}
	ps := []model.DockerComposeProject{
		{Name: "alpha-web", EndpointID: eps[0].ID, Content: "services: {}", Status: model.ComposeStatusUnknown},
		{Name: "beta-db", EndpointID: eps[1].ID, Content: "services: {}", Status: model.ComposeStatusRunning, Notes: "含关键词备注"},
		{Name: "gamma", EndpointID: 999, Content: "services: {}", Status: model.ComposeStatusDown},
	}
	if err := db.Create(&ps).Error; err != nil {
		t.Fatalf("造项目: %v", err)
	}

	// 全量列表 id 倒序 + 接入点名拼装（未匹配接入点退化空名）
	list, err := s.GetComposeProjectList("")
	if err != nil || len(list) != 3 {
		t.Fatalf("列表应 3 条: err=%v n=%d", err, len(list))
	}
	if list[0]["name"] != "gamma" || list[2]["name"] != "alpha-web" {
		t.Fatalf("列表应 id 倒序: %v %v", list[0]["name"], list[2]["name"])
	}
	if list[2]["endpointName"] != "ep-a" || list[1]["endpointName"] != "ep-b" || list[0]["endpointName"] != "" {
		t.Fatalf("接入点名拼装不符: %v %v %v", list[2]["endpointName"], list[1]["endpointName"], list[0]["endpointName"])
	}
	if list[1]["status"] != model.ComposeStatusRunning {
		t.Fatalf("状态字段不符: %v", list[1]["status"])
	}

	// keyword 命中名称 / 命中备注 / 无命中
	if list, err = s.GetComposeProjectList("alpha"); err != nil || len(list) != 1 || list[0]["name"] != "alpha-web" {
		t.Fatalf("keyword 名称过滤不符: err=%v n=%d", err, len(list))
	}
	if list, err = s.GetComposeProjectList("关键词"); err != nil || len(list) != 1 || list[0]["name"] != "beta-db" {
		t.Fatalf("keyword 备注过滤不符: err=%v n=%d", err, len(list))
	}
	if list, err = s.GetComposeProjectList("无命中词"); err != nil || len(list) != 0 {
		t.Fatalf("keyword 无命中应为空: err=%v n=%d", err, len(list))
	}

	// 存储故障：项目表被删后列表查询统一分段码
	if err := db.Migrator().DropTable(&model.DockerComposeProject{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	_, err = s.GetComposeProjectList("")
	wantCtCode(t, "表被删后项目列表", err, ErrCodeCtStore)
}

// TestComposeProjectListEndpointFaultBypassDB 接入点名取数为尽力而为的旁路读（保持忽略）：
// 接入点表故障不中断项目列表，名称退化空串
func TestComposeProjectListEndpointFaultBypassDB(t *testing.T) {
	base, db := newCtTestBase(t, &model.DockerComposeProject{}, &model.DockerEndpoint{})
	s := &ComposeService{base}

	if err := db.Create(&model.DockerComposeProject{
		Name: "solo-app", EndpointID: 1, Content: "services: {}", Status: model.ComposeStatusUnknown,
	}).Error; err != nil {
		t.Fatalf("造项目: %v", err)
	}
	if err := db.Migrator().DropTable(&model.DockerEndpoint{}); err != nil {
		t.Fatalf("删接入点表: %v", err)
	}
	list, err := s.GetComposeProjectList("")
	if err != nil || len(list) != 1 {
		t.Fatalf("接入点表故障不中断列表: err=%v n=%d", err, len(list))
	}
	if list[0]["endpointName"] != "" {
		t.Fatalf("接入点表故障应退化空名: %v", list[0]["endpointName"])
	}
}

// TestComposeProjectDetailDB 详情：字段与 services JSON 解析 / 不存在业务码 / 表被删后分段码
func TestComposeProjectDetailDB(t *testing.T) {
	base, db := newCtTestBase(t, &model.DockerComposeProject{})
	s := &ComposeService{base}

	p := model.DockerComposeProject{
		Name: "web-app", EndpointID: 3, Content: "services:\n  web:\n    image: nginx",
		Status: model.ComposeStatusPartial, CreatedBy: "op", Notes: "n1",
		Services: `[{"name":"web-1","service":"web","state":"running","ports":"80->80"}]`,
	}
	if err := db.Create(&p).Error; err != nil {
		t.Fatalf("造项目: %v", err)
	}

	d, err := s.GetComposeProjectDetail(p.ID)
	if err != nil {
		t.Fatalf("详情: %v", err)
	}
	if d["content"] != p.Content || d["name"] != "web-app" || d["endpointId"] != uint(3) || d["createdBy"] != "op" {
		t.Fatalf("详情字段不符: %+v", d)
	}
	items, ok := d["services"].([]ComposeServiceItem)
	if !ok || len(items) != 1 || items[0].State != "running" || items[0].Ports != "80->80" {
		t.Fatalf("services JSON 应解析: %+v", d["services"])
	}

	// 不存在 → 业务码
	_, err = s.GetComposeProjectDetail(999)
	wantCtCode(t, "详情项目不存在", err, ErrCodeEpNotFound)

	// 存储故障
	if err := db.Migrator().DropTable(&model.DockerComposeProject{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	_, err = s.GetComposeProjectDetail(p.ID)
	wantCtCode(t, "表被删后详情", err, ErrCodeCtStore)
}

// TestComposeProjectCreateGuardsDB 创建前置守卫（均在 CLI 调用之前返回，不触 docker）：
// 重名 → 业务码；接入点缺失 → 业务码；重名计数读库故障 → 分段码
// （原实现丢弃计数错误，故障时静默落库撞唯一键才暴露——收紧为显式返回）
func TestComposeProjectCreateGuardsDB(t *testing.T) {
	base, db := newCtTestBase(t, &model.DockerComposeProject{}, &model.DockerEndpoint{})
	s := &ComposeService{base}

	if err := db.Create(&model.DockerComposeProject{
		Name: "dup-app", EndpointID: 1, Content: "services: {}", Status: model.ComposeStatusUnknown,
	}).Error; err != nil {
		t.Fatalf("造重名项目: %v", err)
	}

	// 重名
	_, err := s.CreateComposeProject("dup-app", 1, "services:\n  web:\n    image: nginx", "op", "")
	wantCtCode(t, "重名创建", err, ErrCodeEpDuplicate)

	// 接入点不存在
	_, err = s.CreateComposeProject("fresh-app", 999, "services:\n  web:\n    image: nginx", "op", "")
	wantCtCode(t, "接入点缺失创建", err, ErrCodeEpNotFound)

	// 表被删 → 重名计数读库失败显式返回分段码（收紧路径）
	if err := db.Migrator().DropTable(&model.DockerComposeProject{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	_, err = s.CreateComposeProject("other-app", 1, "services:\n  web:\n    image: nginx", "op", "")
	wantCtCode(t, "表被删后重名计数", err, ErrCodeCtStore)
}

// TestComposePSActionGuardsDB ps 与动作的查库段（均在 CLI 调用之前返回，不触 docker）：
// 项目不存在 / 接入点缺失 / 未知动作 → 业务码；表被删 → 分段码
func TestComposePSActionGuardsDB(t *testing.T) {
	base, db := newCtTestBase(t, &model.DockerComposeProject{}, &model.DockerEndpoint{})
	s := &ComposeService{base}

	ep := model.DockerEndpoint{Name: "ep-x", Addr: "unix:///var/run/docker.sock"}
	if err := db.Create(&ep).Error; err != nil {
		t.Fatalf("造接入点: %v", err)
	}
	noEp := model.DockerComposeProject{Name: "no-ep-app", EndpointID: 999, Content: "services: {}", Status: model.ComposeStatusUnknown}
	if err := db.Create(&noEp).Error; err != nil {
		t.Fatalf("造项目: %v", err)
	}
	withEp := model.DockerComposeProject{Name: "bogus-app", EndpointID: ep.ID, Content: "services: {}", Status: model.ComposeStatusUnknown}
	if err := db.Create(&withEp).Error; err != nil {
		t.Fatalf("造项目: %v", err)
	}

	// 项目不存在
	_, err := s.ComposePS(999)
	wantCtCode(t, "ps 项目不存在", err, ErrCodeEpNotFound)
	_, err = s.ComposeAction(999, "up")
	wantCtCode(t, "动作项目不存在", err, ErrCodeEpNotFound)

	// 接入点缺失
	_, err = s.ComposePS(noEp.ID)
	wantCtCode(t, "ps 接入点缺失", err, ErrCodeEpNotFound)
	_, err = s.ComposeAction(noEp.ID, "up")
	wantCtCode(t, "动作接入点缺失", err, ErrCodeEpNotFound)

	// 未知动作（查库通过、CLI 调用之前返回）
	_, err = s.ComposeAction(withEp.ID, "bogus")
	wantCtCode(t, "未知动作", err, ErrCodeEpAddrInvalid)

	// 存储故障：项目表被删后 ps/动作查库段统一分段码
	if err := db.Migrator().DropTable(&model.DockerComposeProject{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	_, err = s.ComposePS(noEp.ID)
	wantCtCode(t, "表被删后 ps", err, ErrCodeCtStore)
	_, err = s.ComposeAction(noEp.ID, "up")
	wantCtCode(t, "表被删后动作", err, ErrCodeCtStore)
}

// TestComposeProjectContentDB projectContent（runCompose 的前置查库段，不触 CLI）：
// 命中取内容 / 不存在业务码 / 空内容业务码
func TestComposeProjectContentDB(t *testing.T) {
	base, db := newCtTestBase(t, &model.DockerComposeProject{})
	s := &ComposeService{base}

	if err := db.Create(&model.DockerComposeProject{
		Name: "web-app", Content: "services:\n  web:\n    image: nginx", Status: model.ComposeStatusUnknown,
	}).Error; err != nil {
		t.Fatalf("造项目: %v", err)
	}
	if err := db.Create(&model.DockerComposeProject{
		Name: "blank-app", Content: "   ", Status: model.ComposeStatusUnknown,
	}).Error; err != nil {
		t.Fatalf("造空内容项目: %v", err)
	}

	content, err := s.projectContent("web-app")
	if err != nil || content != "services:\n  web:\n    image: nginx" {
		t.Fatalf("取内容不符: err=%v content=%q", err, content)
	}
	if _, err = s.projectContent("nope"); err == nil {
		t.Fatal("项目不存在应报错")
	} else {
		wantCtCode(t, "项目不存在取内容", err, ErrCodeComposeFileEmpty)
	}
	if _, err = s.projectContent("blank-app"); err == nil {
		t.Fatal("空内容应报错")
	} else {
		wantCtCode(t, "空内容取内容", err, ErrCodeComposeFileEmpty)
	}
}

// TestComposeProjectDeleteDB 删除登记（接入点缺失跳过 down 的粗分支保持原样）：
// 软删除后查不到 / 不存在业务码 / 表被删后分段码
func TestComposeProjectDeleteDB(t *testing.T) {
	base, db := newCtTestBase(t, &model.DockerComposeProject{}, &model.DockerEndpoint{})
	s := &ComposeService{base}

	p := model.DockerComposeProject{Name: "del-app", EndpointID: 999, Content: "services: {}", Status: model.ComposeStatusUnknown}
	if err := db.Create(&p).Error; err != nil {
		t.Fatalf("造项目: %v", err)
	}

	// 接入点不存在 → 跳过 down（既有粗分支），直接删登记（软删除）
	if err := s.DeleteComposeProject(p.ID); err != nil {
		t.Fatalf("删除: %v", err)
	}
	var row model.DockerComposeProject
	if err := db.First(&row, p.ID).Error; !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("删除后应查不到: err=%v", err)
	}

	// 不存在 → 业务码
	if err := s.DeleteComposeProject(999); err == nil {
		t.Fatal("删除不存在项目应报错")
	} else {
		wantCtCode(t, "删除不存在项目", err, ErrCodeEpNotFound)
	}

	// 存储故障：表被删后查询段分段码
	if err := db.Migrator().DropTable(&model.DockerComposeProject{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	err := s.DeleteComposeProject(p.ID)
	wantCtCode(t, "表被删后删除", err, ErrCodeCtStore)
}

// TestComposeProjectRepoDirectDB 服务路径被 CLI 依赖阻断的 repo 方法直调：
// 创建/更新内容/列回写/重名计数落库口径 + 表被删后返回原始错误（分段码由 service Wrap 加注）
func TestComposeProjectRepoDirectDB(t *testing.T) {
	_, db := newCtTestBase(t, &model.DockerComposeProject{})
	var r repo.Repo

	p := &model.DockerComposeProject{Name: "repo-app", EndpointID: 2, Content: "c1", Status: model.ComposeStatusUnknown}
	if err := r.CreateComposeProject(db, p); err != nil || p.ID == 0 {
		t.Fatalf("repo 创建: err=%v id=%d", err, p.ID)
	}
	var row model.DockerComposeProject
	if err := db.First(&row, p.ID).Error; err != nil || row.Content != "c1" || row.EndpointID != 2 {
		t.Fatalf("repo 创建落库不符: err=%v row=%+v", err, row)
	}

	if n, err := r.CountComposeProjectByName(db, "repo-app"); err != nil || n != 1 {
		t.Fatalf("重名计数: err=%v n=%d", err, n)
	}

	if err := r.UpdateComposeProjectContent(db, p.ID, "c2"); err != nil {
		t.Fatalf("更新内容: %v", err)
	}
	if err := db.First(&row, p.ID).Error; err != nil || row.Content != "c2" {
		t.Fatalf("内容未落库: err=%v row=%+v", err, row)
	}

	loaded, err := r.FindComposeProject(db, p.ID)
	if err != nil || loaded.Name != "repo-app" {
		t.Fatalf("按 id 查: err=%v loaded=%+v", err, loaded)
	}
	now := time.Now()
	if err := r.UpdateComposeProjectColumns(db, loaded, map[string]any{"status": model.ComposeStatusRunning, "last_op_at": &now}); err != nil {
		t.Fatalf("回写列: %v", err)
	}
	if err := db.First(&row, p.ID).Error; err != nil || row.Status != model.ComposeStatusRunning || row.LastOpAt == nil {
		t.Fatalf("列回写未落库: err=%v row=%+v", err, row)
	}

	// 表被删：repo 返回原始 gorm 错误
	if err := db.Migrator().DropTable(&model.DockerComposeProject{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	if err := r.CreateComposeProject(db, &model.DockerComposeProject{Name: "x"}); err == nil {
		t.Fatal("表被删后 repo 创建应报错")
	}
	if err := r.UpdateComposeProjectContent(db, p.ID, "c3"); err == nil {
		t.Fatal("表被删后 repo 更新应报错")
	}
	if _, err := r.FindComposeProject(db, p.ID); err == nil {
		t.Fatal("表被删后 repo 查询应报错")
	}
}
