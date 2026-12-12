// Package service pipeline：流水线定义 DB 路径单测（内存库注入：CRUD 各错误码、
// 三层嵌套事务整体替换与失败回滚、列表/详情/删除、启用停用与令牌保留）。
package service

import (
	"fmt"
	"testing"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/global"
	"github.com/hequan2017/new-ops/server/plugin/pipeline/model"
)

// pipelineDef 组装一个启用中的合法定义（名称 + 描述 + 阶段）
func pipelineDef(name, desc string, stages ...model.PipelineStage) *model.Pipeline {
	return &model.Pipeline{Name: name, Description: desc, Enabled: true, Stages: stages}
}

// pipelineSession 直连查询取全新会话（根 *gorm.DB 上重复执行 finisher 会串用上一次的条件）
func pipelineSession(db *gorm.DB) *gorm.DB {
	return db.Session(&gorm.Session{NewDB: true})
}

// pipelineMustCreate 经服务创建定义（失败直接 Fatal）
func pipelineMustCreate(t *testing.T, s *PipelineService, p *model.Pipeline) *model.Pipeline {
	t.Helper()
	if err := s.CreatePipeline(p); err != nil {
		t.Fatalf("创建流水线 %s: %v", p.Name, err)
	}
	return p
}

// pipelineCount 统计表行数（默认作用域，排除软删；query 为空串表示不过滤）
func pipelineCount(t *testing.T, db *gorm.DB, dest any, query string, args ...any) int64 {
	t.Helper()
	q := pipelineSession(db).Model(dest)
	if query != "" {
		q = q.Where(query, args...)
	}
	var n int64
	if err := q.Count(&n).Error; err != nil {
		t.Fatalf("统计行数: %v", err)
	}
	return n
}

// pipelineStageIDs 取流水线现有阶段的 ID 集合（按 sort 升序）
func pipelineStageIDs(t *testing.T, db *gorm.DB, pipelineID uint) []uint {
	t.Helper()
	var ids []uint
	if err := pipelineSession(db).Model(&model.PipelineStage{}).Where("pipeline_id = ?", pipelineID).
		Order("sort ASC").Pluck("id", &ids).Error; err != nil {
		t.Fatalf("取阶段ID: %v", err)
	}
	return ids
}

func TestPipelineCreateDB(t *testing.T) {
	base, db := newPipelineTestBase(t, &model.Pipeline{}, &model.PipelineStage{}, &model.PipelineStep{})
	s := &PipelineService{base}

	// 名称必填 → 1301
	err := s.CreatePipeline(&model.Pipeline{})
	if err == nil {
		t.Fatal("缺名称应报错")
	}
	wantPlCode(t, "缺名称", err, ErrCodePlNameRequired)

	// 结构非法（启用 cron 但缺表达式）→ 1303
	err = s.CreatePipeline(&model.Pipeline{Name: "x", CronEnabled: true})
	if err == nil {
		t.Fatal("cron 缺表达式应报错")
	}
	wantPlCode(t, "cron缺表达式", err, ErrCodePlStructInvalid)

	// 成功：嵌套落库 + Sort 归一 + 步骤归属阶段
	p := pipelineMustCreate(t, s, pipelineDef("deploy-web", "web 部署",
		model.PipelineStage{Name: "build", Steps: []model.PipelineStep{
			mkShellStep("go build", "go build ./..."), mkShellStep("vet", "go vet ./..."),
		}},
		model.PipelineStage{Name: "notify", Steps: []model.PipelineStep{mkShellStep("hook", "curl hook")}},
	))
	if p.ID == 0 {
		t.Fatal("应回填自增ID")
	}
	if n := pipelineCount(t, db, &model.PipelineStage{}, "pipeline_id = ?", p.ID); n != 2 {
		t.Fatalf("应落 2 个阶段，实际 %d", n)
	}
	if n := pipelineCount(t, db, &model.PipelineStep{}, ""); n != 3 {
		t.Fatalf("应落 3 个步骤，实际 %d", n)
	}
	var stages []model.PipelineStage
	if err := pipelineSession(db).Where("pipeline_id = ?", p.ID).Order("sort ASC").Find(&stages).Error; err != nil {
		t.Fatalf("查阶段: %v", err)
	}
	if stages[0].Name != "build" || stages[0].Sort != 1 || stages[1].Name != "notify" || stages[1].Sort != 2 {
		t.Fatalf("阶段 Sort 应按下标归一: %+v", stages)
	}
	var steps []model.PipelineStep
	if err := pipelineSession(db).Where("stage_id = ?", stages[0].ID).Order("sort ASC").Find(&steps).Error; err != nil {
		t.Fatalf("查步骤: %v", err)
	}
	if len(steps) != 2 || steps[0].Name != "go build" || steps[0].Sort != 1 || steps[1].Sort != 2 {
		t.Fatalf("步骤应归属阶段且 Sort 归一: %+v", steps)
	}
	// 未开启 webhook → 不生成令牌
	var row model.Pipeline
	if err := pipelineSession(db).First(&row, p.ID).Error; err != nil || row.WebhookToken != "" {
		t.Fatalf("未开启 webhook 不应有令牌: err=%v token=%q", err, row.WebhookToken)
	}

	// 重复名称 → 1302
	err = s.CreatePipeline(pipelineDef("deploy-web", ""))
	if err == nil {
		t.Fatal("重名应报错")
	}
	wantPlCode(t, "重名", err, ErrCodePlDuplicate)

	// 开启 webhook 且未带令牌 → 自动生成 32 位令牌
	pw := pipelineDef("with-hook", "")
	pw.WebhookEnabled = true
	pipelineMustCreate(t, s, pw)
	var tokRow model.Pipeline
	if err := pipelineSession(db).First(&tokRow, pw.ID).Error; err != nil || len(tokRow.WebhookToken) != 32 {
		t.Fatalf("应自动生成 32 位令牌: err=%v token=%q", err, tokRow.WebhookToken)
	}
	// 带令牌开启 → 原样保留
	pw2 := pipelineDef("with-hook2", "")
	pw2.WebhookEnabled = true
	pw2.WebhookToken = "my-token"
	pipelineMustCreate(t, s, pw2)
	var tok2Row model.Pipeline
	if err := pipelineSession(db).First(&tok2Row, pw2.ID).Error; err != nil || tok2Row.WebhookToken != "my-token" {
		t.Fatalf("已有令牌应保留: err=%v token=%q", err, tok2Row.WebhookToken)
	}
}

