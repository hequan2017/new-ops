// Package service eduadmin：资产故障预测（需求 3.6-18）
// 口径：时序读数线性回归斜率（复用 talent.go linearRegression）+ 最新读数阈值
// 双因子判级——严重=最新≥阈值；轻微=最新≥0.8×阈值 或 斜率>阈值×0.02/步；其余无故障；
// 维护计划模板（严重立即停机/轻微 7 日巡检/无故障月检），纯函数可测。
package service

import (
	"fmt"
	"strings"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（eduadmin 段 2800-2899）
const (
	ErrCodeEduAssetParam    = 2816
	ErrCodeEduAssetNotFound = 2817
)

// faultLevel 故障等级判定（纯函数，测试锚点）
func faultLevel(threshold, slope, latest float64) string {
	if threshold <= 0 {
		return "无故障"
	}
	if latest >= threshold {
		return "严重"
	}
	slopeTol := threshold * 0.02
	if latest >= threshold*0.8 || slope > slopeTol {
		return "轻微"
	}
	return "无故障"
}

// maintenancePlan 维护计划模板（纯函数，测试锚点）
func maintenancePlan(level, assetName string) string {
	switch level {
	case "严重":
		return fmt.Sprintf("【%s】已达故障阈值：立即停机检修，通知设备科与使用部门，预计停机 1-2 个工作日。", assetName)
	case "轻微":
		return fmt.Sprintf("【%s】指标接近阈值或呈上升趋势：7 日内安排巡检复测，必要时降载运行。", assetName)
	default:
		return fmt.Sprintf("【%s】运行正常：纳入常规月度保养计划。", assetName)
	}
}

// PredictAssetFault 故障预测（读数+判定+计划落库，按设备幂等覆盖）
func (s *EduadminService) PredictAssetFault(assetId uint) (*model.EduMaintPlan, error) {
	db := s.dbh()
	asset, err := s.repo.FindEduAssetByID(db, assetId)
	if err != nil {
		return nil, errx.New(ErrCodeEduAssetNotFound, "设备不存在")
	}
	readings, err := s.repo.ListEduSensorReadings(db, assetId)
	if err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "查询传感器读数失败", err)
	}
	if len(readings) < 2 {
		return nil, errx.New(ErrCodeEduAssetParam, "传感器读数须 ≥2 条方可预测")
	}
	xs := make([]float64, len(readings))
	ys := make([]float64, len(readings))
	for i, r := range readings {
		xs[i] = float64(i)
		ys[i] = r.MetricValue
	}
	slope, _, err := linearRegression(xs, ys)
	if err != nil {
		return nil, err
	}
	latest := readings[len(readings)-1].MetricValue
	level := faultLevel(asset.Threshold, slope, latest)
	plan := model.EduMaintPlan{
		AssetId: assetId, Level: level, Slope: round2(slope), Latest: latest,
		Plan: maintenancePlan(level, asset.Name),
	}
	// 查找成功即覆盖更新，查找失败（含存储错误）一律走新建——保持原控制流
	exist, err := s.repo.FindEduMaintPlanByAsset(db, assetId)
	if err == nil {
		if err := s.repo.UpdateEduMaintPlanColumns(db, exist, map[string]any{
			"level": level, "slope": plan.Slope, "latest": latest, "plan": plan.Plan,
		}); err != nil {
			return nil, errx.Wrap(ErrCodeEduStore, "更新维护计划失败", err)
		}
		return exist, nil
	}
	if err := s.repo.CreateEduMaintPlan(db, &plan); err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "创建维护计划失败", err)
	}
	return &plan, nil
}

// SaveEduAsset 新建/更新设备
func (s *EduadminService) SaveEduAsset(in *model.EduAsset) (*model.EduAsset, error) {
	if strings.TrimSpace(in.Name) == "" || in.Threshold <= 0 {
		return nil, errx.New(ErrCodeEduAssetParam, "设备名与阈值必填")
	}
	db := s.dbh()
	if in.ID > 0 {
		exist, err := s.repo.FindEduAssetByID(db, in.ID)
		if err != nil {
			return nil, errx.New(ErrCodeEduAssetNotFound, "设备不存在")
		}
		if err := s.repo.UpdateEduAssetColumns(db, exist, map[string]any{
			"name": in.Name, "location": in.Location, "metric": in.Metric, "threshold": in.Threshold,
		}); err != nil {
			return nil, errx.Wrap(ErrCodeEduStore, "更新设备失败", err)
		}
		return exist, nil
	}
	if err := s.repo.CreateEduAsset(db, in); err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "创建设备失败", err)
	}
	return in, nil
}

// GetEduAssets 设备列表
func (s *EduadminService) GetEduAssets() ([]model.EduAsset, error) {
	list, err := s.repo.ListEduAssets(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "查询设备列表失败", err)
	}
	return list, nil
}

// AddEduSensorReading 新增读数
func (s *EduadminService) AddEduSensorReading(in *model.EduSensorReading) (*model.EduSensorReading, error) {
	db := s.dbh()
	if _, err := s.repo.FindEduAssetByID(db, in.AssetId); err != nil {
		return nil, errx.New(ErrCodeEduAssetNotFound, "设备不存在")
	}
	if in.RecordedAt == "" {
		return nil, errx.New(ErrCodeEduAssetParam, "采集时间必填")
	}
	if err := s.repo.CreateEduSensorReading(db, in); err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "创建读数失败", err)
	}
	return in, nil
}

// GetEduMaintPlans 维护计划列表
func (s *EduadminService) GetEduMaintPlans() ([]model.EduMaintPlan, error) {
	list, err := s.repo.ListEduMaintPlans(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "查询维护计划列表失败", err)
	}
	return list, nil
}
