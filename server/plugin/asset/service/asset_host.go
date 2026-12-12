package service

import (
	"errors"
	"fmt"
	"strings"

	"github.com/hequan2017/new-ops/server/model/common/request"
	"github.com/hequan2017/new-ops/server/plugin/asset/model"
	"github.com/hequan2017/new-ops/server/plugin/asset/repo"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
	"gorm.io/gorm"
)

// AssetHostService 主机资产服务
type AssetHostService struct{ serviceBase }

// CreateAssetHost 创建主机资产（校验 + IP 唯一性 + 产品线关联 + 变更历史）
func (s *AssetHostService) CreateAssetHost(h *model.AssetHost, operator string) error {
	if err := validateHost(h); err != nil {
		return err
	}
	if err := s.validateJumpTarget(h.JumpHostID); err != nil {
		return err
	}
	h.SSHFP = "" // 指纹仅经 SSH 链路 TOFU 录入，不接受创建请求预置
	db := s.dbh()
	// 同 IP 存在软删除行时先物理清理，避免唯一索引冲突（该 IP 视为已释放）；
	// 清理失败会让后续主写入撞唯一索引，故不再丢弃错误
	if err := s.repo.PurgeDeletedHostByIP(db, h.IP); err != nil {
		return errx.Wrap(ErrCodeAssetStore, "清理同IP已删除行失败", err)
	}
	count, err := s.repo.CountHostByIP(db, h.IP)
	if err != nil {
		return errx.Wrap(ErrCodeAssetStore, "查询IP是否已存在失败", err)
	}
	if count > 0 {
		return newServiceErr(ErrCodeIPDuplicate, fmt.Sprintf("内网IP已存在: %s", h.IP))
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := s.repo.CreateHost(tx, h); err != nil {
			return errx.Wrap(ErrCodeAssetStore, "创建主机失败", err)
		}
		if err := s.replaceProductLines(tx, h); err != nil {
			return err
		}
		recordHostHistory(tx, h.ID, model.HostHistoryCreate, h, operator)
		return nil
	})
}

// DeleteAssetHost 删除主机资产（软删除，联动清理产品线关联 + 变更历史）
func (s *AssetHostService) DeleteAssetHost(id uint, operator string) error {
	return s.dbh().Transaction(func(tx *gorm.DB) error {
		host, err := s.repo.FindHostByID(tx, id)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return errx.Wrap(ErrCodeAssetStore, "查询主机失败", err)
		}
		if err := s.repo.ClearHostProductLines(tx, host); err != nil {
			return errx.Wrap(ErrCodeAssetStore, "清理产品线关联失败", err)
		}
		if err := s.repo.DeleteHost(tx, host); err != nil {
			return errx.Wrap(ErrCodeAssetStore, "删除主机失败", err)
		}
		recordHostHistory(tx, host.ID, model.HostHistoryDelete, *host, operator)
		return nil
	})
}

// DeleteAssetHostByIds 批量删除主机资产（一次载入 + 批量清关联/软删/记历史，消除逐台 N+1）
func (s *AssetHostService) DeleteAssetHostByIds(ids []uint, operator string) error {
	if len(ids) == 0 {
		return nil
	}
	return s.dbh().Transaction(func(tx *gorm.DB) error {
		// 软删除/不存在的主机自然排除（与逐台 First+跳过语义一致）
		hosts, err := s.repo.FindHostsByIDs(tx, ids)
		if err != nil {
			return errx.Wrap(ErrCodeAssetStore, "查询主机失败", err)
		}
		if len(hosts) == 0 {
			return nil
		}
		foundIDs := make([]uint, 0, len(hosts))
		for _, h := range hosts {
			foundIDs = append(foundIDs, h.ID)
		}
		if err := s.repo.DeleteHostProductLines(tx, foundIDs); err != nil {
			return errx.Wrap(ErrCodeAssetStore, "清理产品线关联失败", err)
		}
		if err := s.repo.DeleteHostsByIDs(tx, foundIDs); err != nil {
			return errx.Wrap(ErrCodeAssetStore, "删除主机失败", err)
		}
		for _, h := range hosts {
			recordHostHistory(tx, h.ID, model.HostHistoryDelete, h, operator)
		}
		return nil
	})
}

