package service

import (
	"fmt"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/asset/model"
	"github.com/hequan2017/new-ops/server/plugin/asset/repo"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// asset 插件错误码补充（资产组）
const (
	ErrCodeGroupNameRequired = 1012
	ErrCodeGroupDuplicate    = 1013
)

// AssetGroupService 资产组服务（数据权限单元）
type AssetGroupService struct{ serviceBase }

// validateGroup 资产组校验（纯逻辑）
func validateGroup(g *model.AssetGroup) error {
	if g == nil || g.Name == "" {
		return newServiceErr(ErrCodeGroupNameRequired, "资产组名称不能为空")
	}
	return nil
}

// CreateAssetGroup 创建资产组（名称唯一，可同时绑定主机与用户）
func (s *AssetGroupService) CreateAssetGroup(g *model.AssetGroup, hostIDs, userIDs []uint) error {
	if err := validateGroup(g); err != nil {
		return err
	}
	count, err := s.repo.GroupCountByName(s.dbh(), g.Name)
	if err != nil {
		return errx.Wrap(ErrCodeAssetStore, "查询资产组重名计数失败", err)
	}
	if count > 0 {
		return newServiceErr(ErrCodeGroupDuplicate, fmt.Sprintf("资产组已存在: %s", g.Name))
	}
	return s.dbh().Transaction(func(tx *gorm.DB) error {
		if err := s.repo.CreateGroup(tx, g); err != nil {
			return errx.Wrap(ErrCodeAssetStore, "创建资产组失败", err)
		}
		return s.replaceGroupRelations(tx, g.ID, hostIDs, userIDs)
	})
}

// DeleteAssetGroup 删除资产组（联动清理关联）
func (s *AssetGroupService) DeleteAssetGroup(id uint) error {
	return s.dbh().Transaction(func(tx *gorm.DB) error {
		if err := s.repo.DeleteGroupHostsByGroup(tx, id); err != nil {
			return errx.Wrap(ErrCodeAssetStore, "清理资产组主机关联失败", err)
		}
		if err := s.repo.DeleteGroupUsersByGroup(tx, id); err != nil {
			return errx.Wrap(ErrCodeAssetStore, "清理资产组用户关联失败", err)
		}
		if err := s.repo.DeleteGroup(tx, id); err != nil {
			return errx.Wrap(ErrCodeAssetStore, "删除资产组失败", err)
		}
		return nil
	})
}

// UpdateAssetGroup 更新资产组（名称唯一检查 + 关联重写）
func (s *AssetGroupService) UpdateAssetGroup(g *model.AssetGroup, hostIDs, userIDs []uint) error {
	if err := validateGroup(g); err != nil {
		return err
	}
	count, err := s.repo.GroupCountByNameExcludeID(s.dbh(), g.ID, g.Name)
	if err != nil {
		return errx.Wrap(ErrCodeAssetStore, "查询资产组重名计数失败", err)
	}
	if count > 0 {
		return newServiceErr(ErrCodeGroupDuplicate, fmt.Sprintf("资产组已存在: %s", g.Name))
	}
	return s.dbh().Transaction(func(tx *gorm.DB) error {
		if err := s.repo.UpdateGroupColumns(tx, g.ID, map[string]any{
			"name":  g.Name,
			"notes": g.Notes,
		}); err != nil {
			return errx.Wrap(ErrCodeAssetStore, "更新资产组失败", err)
		}
		return s.replaceGroupRelations(tx, g.ID, hostIDs, userIDs)
	})
}

// replaceGroupRelations 重写资产组的主机与用户关联
func (s *AssetGroupService) replaceGroupRelations(tx *gorm.DB, groupID uint, hostIDs, userIDs []uint) error {
	if err := s.repo.DeleteGroupHostsByGroup(tx, groupID); err != nil {
		return errx.Wrap(ErrCodeAssetStore, "清理资产组主机关联失败", err)
	}
	if err := s.repo.DeleteGroupUsersByGroup(tx, groupID); err != nil {
		return errx.Wrap(ErrCodeAssetStore, "清理资产组用户关联失败", err)
	}
	for _, hid := range hostIDs {
		if err := s.repo.CreateGroupHost(tx, &model.AssetGroupHost{GroupID: groupID, HostID: hid}); err != nil {
			return errx.Wrap(ErrCodeAssetStore, "写入资产组主机关联失败", err)
		}
	}
	for _, uid := range userIDs {
		if err := s.repo.CreateGroupUser(tx, &model.AssetGroupUser{GroupID: groupID, UserID: uid}); err != nil {
			return errx.Wrap(ErrCodeAssetStore, "写入资产组用户关联失败", err)
		}
	}
	return nil
}

// AssetGroupWithRelations 资产组列表项（含关联 ID）
type AssetGroupWithRelations struct {
	model.AssetGroup
	HostIDs []uint `json:"hostIds"`
	UserIDs []uint `json:"userIds"`
	HostNum int64  `json:"hostNum"`
	UserNum int64  `json:"userNum"`
}

// groupMappingRow 关联行（扫描用；与 repo 扫描行同型的别名，扫描结果直接喂给下方纯函数）
type groupMappingRow = repo.GroupMappingRow

// groupHostIDsByGroup 把组-主机行按组聚合（纯逻辑：优化前为每组一次 Pluck 的 N+1）
func groupHostIDsByGroup(rows []groupMappingRow) map[uint][]uint {
	out := make(map[uint][]uint)
	for _, r := range rows {
		out[r.GroupID] = append(out[r.GroupID], r.HostID)
	}
	return out
}

// groupUserIDsByGroup 把组-用户行按组聚合（纯逻辑）
func groupUserIDsByGroup(rows []groupMappingRow) map[uint][]uint {
	out := make(map[uint][]uint)
	for _, r := range rows {
		out[r.GroupID] = append(out[r.GroupID], r.UserID)
	}
	return out
}

// GetAssetGroupList 资产组全量列表（含关联 ID 与计数；两次批量查询消除 N+1）
func (s *AssetGroupService) GetAssetGroupList() (list []*AssetGroupWithRelations, err error) {
	groups, err := s.repo.GroupList(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeAssetStore, "查询资产组列表失败", err)
	}
	var hostRows, userRows []groupMappingRow
	if err = s.repo.GroupHostRows(s.dbh(), &hostRows); err != nil {
		return nil, errx.Wrap(ErrCodeAssetStore, "查询资产组主机关联失败", err)
	}
	if err = s.repo.GroupUserRows(s.dbh(), &userRows); err != nil {
		return nil, errx.Wrap(ErrCodeAssetStore, "查询资产组用户关联失败", err)
	}
	hostIndex := groupHostIDsByGroup(hostRows)
	userIndex := groupUserIDsByGroup(userRows)
	for i := range groups {
		item := &AssetGroupWithRelations{AssetGroup: groups[i]}
		item.HostIDs = hostIndex[groups[i].ID]
		item.UserIDs = userIndex[groups[i].ID]
		if item.HostIDs == nil {
			item.HostIDs = []uint{}
		}
		if item.UserIDs == nil {
			item.UserIDs = []uint{}
		}
		item.HostNum = int64(len(item.HostIDs))
		item.UserNum = int64(len(item.UserIDs))
		list = append(list, item)
	}
	return list, nil
}

// GetAssetGroupUserIDs 查询用户所属资产组绑定的全部主机 ID（数据权限过滤用）
func (s *AssetGroupService) GetUserAuthorizedHostIDs(userID uint) ([]uint, error) {
	ids, err := s.repo.AuthorizedHostIDsByUser(s.dbh(), userID)
	if err != nil {
		return nil, errx.Wrap(ErrCodeAssetStore, "查询用户授权主机失败", err)
	}
	return ids, nil
}
