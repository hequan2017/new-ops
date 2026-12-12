// Package service crossauth：数据分级 DB 路径单测（data.OpenMemory 内存库注入：
// 参数校验/白名单守卫/批量落库与回读/分级分类过滤）
package service

import (
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
)

// TestScanCaClassifyDB 批量扫描落库与参数校验（内存库）
func TestScanCaClassifyDB(t *testing.T) {
	s, _ := newCaTestService(t, &model.CaDataClassify{})

	// 空列表 2914
	_, err := s.ScanCaClassify(nil)
	wantCaCode(t, "空列表", err, ErrCodeCaClassifyParam)

	// 超量 2914（校验先于任何落库）
	big := make([]ClassifyScanItem, 501)
	_, err = s.ScanCaClassify(big)
	wantCaCode(t, "501 条", err, ErrCodeCaClassifyParam)

	// 资源名空白 2914
	_, err = s.ScanCaClassify([]ClassifyScanItem{{Name: "  ", Content: "x"}})
	wantCaCode(t, "空白资源名", err, ErrCodeCaClassifyParam)

	// 正常扫描两条：敏感/教学 与 内部/科研
	out, err := s.ScanCaClassify([]ClassifyScanItem{
		{Name: "学生成绩单", Content: "含身份证号"},
		{Name: "科研项目预算", Content: ""},
	})
	if err != nil || len(out) != 2 {
		t.Fatalf("扫描应成功 2 条: err=%v n=%d", err, len(out))
	}
	if out[0].Level != "敏感" || out[0].Category != "教学" || out[0].HitRule == "" || out[0].ScannedAt == "" {
		t.Fatalf("成绩单应 敏感/教学 且留痕: %+v", out[0])
	}
	if out[1].Level != "内部" || out[1].Category != "科研" {
		t.Fatalf("科研预算应 内部/科研: %+v", out[1])
	}
}

// TestGetCaClassifyResultsDB 分级结果列表过滤与白名单守卫（内存库）
func TestGetCaClassifyResultsDB(t *testing.T) {
	s, _ := newCaTestService(t, &model.CaDataClassify{})
	if _, err := s.ScanCaClassify([]ClassifyScanItem{
		{Name: "学生成绩单", Content: "含身份证号"},
		{Name: "科研项目预算", Content: ""},
	}); err != nil {
		t.Fatalf("造数: %v", err)
	}

	// 全量 2 行，id 倒序
	list, err := s.GetCaClassifyResults("", "")
	if err != nil || len(list) != 2 || list[0].ResourceName != "科研项目预算" {
		t.Fatalf("全量应 2 行且 id 倒序: err=%v %+v", err, list)
	}
	// 分级过滤
	if list, err = s.GetCaClassifyResults("敏感", ""); err != nil || len(list) != 1 || list[0].Level != "敏感" {
		t.Fatalf("敏感过滤应 1 行: err=%v %+v", err, list)
	}
	// 分类过滤
	if list, err = s.GetCaClassifyResults("", "科研"); err != nil || len(list) != 1 || list[0].Category != "科研" {
		t.Fatalf("科研过滤应 1 行: err=%v %+v", err, list)
	}
	// 组合过滤无命中
	if list, err = s.GetCaClassifyResults("敏感", "科研"); err != nil || len(list) != 0 {
		t.Fatalf("敏感×科研应空: err=%v n=%d", err, len(list))
	}

	// 白名单外 2914
	_, err = s.GetCaClassifyResults("绝密", "")
	wantCaCode(t, "分级白名单外", err, ErrCodeCaClassifyParam)
	_, err = s.GetCaClassifyResults("", "军事")
	wantCaCode(t, "分类白名单外", err, ErrCodeCaClassifyParam)
}
