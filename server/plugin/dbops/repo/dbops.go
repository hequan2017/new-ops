// Package repo dbops 数据访问层：只做查询与写库；业务规则（实例校验/密码加解密/工单状态机与
// 乐观锁决策/goInception 提交编排）留在 service。方法首参 db 为当前会话（全局库、事务 tx
// 或备份库会话），由 service 决定传入哪一个。
package repo

import (
	"time"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/dbops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/data"
)

// Repo dbops 数据访问（无状态，可零值使用）
type Repo struct{}

// ---------- 实例 ----------

// InstanceCountByName 按名查实例数（重名校验）
func (Repo) InstanceCountByName(db *gorm.DB, name string) (int64, error) {
	var count int64
	err := db.Model(&model.DbopsInstance{}).Where("name = ?", name).Count(&count).Error
	return count, err
}

// CreateInstance 落库实例
func (Repo) CreateInstance(db *gorm.DB, inst *model.DbopsInstance) error {
	return db.Create(inst).Error
}

// UpdateInstanceColumns 更新实例指定列
func (Repo) UpdateInstanceColumns(db *gorm.DB, id uint, cols map[string]any) error {
	return db.Model(&model.DbopsInstance{}).Where("id = ?", id).Updates(cols).Error
}

// DeleteInstance 删除实例
func (Repo) DeleteInstance(db *gorm.DB, id uint) error {
	return db.Delete(&model.DbopsInstance{}, id).Error
}

// InstanceList 实例列表（keyword 对名称/主机/备注模糊，status 精确；id 倒序）
func (Repo) InstanceList(db *gorm.DB, keyword, status string) ([]*model.DbopsInstance, error) {
	var list []*model.DbopsInstance
	q := db.Model(&model.DbopsInstance{})
	if keyword != "" {
		kw := "%" + keyword + "%"
		q = q.Where("name LIKE ? OR host LIKE ? OR notes LIKE ?", kw, kw, kw)
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	err := q.Order("id DESC").Find(&list).Error
	return list, err
}

// FindInstance 取实例（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindInstance(db *gorm.DB, id uint) (*model.DbopsInstance, error) {
	var inst model.DbopsInstance
	err := db.First(&inst, id).Error
	return &inst, err
}

// ---------- SQL 工单 ----------

// OrderCountByStatus 实例名下处于给定状态的工单数（删除实例前的未结束工单守卫）
func (Repo) OrderCountByStatus(db *gorm.DB, instanceID uint, statuses []string) (int64, error) {
	var count int64
	err := db.Model(&model.DbopsOrder{}).
		Where("instance_id = ? AND status IN ?", instanceID, statuses).
		Count(&count).Error
	return count, err
}

// CreateOrder 落库工单
func (Repo) CreateOrder(db *gorm.DB, order *model.DbopsOrder) error {
	return db.Create(order).Error
}

// FindOrder 取工单（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindOrder(db *gorm.DB, id uint) (*model.DbopsOrder, error) {
	var order model.DbopsOrder
	err := db.First(&order, id).Error
	return &order, err
}

// UpdateOrderIfStatus 乐观锁条件更新：仅当工单仍处于 from 状态时更新 cols，返回受影响行数
// （0=状态已被并发改走）。防审核/执行/取消并发互相覆盖。
func (Repo) UpdateOrderIfStatus(db *gorm.DB, id uint, from string, cols map[string]any) (int64, error) {
	res := db.Model(&model.DbopsOrder{}).
		Where("id = ? AND status = ?", id, from).
		Updates(cols)
	return res.RowsAffected, res.Error
}

// UpdateOrderColumns 更新工单指定列（无状态条件）
func (Repo) UpdateOrderColumns(db *gorm.DB, id uint, cols map[string]any) error {
	return db.Model(&model.DbopsOrder{}).Where("id = ?", id).Updates(cols).Error
}

