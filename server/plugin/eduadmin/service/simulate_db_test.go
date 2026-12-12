// Package service eduadmin：政策模拟单测（本聚合为纯函数实现、无 DB 路径：
// 经公开方法验证参数校验 2827 与弹性系数模型口径；夹具仅统一构造形态，不触库）
package service

import (
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestEduSimulateDB 政策模拟公开方法主流程（无 DB 路径）
func TestEduSimulateDB(t *testing.T) {
	s, _ := newEduTestService(t)

	// 参数校验 → 2827：基期预算非正 / 预算增减率越界 / 费率调整越界
	if _, err := s.SimulateEduPolicy(SimInput{Name: "x", BaseBudget: 0}); errx.CodeOf(err) != ErrCodeEduSimParam {
		t.Fatalf("基期预算非正应 2827，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SimulateEduPolicy(SimInput{Name: "x", BaseBudget: 100, BudgetChangeRate: 1.5}); errx.CodeOf(err) != ErrCodeEduSimParam {
		t.Fatalf("预算增减率越界应 2827，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SimulateEduPolicy(SimInput{Name: "x", BaseBudget: 100, FeeRateChange: 0.6}); errx.CodeOf(err) != ErrCodeEduSimParam {
		t.Fatalf("费率调整越界应 2827，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 正常模拟：弹性系数缺省 0.6（ΔRev=500×0.2×0.6=60，净影响 +160，风险低）
	res, err := s.SimulateEduPolicy(SimInput{Name: "A", BaseBudget: 1000, BaseRevenue: 500, BudgetChangeRate: 0.1, FeeRateChange: 0.2})
	if err != nil || res.Net != 160 || res.NetRate != 0.16 || res.RiskLevel != "低" || res.NewBudget != 1100 {
		t.Fatalf("模拟口径不符: err=%v res=%+v", err, res)
	}
	// 高风险：净影响 -200，占比 -20% → 高 + 对策建议
	res, err = s.SimulateEduPolicy(SimInput{Name: "B", BaseBudget: 1000, BudgetChangeRate: -0.2})
	if err != nil || res.Net != -200 || res.NetRate != -0.2 || res.RiskLevel != "高" || res.Advice == "" {
		t.Fatalf("高风险口径不符: err=%v res=%+v", err, res)
	}

	// 双方案对比：任一方案非法 → 2827 透出；双方案合法 → 汇总非空
	if _, _, _, err := s.CompareEduPolicySims(
		SimInput{Name: "A", BaseBudget: 1000, BudgetChangeRate: 0.1},
		SimInput{Name: "B", BaseBudget: 0},
	); errx.CodeOf(err) != ErrCodeEduSimParam {
		t.Fatalf("对比中 B 非法应 2827，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	ra, rb, summary, err := s.CompareEduPolicySims(
		SimInput{Name: "A", BaseBudget: 1000, BudgetChangeRate: 0.1},
		SimInput{Name: "B", BaseBudget: 1000, BudgetChangeRate: -0.1},
	)
	if err != nil || ra == nil || rb == nil || summary == "" {
		t.Fatalf("双方案对比: err=%v summary=%q", err, summary)
	}
	if ra.Name != "A" || rb.Name != "B" {
		t.Fatalf("对比应返回两方案结果: %+v %+v", ra, rb)
	}
}
