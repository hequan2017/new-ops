package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
)

// ---------- 高校身份源对接 ----------

// FindCaFederationByID 按 ID 取对接配置（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindCaFederationByID(db *gorm.DB, id uint) (*model.CaFederation, error) {
	var fed model.CaFederation
	err := db.First(&fed, id).Error
	return &fed, err
}

// CreateCaFederation 落库对接配置
func (Repo) CreateCaFederation(db *gorm.DB, in *model.CaFederation) error {
	return db.Create(in).Error
}

// UpdateCaFederationColumns 更新对接配置指定列（条件为主键，取自传入行）
func (Repo) UpdateCaFederationColumns(db *gorm.DB, fed *model.CaFederation, updates map[string]any) error {
	return db.Model(fed).Updates(updates).Error
}

// CaFederationList 对接配置全量（id 升序，上限 50）
func (Repo) CaFederationList(db *gorm.DB) ([]model.CaFederation, error) {
	var list []model.CaFederation
	err := db.Order("id ASC").Limit(50).Find(&list).Error
	return list, err
}

// ---------- 同步用户与任务记录 ----------

// CaSyncUserPage 同步用户分页（院校/身份状态过滤，id 倒序）。
// 口径冻结：与 data.Page 不等价（page 下限 1 无全量模式；pageSize<1 或 >200 一律归一为
// 缺省 20，而非钳位 100），保留本地 Count+Offset/Limit；page/pageSize 已由 service 归一。
func (Repo) CaSyncUserPage(db *gorm.DB, school, identityStatus string, page, pageSize int) ([]model.CaSyncUser, int64, error) {
	q := db.Model(&model.CaSyncUser{})
	if school != "" {
		q = q.Where("school = ?", school)
	}
	if identityStatus != "" {
		q = q.Where("identity_status = ?", identityStatus)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.CaSyncUser
	err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}

// CaSyncTaskPage 任务记录分页（对接配置过滤，id 倒序）。
// 口径冻结：同 CaSyncUserPage（pageSize<1 或 >200 归一为 20，无全量口径），保留本地
// Count+Offset/Limit；page/pageSize 已由 service 归一。
func (Repo) CaSyncTaskPage(db *gorm.DB, federationId uint, page, pageSize int) ([]model.CaSyncTask, int64, error) {
	q := db.Model(&model.CaSyncTask{})
	if federationId > 0 {
		q = q.Where("federation_id = ?", federationId)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.CaSyncTask
	err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}

// CreateCaSyncTask 落库同步任务执行记录
func (Repo) CreateCaSyncTask(db *gorm.DB, task *model.CaSyncTask) error {
	return db.Create(task).Error
}

// FindCaSyncUserBySchoolNo 按院校+学号/工号取同步用户（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindCaSyncUserBySchoolNo(db *gorm.DB, school, userNo string) (*model.CaSyncUser, error) {
	var u model.CaSyncUser
	err := db.Where("school = ? AND user_no = ?", school, userNo).First(&u).Error
	return &u, err
}

// UpdateCaSyncUserColumns 更新同步用户指定列（条件为主键，取自传入行）
func (Repo) UpdateCaSyncUserColumns(db *gorm.DB, u *model.CaSyncUser, cols map[string]any) error {
	return db.Model(u).Updates(cols).Error
}

// CreateCaSyncUser 落库同步用户
func (Repo) CreateCaSyncUser(db *gorm.DB, rec *model.CaSyncUser) error {
	return db.Create(rec).Error
}
