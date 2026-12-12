package repo

import (
	"time"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/container/model"
)

// ---------- 容器资源统计采样（service/stats_history.go；5 分钟采样 7 天留存） ----------

// CreateStatsSample 落库单个采样点
func (Repo) CreateStatsSample(db *gorm.DB, sample *model.DockerStatsSample) error {
	return db.Create(sample).Error
}

// DeleteStatsSamplesBefore 删除 created_at 早于 cutoff 的采样点一批（留存清理；过期不存在影响 0 行）
func (Repo) DeleteStatsSamplesBefore(db *gorm.DB, cutoff time.Time) error {
	return db.Where("created_at < ?", cutoff).Delete(&model.DockerStatsSample{}).Error
}

// StatsSampleList 容器统计历史（endpoint_id+container_id+created_at 起点过滤，
// created_at 倒序截 limit 后由 service 反转为正序供绘图；无数据返回空切片）
func (Repo) StatsSampleList(db *gorm.DB, endpointID uint, containerID string, since time.Time, limit int) ([]model.DockerStatsSample, error) {
	var list []model.DockerStatsSample
	err := db.
		Where("endpoint_id = ? AND container_id = ? AND created_at > ?", endpointID, containerID, since).
		Order("created_at DESC").Limit(limit).Find(&list).Error
	return list, err
}
