// Package service eduadmin：六大知识库 DB 路径单测（data.OpenMemory 内存库注入：
// 入参校验 2805/条目不存在 2806/新建更新删除/检索打分与截断/分页口径/存储码 2841 透出）
package service

import (
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestEduPolicyDB 六大知识库主流程（内存库）
func TestEduPolicyDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduPolicy{})

	// 入参校验 → 2805：检索词空 / 域白名单外（检索与列表两处）/ 标题空 / 域白名单外（保存）
	if _, err := s.SearchEduPolicies("  ", "", 5); errx.CodeOf(err) != ErrCodeEduPolicyParam {
		t.Fatalf("检索词空应 2805，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SearchEduPolicies("师资", "教务", 5); errx.CodeOf(err) != ErrCodeEduPolicyParam {
		t.Fatalf("检索域白名单外应 2805，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, _, err := s.GetEduPolicies("教务", 1, 20); errx.CodeOf(err) != ErrCodeEduPolicyParam {
		t.Fatalf("列表域白名单外应 2805，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveEduPolicy(&model.EduPolicy{Title: " ", Domain: "人事"}); errx.CodeOf(err) != ErrCodeEduPolicyParam {
		t.Fatalf("标题空应 2805，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveEduPolicy(&model.EduPolicy{Title: "x", Domain: "教务"}); errx.CodeOf(err) != ErrCodeEduPolicyParam {
		t.Fatalf("保存域白名单外应 2805，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 新建落库
	in := &model.EduPolicy{Domain: "人事", Title: "教师考核办法", Content: "年度考核 师资队伍 建设", Tags: "考核"}
	if _, err := s.SaveEduPolicy(in); err != nil || in.ID == 0 {
		t.Fatalf("新建条目: err=%v id=%d", err, in.ID)
	}
	var row model.EduPolicy
	if err := db.First(&row, in.ID).Error; err != nil || row.Title != "教师考核办法" || row.Domain != "人事" {
		t.Fatalf("条目应落库: err=%v row=%+v", err, row)
	}

	// 更新既有条目（按 ID 命中）→ 库内列被更新
	upd := &model.EduPolicy{Domain: "财务", Title: "预算管理办法", Content: "预算", Tags: ""}
	upd.ID = in.ID
	if _, err := s.SaveEduPolicy(upd); err != nil {
		t.Fatalf("更新条目: %v", err)
	}
	if err := db.First(&row, in.ID).Error; err != nil || row.Title != "预算管理办法" || row.Domain != "财务" {
		t.Fatalf("更新应落库: err=%v row=%+v", err, row)
	}
	// 更新不存在的条目 → 2806（既有口径：任意查找错误都当条目不存在）
	miss := &model.EduPolicy{Domain: "人事", Title: "x"}
	miss.ID = 9999
	if _, err := s.SaveEduPolicy(miss); errx.CodeOf(err) != ErrCodeEduPolicyNotFound {
		t.Fatalf("更新不存在条目应 2806，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 检索：bigram 命中降序、topK 截断（上一步更新后 in 已是 财务/预算管理办法）
	p2 := &model.EduPolicy{Domain: "人事", Title: "师资队伍建设规划", Content: "师资队伍 培训"}
	p3 := &model.EduPolicy{Domain: "人事", Title: "师资队伍管理办法", Content: "年度考核"}
	for _, p := range []*model.EduPolicy{p2, p3} {
		if _, err := s.SaveEduPolicy(p); err != nil {
			t.Fatalf("造数 %s: %v", p.Title, err)
		}
	}
	hits, err := s.SearchEduPolicies("师资队伍", "人事", 5)
	if err != nil || len(hits) != 2 {
		t.Fatalf("人事域应命中 2 条: err=%v n=%d", err, len(hits))
	}
	if hits[0].ID > hits[1].ID {
		t.Fatalf("同分应按 id 升序: %d,%d", hits[0].ID, hits[1].ID)
	}
	if hits, err = s.SearchEduPolicies("师资队伍", "", 1); err != nil || len(hits) != 1 {
		t.Fatalf("topK=1 应截断为 1 条: err=%v n=%d", err, len(hits))
	}
	if hits[0].ID != p2.ID {
		t.Fatalf("同分截断应保留 id 最小者: got=%d want=%d", hits[0].ID, p2.ID)
	}
	if hits, err = s.SearchEduPolicies("预算", "财务", 5); err != nil || len(hits) != 1 || hits[0].ID != in.ID {
		t.Fatalf("财务域应命中更新后的条目: err=%v n=%d", err, len(hits))
	}
	// 全不命中 → 空结果
	if hits, err = s.SearchEduPolicies("国资", "", 5); err != nil || len(hits) != 0 {
		t.Fatalf("无命中应空: err=%v n=%d", err, len(hits))
	}

	// 列表：page<1→1、pageSize>200→20、域过滤、id 倒序
	list, total, err := s.GetEduPolicies("人事", 0, 999)
	if err != nil || total != 2 || len(list) != 2 || list[0].ID != p3.ID {
		t.Fatalf("人事域分页应 2 条且倒序: err=%v total=%d list=%+v", err, total, list)
	}
	if list, total, err = s.GetEduPolicies("", 1, 2); err != nil || total != 3 || len(list) != 2 {
		t.Fatalf("全域 pageSize=2 应 total=3 取 2 条: err=%v total=%d n=%d", err, total, len(list))
	}

	// 删除：不存在 → 2806；存在 → 软删除后列表不再含
	if err := s.DeleteEduPolicy(9999); errx.CodeOf(err) != ErrCodeEduPolicyNotFound {
		t.Fatalf("删除不存在条目应 2806，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if err := s.DeleteEduPolicy(in.ID); err != nil {
		t.Fatalf("删除条目: %v", err)
	}
	if _, total, err = s.GetEduPolicies("", 1, 20); err != nil || total != 2 {
		t.Fatalf("删除后应剩 2 条: err=%v total=%d", err, total)
	}

	// 存储码 2841 自然触发：不迁移 edu_policy 表（no such table）
	s2, _ := newEduTestService(t)
	if _, _, err := s2.GetEduPolicies("", 1, 20); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("查表失败应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s2.SearchEduPolicies("师资", "", 5); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("检索查表失败应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if err := s2.DeleteEduPolicy(1); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("删表失败应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
