// 训练产物聚合数据访问：压缩/训练产物登记、列表与删除。
// 只做查询与写库；路径防注入与方法白名单校验留在 service。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// CreateArtifact 落库训练/压缩产物
func (Repo) CreateArtifact(db *gorm.DB, art *model.LlmopsArtifact) error {
	return db.Create(art).Error
}

// FindArtifactList 产物列表（id 倒序；无数据返回空切片）
func (Repo) FindArtifactList(db *gorm.DB) ([]model.LlmopsArtifact, error) {
	var list []model.LlmopsArtifact
	err := db.Order("id desc").Find(&list).Error
	return list, err
}

// FindArtifactById 按主键取产物（不存在返回 gorm.ErrRecordNotFound，out 不变；
// 产物删除守卫与预测服务注册链路复用同一查询）
func (Repo) FindArtifactById(db *gorm.DB, id uint, out *model.LlmopsArtifact) error {
	return db.First(out, id).Error
}

// DeleteArtifact 按主键删除产物（软删除；返回影响行数，0 表示不存在）
func (Repo) DeleteArtifact(db *gorm.DB, id uint) (int64, error) {
	res := db.Delete(&model.LlmopsArtifact{}, id)
	return res.RowsAffected, res.Error
}
