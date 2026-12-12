// Package repo asset：主机资产数据访问（包说明见 repo.go）。只做查询与写库；
// 业务规则（校验、IP 唯一性判定、跳板机校验、数据权限范围折算、排序白名单、
// 事务编排、TOFU 语义）留在 service。首参 db 为当前会话（全局库或事务 tx）。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/asset/model"
)

// ---------- 查询 ----------

// CountHostByIP 统计未删除主机中占用该内网IP的行数（新建时 IP 唯一性判定）
func (Repo) CountHostByIP(db *gorm.DB, ip string) (int64, error) {
	var count int64
	err := db.Model(&model.AssetHost{}).Where("ip = ?", ip).Count(&count).Error
	return count, err
}

// CountHostByIPExcludeID 统计除指定主机外占用该内网IP的行数（更新时判定；无占用返回 0）
func (Repo) CountHostByIPExcludeID(db *gorm.DB, ip string, excludeID uint) (int64, error) {
	var count int64
	err := db.Model(&model.AssetHost{}).Where("ip = ? AND id <> ?", ip, excludeID).Count(&count).Error
	return count, err
}

// CountHostByID 统计未删除主机中该 ID 的行数（跳板机存在性校验；0 = 不存在或已软删除）
func (Repo) CountHostByID(db *gorm.DB, id uint) (int64, error) {
	var count int64
	err := db.Model(&model.AssetHost{}).Where("id = ?", id).Count(&count).Error
	return count, err
}

// FindHostByID 按主键取主机（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindHostByID(db *gorm.DB, id uint) (*model.AssetHost, error) {
	var row model.AssetHost
	err := db.First(&row, id).Error
	return &row, err
}

// FindHostDetailByID 按主键取主机并预载机房/机柜/产品线（详情接口；记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindHostDetailByID(db *gorm.DB, id uint) (*model.AssetHost, error) {
	var row model.AssetHost
	err := db.Preload("Room").Preload("Rack").Preload("ProductLines").First(&row, id).Error
	return &row, err
}

// FindHostsByIDs 按主键批量取主机（软删除/不存在的主机自然排除；可能少于入参个数）
func (Repo) FindHostsByIDs(db *gorm.DB, ids []uint) ([]model.AssetHost, error) {
	var rows []model.AssetHost
	err := db.Find(&rows, ids).Error
	return rows, err
}

// FindProductLinesByIDs 按主键批量取产品线（缺失的 ID 自然排除）
func (Repo) FindProductLinesByIDs(db *gorm.DB, ids []uint) ([]model.AssetProductLine, error) {
	var rows []model.AssetProductLine
	err := db.Find(&rows, ids).Error
	return rows, err
}

// HostListFilter 主机列表查询条件（均为 service 解析后的落库参数：
// 数据权限范围已折算为主机 ID 集合，排序列/方向已经过白名单解析）
type HostListFilter struct {
	ScopeIDs      []uint                  // 数据权限范围：非超管时为主机 ID 全集（nil = 不过滤）
	Keyword       string                  // 主机名/IP/SN/负责人模糊匹配（空串不过滤）
	Status        string                  // 状态等值过滤（空串不过滤）
	RoomID        *uint                   // 机房过滤（nil 或 <=0 不过滤）
	ProductLineID *uint                   // 产品线过滤（nil 或 <=0 不过滤）
	SortColumn    string                  // 排序列（service 白名单解析）
	SortOrder     string                  // 排序方向 ASC/DESC（service 白名单解析）
	Paginate      func(*gorm.DB) *gorm.DB // GVA 标准分页 scope（info.Paginate()）
}

