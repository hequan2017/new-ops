// Package service eduadmin：数据驾驶舱 DB 路径单测（data.OpenMemory 内存库注入：
// 域/月份格式校验、四域计数与来源分布、来源 LIKE 钻取、近 7 日趋势补零；
// 月度钻取的 DATE_FORMAT 为 MySQL 方言，sqlite 下自然触发存储码 2841）
package service

import (
	"testing"
	"time"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestEduDashboardDB 数据驾驶舱主流程（内存库）
func TestEduDashboardDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduRecord{})

	// 参数校验 2825：域白名单 / 月份格式
	if _, err := s.GetEduDashboard("教育", "", ""); errx.CodeOf(err) != ErrCodeEduDashboardParam {
		t.Fatalf("域白名单外应 2825，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.GetEduDashboard("", "", "2026年1月"); errx.CodeOf(err) != ErrCodeEduDashboardParam {
		t.Fatalf("月份格式非法应 2825，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 空库：计数为零、趋势 7 点补零
	if st, err := s.GetEduDashboard("", "", ""); err != nil {
		t.Fatalf("空库聚合: %v", err)
	} else if st.Total != 0 || len(st.DomainCounts) != 0 || len(st.SourceCounts) != 0 || len(st.Trend) != 7 {
		t.Fatalf("空库统计不符: %+v", st)
	}

	// 造数：人事 2（一条 3 日前）、财务 1、后勤 1
	today := time.Now()
	seed := []*model.EduRecord{
		{Domain: "人事", ExternalKey: "hr1", PayloadJSON: `{}`, Source: "人事系统"},
		{Domain: "人事", ExternalKey: "hr2", PayloadJSON: `{}`, Source: "OA 导入"},
		{Domain: "财务", ExternalKey: "fin1", PayloadJSON: `{}`, Source: "财务系统"},
		{Domain: "后勤", ExternalKey: "log1", PayloadJSON: `{}`, Source: "后勤系统-维修"},
	}
	for i, rec := range seed {
		if i == 0 {
			rec.CreatedAt = today.AddDate(0, 0, -3)
		}
		if err := db.Create(rec).Error; err != nil {
			t.Fatalf("造记录 %s: %v", rec.ExternalKey, err)
		}
	}

	// 全域聚合：四域计数 4、来源分布 4、趋势今日 3 / 三日前 1
	st, err := s.GetEduDashboard("", "", "")
	if err != nil {
		t.Fatalf("全域聚合: %v", err)
	}
	if st.Total != 4 || st.DomainCounts["人事"] != 2 || st.DomainCounts["财务"] != 1 || st.DomainCounts["后勤"] != 1 {
		t.Fatalf("四域计数不符: %+v", st.DomainCounts)
	}
	if st.SourceCounts["人事系统"] != 1 || st.SourceCounts["OA 导入"] != 1 || st.SourceCounts["财务系统"] != 1 || st.SourceCounts["后勤系统-维修"] != 1 {
		t.Fatalf("来源分布不符: %+v", st.SourceCounts)
	}
	if len(st.Trend) != 7 || st.Trend[6].Count != 3 || st.Trend[3].Count != 1 {
		t.Fatalf("趋势不符: %+v", st.Trend)
	}

	// 域钻取
	if st, err = s.GetEduDashboard("人事", "", ""); err != nil || st.Total != 2 || st.DomainCounts["人事"] != 2 {
		t.Fatalf("人事钻取应 2 条: err=%v st=%+v", err, st)
	}

	// 来源 LIKE 钻取
	if st, err = s.GetEduDashboard("", "系统", ""); err != nil || st.Total != 3 {
		t.Fatalf("来源含「系统」应 3 条: err=%v st=%+v", err, st)
	}
	if st, err = s.GetEduDashboard("", "OA", ""); err != nil || st.Total != 1 {
		t.Fatalf("来源含「OA」应 1 条: err=%v st=%+v", err, st)
	}

	// 月度钻取：DATE_FORMAT 为 MySQL 方言，sqlite 无此函数 → 存储码 2841 自然触发
	if _, err := s.GetEduDashboard("", "", "2026-12"); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("sqlite 月度钻取应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}

// TestEduDashboardCrossDomainSourceDB 同一来源横跨多个域时的聚合（内存库）：来源分布与近 7 日趋势
// 按来源/日期汇总。各聚合查询须各自独立成链——原实现复用同一条 GORM 链，分组子句跨查询累加，
// 跨域来源被拆成「域+来源」多行、按 key 覆盖后只留最后一行的计数
func TestEduDashboardCrossDomainSourceDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduRecord{})

	// 同一来源「共享平台」分布在两个域：人事 2（其中一条 3 日前）、财务 1
	seed := []*model.EduRecord{
		{Domain: "人事", ExternalKey: "x1", PayloadJSON: `{}`, Source: "共享平台"},
		{Domain: "人事", ExternalKey: "x2", PayloadJSON: `{}`, Source: "共享平台"},
		{Domain: "财务", ExternalKey: "x3", PayloadJSON: `{}`, Source: "共享平台"},
	}
	for i, rec := range seed {
		if i == 0 {
			rec.CreatedAt = time.Now().AddDate(0, 0, -3)
		}
		if err := db.Create(rec).Error; err != nil {
			t.Fatalf("造记录 %s: %v", rec.ExternalKey, err)
		}
	}

	st, err := s.GetEduDashboard("", "", "")
	if err != nil {
		t.Fatalf("全域聚合: %v", err)
	}
	if st.SourceCounts["共享平台"] != 3 {
		t.Fatalf("跨域来源应汇总为 3: %+v", st.SourceCounts)
	}
	if len(st.Trend) != 7 || st.Trend[6].Count != 2 || st.Trend[3].Count != 1 {
		t.Fatalf("跨域来源趋势应按日期汇总（今日 2、三日前 1）: %+v", st.Trend)
	}
}
