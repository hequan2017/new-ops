package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// ---------- 数据同步 ----------

// FindEduSyncAdapter 按主键取同步适配器（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindEduSyncAdapter(db *gorm.DB, id uint) (*model.EduSyncAdapter, error) {
	var adapter model.EduSyncAdapter
	err := db.First(&adapter, id).Error
	return &adapter, err
}

// CreateEduSyncAdapter 落库同步适配器
func (Repo) CreateEduSyncAdapter(db *gorm.DB, in *model.EduSyncAdapter) error {
	return db.Create(in).Error
}

// UpdateEduSyncAdapterColumns 更新适配器指定列（条件为主键，取自传入行）
func (Repo) UpdateEduSyncAdapterColumns(db *gorm.DB, adapter *model.EduSyncAdapter, cols map[string]any) error {
	return db.Model(adapter).Updates(cols).Error
}

// EduSyncAdapterList 适配器全量（id 升序，上限 100）
func (Repo) EduSyncAdapterList(db *gorm.DB) ([]model.EduSyncAdapter, error) {
	var list []model.EduSyncAdapter
	err := db.Order("id ASC").Limit(100).Find(&list).Error
	return list, err
}

// CreateEduSyncTask 落库同步任务执行记录
func (Repo) CreateEduSyncTask(db *gorm.DB, task *model.EduSyncTask) error {
	return db.Create(task).Error
}

// EduSyncTaskPage 任务执行记录分页（adapterId>0 过滤，id 倒序；先 Count 后 Offset/Limit）
func (Repo) EduSyncTaskPage(db *gorm.DB, adapterId uint, page, pageSize int) ([]model.EduSyncTask, int64, error) {
	q := db.Model(&model.EduSyncTask{})
	if adapterId > 0 {
		q = q.Where("adapter_id = ?", adapterId)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.EduSyncTask
	err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}

// CountEduRecordByDomainKey 唯一键去重计数：指定域+外部键的全场景记录数
func (Repo) CountEduRecordByDomainKey(db *gorm.DB, domain, externalKey string) (int64, error) {
	var count int64
	err := db.Model(&model.EduRecord{}).
		Where("domain = ? AND external_key = ?", domain, externalKey).Count(&count).Error
	return count, err
}
