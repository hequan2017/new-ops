package service

import (
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/asset/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// asset 插件错误码补充（机房/机柜/产品线）
const (
	ErrCodeRoomNameRequired = 1005
	ErrCodeRoomDuplicate    = 1006
	ErrCodeRackRoomNotFound = 1007
	ErrCodePLNameRequired   = 1008
	ErrCodePLDuplicate      = 1009
	ErrCodeRoomHasRacks     = 1010
	ErrCodeRackNameRequired = 1011
)

// AssetRoomService 机房服务
type AssetRoomService struct{ serviceBase }

// validateRoom 机房校验（纯逻辑）
func validateRoom(r *model.AssetRoom) error {
	if r == nil || r.Name == "" {
		return newServiceErr(ErrCodeRoomNameRequired, "机房名称不能为空")
	}
	return nil
}

// CreateAssetRoom 创建机房（名称唯一）
func (s *AssetRoomService) CreateAssetRoom(r *model.AssetRoom) error {
	if err := validateRoom(r); err != nil {
		return err
	}
	count, err := s.repo.RoomCountByName(s.dbh(), r.Name)
	if err != nil {
		return errx.Wrap(ErrCodeAssetStore, "查询机房重名计数失败", err)
	}
	if count > 0 {
		return newServiceErr(ErrCodeRoomDuplicate, fmt.Sprintf("机房已存在: %s", r.Name))
	}
	if err := s.repo.CreateRoom(s.dbh(), r); err != nil {
		return errx.Wrap(ErrCodeAssetStore, "创建机房失败", err)
	}
	return nil
}

// DeleteAssetRoom 删除机房（存在机柜时禁止删除）
func (s *AssetRoomService) DeleteAssetRoom(id uint) error {
	count, err := s.repo.RackCountByRoom(s.dbh(), id)
	if err != nil {
		return errx.Wrap(ErrCodeAssetStore, "查询机房机柜计数失败", err)
	}
	if count > 0 {
		return newServiceErr(ErrCodeRoomHasRacks, "该机房下存在机柜，请先删除机柜")
	}
	if err := s.repo.DeleteRoom(s.dbh(), id); err != nil {
		return errx.Wrap(ErrCodeAssetStore, "删除机房失败", err)
	}
	return nil
}

// UpdateAssetRoom 更新机房
func (s *AssetRoomService) UpdateAssetRoom(r *model.AssetRoom) error {
	if err := validateRoom(r); err != nil {
		return err
	}
	count, err := s.repo.RoomCountByNameExcludeID(s.dbh(), r.ID, r.Name)
	if err != nil {
		return errx.Wrap(ErrCodeAssetStore, "查询机房重名计数失败", err)
	}
	if count > 0 {
		return newServiceErr(ErrCodeRoomDuplicate, fmt.Sprintf("机房已存在: %s", r.Name))
	}
	if err := s.repo.UpdateRoomColumns(s.dbh(), r.ID, map[string]any{
		"name":    r.Name,
		"region":  r.Region,
		"address": r.Address,
		"notes":   r.Notes,
	}); err != nil {
		return errx.Wrap(ErrCodeAssetStore, "更新机房失败", err)
	}
	return nil
}

// GetAssetRoomList 机房全量列表（机房数量有限，不分页，供下拉与页面使用）
func (s *AssetRoomService) GetAssetRoomList(keyword string) (list []*model.AssetRoom, err error) {
	list, err = s.repo.RoomList(s.dbh(), keyword)
	if err != nil {
		return nil, errx.Wrap(ErrCodeAssetStore, "查询机房列表失败", err)
	}
	return list, nil
}

// AssetRackService 机柜服务
type AssetRackService struct{ serviceBase }

// validateRack 机柜校验（纯逻辑）
func validateRack(r *model.AssetRack) error {
	if r == nil || r.Name == "" {
		return newServiceErr(ErrCodeRackNameRequired, "机柜名称不能为空")
	}
	if r.RoomID == 0 {
		return newServiceErr(ErrCodeRackRoomNotFound, "请选择所属机房")
	}
	if r.TotalU < 0 {
		return newServiceErr(ErrCodeRoomNameRequired, "总U数不能为负")
	}
	return nil
}

// CreateAssetRack 创建机柜（校验机房存在）
func (s *AssetRackService) CreateAssetRack(r *model.AssetRack) error {
	if err := validateRack(r); err != nil {
		return err
	}
	if _, err := s.repo.FindRoom(s.dbh(), r.RoomID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return newServiceErr(ErrCodeRackRoomNotFound, "所属机房不存在")
		}
		return errx.Wrap(ErrCodeAssetStore, "查询所属机房失败", err)
	}
	if err := s.repo.CreateRack(s.dbh(), r); err != nil {
		return errx.Wrap(ErrCodeAssetStore, "创建机柜失败", err)
	}
	return nil
}

