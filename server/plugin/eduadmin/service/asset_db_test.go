// Package service eduadmin：资产故障预测 DB 路径单测（data.OpenMemory 内存库注入：
// 设备新建/更新幂等、读数落库、预测判级与维护计划按设备覆盖、列表；缺表自然触发存储码 2841）
package service

import (
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// eduAssetMissingPlanSvc 未迁移 edu_maint_plan 表的服务与已备好读数的设备（存储码 2841 专用）
func eduAssetMissingPlanSvc(t *testing.T) (*EduadminService, uint) {
	t.Helper()
	s, _ := newEduTestService(t, &model.EduAsset{}, &model.EduSensorReading{})
	asset := &model.EduAsset{Name: "空压机", Location: "车间", Metric: "振动", Threshold: 10}
	if _, err := s.SaveEduAsset(asset); err != nil {
		t.Fatalf("造设备: %v", err)
	}
	for _, v := range []float64{1, 2} {
		r := &model.EduSensorReading{MetricValue: v, RecordedAt: "2026-12-01 10:00:00"}
		r.AssetId = asset.ID
		if _, err := s.AddEduSensorReading(r); err != nil {
			t.Fatalf("造读数: %v", err)
		}
	}
	return s, asset.ID
}

// TestEduAssetDB 资产故障预测主流程（内存库）
func TestEduAssetDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduAsset{}, &model.EduSensorReading{}, &model.EduMaintPlan{})

	// 参数缺失 2816：设备名/阈值
	if _, err := s.SaveEduAsset(&model.EduAsset{Name: " ", Threshold: 1}); errx.CodeOf(err) != ErrCodeEduAssetParam {
		t.Fatalf("设备名空白应 2816，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveEduAsset(&model.EduAsset{Name: "电梯主机"}); errx.CodeOf(err) != ErrCodeEduAssetParam {
		t.Fatalf("阈值缺失应 2816，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	// 设备不存在 2817（assetId=0 与未知 id 均按主键落空）
	if _, err := s.AddEduSensorReading(&model.EduSensorReading{MetricValue: 1}); errx.CodeOf(err) != ErrCodeEduAssetNotFound {
		t.Fatalf("无主读数应 2817，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	in := &model.EduAsset{Name: "x", Threshold: 1}
	in.ID = 999
	if _, err := s.SaveEduAsset(in); errx.CodeOf(err) != ErrCodeEduAssetNotFound {
		t.Fatalf("更新不存在设备应 2817，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.PredictAssetFault(999); errx.CodeOf(err) != ErrCodeEduAssetNotFound {
		t.Fatalf("预测不存在设备应 2817，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 新建落库
	asset, err := s.SaveEduAsset(&model.EduAsset{Name: "中央空调机组", Location: "1 号楼", Metric: "温度", Threshold: 100})
	if err != nil || asset.ID == 0 {
		t.Fatalf("新建设备: err=%v id=%d", err, asset.ID)
	}
	var row model.EduAsset
	if err := db.First(&row, asset.ID).Error; err != nil || row.Name != "中央空调机组" || row.Threshold != 100 {
		t.Fatalf("设备应落库: err=%v row=%+v", err, row)
	}

	// 更新既有设备
	upd := &model.EduAsset{Name: "中央空调机组", Location: "2 号楼", Metric: "温度", Threshold: 80}
	upd.ID = asset.ID
	if got, err := s.SaveEduAsset(upd); err != nil || got.ID != asset.ID {
		t.Fatalf("更新设备: err=%v got=%+v", err, got)
	}
	if err := db.First(&row, asset.ID).Error; err != nil || row.Threshold != 80 || row.Location != "2 号楼" {
		t.Fatalf("更新应落库: err=%v row=%+v", err, row)
	}

	// 读数：采集时间必填 2816
	r1 := &model.EduSensorReading{MetricValue: 100}
	r1.AssetId = asset.ID
	if _, err := s.AddEduSensorReading(r1); errx.CodeOf(err) != ErrCodeEduAssetParam {
		t.Fatalf("采集时间缺失应 2816，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 读数不足 2816
	if _, err := s.PredictAssetFault(asset.ID); errx.CodeOf(err) != ErrCodeEduAssetParam {
		t.Fatalf("读数不足应 2816，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 补足 3 条读数（上升趋势），预测：最新 120 ≥ 阈值 80 → 严重，计划落库
	for _, v := range []float64{100, 110, 120} {
		r := &model.EduSensorReading{MetricValue: v, RecordedAt: "2026-12-01 10:00:00"}
		r.AssetId = asset.ID
		if _, err := s.AddEduSensorReading(r); err != nil {
			t.Fatalf("造读数: %v", err)
		}
	}
	plan, err := s.PredictAssetFault(asset.ID)
	if err != nil {
		t.Fatalf("预测: %v", err)
	}
	if plan.Level != "严重" || !strings.Contains(plan.Plan, "立即停机检修") {
		t.Fatalf("判级应为严重: %+v", plan)
	}
	var planRow model.EduMaintPlan
	if err := db.Where("asset_id = ?", asset.ID).First(&planRow).Error; err != nil || planRow.ID != plan.ID {
		t.Fatalf("维护计划应落库: err=%v row=%+v plan=%d", err, planRow, plan.ID)
	}

	// 幂等覆盖：再预测复用同一行
	plan2, err := s.PredictAssetFault(asset.ID)
	if err != nil || plan2.ID != plan.ID {
		t.Fatalf("再预测应覆盖同一计划: err=%v first=%d again=%d", err, plan.ID, plan2.ID)
	}

	// 列表
	if list, err := s.GetEduAssets(); err != nil || len(list) != 1 {
		t.Fatalf("设备应 1 台: err=%v n=%d", err, len(list))
	}
	if list, err := s.GetEduMaintPlans(); err != nil || len(list) != 1 {
		t.Fatalf("维护计划应 1 条: err=%v n=%d", err, len(list))
	}

	// 存储码 2841：未迁移 edu_maint_plan 表，落计划失败自然触发
	s2, assetId := eduAssetMissingPlanSvc(t)
	if _, err := s2.PredictAssetFault(assetId); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("缺表预测应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
