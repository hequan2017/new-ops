package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// FindEduIdpAdapterBySchool 按高校名取身份适配器（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindEduIdpAdapterBySchool(db *gorm.DB, school string) (*model.EduIdpAdapter, error) {
	var adapter model.EduIdpAdapter
	err := db.Where("school = ?", school).First(&adapter).Error
	return &adapter, err
}

// UpdateEduIdpAdapterColumns 更新适配器指定列（条件为主键，取自传入行）
func (Repo) UpdateEduIdpAdapterColumns(db *gorm.DB, adapter *model.EduIdpAdapter, cols map[string]any) error {
	return db.Model(adapter).Updates(cols).Error
}

// CreateEduIdpAdapter 落库适配器
func (Repo) CreateEduIdpAdapter(db *gorm.DB, in *model.EduIdpAdapter) error {
	return db.Create(in).Error
}

// EduIdpAdapterList 适配器全量列表（id 升序，上限 50）
func (Repo) EduIdpAdapterList(db *gorm.DB) ([]model.EduIdpAdapter, error) {
	var list []model.EduIdpAdapter
	err := db.Order("id ASC").Limit(50).Find(&list).Error
	return list, err
}

// CreateEduIdpUserSync 落库用户同步任务记录
func (Repo) CreateEduIdpUserSync(db *gorm.DB, task *model.EduIdpUserSync) error {
	return db.Create(task).Error
}