// AssetHostPage 主机列表分页：动态过滤链 + Count + 分页 Find（含 Room/Rack/ProductLines 预载）；
// 无匹配记录返回空列表与 total=0
func (Repo) AssetHostPage(db *gorm.DB, f HostListFilter) ([]*model.AssetHost, int64, error) {
	q := db.Model(&model.AssetHost{})
	if f.ScopeIDs != nil {
		q = q.Where("id IN ?", f.ScopeIDs)
	}
	if f.Keyword != "" {
		kw := "%" + f.Keyword + "%"
		q = q.Where("hostname LIKE ? OR ip LIKE ? OR sn LIKE ? OR owner LIKE ?", kw, kw, kw, kw)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.RoomID != nil && *f.RoomID > 0 {
		q = q.Where("room_id = ?", *f.RoomID)
	}
	if f.ProductLineID != nil && *f.ProductLineID > 0 {
		q = q.Joins("JOIN asset_host_product_lines ON asset_host_product_lines.asset_host_id = asset_hosts.id").
			Where("asset_host_product_lines.asset_product_line_id = ?", *f.ProductLineID)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []*model.AssetHost
	err := q.Scopes(f.Paginate).Preload("Room").Preload("Rack").Preload("ProductLines").
		Order(f.SortColumn + " " + f.SortOrder).Find(&list).Error
	return list, total, err
}

// ---------- 写库 ----------

// PurgeDeletedHostByIP 物理清理该内网IP的软删除行（同 IP 重建时避开唯一索引冲突）
func (Repo) PurgeDeletedHostByIP(db *gorm.DB, ip string) error {
	return db.Unscoped().
		Where("ip = ? AND deleted_at IS NOT NULL", ip).
		Delete(&model.AssetHost{}).Error
}

// CreateHost 落库主机
func (Repo) CreateHost(db *gorm.DB, h *model.AssetHost) error {
	return db.Create(h).Error
}

// UpdateHostColumns 按主键更新主机基础列（Omit 关联与 ssh_fp：指纹仅经 SSH 链路 TOFU 录入）
func (Repo) UpdateHostColumns(db *gorm.DB, h *model.AssetHost) error {
	return db.Model(&model.AssetHost{}).Where("id = ?", h.ID).
		Omit("ProductLines", "ssh_fp").Updates(h).Error
}

// UpdateHostJumpHost 显式写跳板机列（指针为 nil 时写 NULL，保证「取消跳板机」生效）
func (Repo) UpdateHostJumpHost(db *gorm.DB, id uint, jumpHostID *uint) error {
	return db.Model(&model.AssetHost{}).Where("id = ?", id).
		Update("jump_host_id", jumpHostID).Error
}

// UpdateHostSSHFPIfEmpty 仅在当前指纹为空时写入 SSH 指纹（TOFU 首录，已有值不覆盖），
// 返回受影响行数（0 = 已有指纹或主机不存在）
func (Repo) UpdateHostSSHFPIfEmpty(db *gorm.DB, id uint, fingerprint string) (int64, error) {
	res := db.Model(&model.AssetHost{}).
		Where("id = ? AND (ssh_fp IS NULL OR ssh_fp = '')", id).
		Update("ssh_fp", fingerprint)
	return res.RowsAffected, res.Error
}

// ClearHostProductLines 清空主机的产品线关联
func (Repo) ClearHostProductLines(db *gorm.DB, h *model.AssetHost) error {
	return db.Model(h).Association("ProductLines").Clear()
}

// ReplaceHostProductLines 重写主机的产品线关联
func (Repo) ReplaceHostProductLines(db *gorm.DB, h *model.AssetHost, lines []model.AssetProductLine) error {
	return db.Model(h).Association("ProductLines").Replace(&lines)
}

// DeleteHost 软删除单台主机
func (Repo) DeleteHost(db *gorm.DB, h *model.AssetHost) error {
	return db.Delete(h).Error
}

// DeleteHostsByIDs 按主键批量软删除主机
func (Repo) DeleteHostsByIDs(db *gorm.DB, ids []uint) error {
	return db.Delete(&model.AssetHost{}, ids).Error
}

// DeleteHostProductLines 物理清理主机的产品线关联行（批量删除主机前的 join 表清理）
func (Repo) DeleteHostProductLines(db *gorm.DB, hostIDs []uint) error {
	return db.Exec("DELETE FROM asset_host_product_lines WHERE asset_host_id IN ?", hostIDs).Error
}

// ---------- 批量导入 / 云同步 / 采集回填 ----------

// FindHostsBySNs 按 SN 集合取主机行（Unscoped 含软删行，供软删占用判定；无匹配返回空切片、无错误）
func (Repo) FindHostsBySNs(db *gorm.DB, sns []string) ([]model.AssetHost, error) {
	var rows []model.AssetHost
	err := db.Unscoped().Where("sn IN ?", sns).Find(&rows).Error
	return rows, err
}

// ListHostIPRows 取全部非空内网 IP 的主机行（Unscoped 含软删行，仅 id/ip 两列，供 IP 占用表；无匹配返回空切片、无错误）
func (Repo) ListHostIPRows(db *gorm.DB) ([]model.AssetHost, error) {
	var rows []model.AssetHost
	err := db.Unscoped().Select("id, ip").Where("ip <> ''").Find(&rows).Error
	return rows, err
}

// FindHostsByIPs 按 IP 批量取主机行（Unscoped 含软删行，供导入预判创建/更新与占用；
// 无匹配行返回空切片、nil 错误）
func (Repo) FindHostsByIPs(db *gorm.DB, ips []string) ([]model.AssetHost, error) {
	var existing []model.AssetHost
	err := db.Unscoped().Where("ip IN ?", ips).Find(&existing).Error
	return existing, err
}

// CreateHostsInBatches 批量插入主机资产（每批 500 条；失败返回 gorm 错误）
func (Repo) CreateHostsInBatches(db *gorm.DB, hosts []*model.AssetHost) error {
	return db.CreateInBatches(hosts, 500).Error
}

// UpdateHostColumnsByMap 按主键更新主机指定列（采集回填与云同步回写共用；行不存在时影响 0 行、不报错）
func (Repo) UpdateHostColumnsByMap(db *gorm.DB, id uint, cols map[string]any) error {
	return db.Model(&model.AssetHost{}).Where("id = ?", id).Updates(cols).Error
}
