// k8s 集群聚合数据访问（服务层取数落库；对应 service/k8s_cluster.go 与各包级函数的集群读取）

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/k8s/model"
)

// ---------- 集群 CRUD ----------

// CountK8sClusterByName 按名称计数集群（注册重名校验；软删作用域自动排除已删行——已删的同名集群不计入，
// 同名重建会通过本检查、在落库时撞名称唯一索引）
func (Repo) CountK8sClusterByName(db *gorm.DB, name string) (count int64, err error) {
	err = db.Model(&model.K8sCluster{}).Where("name = ?", name).Count(&count).Error
	return count, err
}

// CreateK8sCluster 落库集群
func (Repo) CreateK8sCluster(db *gorm.DB, c *model.K8sCluster) error {
	return db.Create(c).Error
}

// DeleteK8sCluster 按主键删除集群（模型含 DeletedAt，软删除；集群不存在影响 0 行）
func (Repo) DeleteK8sCluster(db *gorm.DB, id uint) error {
	return db.Delete(&model.K8sCluster{}, id).Error
}

// K8sClusterList 集群列表：keyword 非空时按名称/备注模糊过滤，id 倒序
func (Repo) K8sClusterList(db *gorm.DB, keyword string) (list []*model.K8sCluster, err error) {
	q := db.Model(&model.K8sCluster{})
	if keyword != "" {
		kw := "%" + keyword + "%"
		q = q.Where("name LIKE ? OR remark LIKE ?", kw, kw)
	}
	err = q.Order("id DESC").Find(&list).Error
	return list, err
}

// FindK8sCluster 按主键取集群（不存在返回 gorm.ErrRecordNotFound，其余错误原样返回）
func (Repo) FindK8sCluster(db *gorm.DB, id uint) (*model.K8sCluster, error) {
	var c model.K8sCluster
	err := db.First(&c, id).Error
	return &c, err
}