func TestPipelineUpdateReplaceDB(t *testing.T) {
	base, db := newPipelineTestBase(t, &model.Pipeline{}, &model.PipelineStage{}, &model.PipelineStep{})
	s := &PipelineService{base}

	p := pipelineMustCreate(t, s, pipelineDef("svc", "服务",
		model.PipelineStage{Name: "a", Steps: []model.PipelineStep{mkShellStep("a1", "ls"), mkShellStep("a2", "ls")}},
		model.PipelineStage{Name: "b", Steps: []model.PipelineStep{mkShellStep("b1", "ls")}},
	))
	oldIDs := pipelineStageIDs(t, db, p.ID)
	if len(oldIDs) != 2 {
		t.Fatalf("初始应 2 个阶段: %v", oldIDs)
	}

	// ID 必填 → 1301
	err := s.UpdatePipeline(&model.Pipeline{Name: "svc"})
	if err == nil {
		t.Fatal("缺ID应报错")
	}
	wantPlCode(t, "缺ID", err, ErrCodePlNameRequired)

	// 结构非法（启用 cron 缺表达式）→ 1303
	err = s.UpdatePipeline(&model.Pipeline{GVA_MODEL: global.GVA_MODEL{ID: p.ID}, Name: "svc", CronEnabled: true})
	if err == nil {
		t.Fatal("cron 缺表达式应报错")
	}
	wantPlCode(t, "cron缺表达式", err, ErrCodePlStructInvalid)

	// 重名（排除自身后命中他人）→ 1302
	p2 := pipelineMustCreate(t, s, pipelineDef("svc2", "",
		model.PipelineStage{Name: "c", Steps: []model.PipelineStep{mkShellStep("c1", "ls")}},
	))
	err = s.UpdatePipeline(&model.Pipeline{GVA_MODEL: global.GVA_MODEL{ID: p2.ID}, Name: "svc",
		Stages: []model.PipelineStage{{Name: "c", Steps: []model.PipelineStep{mkShellStep("c1", "ls")}}}})
	if err == nil {
		t.Fatal("与他人重名应报错")
	}
	wantPlCode(t, "重名", err, ErrCodePlDuplicate)

	// 不存在 → 1304（且不留任何阶段）
	err = s.UpdatePipeline(&model.Pipeline{GVA_MODEL: global.GVA_MODEL{ID: 9999}, Name: "ghost",
		Stages: []model.PipelineStage{{Name: "g", Steps: []model.PipelineStep{mkShellStep("g1", "ls")}}}})
	if err == nil {
		t.Fatal("更新不存在的流水线应报错")
	}
	wantPlCode(t, "不存在", err, ErrCodePlNotFound)
	if n := pipelineCount(t, db, &model.PipelineStage{}, "pipeline_id = ?", 9999); n != 0 {
		t.Fatalf("不存在的流水线不应有阶段: %d", n)
	}

	// 成功：三层嵌套整体替换 + 停用 + 令牌保留
	nu := pipelineDef("svc-renamed", "新描述",
		model.PipelineStage{Name: "c", Steps: []model.PipelineStep{mkShellStep("c1", "ls")}},
		model.PipelineStage{Name: "d", Steps: []model.PipelineStep{mkShellStep("d1", "ls"), mkShellStep("d2", "ls")}},
	)
	nu.ID = p.ID
	nu.Enabled = false
	nu.WebhookEnabled = true
	nu.WebhookToken = "keep-tok"
	if err := s.UpdatePipeline(nu); err != nil {
		t.Fatalf("整体替换更新: %v", err)
	}
	newIDs := pipelineStageIDs(t, db, p.ID)
	if len(newIDs) != 2 || newIDs[0] == oldIDs[0] || newIDs[1] == oldIDs[1] {
		t.Fatalf("阶段应被整体替换（旧 %v 新 %v）", oldIDs, newIDs)
	}
	var steps []model.PipelineStep
	if err := pipelineSession(db).Where("stage_id = ?", newIDs[1]).Order("sort ASC").Find(&steps).Error; err != nil {
		t.Fatalf("查新步骤: %v", err)
	}
	if len(steps) != 2 || steps[0].Name != "d1" || steps[1].Name != "d2" {
		t.Fatalf("新阶段步骤应整体落库: %+v", steps)
	}
	var row model.Pipeline
	if err := pipelineSession(db).First(&row, p.ID).Error; err != nil {
		t.Fatalf("查定义: %v", err)
	}
	if row.Name != "svc-renamed" || row.Enabled || row.WebhookToken != "keep-tok" || row.Description != "新描述" {
		t.Fatalf("定义列应更新: %+v", row)
	}
	// 旧步骤应随旧阶段一并被清掉（默认作用域计数）
	if n := pipelineCount(t, db, &model.PipelineStep{}, "stage_id = ?", oldIDs[0]); n != 0 {
		t.Fatalf("旧阶段步骤应清理: %d", n)
	}
}

