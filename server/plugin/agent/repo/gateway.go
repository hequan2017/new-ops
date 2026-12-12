// Agent 网关聚合数据访问：接入实例（令牌/心跳/注册信息）与 agent 上报指标。
// 只做查询与写库；令牌校验规则、在线判定、WS 注册与心跳节流留在 service。

package repo

import (
	"gorm.io/gorm"

	model "github.com/hequan2017/new-ops/server/plugin/agent/model"
	monitorModel "github.com/hequan2017/new-ops/server/plugin/monitor/model"
)

// ---------- 接入实例 ----------

// FindAgentInstanceByAssetID 按资产取接入实例（记录不存在返回 gorm.ErrRecordNotFound，dest 不变）
func (Repo) FindAgentInstanceByAssetID(db *gorm.DB, assetID uint, dest *model.AgentInstance) error {
	return db.Where("asset_id = ?", assetID).First(dest).Error
}

// FindAgentInstanceByTokenHash 按令牌哈希取接入实例（注册鉴权；记录不存在或已吊销返回 gorm.ErrRecordNotFound，dest 不变）
func (Repo) FindAgentInstanceByTokenHash(db *gorm.DB, tokenHash string, dest *model.AgentInstance) error {
	return db.Where("token_hash = ?", tokenHash).First(dest).Error
}

// SaveAgentInstance 落库接入实例（新建与重置令牌共用 Save：有主键即整行更新）
func (Repo) SaveAgentInstance(db *gorm.DB, inst *model.AgentInstance) error {
	return db.Save(inst).Error
}

// DeleteAgentInstance 按主键删除接入实例（吊销注册；软删除）
func (Repo) DeleteAgentInstance(db *gorm.DB, id uint) error {
	return db.Delete(&model.AgentInstance{}, id).Error
}

// UpdateAgentInstanceColumns 更新接入实例指定列（主键取自传入行；注册信息与心跳时间共用）
func (Repo) UpdateAgentInstanceColumns(db *gorm.DB, inst *model.AgentInstance, cols map[string]any) error {
	return db.Model(inst).Updates(cols).Error
}

// AgentInstanceList 接入实例全量（id 倒序；空表返回空切片）
func (Repo) AgentInstanceList(db *gorm.DB) ([]model.AgentInstance, error) {
	var list []model.AgentInstance
	err := db.Order("id DESC").Find(&list).Error
	return list, err
}

// AgentHostBrief 资产主机简表行（实例列表联表展示用）
type AgentHostBrief struct {
	ID       uint
	Hostname string
	IP       string
}

// AgentHostBriefList 资产主机简表（id/hostname/ip，供实例列表联主机名/IP）
func (Repo) AgentHostBriefList(db *gorm.DB) ([]AgentHostBrief, error) {
	var hosts []AgentHostBrief
	err := db.Table("asset_hosts").Select("id, hostname, ip").Find(&hosts).Error
	return hosts, err
}

// ---------- 指标 ----------

// CreateAgentMetrics agent 上报指标批量落 monitor_metric（失败原样返回错误，由调用方决定处置）
func (Repo) CreateAgentMetrics(db *gorm.DB, rows []monitorModel.MonitorMetric) error {
	return db.Create(&rows).Error
}