// UpdateAssetHost 更新主机资产（校验 + IP 占用检查 + 关联重写 + 变更历史）
func (s *AssetHostService) UpdateAssetHost(h *model.AssetHost, operator string) error {
	if err := validateHost(h); err != nil {
		return err
	}
	if err := s.validateJumpTarget(h.JumpHostID); err != nil {
		return err
	}
	db := s.dbh()
	count, err := s.repo.CountHostByIPExcludeID(db, h.IP, h.ID)
	if err != nil {
		return errx.Wrap(ErrCodeAssetStore, "查询IP占用失败", err)
	}
	if count > 0 {
		return newServiceErr(ErrCodeIPDuplicate, fmt.Sprintf("内网IP已被其他资产占用: %s", h.IP))
	}
	return db.Transaction(func(tx *gorm.DB) error {
		// ssh_fp 不经通用 CRUD 修改（仅 SSH 链路 TOFU 录入，防请求伪造绕过校验）
		if err := s.repo.UpdateHostColumns(tx, h); err != nil {
			return errx.Wrap(ErrCodeAssetStore, "更新主机失败", err)
		}
		// 指针零值 GORM Updates 会跳过，显式写入保证「取消跳板机」生效
		if err := s.repo.UpdateHostJumpHost(tx, h.ID, h.JumpHostID); err != nil {
			return errx.Wrap(ErrCodeAssetStore, "更新跳板机字段失败", err)
		}
		if err := s.replaceProductLines(tx, h); err != nil {
			return err
		}
		recordHostHistory(tx, h.ID, model.HostHistoryUpdate, h, operator)
		return nil
	})
}

// validateJumpTarget 跳板机存在性校验（软删除后的主机不可再用作跳板）
func (s *AssetHostService) validateJumpTarget(jumpHostID *uint) error {
	if jumpHostID == nil || *jumpHostID == 0 {
		return nil
	}
	count, err := s.repo.CountHostByID(s.dbh(), *jumpHostID)
	if err != nil {
		return errx.Wrap(ErrCodeAssetStore, "查询跳板机失败", err)
	}
	if count == 0 {
		return newServiceErr(ErrCodeJumpHostInvalid, fmt.Sprintf("跳板机不存在(id=%d)", *jumpHostID))
	}
	return nil
}

// GetAssetHost 根据 ID 获取主机资产（含机房/机柜/产品线）
func (s *AssetHostService) GetAssetHost(id uint) (h *model.AssetHost, err error) {
	h, err = s.repo.FindHostDetailByID(s.dbh(), id)
	if err != nil {
		return h, errx.Wrap(ErrCodeAssetStore, "查询主机失败", err)
	}
	return h, nil
}

// CheckHostInScope 单机数据权限校验：888 放行；其他用户仅可访问其资产组内主机
// （find/history 等按 ID 直查的接口在取数前调用，避免绕过列表层的 scope 过滤）
func (s *AssetHostService) CheckHostInScope(hostID uint, scope *HostUserScope) (bool, error) {
	if scope == nil || scope.IsSuperAdmin {
		return true, nil
	}
	ids, err := new(AssetGroupService).GetUserAuthorizedHostIDs(scope.UserID)
	if err != nil {
		return false, err
	}
	for _, id := range ids {
		if id == hostID {
			return true, nil
		}
	}
	return false, nil
}

// HostUserScope 主机数据权限范围：888 全量；其他用户仅见其资产组内主机
type HostUserScope struct {
	IsSuperAdmin bool
	UserID       uint
}

// hostSortColumns 主机列表排序白名单：API 字段名 → 数据库列（防注入，白名单外回退默认 id DESC）
var hostSortColumns = map[string]string{
	"id":            "asset_hosts.id",
	"updatedAt":     "asset_hosts.updated_at",
	"lastCollectAt": "asset_hosts.last_collect_at",
}