func TestPipelineUpdateRollbackDB(t *testing.T) {
	base, db := newPipelineTestBase(t, &model.Pipeline{}, &model.PipelineStage{}, &model.PipelineStep{})
	s := &PipelineService{base}

	p := pipelineMustCreate(t, s, pipelineDef("svc", "",
		model.PipelineStage{Name: "a", Steps: []model.PipelineStep{mkShellStep("orig", "ls")}},
	))
	oldIDs := pipelineStageIDs(t, db, p.ID)

	// 注入批量步骤落库失败（命中标记名的批量步骤 Create 即报错）
	if err := db.Callback().Create().Before("gorm:create").Register("pipeline_test_fail_steps",
		func(tx *gorm.DB) {
			if steps, ok := tx.Statement.Dest.(*[]model.PipelineStep); ok &&
				len(*steps) > 0 && (*steps)[0].Name == "___fail___" {
				tx.AddError(fmt.Errorf("注入的批量步骤落库失败"))
			}
		}); err != nil {
		t.Fatalf("注册回调: %v", err)
	}

	// 更新为两阶段（第二阶段批量步骤带失败标记）→ 存储错误 1305
	bad := pipelineDef("svc-new", "",
		model.PipelineStage{Name: "a2", Steps: []model.PipelineStep{mkShellStep("x", "ls")}},
		model.PipelineStage{Name: "b2", Steps: []model.PipelineStep{mkShellStep("___fail___", "ls"), mkShellStep("y", "ls")}},
	)
	bad.ID = p.ID
	err := s.UpdatePipeline(bad)
	if err == nil {
		t.Fatal("注入失败后更新应报错")
	}
	wantPlCode(t, "注入失败", err, ErrCodePlStore)

	// 回滚不留半截：定义行、旧阶段、旧步骤全部原样
	var row model.Pipeline
	if err := pipelineSession(db).First(&row, p.ID).Error; err != nil || row.Name != "svc" {
		t.Fatalf("定义行应回滚: err=%v row=%+v", err, row)
	}
	if ids := pipelineStageIDs(t, db, p.ID); len(ids) != 1 || ids[0] != oldIDs[0] {
		t.Fatalf("应只保留旧阶段（旧 %v 实际 %v）", oldIDs, ids)
	}
	var step model.PipelineStep
	if err := pipelineSession(db).Where("stage_id = ?", oldIDs[0]).First(&step).Error; err != nil || step.Name != "orig" {
		t.Fatalf("旧步骤应原样保留: err=%v step=%+v", err, step)
	}
}

