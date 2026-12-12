// Package service eduadmin：智能采购 DB 路径单测（data.OpenMemory 内存库注入：
// 入参校验 2818/落库与列表/移动平均预测与预算口径/存储码 2841 透出）
package service

import (
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestEduPurchaseDB 智能采购主流程（内存库）
func TestEduPurchaseDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduPurchase{})

	// 入参校验 → 2818：品目空/月份越界/年份过小/数量非正/单价为负
	cases := []*model.EduPurchase{
		{Item: " ", Year: 2024, Month: 1, Qty: 1, UnitPrice: 1},
		{Item: "打印纸", Year: 2024, Month: 13, Qty: 1, UnitPrice: 1},
		{Item: "打印纸", Year: 2024, Month: 0, Qty: 1, UnitPrice: 1},
		{Item: "打印纸", Year: 1999, Month: 1, Qty: 1, UnitPrice: 1},
		{Item: "打印纸", Year: 2024, Month: 1, Qty: 0, UnitPrice: 1},
		{Item: "打印纸", Year: 2024, Month: 1, Qty: 1, UnitPrice: -1},
	}
	for i, in := range cases {
		if _, err := s.SaveEduPurchase(in); errx.CodeOf(err) != ErrCodeEduPurchaseParam {
			t.Fatalf("case %d 应 2818，实际 code=%d err=%v", i, errx.CodeOf(err), err)
		}
	}

	// 新建落库：三年历史（3 月两次 → 峰值月），最近单价取 2025-3
	rows := []*model.EduPurchase{
		{Year: 2024, Month: 3, Item: "打印纸", Qty: 100, UnitPrice: 10},
		{Year: 2024, Month: 1, Item: "打印纸", Qty: 200, UnitPrice: 12},
		{Year: 2025, Month: 3, Item: "打印纸", Qty: 150, UnitPrice: 11},
		{Year: 2025, Month: 1, Item: "硒鼓", Qty: 5, UnitPrice: 300},
	}
	for _, in := range rows {
		if _, err := s.SaveEduPurchase(in); err != nil || in.ID == 0 {
			t.Fatalf("保存 %s %d-%d: err=%v id=%d", in.Item, in.Year, in.Month, err, in.ID)
		}
	}
	var row model.EduPurchase
	if err := db.First(&row, rows[0].ID).Error; err != nil || row.Qty != 100 {
		t.Fatalf("采购记录应落库: err=%v row=%+v", err, row)
	}

	// 列表：品目过滤 + 年月升序
	list, err := s.GetEduPurchases("打印纸")
	if err != nil || len(list) != 3 || list[0].Year != 2024 || list[0].Month != 1 || list[2].Year != 2025 {
		t.Fatalf("打印纸应 3 条且年月升序: err=%v list=%+v", err, list)
	}
	if list, err = s.GetEduPurchases(""); err != nil || len(list) != 4 {
		t.Fatalf("不过滤应 4 条: err=%v n=%d", err, len(list))
	}

	// 建议：品目空 → 2818；无历史 → 2818
	if _, err := s.SuggestEduPurchase("  "); errx.CodeOf(err) != ErrCodeEduPurchaseParam {
		t.Fatalf("品目空应 2818，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SuggestEduPurchase("投影仪"); errx.CodeOf(err) != ErrCodeEduPurchaseParam {
		t.Fatalf("无采购历史应 2818，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	// 正常建议：qtys=[200,100,150] → 3 期移动平均 150；最近单价 11 → 预算 1650；峰值月 3 → 下月 2
	sug, err := s.SuggestEduPurchase("打印纸")
	if err != nil {
		t.Fatalf("采购建议: %v", err)
	}
	if len(sug.History) != 3 || sug.History[0] != 200 || sug.ForecastQty != 150 ||
		sug.UnitPrice != 11 || sug.Budget != 1650 || sug.OrderMonth != 2 {
		t.Fatalf("建议口径不符: %+v", sug)
	}

	// 存储码 2841 自然触发：不迁移 edu_purchase 表
	s2, _ := newEduTestService(t)
	if _, err := s2.GetEduPurchases(""); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("查表失败应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s2.SaveEduPurchase(&model.EduPurchase{Item: "打印纸", Year: 2024, Month: 1, Qty: 1, UnitPrice: 1}); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("落表失败应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
