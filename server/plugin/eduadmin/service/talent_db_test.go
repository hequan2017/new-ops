// Package service eduadmin：人才预测 DB 路径单测（data.OpenMemory 内存库：
// 年度校验/空库拒绝/四年时序回归数值锚点/同年幂等更新/列表升序/存储码 2841）
package service

import (
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestEduTalentDB 人才预测主流程（内存库）
func TestEduTalentDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduTalentStat{})

	// 年度越界 → 2811
	if _, err := s.SaveEduTalentStat(&model.EduTalentStat{Year: 1900}); errx.CodeOf(err) != ErrCodeEduTalentParam {
		t.Fatalf("年度越界应 2811，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	// 空库预测 → 2811（历史数据不足）
	if _, err := s.ForecastTalent(3); errx.CodeOf(err) != ErrCodeEduTalentParam {
		t.Fatalf("空库预测应 2811，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 四年时序 y=100x-199900（2000→100 … 2003→400），离职构造流动率序列
	for i, y := range []int{2000, 2001, 2002, 2003} {
		st := &model.EduTalentStat{Year: y, NewHires: 10, Departures: 10 * (i + 1), Headcount: 100 * (i + 1)}
		if _, err := s.SaveEduTalentStat(st); err != nil {
			t.Fatalf("存 %d 年统计: %v", y, err)
		}
	}
	var row2003 model.EduTalentStat
	if err := db.Where("year = ?", 2003).First(&row2003).Error; err != nil {
		t.Fatalf("查 2003 行: %v", err)
	}

	// 预测数值锚点：slope=100、intercept=-199900、未来两年 500/600
	fc, err := s.ForecastTalent(2)
	if err != nil {
		t.Fatalf("预测: %v", err)
	}
	if fc.Slope != 100 || fc.Intercept != -199900 {
		t.Fatalf("回归系数不符: %+v", fc)
	}
	if len(fc.Forecast) != 2 || fc.Forecast[0] != 500 || fc.Forecast[1] != 600 {
		t.Fatalf("预测值应 500/600: %+v", fc.Forecast)
	}
	if len(fc.HistoryYears) != 4 || fc.HistoryYears[0] != 2000 || fc.HistoryHead[3] != 400 {
		t.Fatalf("历史序列不符: %+v %+v", fc.HistoryYears, fc.HistoryHead)
	}
	// 流动率序列 0.2/0.15/0.1333 → MA3 均值 0.16
	if len(fc.TurnoverMA) != 1 || fc.TurnoverMA[0] != 0.16 {
		t.Fatalf("流动率 MA3 应 0.16: %+v", fc.TurnoverMA)
	}
	joined := strings.Join(fc.Suggestion, "|")
	if !strings.Contains(joined, "偏高") || !strings.Contains(joined, "净增 200") || !strings.Contains(joined, "梯队") {
		t.Fatalf("建议应含 偏高/净增/梯队: %s", joined)
	}

	// 同年再存 → 幂等更新（ID 不变，new_hires/departures/headcount 三列按传入值落库）
	if _, err := s.SaveEduTalentStat(&model.EduTalentStat{Year: 2003, Departures: 45, Headcount: 350}); err != nil {
		t.Fatalf("同年再存: %v", err)
	}
	if err := db.First(&row2003, row2003.ID).Error; err != nil || row2003.Headcount != 350 || row2003.Departures != 45 || row2003.NewHires != 0 {
		t.Fatalf("同年更新应只改更新列: err=%v row=%+v", err, row2003)
	}

	// 列表升序
	list, err := s.GetEduTalentStats()
	if err != nil || len(list) != 4 || list[0].Year != 2000 || list[3].Year != 2003 {
		t.Fatalf("列表应 4 条且按年升序: err=%v list=%+v", err, list)
	}

	// 存储码 2841：不迁移表 → 列表/创建/预测三路
	s2, _ := newEduTestService(t)
	if _, err := s2.GetEduTalentStats(); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("缺表列表应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s2.SaveEduTalentStat(&model.EduTalentStat{Year: 2026}); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("缺表创建应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s2.ForecastTalent(3); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("缺表预测应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
