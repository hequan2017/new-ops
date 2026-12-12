// Package service job：脚本库与变量组 DB 路径单测（data.OpenMemory 内存库注入：
// 脚本 CRUD 全码段与版本归档联动、列表过滤与引用计数聚合、变量组 CRUD 与被引用不可删、
// 缺表自然触发存储码 1215）
package service

import (
	"errors"
	"testing"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/job/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestJobScriptDB 脚本库主流程（内存库）
func TestJobScriptDB(t *testing.T) {
	base, db := newJobTestBase(t, &model.JobScript{}, &model.JobScriptVersion{}, &model.JobExecRecord{})
	s := &ScriptService{base}

	// 名称必填 1201 / 语言非法 1203
	if err := s.CreateScript(&model.JobScript{Language: "shell"}, "op"); errx.CodeOf(err) != ErrCodeScriptNameRequired {
		t.Fatalf("缺名称应 1201，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if err := s.CreateScript(&model.JobScript{Name: "x", Language: "batch"}, "op"); errx.CodeOf(err) != ErrCodeScriptLangInvalid {
		t.Fatalf("非法语言应 1203，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 创建落库：版本 1 + 版本表归档
	sc := &model.JobScript{Name: "df-check", Language: "shell", Content: "df -h"}
	if err := s.CreateScript(sc, "alice"); err != nil {
		t.Fatalf("创建脚本: %v", err)
	}
	if sc.Version != 1 || sc.ID == 0 {
		t.Fatalf("创建后应版本 1: %+v", sc)
	}
	var ver model.JobScriptVersion
	if err := db.Where("script_id = ?", sc.ID).First(&ver).Error; err != nil || ver.Version != 1 || ver.Content != "df -h" || ver.Operator != "alice" {
		t.Fatalf("初始版本应归档: err=%v ver=%+v", err, ver)
	}

	// 重名 1202
	if err := s.CreateScript(&model.JobScript{Name: "df-check", Language: "shell"}, "op"); errx.CodeOf(err) != ErrCodeScriptDuplicate {
		t.Fatalf("重名应 1202，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 更新：不存在 1204
	ghost := &model.JobScript{Name: "ghost", Language: "shell"}
	ghost.ID = 999
	if err := s.UpdateScript(ghost, "op"); errx.CodeOf(err) != ErrCodeScriptNotFound {
		t.Fatalf("更新不存在应 1204，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 更新：内容变更 → 版本递增并归档
	upd := &model.JobScript{Name: "df-check", Language: "python", Content: "df -h | tail -1", Notes: "根分区"}
	upd.ID = sc.ID
	if err := s.UpdateScript(upd, "bob"); err != nil {
		t.Fatalf("更新脚本: %v", err)
	}
	var row model.JobScript
	if err := db.First(&row, sc.ID).Error; err != nil || row.Version != 2 || row.Language != "python" || row.Notes != "根分区" {
		t.Fatalf("更新应落库: err=%v row=%+v", err, row)
	}
	var vers []*model.JobScriptVersion
	if err := db.Where("script_id = ?", sc.ID).Order("version ASC").Find(&vers).Error; err != nil || len(vers) != 2 || vers[1].Version != 2 || vers[1].Operator != "bob" {
		t.Fatalf("更新应归档新版本: err=%v vers=%+v", err, vers)
	}

	// 更新：同名保留自身不算重名（排除自身ID），版本继续递增
	same := &model.JobScript{Name: "df-check", Language: "python", Content: "x"}
	same.ID = sc.ID
	if err := s.UpdateScript(same, "op"); err != nil {
		t.Fatalf("同名更新不应报重名: %v", err)
	}

	// 造第二个脚本 + 批次引用（引用计数聚合）
	sc2 := &model.JobScript{Name: "free-check", Language: "shell", Content: "free -m"}
	if err := s.CreateScript(sc2, "op"); err != nil {
		t.Fatalf("创建脚本2: %v", err)
	}
	rec := model.JobExecRecord{ScriptID: &sc.ID, Status: model.ExecStatusFinished}
	if err := db.Create(&rec).Error; err != nil {
		t.Fatalf("造批次: %v", err)
	}

	// 列表：id 倒序 + 引用计数
	list, err := s.GetScriptList("", "")
	if err != nil || len(list) != 2 {
		t.Fatalf("全量列表应 2 条: err=%v n=%d", err, len(list))
	}
	if list[0].ID != sc2.ID {
		t.Fatalf("列表应 id 倒序: %+v", list)
	}
	byID := map[uint]*model.JobScript{}
	for _, it := range list {
		byID[it.ID] = it
	}
	if byID[sc.ID].UseCount != 1 || byID[sc2.ID].UseCount != 0 {
		t.Fatalf("引用计数错误: sc=%d sc2=%d", byID[sc.ID].UseCount, byID[sc2.ID].UseCount)
	}
	// keyword / language 过滤
	if kw, err := s.GetScriptList("free", ""); err != nil || len(kw) != 1 || kw[0].ID != sc2.ID {
		t.Fatalf("keyword 过滤: err=%v n=%d", err, len(kw))
	}
	if lang, err := s.GetScriptList("", "python"); err != nil || len(lang) != 1 || lang[0].ID != sc.ID {
		t.Fatalf("language 过滤: err=%v n=%d", err, len(lang))
	}

	// 版本列表：新→旧（此时 sc 已有 v1/v2/v3 三版）
	vlist, err := s.GetScriptVersions(sc.ID)
	if err != nil || len(vlist) != 3 || vlist[0].Version != 3 || vlist[2].Version != 1 {
		t.Fatalf("版本列表应新→旧: err=%v list=%+v", err, vlist)
	}

	// 删除：联动清版本表；重复删除幂等不报错（0 行）
	if err := s.DeleteScript(sc2.ID); err != nil {
		t.Fatalf("删除脚本: %v", err)
	}
	if err := s.DeleteScript(sc2.ID); err != nil {
		t.Fatalf("重复删除应幂等不报错: %v", err)
	}
	var n int64
	db.Model(&model.JobScriptVersion{}).Where("script_id = ?", sc2.ID).Count(&n)
	if n != 0 {
		t.Fatalf("删除应联动清版本表: %d", n)
	}
}

// TestJobScriptStoreErrDB 缺表自然触发存储码 1215（主流程读写错误经 errx.Wrap 携带分段码）
func TestJobScriptStoreErrDB(t *testing.T) {
	base, _ := newJobTestBase(t, &model.JobScript{}) // 只迁移主表：版本表缺失
	s := &ScriptService{base}
	if err := s.CreateScript(&model.JobScript{Name: "x", Language: "shell", Content: "y"}, "op"); errx.CodeOf(err) != ErrCodeJobStore {
		t.Fatalf("版本表缺失应 1215，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.GetScriptVersions(1); errx.CodeOf(err) != ErrCodeJobStore {
		t.Fatalf("版本表缺失查询应 1215，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}

// TestJobVarGroupDB 变量组主流程（内存库）：CRUD + 被执行批次引用不可删
func TestJobVarGroupDB(t *testing.T) {
	base, db := newJobTestBase(t, &model.JobVariableGroup{}, &model.JobExecRecord{})
	s := &VariableGroupService{base}

	// 名称必填 1205 / 变量 JSON 非法 1207
	if err := s.CreateVariableGroup(&model.JobVariableGroup{Variables: "[]"}); errx.CodeOf(err) != ErrCodeVarGroupRequired {
		t.Fatalf("缺名称应 1205，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if err := s.CreateVariableGroup(&model.JobVariableGroup{Name: "bad", Variables: "{not-json"}); errx.CodeOf(err) != ErrCodeVariablesInvalid {
		t.Fatalf("非法 JSON 应 1207，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 创建落库 + 重名 1206
	vg := &model.JobVariableGroup{Name: "web-params", Variables: `[{"key":"port","value":"8080"}]`}
	if err := s.CreateVariableGroup(vg); err != nil || vg.ID == 0 {
		t.Fatalf("创建变量组: err=%v id=%d", err, vg.ID)
	}
	var row model.JobVariableGroup
	if err := db.First(&row, vg.ID).Error; err != nil || row.Variables != `[{"key":"port","value":"8080"}]` {
		t.Fatalf("变量组应落库: err=%v row=%+v", err, row)
	}
	if err := s.CreateVariableGroup(&model.JobVariableGroup{Name: "web-params"}); errx.CodeOf(err) != ErrCodeVarGroupDuplicate {
		t.Fatalf("重名应 1206，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 更新：ID/名称必填 1205、非法 JSON 1207、改名撞他人 1206、正常更新落库
	if err := s.UpdateVariableGroup(&model.JobVariableGroup{Variables: "[]"}); errx.CodeOf(err) != ErrCodeVarGroupRequired {
		t.Fatalf("缺ID/名称应 1205，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	badJSON := &model.JobVariableGroup{Name: "web-params", Variables: "{bad"}
	badJSON.ID = vg.ID
	if err := s.UpdateVariableGroup(badJSON); errx.CodeOf(err) != ErrCodeVariablesInvalid {
		t.Fatalf("更新非法 JSON 应 1207，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	vg2 := &model.JobVariableGroup{Name: "db-params"}
	if err := s.CreateVariableGroup(vg2); err != nil {
		t.Fatalf("创建变量组2: %v", err)
	}
	clash := &model.JobVariableGroup{Name: "web-params"}
	clash.ID = vg2.ID
	if err := s.UpdateVariableGroup(clash); errx.CodeOf(err) != ErrCodeVarGroupDuplicate {
		t.Fatalf("改名撞既有应 1206，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	updVG := &model.JobVariableGroup{Name: "web-params", Variables: `[{"key":"port","value":"9090"}]`, Notes: "改端口"}
	updVG.ID = vg.ID
	if err := s.UpdateVariableGroup(updVG); err != nil {
		t.Fatalf("更新变量组: %v", err)
	}
	if err := db.First(&row, vg.ID).Error; err != nil || row.Notes != "改端口" || row.Variables != `[{"key":"port","value":"9090"}]` {
		t.Fatalf("更新应落库: err=%v row=%+v", err, row)
	}

	// 列表：keyword 过滤
	if list, err := s.GetVariableGroupList(""); err != nil || len(list) != 2 {
		t.Fatalf("全量列表应 2 条: err=%v n=%d", err, len(list))
	}
	if list, err := s.GetVariableGroupList("db"); err != nil || len(list) != 1 || list[0].ID != vg2.ID {
		t.Fatalf("keyword 过滤: err=%v n=%d", err, len(list))
	}

	// 删除：被批次引用拒绝 1208；未引用可删
	ref := model.JobExecRecord{VariableGroupID: &vg.ID, Status: model.ExecStatusFinished}
	if err := db.Create(&ref).Error; err != nil {
		t.Fatalf("造引用批次: %v", err)
	}
	if err := s.DeleteVariableGroup(vg.ID); errx.CodeOf(err) != ErrCodeVarGroupInUse {
		t.Fatalf("被引用应 1208，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if err := s.DeleteVariableGroup(vg2.ID); err != nil {
		t.Fatalf("未引用应可删: %v", err)
	}
	if err := db.First(&row, vg2.ID).Error; !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("删除应生效: err=%v", err)
	}
}
