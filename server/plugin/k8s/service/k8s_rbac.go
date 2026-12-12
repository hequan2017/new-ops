// Package service 三级 RBAC 之命名空间层：普通用户仅见授权 namespace（888 全量不经此表；
// 写操作与终端仍按 casbin 仅 888——本层只做浏览面隔离）
package service

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/k8s/model"
	"github.com/hequan2017/new-ops/server/plugin/k8s/repo"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// isSuperAdmin 超管判定（888）
func isSuperAdmin(authorityID uint) bool { return authorityID == 888 }

// grantedNamespaces 用户在集群被授权的 namespace 列表
func grantedNamespaces(db *gorm.DB, clusterID, userID uint) ([]string, error) {
	rows, err := repo.Repo{}.K8sNsGrantListOfUser(db, clusterID, userID)
	if err != nil {
		return nil, errx.Wrap(ErrCodeK8sStore, "查询命名空间授权失败", err)
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.Namespace)
	}
	return out, nil
}

// namespaceVisible 指定 namespace 对用户是否可见（超管恒真）
func namespaceVisible(db *gorm.DB, clusterID, userID, authorityID uint, namespace string) bool {
	if isSuperAdmin(authorityID) {
		return true
	}
	granted, err := grantedNamespaces(db, clusterID, userID)
	if err != nil {
		return false
	}
	for _, ns := range granted {
		if ns == namespace {
			return true
		}
	}
	return false
}

// scopedList 命名空间类列表统一过滤：超管按原语义（空=全部）；
// 普通用户显式 ns 须在授权内（否则空结果），空 ns 聚合全部授权 ns
func scopedList[T any](db *gorm.DB, clusterID, userID, authorityID uint, namespace string, fetch func(ns string) ([]T, error)) ([]T, error) {
	if isSuperAdmin(authorityID) {
		return fetch(namespace)
	}
	granted, err := grantedNamespaces(db, clusterID, userID)
	if err != nil {
		return nil, err
	}
	if namespace != "" {
		for _, ns := range granted {
			if ns == namespace {
				return fetch(namespace)
			}
		}
		return []T{}, nil
	}
	var out []T
	for _, ns := range granted {
		part, err := fetch(ns)
		if err != nil {
			return nil, err
		}
		out = append(out, part...)
	}
	if out == nil {
		out = []T{}
	}
	return out, nil
}

// NsVisibilityItem 命名空间可见性（前端下拉与授权管理共用）
type NsVisibilityItem struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Granted bool   `json:"granted"` // 对当前用户是否已授权（超管恒真）
}

// ListNamespacesForUser 集群实际 namespace 列表 + 当前用户授权标记
func (s *K8sClusterService) ListNamespacesForUser(clusterID, userID, authorityID uint) ([]NsVisibilityItem, error) {
	cs, _, err := clientsetForCluster(s.dbh(), clusterID)
	if err != nil {
		return nil, err
	}
	nsList, err := cs.CoreV1().Namespaces().List(context.Background(), metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("命名空间列表获取失败: %w", err)
	}
	grantedSet := map[string]bool{}
	if !isSuperAdmin(authorityID) {
		granted, err := grantedNamespaces(s.dbh(), clusterID, userID)
		if err != nil {
			return nil, err
		}
		for _, ns := range granted {
			grantedSet[ns] = true
		}
	}
	out := make([]NsVisibilityItem, 0, len(nsList.Items))
	for i := range nsList.Items {
		ns := &nsList.Items[i]
		out = append(out, NsVisibilityItem{
			Name:    ns.Name,
			Status:  string(ns.Status.Phase),
			Granted: isSuperAdmin(authorityID) || grantedSet[ns.Name],
		})
	}
	return out, nil
}