// OrderFilter 工单列表过滤条件（归属/发起人/状态 + 分页；page/pageSize 已由 service 归一）
type OrderFilter struct {
	Creator   string
	Status    string
	UserID    uint
	OnlyOwner bool // 普通用户仅本人
	Page      int
	PageSize  int
}

// OrderList 工单分页（id 倒序；data.Page 统一口径）
func (Repo) OrderList(db *gorm.DB, f OrderFilter) ([]*model.DbopsOrder, int64, error) {
	q := db.Model(&model.DbopsOrder{})
	if f.OnlyOwner {
		q = q.Where("user_id = ?", f.UserID)
	}
	if f.Creator != "" {
		q = q.Where("creator LIKE ?", "%"+f.Creator+"%")
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	q = q.Order("id DESC")
	var list []*model.DbopsOrder
	total, err := data.Page(q, f.Page, f.PageSize, &list)
	return list, total, err
}

// FailOrdersStaleInStatus 把 updated_at 早于 cutoff 的指定状态工单置为给定列值，返回受影响行数
// （启动清扫滞留"执行中"工单用）
func (Repo) FailOrdersStaleInStatus(db *gorm.DB, status string, cutoff time.Time, cols map[string]any) (int64, error) {
	res := db.Model(&model.DbopsOrder{}).
		Where("status = ? AND updated_at < ?", status, cutoff).
		Updates(cols)
	return res.RowsAffected, res.Error
}

// ---------- 审核引擎配置 ----------

// FindDefaultInceptionConfig 取默认审核引擎配置（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindDefaultInceptionConfig(db *gorm.DB) (*model.DbopsInceptionConfig, error) {
	var cfg model.DbopsInceptionConfig
	err := db.Where("name = ?", "default").First(&cfg).Error
	return &cfg, err
}

// InceptionConfigCountByName 按配置名查配置数
func (Repo) InceptionConfigCountByName(db *gorm.DB, name string) (int64, error) {
	var count int64
	err := db.Model(&model.DbopsInceptionConfig{}).Where("name = ?", name).Count(&count).Error
	return count, err
}

// CreateInceptionConfig 落库审核引擎配置
func (Repo) CreateInceptionConfig(db *gorm.DB, cfg *model.DbopsInceptionConfig) error {
	return db.Create(cfg).Error
}

// UpdateInceptionConfigColumns 按配置名更新指定列
func (Repo) UpdateInceptionConfigColumns(db *gorm.DB, name string, cols map[string]any) error {
	return db.Model(&model.DbopsInceptionConfig{}).Where("name = ?", name).Updates(cols).Error
}

// ---------- 备份库回滚语句 ----------
// 以下两个方法的 db 为备份库会话（goInception 回滚备份库，非底座库），由 service 建连后传入。

// RollbackStatement 备份库回滚语句记录
type RollbackStatement struct {
	OpidTime          string
	RollbackStatement string
}

// BackupInfoTableBySeq 备份库信息表 $_$Inception_backup_information$_$：opid_time → 回滚表名
// （仅 tablename 非空行；表名带 schema 前缀）
func (Repo) BackupInfoTableBySeq(backup *gorm.DB, schema string, seqs []string) (map[string]string, error) {
	type infoRow struct {
		OpidTime  string
		Tablename string
	}
	var infos []infoRow
	err := backup.Table(schema+".$_$Inception_backup_information$_$").
		Select("opid_time, tablename").Where("opid_time IN ?", seqs).Scan(&infos).Error
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(infos))
	for _, ir := range infos {
		if ir.Tablename != "" {
			out[ir.OpidTime] = schema + "." + ir.Tablename
		}
	}
	return out, nil
}

// BackupRollbackStatements 备份库回滚表：按 opid_time 批量取回滚语句
func (Repo) BackupRollbackStatements(backup *gorm.DB, table string, seqs []string) ([]RollbackStatement, error) {
	var recs []RollbackStatement
	err := backup.Table(table).
		Select("opid_time, rollback_statement").
		Where("opid_time IN ?", seqs).Scan(&recs).Error
	return recs, err
}
