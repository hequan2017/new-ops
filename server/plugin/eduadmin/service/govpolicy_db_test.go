// Package service eduadmin：政策数据更新 DB 路径单测（data.OpenMemory 内存库注入 +
// httptest 本地假端点：白名单/拉取解析/哈希幂等去重/列表过滤分页/存储码 2841）
package service

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// eduGovServer 固定负载的本地假政策端点
func eduGovServer(t *testing.T, payload string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, payload)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// TestEduGovpolicyDB 政策拉取主流程（内存库 + httptest 真 HTTP）
func TestEduGovpolicyDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduGovPolicy{})

	// 白名单外来源 → 2834；端点空白 → 2834
	if _, err := s.PullEduGovPolicy("地方政府", "http://example.invalid/x"); errx.CodeOf(err) != ErrCodeEduGovParam {
		t.Fatalf("来源白名单外应 2834，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.PullEduGovPolicy("教育部", "  "); errx.CodeOf(err) != ErrCodeEduGovParam {
		t.Fatalf("端点空白应 2834，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 负载非数组 → 2834
	badSrv := eduGovServer(t, `{"a":1}`)
	if _, err := s.PullEduGovPolicy("教育部", badSrv.URL); errx.CodeOf(err) != ErrCodeEduGovParam {
		t.Fatalf("对象负载应 2834，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 端点不可达 → 2834
	if _, err := s.PullEduGovPolicy("教育部", "http://127.0.0.1:1/nope"); errx.CodeOf(err) != ErrCodeEduGovParam {
		t.Fatalf("拉取失败应 2834，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 正常拉取：3 行 = 1 入库 + 1 空标题计入失败 + 1 幂等占位（首轮全部插入）
	srv := eduGovServer(t, `[
		{"title":"关于做好2026年高校招生工作的通知","url":"https://moe.gov.cn/a1","publishedAt":"2026-10-20"},
		{"title":"  ","url":"https://moe.gov.cn/bad","publishedAt":"2026-10-21"},
		{"title":"上海市教育综合改革方案","url":"https://shmec.edu.cn/a2","publishedAt":"2026-10-22"}
	]`)
	out, err := s.PullEduGovPolicy("教育部", srv.URL)
	if err != nil || out["inserted"] != 2 || out["failed"] != 1 || out["pulled"] != 3 {
		t.Fatalf("首轮拉取应 2 入库 1 失败: err=%v out=%+v", err, out)
	}
	var rows []model.EduGovPolicy
	if err := db.Where("source = ?", "教育部").Order("id ASC").Find(&rows).Error; err != nil || len(rows) != 2 {
		t.Fatalf("政策应落库 2 条: err=%v rows=%d", err, len(rows))
	}
	if rows[0].Title != "关于做好2026年高校招生工作的通知" || rows[0].ContentHash == "" || rows[0].FetchedAt == "" {
		t.Fatalf("时效性与哈希字段应填充: %+v", rows[0])
	}

	// 幂等：同负载再拉 → 全部 skipped（哈希命中）
	out, err = s.PullEduGovPolicy("教育部", srv.URL)
	if err != nil || out["skipped"] != 2 || out["inserted"] != 0 {
		t.Fatalf("重复拉取应全跳过: err=%v out=%+v", err, out)
	}

	// 第二来源入库，供列表过滤
	srv2 := eduGovServer(t, `[{"title":"上海中小学课后服务方案","url":"https://shmec.edu.cn/b1","publishedAt":"2026-11-01"}]`)
	if _, err := s.PullEduGovPolicy("上海市教委", srv2.URL); err != nil {
		t.Fatalf("第二来源拉取: %v", err)
	}

	// 列表：来源白名单外 → 2834
	if _, _, err := s.GetEduGovPolicies("地方政府", 1, 20); errx.CodeOf(err) != ErrCodeEduGovParam {
		t.Fatalf("来源白名单外应 2834，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	// 全量 3 条；来源过滤 教育部 2 条；published_at 倒序（2026-11-01 在前）
	list, total, err := s.GetEduGovPolicies("", 0, 999)
	if err != nil || total != 3 || len(list) != 3 || list[0].PublishedAt != "2026-11-01" {
		t.Fatalf("全量应 3 条且发布时间倒序: err=%v total=%d list=%+v", err, total, list)
	}
	if _, total, err = s.GetEduGovPolicies("教育部", 1, 1); err != nil || total != 2 {
		t.Fatalf("教育部过滤应 2 条: err=%v total=%d", err, total)
	}

	// 存储码 2841：政策表未迁移 → 哈希判重计数失败
	s2, _ := newEduTestService(t)
	srv3 := eduGovServer(t, `[{"title":"通知","url":"https://moe.gov.cn/x","publishedAt":"2026-11-01"}]`)
	if _, err := s2.PullEduGovPolicy("教育部", srv3.URL); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("政策表缺失应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