// CreateNsGrant 授予命名空间可见性（幂等）
func (s *K8sClusterService) CreateNsGrant(g *model.K8sNsGrant) error {
	if g.ClusterID == 0 || g.Namespace == "" || g.UserID == 0 {
		return newK8sErr(ErrCodeNamespaceReq, "clusterId/namespace/userId 必填")
	}
	db := s.dbh()
	// 先硬清同键软删残留：唯一索引含软删行，不清会以 2067 挡住重新授权（同 asset IP 唯一索引教训）
	if err := s.repo.DeleteK8sNsGrantSoftDeleted(db, g.ClusterID, g.Namespace, g.UserID); err != nil {
		return errx.Wrap(ErrCodeK8sStore, "清理授权软删残留失败", err)
	}
	count, err := s.repo.CountK8sNsGrant(db, g.ClusterID, g.Namespace, g.UserID)
	if err != nil {
		return errx.Wrap(ErrCodeK8sStore, "查询授权重名失败", err)
	}
	if count > 0 {
		return newK8sErr(ErrCodeClusterDuplicate, "该用户已被授权此命名空间")
	}
	if err := s.repo.CreateK8sNsGrant(db, g); err != nil {
		return errx.Wrap(ErrCodeK8sStore, "创建命名空间授权失败", err)
	}
	return nil
}

// DeleteNsGrant 收回授权
func (s *K8sClusterService) DeleteNsGrant(id uint) error {
	if err := s.repo.DeleteK8sNsGrant(s.dbh(), id); err != nil {
		return errx.Wrap(ErrCodeK8sStore, "收回命名空间授权失败", err)
	}
	return nil
}

// ListNsGrants 集群授权清单（含用户名，888 管理面）
type NsGrantItem struct {
	ID        uint   `json:"ID"`
	ClusterID uint   `json:"clusterId"`
	Namespace string `json:"namespace"`
	UserID    uint   `json:"userId"`
	Username  string `json:"username"`
	NickName  string `json:"nickName"`
}

func (s *K8sClusterService) ListNsGrants(clusterID uint) ([]NsGrantItem, error) {
	rows, err := s.repo.K8sNsGrantListByCluster(s.dbh(), clusterID)
	if err != nil {
		return nil, errx.Wrap(ErrCodeK8sStore, "查询授权清单失败", err)
	}
	out := make([]NsGrantItem, 0, len(rows))
	for _, r := range rows {
		item := NsGrantItem{ID: r.ID, ClusterID: r.ClusterID, Namespace: r.Namespace, UserID: r.UserID}
		// 用户名/昵称为旁路装饰读：sys_users 缺行或读失败仅留空，不阻断授权清单（维持原实现的忽略口径）
		username, nickName, _ := s.repo.FindSysUserNameNickName(s.dbh(), r.UserID)
		item.Username, item.NickName = username, nickName
		out = append(out, item)
	}
	return out, nil
}

// GuardNamespace 单对象读写守卫（detail/logs/yaml/history 等命名空间内资源）
func (s *K8sClusterService) GuardNamespace(clusterID, userID, authorityID uint, namespace string) error {
	if namespaceVisible(s.dbh(), clusterID, userID, authorityID, namespace) {
		return nil
	}
	return newK8sErr(ErrCodeNsForbidden, fmt.Sprintf("无命名空间 %s 的访问权限", namespace))
}

// ScopedOverview 总览的浏览面隔离：普通用户 namespaces/pods 计数按授权 ns 聚合（节点/用量为集群基础设施面保持只读汇总）
func (s *K8sClusterService) ScopedOverview(clusterID, userID, authorityID uint) (*ClusterOverview, error) {
	ov, err := s.GetClusterOverview(clusterID)
	if err != nil {
		return nil, err
	}
	if isSuperAdmin(authorityID) {
		return ov, nil
	}
	granted, err := grantedNamespaces(s.dbh(), clusterID, userID)
	if err != nil {
		return nil, err
	}
	ov.Namespaces = len(granted)
	if len(granted) == 0 {
		ov.Pods = PodSummary{}
		return ov, nil
	}
	cs, _, err := clientsetForCluster(s.dbh(), clusterID)
	if err != nil {
		return nil, err
	}
	total, running := 0, 0
	for _, ns := range granted {
		pods, err := cs.CoreV1().Pods(ns).List(context.Background(), metav1.ListOptions{})
		if err != nil {
			continue
		}
		total += len(pods.Items)
		for i := range pods.Items {
			if pods.Items[i].Status.Phase == "Running" {
				running++
			}
		}
	}
	ov.Pods = PodSummary{Total: total, Running: running}
	return ov, nil
}

