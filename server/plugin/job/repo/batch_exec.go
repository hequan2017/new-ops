// 批量执行数据访问（对应 service/batch_exec.go）：
// 只做查询与写库，原样返回 gorm 错误/行数；主机授权判定、批次状态机与执行编排留在 service。
// 变量组被批次引用的计数（与脚本引用计数同为跨聚合查询）也归入本文件。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/model/common/request"
	assetModel "github.com/hequan2017/new-ops/server/plugin/asset/model"
	"github.com/hequan2017/new-ops/server/plugin/job/model"
)

// ---------- 主机快照（asset 表，只读） ----------

// FindAssetHosts 按ID批量取主机快照（软删除/不存在的主机不返回；无匹配返回空切片）
func (Repo) FindAssetHosts(db *gorm.DB, ids []uint) ([]assetModel.AssetHost, error) {
	var found []assetModel.AssetHost
	err := db.Find(&found, ids).Error
	return found, err
}

// AssetGroupHostRow 主机→资产组关联扫描行（asset_group_hosts 中间表）
type AssetGroupHostRow struct {
	HostID  uint
	GroupID uint
}

// FindAssetGroupHostRows 批量取主机所属资产组（group_id 升序；无匹配返回空切片）
func (Repo) FindAssetGroupHostRows(db *gorm.DB, hostIDs []uint) ([]AssetGroupHostRow, error) {
	var rows []AssetGroupHostRow
	err := db.Table("asset_group_hosts").Where("host_id IN ?", hostIDs).
		Order("group_id ASC").Select("host_id, group_id").Find(&rows).Error
	return rows, err
}

// ---------- 批次 ----------

// CreateJobExecRecord 落库批次
func (Repo) CreateJobExecRecord(db *gorm.DB, record *model.JobExecRecord) error {
	return db.Create(record).Error
}

// FindJobExecRecord 按ID取批次（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindJobExecRecord(db *gorm.DB, id uint) (*model.JobExecRecord, error) {
	var record model.JobExecRecord
	err := db.First(&record, id).Error
	return &record, err
}

// UpdateJobExecRecordColumns 更新批次指定列（条件为主键ID，记录不存在返回 0 行不报错）
func (Repo) UpdateJobExecRecordColumns(db *gorm.DB, id uint, cols map[string]any) error {
	return db.Model(&model.JobExecRecord{}).Where("id = ?", id).Updates(cols).Error
}

// CountJobRecordByVarGroup 变量组被执行批次引用数（删除守卫；未被引用返回 0）
func (Repo) CountJobRecordByVarGroup(db *gorm.DB, variableGroupID uint) (int64, error) {
	var used int64
	err := db.Model(&model.JobExecRecord{}).
		Where("variable_group_id = ?", variableGroupID).Limit(1).Count(&used).Error
	return used, err
}

// JobExecRecordPage 批次分页（isSuperAdmin=false 时仅本人批次，status 非空按状态过滤；id 倒序；
// 无记录返回空列表与 0）
func (Repo) JobExecRecordPage(db *gorm.DB, info request.PageInfo, userID uint, isSuperAdmin bool, status string) ([]*model.JobExecRecord, int64, error) {
	q := db.Model(&model.JobExecRecord{})
	if !isSuperAdmin {
		q = q.Where("user_id = ?", userID)
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []*model.JobExecRecord
	err := q.Scopes(info.Paginate()).Order("id DESC").Find(&list).Error
	return list, total, err
}

// ---------- 批次结果 ----------

// CreateJobExecResult 落库单主机执行结果
func (Repo) CreateJobExecResult(db *gorm.DB, row *model.JobExecResult) error {
	return db.Create(row).Error
}

// JobExecResultList 批次结果列表（resultStatus 非空按状态过滤；id 升序，上限 1000；无记录返回空列表）
func (Repo) JobExecResultList(db *gorm.DB, recordID uint, resultStatus string) ([]*model.JobExecResult, error) {
	q := db.Where("record_id = ?", recordID)
	if resultStatus != "" {
		q = q.Where("status = ?", resultStatus)
	}
	var results []*model.JobExecResult
	err := q.Order("id ASC").Limit(1000).Find(&results).Error
	return results, err
}
