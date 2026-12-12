// Package service 白泽 Kubernetes 多集群服务（M4 K1）
package service

import (
	"fmt"

	agentSvc "github.com/hequan2017/new-ops/server/plugin/agent/service"
	"github.com/hequan2017/new-ops/server/plugin/asset/crypto"
	"github.com/hequan2017/new-ops/server/plugin/k8s/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// K8sClusterService 集群服务
type K8sClusterService struct{ serviceBase }

// validateCluster 集群校验（纯逻辑）
func validateCluster(c *model.K8sCluster, kubeconfig string) error {
	if c == nil || c.Name == "" {
		return newK8sErr(ErrCodeClusterNameRequired, "集群名称不能为空")
	}
	if kubeconfig == "" {
		return newK8sErr(ErrCodeKubeconfigInvalid, "kubeconfig 内容不能为空")
	}
	return nil
}

// parseKubeconfig 解析 kubeconfig 并构造 clientset（不发起网络请求）
func parseKubeconfig(kubeconfig string) (*kubernetes.Clientset, string, error) {
	cfg, err := clientcmd.RESTConfigFromKubeConfig([]byte(kubeconfig))
	if err != nil {
		return nil, "", fmt.Errorf("kubeconfig 解析失败: %w", err)
	}
	server := cfg.Host
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, server, fmt.Errorf("构造 clientset 失败: %w", err)
	}
	return cs, server, nil
}

// agentRESTConfig agent 模式集群 RESTConfig：HTTP 请求经集群内 agent 的 ServiceAccount 代理（K4）
func agentRESTConfig(c *model.K8sCluster) *rest.Config {
	return &rest.Config{
		Host:      "https://kubernetes.default.svc",
		Transport: &agentSvc.AgentDockerTransport{AssetID: c.AssetID, FrameType: "k8s_req"},
	}
}

// CreateCluster 注册集群（kubeconfig AES-256-GCM 加密落库 + 解析校验 + 连接测试；
// viaAgent 走集群内 agent 代理，无 kubeconfig）
func (s *K8sClusterService) CreateCluster(c *model.K8sCluster, kubeconfig string) error {
	if c.ViaAgent {
		return s.createAgentCluster(c)
	}
	if err := validateCluster(c, kubeconfig); err != nil {
		return err
	}
	db := s.dbh()
	count, err := s.repo.CountK8sClusterByName(db, c.Name)
	if err != nil {
		return errx.Wrap(ErrCodeK8sStore, "查询集群重名失败", err)
	}
	if count > 0 {
		return newK8sErr(ErrCodeClusterDuplicate, fmt.Sprintf("集群已存在: %s", c.Name))
	}
	cs, server, err := parseKubeconfig(kubeconfig)
	if err != nil {
		return err
	}
	// 连接测试：失败不阻断注册（网络波动常见），状态记为离线，可随时 TestCluster 重测
	c.Server = server
	c.Status = model.K8sStatusOffline
	if sv, err := cs.Discovery().ServerVersion(); err == nil {
		c.Version = sv.GitVersion
		c.Status = model.K8sStatusOnline
	}
	cipher, err := crypto.Encrypt(kubeconfig)
	if err != nil {
		return err
	}
	c.KubeconfigCipher = cipher
	if err := s.repo.CreateK8sCluster(db, c); err != nil {
		return errx.Wrap(ErrCodeK8sStore, "创建集群失败", err)
	}
	return nil
}

// createAgentCluster agent 模式注册：无 kubeconfig，凭 assetId 经集群内 agent 代理（K4；连接测试 best-effort）
func (s *K8sClusterService) createAgentCluster(c *model.K8sCluster) error {
	if c == nil || c.Name == "" {
		return newK8sErr(ErrCodeClusterNameRequired, "集群名称不能为空")
	}
	if c.AssetID == 0 {
		return newK8sErr(ErrCodeK8sAgentAssetRequired, "agent 模式必须关联资产（集群内运行 Agent 的节点）")
	}
	db := s.dbh()
	count, err := s.repo.CountK8sClusterByName(db, c.Name)
	if err != nil {
		return errx.Wrap(ErrCodeK8sStore, "查询集群重名失败", err)
	}
	if count > 0 {
		return newK8sErr(ErrCodeClusterDuplicate, fmt.Sprintf("集群已存在: %s", c.Name))
	}
	c.Server = fmt.Sprintf("agent://asset-%d", c.AssetID)
	c.Status = model.K8sStatusOffline
	if cs, err := kubernetes.NewForConfig(agentRESTConfig(c)); err == nil {
		if sv, verr := cs.Discovery().ServerVersion(); verr == nil {
			c.Version = sv.GitVersion
			c.Status = model.K8sStatusOnline
		}
	}
	if err := s.repo.CreateK8sCluster(db, c); err != nil {
		return errx.Wrap(ErrCodeK8sStore, "创建集群失败", err)
	}
	return nil
}

// DeleteCluster 删除集群
func (s *K8sClusterService) DeleteCluster(id uint) error {
	if err := s.repo.DeleteK8sCluster(s.dbh(), id); err != nil {
		return errx.Wrap(ErrCodeK8sStore, "删除集群失败", err)
	}
	invalidateClientsetCache(id)
	return nil
}

// GetClusterList 集群列表（密文与 kubeconfig 均不返回，模型字段已 json:"-"）
func (s *K8sClusterService) GetClusterList(keyword string) ([]*model.K8sCluster, error) {
	list, err := s.repo.K8sClusterList(s.dbh(), keyword)
	if err != nil {
		return nil, errx.Wrap(ErrCodeK8sStore, "查询集群列表失败", err)
	}
	return list, nil
}

// TestCluster 对已注册集群做连接测试（解密 kubeconfig → ServerVersion）
func (s *K8sClusterService) TestCluster(id uint) (version string, err error) {
	c, err := s.repo.FindK8sCluster(s.dbh(), id)
	if err != nil {
		return "", errx.Wrap(ErrCodeK8sStore, "查询集群失败", err)
	}
	if c.ViaAgent {
		cs, err := kubernetes.NewForConfig(agentRESTConfig(c))
		if err != nil {
			return "", err
		}
		sv, err := cs.Discovery().ServerVersion()
		if err != nil {
			return "", fmt.Errorf("集群连接失败: %w", err)
		}
		return sv.GitVersion, nil
	}
	kubeconfig, err := crypto.Decrypt(c.KubeconfigCipher)
	if err != nil {
		return "", fmt.Errorf("kubeconfig 解密失败: %w", err)
	}
	cs, _, err := parseKubeconfig(kubeconfig)
	if err != nil {
		return "", err
	}
	sv, err := cs.Discovery().ServerVersion()
	if err != nil {
		return "", fmt.Errorf("集群连接失败: %w", err)
	}
	return sv.GitVersion, nil
}