// ---- 列表类 scoped 变体（委托原实现 + 本文件过滤） ----

func (s *K8sClusterService) ListPodsScoped(clusterID uint, namespace string, userID, authorityID uint) ([]PodInfo, error) {
	return scopedList(s.dbh(), clusterID, userID, authorityID, namespace, func(ns string) ([]PodInfo, error) {
		return s.ListPods(clusterID, ns)
	})
}

func (s *K8sClusterService) ListDeploymentsScoped(clusterID uint, namespace string, userID, authorityID uint) ([]DeploymentInfo, error) {
	return scopedList(s.dbh(), clusterID, userID, authorityID, namespace, func(ns string) ([]DeploymentInfo, error) {
		return s.ListDeployments(clusterID, ns)
	})
}

func (s *K8sClusterService) ListStatefulSetsScoped(clusterID uint, namespace string, userID, authorityID uint) ([]StatefulSetInfo, error) {
	return scopedList(s.dbh(), clusterID, userID, authorityID, namespace, func(ns string) ([]StatefulSetInfo, error) {
		return s.ListStatefulSets(clusterID, ns)
	})
}

func (s *K8sClusterService) ListDaemonSetsScoped(clusterID uint, namespace string, userID, authorityID uint) ([]DaemonSetInfo, error) {
	return scopedList(s.dbh(), clusterID, userID, authorityID, namespace, func(ns string) ([]DaemonSetInfo, error) {
		return s.ListDaemonSets(clusterID, ns)
	})
}

func (s *K8sClusterService) ListServicesScoped(clusterID uint, namespace string, userID, authorityID uint) ([]ServiceInfo, error) {
	return scopedList(s.dbh(), clusterID, userID, authorityID, namespace, func(ns string) ([]ServiceInfo, error) {
		return s.ListServices(clusterID, ns)
	})
}

func (s *K8sClusterService) ListConfigMapsScoped(clusterID uint, namespace string, userID, authorityID uint) ([]ConfigMapInfo, error) {
	return scopedList(s.dbh(), clusterID, userID, authorityID, namespace, func(ns string) ([]ConfigMapInfo, error) {
		return s.ListConfigMaps(clusterID, ns)
	})
}

func (s *K8sClusterService) ListSecretsScoped(clusterID uint, namespace string, userID, authorityID uint) ([]SecretInfo, error) {
	return scopedList(s.dbh(), clusterID, userID, authorityID, namespace, func(ns string) ([]SecretInfo, error) {
		return s.ListSecrets(clusterID, ns)
	})
}

func (s *K8sClusterService) ListPVCsScoped(clusterID uint, namespace string, userID, authorityID uint) ([]PVCInfo, error) {
	return scopedList(s.dbh(), clusterID, userID, authorityID, namespace, func(ns string) ([]PVCInfo, error) {
		return s.ListPVCs(clusterID, ns)
	})
}

func (s *K8sClusterService) ListIngressesScoped(clusterID uint, namespace string, userID, authorityID uint) ([]IngressInfo, error) {
	return scopedList(s.dbh(), clusterID, userID, authorityID, namespace, func(ns string) ([]IngressInfo, error) {
		return s.ListIngresses(clusterID, ns)
	})
}

func (s *K8sClusterService) ListEventsScoped(clusterID uint, namespace string, userID, authorityID uint) ([]EventInfo, error) {
	return scopedList(s.dbh(), clusterID, userID, authorityID, namespace, func(ns string) ([]EventInfo, error) {
		return s.ListEvents(clusterID, ns)
	})
}

func (s *K8sClusterService) ListHelmScoped(clusterID uint, namespace string, userID, authorityID uint) ([]HelmReleaseInfo, error) {
	return scopedList(s.dbh(), clusterID, userID, authorityID, namespace, func(ns string) ([]HelmReleaseInfo, error) {
		return s.ListHelmReleases(clusterID, ns)
	})
}
