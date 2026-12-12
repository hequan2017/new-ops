// k8s Helm chart 仓库聚合数据访问（对应 service/k8s_helm.go 的仓库登记取数落库）

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/k8s/model"
)

// ---------- Helm chart 仓库 CRUD ----------

// CountK8sHelmRepoByName 按名称计数仓库（登记重名校验；软删作用域自动排除已删行——已删的同名仓库不计入，
// 同名重建会通过本检查、在落库时撞名称唯一索引）
func (Repo) CountK8sHelmRepoByName(db *gorm.DB, name string) (count int64, err error) {
	err = db.Model(&model.K8sHelmRepo{}).Where("name = ?", name).Count(&count).Error
	return count, err
}

// CreateK8sHelmRepo 落库仓库登记
func (Repo) CreateK8sHelmRepo(db *gorm.DB, r *model.K8sHelmRepo) error {
	return db.Create(r).Error
}

// DeleteK8sHelmRepo 按主键删除仓库登记（模型含 DeletedAt，软删除；仓库不存在影响 0 行）
func (Repo) DeleteK8sHelmRepo(db *gorm.DB, id uint) error {
	return db.Delete(&model.K8sHelmRepo{}, id).Error
}

// K8sHelmRepoList 仓库全量列表（id 倒序）
func (Repo) K8sHelmRepoList(db *gorm.DB) (list []*model.K8sHelmRepo, err error) {
	err = db.Order("id DESC").Find(&list).Error
	return list, err
}

// FindK8sHelmRepo 按主键取仓库（不存在返回 gorm.ErrRecordNotFound，其余错误原样返回）
func (Repo) FindK8sHelmRepo(db *gorm.DB, id uint) (*model.K8sHelmRepo, error) {
	var r model.K8sHelmRepo
	err := db.First(&r, id).Error
	return &r, err
}