func TestPipelineListDetailDeleteDB(t *testing.T) {
	base, db := newPipelineTestBase(t, &model.Pipeline{}, &model.PipelineStage{}, &model.PipelineStep{})
	s := &PipelineService{base}

	p1 := pipelineMustCreate(t, s, pipelineDef("deploy-api", "api 部署",
		model.PipelineStage{Name: "a", Steps: []model.PipelineStep{mkShellStep("a1", "ls")}},
	))
	p2 := pipelineMustCreate(t, s, pipelineDef("deploy-web", "web 部署",
		model.PipelineStage{Name: "b", Steps: []model.PipelineStep{mkShellStep("b1", "ls")}},
		model.PipelineStage{Name: "c", Steps: []model.PipelineStep{mkShellStep("c1", "ls")}},
	))
	p3 := pipelineMustCreate(t, s, pipelineDef("cron-job", "跑批任务",
		model.PipelineStage{Name: "d", Steps: []model.PipelineStep{mkShellStep("d1", "ls")}},
	))

	// 列表：keyword 命中名称（id 倒序）与描述
	list, err := s.GetPipelineList("deploy")
	if err != nil || len(list) != 2 || list[0].ID != p2.ID || list[1].ID != p1.ID {
		t.Fatalf("deploy 应命中 2 条且 id 倒序: err=%v n=%d", err, len(list))
	}
	if list, err = s.GetPipelineList("跑批"); err != nil || len(list) != 1 || list[0].ID != p3.ID {
		t.Fatalf("描述匹配应命中跑批: err=%v n=%d", err, len(list))
	}
	if list, err = s.GetPipelineList(""); err != nil || len(list) != 3 {
		t.Fatalf("不过滤应 3 条: err=%v n=%d", err, len(list))
	}
	if list, err = s.GetPipelineList("nope"); err != nil || len(list) != 0 {
		t.Fatalf("无命中应为空: err=%v n=%d", err, len(list))
	}
	// 列表预载嵌套定义
	list, err = s.GetPipelineList("deploy-web")
	if err != nil || len(list) != 1 || len(list[0].Stages) != 2 || len(list[0].Stages[1].Steps) != 1 {
		t.Fatalf("列表应预载嵌套定义: err=%v n=%d", err, len(list))
	}

	// 详情：嵌套预载且阶段/步骤按 Sort 升序
	d, err := s.GetPipelineDetail(p2.ID)
	if err != nil {
		t.Fatalf("详情: %v", err)
	}
	if len(d.Stages) != 2 || d.Stages[0].Name != "b" || d.Stages[0].Sort != 1 ||
		len(d.Stages[0].Steps) != 1 || d.Stages[0].Steps[0].Sort != 1 {
		t.Fatalf("详情嵌套应按 Sort 升序: %+v", d.Stages)
	}
	// 详情不存在 → 1304
	_, err = s.GetPipelineDetail(9999)
	if err == nil {
		t.Fatal("详情不存在应报错")
	}
	wantPlCode(t, "详情不存在", err, ErrCodePlNotFound)

	// 删除：定义摘除 + 级联清阶段/步骤
	if err := s.DeletePipeline(p1.ID); err != nil {
		t.Fatalf("删除: %v", err)
	}
	_, err = s.GetPipelineDetail(p1.ID)
	wantPlCode(t, "删除后详情", err, ErrCodePlNotFound)
	if n := pipelineCount(t, db, &model.PipelineStage{}, "pipeline_id = ?", p1.ID); n != 0 {
		t.Fatalf("删除后不应有阶段: %d", n)
	}
	if n := pipelineCount(t, db, &model.PipelineStep{}, ""); n != 3 {
		t.Fatalf("删除后仅剩 p2(2)+p3(1) 共 3 个步骤: %d", n)
	}
	if list, err = s.GetPipelineList(""); err != nil || len(list) != 2 {
		t.Fatalf("删除后列表应 2 条: err=%v n=%d", err, len(list))
	}
}