// resolveHostSort 解析排序参数：sortField 未命中白名单整体回退默认 asset_hosts.id DESC；
// 命中白名单时 sortOrder 仅接受 asc/desc（大小写不敏感），其余一律按 desc
func resolveHostSort(sortField, sortOrder string) (column, order string) {
	col, ok := hostSortColumns[sortField]
	if !ok {
		return "asset_hosts.id", "DESC"
	}
	order = "DESC"
	if strings.ToLower(sortOrder) == "asc" {
		order = "ASC"
	}
	return col, order
}

// GetAssetHostList 分页查询主机资产
// 过滤：keyword（主机名/IP/SN/负责人模糊）、status、roomId、productLineId、数据权限 scope；
// 排序：sortField/sortOrder 白名单解析（见 resolveHostSort），默认 id 倒序
func (s *AssetHostService) GetAssetHostList(info request.PageInfo, status string, roomID, productLineID *uint, scope *HostUserScope, sortField, sortOrder string) (list []*model.AssetHost, total int64, err error) {
	var scopeIDs []uint
	if scope != nil && !scope.IsSuperAdmin {
		ids, err := new(AssetGroupService).GetUserAuthorizedHostIDs(scope.UserID)
		if err != nil {
			return nil, 0, err
		}
		if len(ids) == 0 {
			return []*model.AssetHost{}, 0, nil
		}
		scopeIDs = ids
	}
	sortColumn, sortDir := resolveHostSort(sortField, sortOrder)
	list, total, err = s.repo.AssetHostPage(s.dbh(), repo.HostListFilter{
		ScopeIDs:      scopeIDs,
		Keyword:       info.Keyword,
		Status:        status,
		RoomID:        roomID,
		ProductLineID: productLineID,
		SortColumn:    sortColumn,
		SortOrder:     sortDir,
		Paginate:      info.Paginate(),
	})
	if err != nil {
		return nil, 0, errx.Wrap(ErrCodeAssetStore, "查询主机列表失败", err)
	}
	return list, total, nil
}

// RecordHostFingerprint TOFU 录入主机 SSH 公钥指纹（仅当前值为空时写入，已有值不覆盖；
// 供 term 跳板级联等跨插件链路在首连成功后回填，采集通道在 CollectHostFromCredential 内回填）
func (s *AssetHostService) RecordHostFingerprint(hostID uint, fingerprint, operator string) error {
	if fingerprint == "" {
		return nil
	}
	db := s.dbh()
	affected, err := s.repo.UpdateHostSSHFPIfEmpty(db, hostID, fingerprint)
	if err != nil {
		return errx.Wrap(ErrCodeAssetStore, "写入SSH指纹失败", err)
	}
	if affected > 0 {
		recordHostHistory(db, hostID, model.HostHistoryUpdate,
			map[string]any{"action": "TOFU录入SSH指纹", "ssh_fp": fingerprint}, operator)
	}
	return nil
}

// replaceProductLines 重写主机-产品线关联（按传入 ProductLines 的 ID）
func (s *AssetHostService) replaceProductLines(tx *gorm.DB, h *model.AssetHost) error {
	if len(h.ProductLines) == 0 {
		if err := s.repo.ClearHostProductLines(tx, h); err != nil {
			return errx.Wrap(ErrCodeAssetStore, "清理产品线关联失败", err)
		}
		return nil
	}
	ids := make([]uint, 0, len(h.ProductLines))
	for _, pl := range h.ProductLines {
		ids = append(ids, pl.ID)
	}
	lines, err := s.repo.FindProductLinesByIDs(tx, ids)
	if err != nil {
		return errx.Wrap(ErrCodeAssetStore, "查询产品线失败", err)
	}
	if err := s.repo.ReplaceHostProductLines(tx, h, lines); err != nil {
		return errx.Wrap(ErrCodeAssetStore, "重写产品线关联失败", err)
	}
	return nil
}
