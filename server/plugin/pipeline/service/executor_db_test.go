// Package service pipeline：构建执行器「不触发执行」的 DB 路径单测（内存库注入：
// 构建记录创建与构建号递增、停用/不存在拦截、列表与日志查询、属主校验、
// 重启复跑与 webhook 触发）。
// 经 CreateBuild 的用例一律使用零阶段流水线：后台 run goroutine 只做状态/日志落库，
// 不执行任何 SSH/HTTP 步骤；每个用例等待终态后再继续，避免跨用例并发。
package service

import (
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/pipeline/model"
)

// pipelineWithBuildSvc 组装被测构建服务，并把 CreateBuild 内部依赖的定义服务单例
// 指向注入库的实例（用例结束恢复原单例），使其在测试进程内不回退全局库
func pipelineWithBuildSvc(t *testing.T, base serviceBase) *PipelineBuildService {
	t.Helper()
	old := pipelineSvcForBuild
	pipelineSvcForBuild = &PipelineService{base}
	t.Cleanup(func() { pipelineSvcForBuild = old })
	return &PipelineBuildService{base}
}

// pipelineWaitStatus 轮询等待构建到达指定状态（超时 Fatal）
func pipelineWaitStatus(t *testing.T, db *gorm.DB, buildID uint, want string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		var row model.PipelineBuild
		if err := pipelineSession(db).Select("status").First(&row, buildID).Error; err != nil {
			t.Fatalf("查询构建 %d 状态: %v", buildID, err)
		}
		if row.Status == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("构建 %d 未在超时内到达 %s（当前 %s）", buildID, want, row.Status)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// pipelineMustBuild 经服务触发构建（失败直接 Fatal）
func pipelineMustBuild(t *testing.T, s *PipelineBuildService, pipelineID uint, params map[string]string,
	operator string, userID uint, ip string) *model.PipelineBuild {
	t.Helper()
	b, err := s.CreateBuild(pipelineID, params, operator, userID, ip)
	if err != nil {
		t.Fatalf("触发构建: %v", err)
	}
	return b
}

func TestPipelineBuildCreateDB(t *testing.T) {
	base, db := newPipelineTestBase(t,
		&model.Pipeline{}, &model.PipelineStage{}, &model.PipelineStep{},
		&model.PipelineBuild{}, &model.BuildLog{})
	ps := &PipelineService{base}
	bs := pipelineWithBuildSvc(t, base)

	pl := pipelineMustCreate(t, ps, pipelineDef("zero", "")) // 零阶段：后台执行只落状态与日志

	// 构建记录创建：序号/快照/参数/审计字段
	b1 := pipelineMustBuild(t, bs, pl.ID, map[string]string{"env": "prod"}, "op1", 7, "10.0.0.9")
	if b1.ID == 0 || b1.BuildNo != 1 || b1.Status != model.BuildPending ||
		b1.PipelineName != "zero" || b1.Operator != "op1" || b1.UserID != 7 || b1.TriggerIP != "10.0.0.9" {
		t.Fatalf("构建记录字段不符: %+v", b1)
	}
	var row model.PipelineBuild
	if err := pipelineSession(db).First(&row, b1.ID).Error; err != nil || row.Params != `{"env":"prod"}` || row.Snapshot != `{"stages":[]}` {
		t.Fatalf("落库参数/快照不符: err=%v params=%q snap=%q", err, row.Params, row.Snapshot)
	}
	pipelineWaitStatus(t, db, b1.ID, model.BuildSuccess)
	// 阶段进度写回（零阶段为空数组）
	var progRow model.PipelineBuild
	if err := pipelineSession(db).First(&progRow, b1.ID).Error; err != nil || progRow.StageProgress != "[]" {
		t.Fatalf("阶段进度应写回空数组: err=%v progress=%q", err, progRow.StageProgress)
	}

	// 构建号递增 + nil 参数归一为空对象
	b2 := pipelineMustBuild(t, bs, pl.ID, nil, "op1", 7, "")
	if b2.BuildNo != 2 {
		t.Fatalf("构建号应递增为 2: %d", b2.BuildNo)
	}
	pipelineWaitStatus(t, db, b2.ID, model.BuildSuccess)
	var row2 model.PipelineBuild
	if err := pipelineSession(db).First(&row2, b2.ID).Error; err != nil || row2.Params != `{}` {
		t.Fatalf("nil 参数应落空对象: err=%v params=%q", err, row2.Params)
	}

	// 停用流水线不可触发 → 1303，且不新增构建
	// （Enabled 带 gorm default:true，Create 会把零值 false 落成默认 true，须经更新置停用；
	//   CreatePipeline 会置空入参的嵌套 Steps，停用时以全新定义更新）
	dis := pipelineDef("stopped", "")
	dis.Stages = []model.PipelineStage{{Name: "s1", Steps: []model.PipelineStep{mkShellStep("x", "ls")}}}
	pipelineMustCreate(t, ps, dis)
	disUp := pipelineDef("stopped", "",
		model.PipelineStage{Name: "s1", Steps: []model.PipelineStep{mkShellStep("x", "ls")}})
	disUp.ID = dis.ID
	disUp.Enabled = false
	if err := ps.UpdatePipeline(disUp); err != nil {
		t.Fatalf("置停用: %v", err)
	}
	_, err := bs.CreateBuild(dis.ID, nil, "op", 7, "")
	if err == nil {
		t.Fatal("停用流水线触发应报错")
	}
	wantPlCode(t, "停用触发", err, ErrCodePlStructInvalid)
	if n := pipelineCount(t, db, &model.PipelineBuild{}, ""); n != 2 {
		t.Fatalf("停用触发不应新增构建: %d", n)
	}

	// 流水线不存在 → 1304
	_, err = bs.CreateBuild(9999, nil, "op", 7, "")
	if err == nil {
		t.Fatal("触发不存在的流水线应报错")
	}
	wantPlCode(t, "流水线不存在", err, ErrCodePlNotFound)
}

func TestPipelineBuildQueryDB(t *testing.T) {
	base, db := newPipelineTestBase(t,
		&model.Pipeline{}, &model.PipelineStage{}, &model.PipelineStep{},
		&model.PipelineBuild{}, &model.BuildLog{})
	ps := &PipelineService{base}
	bs := pipelineWithBuildSvc(t, base)

	pl := pipelineMustCreate(t, ps, pipelineDef("zero", ""))
	b1 := pipelineMustBuild(t, bs, pl.ID, nil, "alice", 7, "")
	b2 := pipelineMustBuild(t, bs, pl.ID, nil, "alice", 7, "")
	b3 := pipelineMustBuild(t, bs, pl.ID, nil, "bob", 7, "")
	pipelineWaitStatus(t, db, b3.ID, model.BuildSuccess)
	pipelineWaitStatus(t, db, b2.ID, model.BuildSuccess)
	pipelineWaitStatus(t, db, b1.ID, model.BuildSuccess)

	// 列表：无过滤（id 倒序）、分页、状态、属主、operator 模糊、pipelineID
	list, total, err := bs.GetBuildList(0, 0, nil, "", "", 7, true)
	if err != nil || total != 3 || len(list) != 3 || list[0].ID != b3.ID {
		t.Fatalf("超管全量应 3 条且 id 倒序: err=%v total=%d", err, total)
	}
	if list, total, err = bs.GetBuildList(1, 2, nil, "", "", 7, true); err != nil || total != 3 || len(list) != 2 || list[0].ID != b3.ID {
		t.Fatalf("第 1 页 2 条: err=%v total=%d n=%d", err, total, len(list))
	}
	if list, total, err = bs.GetBuildList(2, 2, nil, "", "", 7, true); err != nil || total != 3 || len(list) != 1 || list[0].ID != b1.ID {
		t.Fatalf("第 2 页应剩 1 条（b1）: err=%v total=%d", err, total)
	}
	if _, total, err = bs.GetBuildList(0, 0, nil, model.BuildSuccess, "", 7, true); err != nil || total != 3 {
		t.Fatalf("按终态过滤应 3 条: err=%v total=%d", err, total)
	}
	if _, total, err = bs.GetBuildList(0, 0, nil, model.BuildPending, "", 7, true); err != nil || total != 0 {
		t.Fatalf("按等待中过滤应 0 条: err=%v total=%d", err, total)
	}
	if _, total, err = bs.GetBuildList(0, 0, nil, "", "", 7, false); err != nil || total != 3 {
		t.Fatalf("本人视图应 3 条: err=%v total=%d", err, total)
	}
	if _, total, err = bs.GetBuildList(0, 0, nil, "", "", 8, false); err != nil || total != 0 {
		t.Fatalf("他人非超管视图应 0 条: err=%v total=%d", err, total)
	}
	if _, total, err = bs.GetBuildList(0, 0, nil, "", "ali", 7, true); err != nil || total != 2 {
		t.Fatalf("operator 模糊 ali 应 2 条: err=%v total=%d", err, total)
	}
	if _, total, err = bs.GetBuildList(0, 0, nil, "", "zzz", 7, true); err != nil || total != 0 {
		t.Fatalf("operator 无命中应 0 条: err=%v total=%d", err, total)
	}
	pid := pl.ID
	if _, total, err = bs.GetBuildList(0, 0, &pid, "", "", 7, true); err != nil || total != 3 {
		t.Fatalf("按流水线过滤应 3 条: err=%v total=%d", err, total)
	}
	other := pl.ID + 999
	if _, total, err = bs.GetBuildList(0, 0, &other, "", "", 7, true); err != nil || total != 0 {
		t.Fatalf("按不存在流水线过滤应 0 条: err=%v total=%d", err, total)
	}

	// 直插一条不经 CreateBuild 的构建（无后台执行、无日志）
	manual := &model.PipelineBuild{PipelineID: pl.ID, BuildNo: 9, Status: model.BuildSuccess, Operator: "manual"}
	if err := pipelineSession(db).Create(manual).Error; err != nil {
		t.Fatalf("直插构建: %v", err)
	}
	if logs, total, err := bs.GetBuildLogs(manual.ID, 0, 0); err != nil || total != 0 || len(logs) != 0 {
		t.Fatalf("无日志构建应为空: err=%v total=%d", err, total)
	}

	// 日志查询：升序、分页、增量（零阶段构建恰 2 条：启动 + 结束）
	logs, total, err := bs.GetBuildLogs(b1.ID, 0, 0)
	if err != nil || total != 2 || len(logs) != 2 || logs[0].ID >= logs[1].ID {
		t.Fatalf("日志应 2 条且升序: err=%v total=%d", err, total)
	}
	if logs[0].Content != "构建结束：成功" && logs[1].Content != "构建结束：成功" {
		t.Fatalf("应含结束日志: %+v", logs)
	}
	page1, _, err := bs.GetBuildLogs(b1.ID, 1, 1)
	if err != nil || len(page1) != 1 {
		t.Fatalf("日志第 1 页: err=%v n=%d", err, len(page1))
	}
	page2, _, err := bs.GetBuildLogs(b1.ID, 2, 1)
	if err != nil || len(page2) != 1 || page1[0].ID >= page2[0].ID {
		t.Fatalf("日志翻页应升序推进: err=%v p1=%d p2=%d", err, page1[0].ID, page2[0].ID)
	}
	after, err := bs.GetBuildLogsAfter(b1.ID, page1[0].ID)
	if err != nil || len(after) != 1 || after[0].ID <= page1[0].ID {
		t.Fatalf("增量应返回其后 1 条: err=%v n=%d", err, len(after))
	}

	// 状态快照：终态命中 / 不存在为存储错误
	if st, err := bs.GetBuildStatus(b1.ID); err != nil || st != model.BuildSuccess {
		t.Fatalf("状态快照应成功: err=%v st=%q", err, st)
	}
	_, err = bs.GetBuildStatus(99999)
	if err == nil {
		t.Fatal("状态快照不存在应报错")
	}
	wantPlCode(t, "状态不存在", err, ErrCodePlStore)

	// 属主校验：超管放行、本人放行、他人 1304
	if err := bs.CheckBuildOwner(b1.ID, 8, true); err != nil {
		t.Fatalf("超管应放行: %v", err)
	}
	if err := bs.CheckBuildOwner(b1.ID, 7, false); err != nil {
		t.Fatalf("本人应放行: %v", err)
	}
	err = bs.CheckBuildOwner(b1.ID, 8, false)
	if err == nil {
		t.Fatal("他人应拒绝")
	}
	wantPlCode(t, "他人访问", err, ErrCodePlNotFound)
}

func TestPipelineBuildRestartWebhookDB(t *testing.T) {
	base, db := newPipelineTestBase(t,
		&model.Pipeline{}, &model.PipelineStage{}, &model.PipelineStep{},
		&model.PipelineBuild{}, &model.BuildLog{})
	ps := &PipelineService{base}
	bs := pipelineWithBuildSvc(t, base)

	pl := pipelineMustCreate(t, ps, pipelineDef("zero", ""))
	b1 := pipelineMustBuild(t, bs, pl.ID, map[string]string{"k": "v"}, "op1", 7, "1.1.1.1")
	pipelineWaitStatus(t, db, b1.ID, model.BuildSuccess)

	// 重启复跑：复用原参数、新序号、留痕日志
	b2, err := bs.RestartBuild(b1.ID, "op2", 8, "2.2.2.2")
	if err != nil {
		t.Fatalf("重启复跑: %v", err)
	}
	if b2.ID == b1.ID || b2.BuildNo != 2 || b2.Params != b1.Params || b2.PipelineID != pl.ID || b2.Operator != "op2" {
		t.Fatalf("重启构建字段不符: %+v", b2)
	}
	var rlog model.BuildLog
	if err := pipelineSession(db).Where("build_id = ? AND content LIKE ?", b2.ID, "复用构建 #1 参数重跑%").First(&rlog).Error; err != nil {
		t.Fatalf("重启应留痕日志: %v", err)
	}
	pipelineWaitStatus(t, db, b2.ID, model.BuildSuccess)

	// 重启不存在的构建 → 1304
	_, err = bs.RestartBuild(9999, "op", 7, "")
	if err == nil {
		t.Fatal("重启不存在的构建应报错")
	}
	wantPlCode(t, "重启不存在", err, ErrCodePlNotFound)

	// webhook：空令牌 / 错令牌 → 1304（404 语义）
	_, err = bs.WebhookTrigger("", nil, "")
	if err == nil {
		t.Fatal("空令牌应报错")
	}
	wantPlCode(t, "空令牌", err, ErrCodePlNotFound)
	_, err = bs.WebhookTrigger("nope", nil, "")
	if err == nil {
		t.Fatal("错令牌应报错")
	}
	wantPlCode(t, "错令牌", err, ErrCodePlNotFound)

	// 有效令牌（须 webhook 开启且流水线启用）：创建构建并审计来源
	plw := pipelineDef("hooked", "")
	plw.WebhookEnabled = true
	plw.WebhookToken = "tok-123"
	pipelineMustCreate(t, ps, plw)
	bw, err := bs.WebhookTrigger("tok-123", nil, "9.9.9.9")
	if err != nil {
		t.Fatalf("webhook 触发: %v", err)
	}
	if bw.PipelineID != plw.ID || bw.BuildNo != 1 || bw.Operator != "webhook" || bw.TriggerIP != "9.9.9.9" {
		t.Fatalf("webhook 构建字段不符: %+v", bw)
	}
	pipelineWaitStatus(t, db, bw.ID, model.BuildSuccess)

	// 停用流水线的令牌 → 1304（同上，停用须经更新落库）
	pld := pipelineDef("hooked-off", "")
	pld.WebhookEnabled = true
	pld.WebhookToken = "tok-off"
	pld.Stages = []model.PipelineStage{{Name: "s1", Steps: []model.PipelineStep{mkShellStep("x", "ls")}}}
	pipelineMustCreate(t, ps, pld)
	pldUp := pipelineDef("hooked-off", "",
		model.PipelineStage{Name: "s1", Steps: []model.PipelineStep{mkShellStep("x", "ls")}})
	pldUp.ID = pld.ID
	pldUp.WebhookEnabled = true
	pldUp.WebhookToken = "tok-off"
	pldUp.Enabled = false
	if err := ps.UpdatePipeline(pldUp); err != nil {
		t.Fatalf("置停用: %v", err)
	}
	_, err = bs.WebhookTrigger("tok-off", nil, "")
	if err == nil {
		t.Fatal("停用流水线的令牌应报错")
	}
	wantPlCode(t, "停用令牌", err, ErrCodePlNotFound)
}

func TestPipelineBuildLogAppendDB(t *testing.T) {
	base, db := newPipelineTestBase(t, &model.PipelineBuild{}, &model.BuildLog{})
	bs := &PipelineBuildService{base}

	// 直插构建（不经 CreateBuild，避免后台执行）
	m := &model.PipelineBuild{PipelineID: 1, BuildNo: 1, Status: model.BuildRunning, Operator: "t"}
	if err := pipelineSession(db).Create(m).Error; err != nil {
		t.Fatalf("直插构建: %v", err)
	}

	// appendLog 常规落库
	bs.appendLog(m.ID, "s1", "p1", model.LogStdout, "hello 日志")
	var row model.BuildLog
	if err := pipelineSession(db).Where("build_id = ?", m.ID).First(&row).Error; err != nil ||
		row.StageName != "s1" || row.StepName != "p1" || row.Level != model.LogStdout || row.Content != "hello 日志" {
		t.Fatalf("日志应原样落库: err=%v row=%+v", err, row)
	}

	// 超长按 UTF-8 边界截断 16KB
	long := strings.Repeat("x", 20*1024)
	bs.appendLog(m.ID, "", "", model.LogSystem, long)
	var longRow model.BuildLog
	if err := pipelineSession(db).Where("build_id = ? AND level = ?", m.ID, model.LogSystem).First(&longRow).Error; err != nil {
		t.Fatalf("查超长日志: %v", err)
	}
	if !strings.HasSuffix(longRow.Content, "\n…(截断)") || len(longRow.Content) != 16*1024+len("\n…(截断)") {
		t.Fatalf("超长日志应截断到 16KB+标记: len=%d", len(longRow.Content))
	}
}

// TestPipelineRenderVars 参数替换（纯逻辑锚点）：{{key}} 替换、未知占位与空键保持原样
func TestPipelineRenderVars(t *testing.T) {
	got := renderVars("echo {{env}} && echo {{env}}-{{miss}}-{{}}", map[string]string{"env": "prod", "": "x"})
	if got != "echo prod && echo prod-{{miss}}-{{}}" {
		t.Fatalf("参数替换不符: %q", got)
	}
	if renderVars("plain", nil) != "plain" {
		t.Fatal("无参数应原样返回")
	}
}