// DeleteAssetRack 删除机柜
func (s *AssetRackService) DeleteAssetRack(id uint) error {
	if err := s.repo.DeleteRack(s.dbh(), id); err != nil {
		return errx.Wrap(ErrCodeAssetStore, "删除机柜失败", err)
	}
	return nil
}

// UpdateAssetRack 更新机柜
func (s *AssetRackService) UpdateAssetRack(r *model.AssetRack) error {
	if err := validateRack(r); err != nil {
		return err
	}
	if err := s.repo.UpdateRackColumns(s.dbh(), r.ID, map[string]any{
		"room_id": r.RoomID,
		"name":    r.Name,
		"total_u": r.TotalU,
		"notes":   r.Notes,
	}); err != nil {
		return errx.Wrap(ErrCodeAssetStore, "更新机柜失败", err)
	}
	return nil
}

// GetAssetRackList 机柜列表（可按机房过滤）
func (s *AssetRackService) GetAssetRackList(roomID *uint) (list []*model.AssetRack, err error) {
	list, err = s.repo.RackList(s.dbh(), roomID)
	if err != nil {
		return nil, errx.Wrap(ErrCodeAssetStore, "查询机柜列表失败", err)
	}
	return list, nil
}

// AssetProductLineService 产品线服务
type AssetProductLineService struct{ serviceBase }

// validateProductLine 产品线校验（纯逻辑）
func validateProductLine(p *model.AssetProductLine) error {
	if p == nil || p.Name == "" {
		return newServiceErr(ErrCodePLNameRequired, "产品线名称不能为空")
	}
	return nil
}

// CreateAssetProductLine 创建产品线（名称唯一）
func (s *AssetProductLineService) CreateAssetProductLine(p *model.AssetProductLine) error {
	if err := validateProductLine(p); err != nil {
		return err
	}
	count, err := s.repo.ProductLineCountByName(s.dbh(), p.Name)
	if err != nil {
		return errx.Wrap(ErrCodeAssetStore, "查询产品线重名计数失败", err)
	}
	if count > 0 {
		return newServiceErr(ErrCodePLDuplicate, fmt.Sprintf("产品线已存在: %s", p.Name))
	}
	if err := s.repo.CreateProductLine(s.dbh(), p); err != nil {
		return errx.Wrap(ErrCodeAssetStore, "创建产品线失败", err)
	}
	return nil
}

// DeleteAssetProductLine 删除产品线（先清空主机关联）
func (s *AssetProductLineService) DeleteAssetProductLine(id uint) error {
	return s.dbh().Transaction(func(tx *gorm.DB) error {
		pl, err := s.repo.FindProductLine(tx, id)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return errx.Wrap(ErrCodeAssetStore, "查询产品线失败", err)
		}
		if err := s.repo.ClearProductLineHosts(tx, pl); err != nil {
			return errx.Wrap(ErrCodeAssetStore, "清空产品线主机关联失败", err)
		}
		if err := s.repo.DeleteProductLine(tx, pl); err != nil {
			return errx.Wrap(ErrCodeAssetStore, "删除产品线失败", err)
		}
		return nil
	})
}

// UpdateAssetProductLine 更新产品线
func (s *AssetProductLineService) UpdateAssetProductLine(p *model.AssetProductLine) error {
	if err := validateProductLine(p); err != nil {
		return err
	}
	count, err := s.repo.ProductLineCountByNameExcludeID(s.dbh(), p.ID, p.Name)
	if err != nil {
		return errx.Wrap(ErrCodeAssetStore, "查询产品线重名计数失败", err)
	}
	if count > 0 {
		return newServiceErr(ErrCodePLDuplicate, fmt.Sprintf("产品线已存在: %s", p.Name))
	}
	if err := s.repo.UpdateProductLineColumns(s.dbh(), p.ID, map[string]any{
		"name":  p.Name,
		"owner": p.Owner,
		"level": p.Level,
		"notes": p.Notes,
	}); err != nil {
		return errx.Wrap(ErrCodeAssetStore, "更新产品线失败", err)
	}
	return nil
}

// GetAssetProductLineList 产品线全量列表
func (s *AssetProductLineService) GetAssetProductLineList(keyword string) (list []*model.AssetProductLine, err error) {
	list, err = s.repo.ProductLineList(s.dbh(), keyword)
	if err != nil {
		return nil, errx.Wrap(ErrCodeAssetStore, "查询产品线列表失败", err)
	}
	return list, nil
}
