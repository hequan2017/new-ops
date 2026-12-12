// k8s 命名空间授权聚合数据访问（对应 service/k8s_rbac.go 的授权写入与浏览面隔离取数）

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/k8s/model"
)

// ---------- 命名空间授权 CRUD ----------

// DeleteK8sNsGrantSoftDeleted 硬清同键软删残留（唯一索引含软删行，重新授权前必须物理清理；
// Unscoped 跳过软删条件，无残留影响 0 行）
func (Repo) DeleteK8sNsGrantSoftDeleted(db *gorm.DB, clusterID uint, namespace string, userID uint) error {
	return db.Unscoped().
		Where("cluster_id = ? AND namespace = ? AND user_id = ? AND deleted_at IS NOT NULL", clusterID, namespace, userID).
		Delete(&model.K8sNsGrant{}).Error
}

// CountK8sNsGrant 同键授权计数（重复授权校验）
func (Repo) CountK8sNsGrant(db *gorm.DB, clusterID uint, namespace string, userID uint) (count int64, err error) {
	err = db.Model(&model.K8sNsGrant{}).
		Where("cluster_id = ? AND namespace = ? AND user_id = ?", clusterID, namespace, userID).
		Count(&count).Error
	return count, err
}

// CreateK8sNsGrant 落库授权
func (Repo) CreateK8sNsGrant(db *gorm.DB, g *model.K8sNsGrant) error {
	return db.Create(g).Error
}

// DeleteK8sNsGrant 按主键收回授权（模型含 DeletedAt，软删除；授权不存在影响 0 行）
func (Repo) DeleteK8sNsGrant(db *gorm.DB, id uint) error {
	return db.Delete(&model.K8sNsGrant{}, id).Error
}

// ---------- 命名空间授权查询 ----------

// K8sNsGrantListOfUser 用户在集群被授权的行（浏览面隔离 granted 集合的源数据）
func (Repo) K8sNsGrantListOfUser(db *gorm.DB, clusterID, userID uint) (rows []model.K8sNsGrant, err error) {
	err = db.Where("cluster_id = ? AND user_id = ?", clusterID, userID).Find(&rows).Error
	return rows, err
}

// K8sNsGrantListByCluster 集群授权清单（namespace,user_id 升序，888 管理面展示）
func (Repo) K8sNsGrantListByCluster(db *gorm.DB, clusterID uint) (rows []model.K8sNsGrant, err error) {
	err = db.Where("cluster_id = ?", clusterID).Order("namespace, user_id").Find(&rows).Error
	return rows, err
}

// FindSysUserNameNickName 跨域读 sys_users 取用户名与昵称（授权清单装饰展示；保留 Table 直查写法
// 不引入关联模型；独立结构承接——Scan 会按列覆写同名映射字段，不可扫进预填结构；
// 行不存在或读失败错误原样返回，由 service 按旁路读口径处理）
func (Repo) FindSysUserNameNickName(db *gorm.DB, userID uint) (username, nickName string, err error) {
	var u struct {
		Username string `gorm:"column:username"`
		NickName string `gorm:"column:nick_name"`
	}
	err = db.Table("sys_users").Select("username, nick_name").Where("id = ?", userID).Scan(&u).Error
	return u.Username, u.NickName, err
}
