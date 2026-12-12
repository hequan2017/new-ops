package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// ---------- 设备资产（service/asset.go） ----------

// FindEduAssetByID 按主键取设备（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindEduAssetByID(db *gorm.DB, id uint) (*model.EduAsset, error) {
	var asset model.EduAsset
	err := db.First(&asset, id).Error
	return &asset, err
}

// UpdateEduAssetColumns 更新设备指定列（条件为主键，取自传入行）
func (Repo) UpdateEduAssetColumns(db *gorm.DB, asset *model.EduAsset, cols map[string]any) error {
	return db.Model(asset).Updates(cols).Error
}

// CreateEduAsset 落库设备
func (Repo) CreateEduAsset(db *gorm.DB, in *model.EduAsset) error {
	return db.Create(in).Error
}

// ListEduAssets 设备全量列表（id 升序，上限 200；空表返回空切片）
func (Repo) ListEduAssets(db *gorm.DB) ([]model.EduAsset, error) {
	var list []model.EduAsset
	err := db.Order("id ASC").Limit(200).Find(&list).Error
	return list, err
}

// ListEduSensorReadings 设备时序读数（id 升序，上限 200；空表返回空切片）
func (Repo) ListEduSensorReadings(db *gorm.DB, assetId uint) ([]model.EduSensorReading, error) {
	var readings []model.EduSensorReading
	err := db.Where("asset_id = ?", assetId).Order("id ASC").Limit(200).Find(&readings).Error
	return readings, err
}

// CreateEduSensorReading 落库读数
func (Repo) CreateEduSensorReading(db *gorm.DB, in *model.EduSensorReading) error {
	return db.Create(in).Error
}

// FindEduMaintPlanByAsset 按设备取维护计划（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindEduMaintPlanByAsset(db *gorm.DB, assetId uint) (*model.EduMaintPlan, error) {
	var plan model.EduMaintPlan
	err := db.Where("asset_id = ?", assetId).First(&plan).Error
	return &plan, err
}

// UpdateEduMaintPlanColumns 更新维护计划指定列（条件为主键，取自传入行）
func (Repo) UpdateEduMaintPlanColumns(db *gorm.DB, plan *model.EduMaintPlan, cols map[string]any) error {
	return db.Model(plan).Updates(cols).Error
}

// CreateEduMaintPlan 落库维护计划
func (Repo) CreateEduMaintPlan(db *gorm.DB, plan *model.EduMaintPlan) error {
	return db.Create(plan).Error
}

// ListEduMaintPlans 维护计划全量列表（id 升序，上限 200；空表返回空切片）
func (Repo) ListEduMaintPlans(db *gorm.DB) ([]model.EduMaintPlan, error) {
	var list []model.EduMaintPlan
	err := db.Order("id ASC").Limit(200).Find(&list).Error
	return list, err
}
