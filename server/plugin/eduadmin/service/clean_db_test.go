// Package service eduadmin：数据清洗 DB 路径单测（data.OpenMemory 内存库注入：
// 域/字段/策略校验、干跑不改库、实跑回写 payload、乱码与格式错误剔除、3σ 异常标记；
// 缺表自然触发存储码 2841）
package service

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestEduCleanDB 数据清洗主流程（内存库）
func TestEduCleanDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduRecord{})

	// 参数缺失 2803：域白名单/字段列表/策略白名单
	if _, err := s.CleanEduRecords(CleanReq{Domain: "教育", Fields: []string{"salary"}}); errx.CodeOf(err) != ErrCodeEduClean {
		t.Fatalf("域白名单外应 2803，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.CleanEduRecords(CleanReq{Domain: "财务"}); errx.CodeOf(err) != ErrCodeEduClean {
		t.Fatalf("字段列表缺失应 2803，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.CleanEduRecords(CleanReq{Domain: "财务", Fields: []string{"salary"}, Strategy: "中位数"}); errx.CodeOf(err) != ErrCodeEduClean {
		t.Fatalf("策略白名单外应 2803，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 造数：财务域 3 条（1 条缺 salary）+ 资产域乱码/非法 JSON 各 1 条
	seed := []*model.EduRecord{
		{Domain: "财务", ExternalKey: "f1", PayloadJSON: `{"salary":100}`, Source: "财务系统"},
		{Domain: "财务", ExternalKey: "f2", PayloadJSON: `{}`, Source: "财务系统"},
		{Domain: "财务", ExternalKey: "f3", PayloadJSON: `{"salary":200}`, Source: "财务系统"},
		{Domain: "资产", ExternalKey: "m1", PayloadJSON: string([]byte{0xff, 0xfe, 0xfd}) + string([]byte{0x80, 0x81}), Source: "资产系统"},
		{Domain: "资产", ExternalKey: "m2", PayloadJSON: `{"a":`, Source: "资产系统"},
	}
	for _, rec := range seed {
		if err := db.Create(rec).Error; err != nil {
			t.Fatalf("造记录 %s: %v", rec.ExternalKey, err)
		}
	}

	// 干跑：填充计数正确且不改库
	out, err := s.CleanEduRecords(CleanReq{Domain: "财务", Fields: []string{"salary"}, Strategy: "均值", DryRun: true})
	if err != nil {
		t.Fatalf("干跑: %v", err)
	}
	if out["filled"] != 1 || out["scanned"] != 3 || out["dryRun"] != true || out["strategy"] != "均值" {
		t.Fatalf("干跑统计不符: %+v", out)
	}
	var f2 model.EduRecord
	if err := db.Where("external_key = ?", "f2").First(&f2).Error; err != nil || f2.PayloadJSON != `{}` {
		t.Fatalf("干跑不应改库: err=%v payload=%q", err, f2.PayloadJSON)
	}

	// 实跑：缺失值按现存均值 150 回写
	out, err = s.CleanEduRecords(CleanReq{Domain: "财务", Fields: []string{"salary"}, Strategy: "均值", DryRun: false})
	if err != nil || out["filled"] != 1 {
		t.Fatalf("实跑填充: err=%v out=%+v", err, out)
	}
	if err := db.Where("external_key = ?", "f2").First(&f2).Error; err != nil || f2.PayloadJSON != `{"salary":150}` {
		t.Fatalf("实跑应回写均值: err=%v payload=%q", err, f2.PayloadJSON)
	}

	// 乱码/格式错误剔除（validPayloadJSON 拦截的条目计入 mojibake 组，formatErr 组保持既有不可达口径）
	out, err = s.CleanEduRecords(CleanReq{Domain: "资产", Fields: []string{"salary"}, Strategy: "均值", DryRun: true})
	if err != nil {
		t.Fatalf("资产域干跑: %v", err)
	}
	moj, ok := out["mojibakeIds"].([]uint)
	if !ok || len(moj) != 2 {
		t.Fatalf("乱码/格式错两条应剔除: %+v", out)
	}
	if fmtErrs, ok := out["formatErrIds"].([]uint); !ok || len(fmtErrs) != 0 {
		t.Fatalf("formatErr 组应空（既有口径）: %+v", out)
	}

	// 3σ 异常标记（人事域 12 条正常 + 1 条极端值，实跑写 _outlier 字段）
	extremeID := uint(0)
	for i, v := range []float64{10, 11, 10, 12, 11, 10, 11, 12, 10, 11, 12, 11, 1000} {
		rec := &model.EduRecord{
			Domain: "人事", ExternalKey: fmt.Sprintf("h%02d", i),
			PayloadJSON: fmt.Sprintf(`{"salary":%g}`, v), Source: "人事系统",
		}
		if err := db.Create(rec).Error; err != nil {
			t.Fatalf("造人事记录 %d: %v", i, err)
		}
		if v == 1000 {
			extremeID = rec.ID
		}
	}
	out, err = s.CleanEduRecords(CleanReq{Domain: "人事", Fields: []string{"salary"}, Strategy: "均值", DryRun: false})
	if err != nil {
		t.Fatalf("异常检测: %v", err)
	}
	oids, ok := out["outlierIds"].([]uint)
	if !ok || len(oids) != 1 || oids[0] != extremeID {
		t.Fatalf("应仅检出极端值: %+v (extreme=%d)", out, extremeID)
	}
	var hRec model.EduRecord
	if err := db.First(&hRec, extremeID).Error; err != nil || !strings.Contains(hRec.PayloadJSON, "_outlier") {
		t.Fatalf("极端值应写入 _outlier: err=%v payload=%q", err, hRec.PayloadJSON)
	}

	// 存储码 2841：未迁移 edu_record 表，扫描查询失败自然触发
	s2, _ := newEduTestService(t)
	if _, err := s2.CleanEduRecords(CleanReq{Domain: "财务", Fields: []string{"salary"}}); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("缺表清洗应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
