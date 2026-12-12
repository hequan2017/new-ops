package service

import (
	"encoding/json"

	"github.com/hequan2017/new-ops/server/global"
	"github.com/hequan2017/new-ops/server/model/common/request"
	"github.com/hequan2017/new-ops/server/plugin/asset/model"
	"github.com/hequan2017/new-ops/server/plugin/asset/repo"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
	"gorm.io/gorm"
)

// recordHostHistory 在事务内记录主机资产变更历史（失败仅记日志不阻断主流程：
// 变更留痕是附随写，明确旁路，故错误只落日志、不向上传播）
func recordHostHistory(tx *gorm.DB, hostID uint, action string, snapshot any, operator string) {
	b, err := json.Marshal(snapshot)
	if err != nil {
		global.GVA_LOG.Warn("asset 历史快照序列化失败: " + err.Error())
		return
	}
	if err := (repo.Repo{}).CreateHostHistory(tx, &model.AssetHostHistory{
		HostID:   hostID,
		Action:   action,
		Snapshot: string(b),
		Operator: operator,
	}); err != nil {
		global.GVA_LOG.Warn("asset 历史记录写入失败: " + err.Error())
	}
}

// GetAssetHostHistoryList 分页查询主机变更历史（新→旧）
func (s *AssetHostService) GetAssetHostHistoryList(hostID uint, info request.PageInfo) (list []*model.AssetHostHistory, total int64, err error) {
	list, total, err = s.repo.HostHistoryPage(s.dbh(), hostID, info.Paginate())
	if err != nil {
		return nil, 0, errx.Wrap(ErrCodeAssetStore, "查询主机变更历史失败", err)
	}
	return list, total, nil
}
