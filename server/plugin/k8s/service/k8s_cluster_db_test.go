// Package service k8s：集群聚合 DB 路径单测（内存库注入）：注册（校验码/加密落库/agent 模式）、
// 列表 keyword 过滤与 id 倒序、删除、连接测试的「集群不存在」段、存储故障统一分段码
// （含原被丢弃的重名计数错误收紧为显式返回的路径）。
package service

import (
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/asset/crypto"
	"github.com/hequan2017/new-ops/server/plugin/k8s/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
	"gorm.io/gorm"
)

// testKubeconfig 最小 kubeconfig 文本（解析与 clientset 构造不联网；
// ServerVersion 指向本机拒连端口，连接测试按原实现口径记离线不阻断注册）
const testKubeconfig = `apiVersion: v1
kind: Config
clusters:
- cluster:
    server: https://127.0.0.1:6443
    insecure-skip-tls-verify: true
  name: c1
contexts:
- context:
    cluster: c1
    user: u1
  name: ctx1
current-context: ctx1
users:
- name: u1
  user:
    token: test-token
`

// k8sSeedCluster 直插一条集群（造数辅助，绕开加密与连接测试）
func k8sSeedCluster(t *testing.T, db *gorm.DB, name, remark string) *model.K8sCluster {
	t.Helper()
	c := &model.K8sCluster{Name: name, Remark: remark, Server: "https://127.0.0.1:6443", Status: model.K8sStatusOffline}
	if err := db.Create(c).Error; err != nil {
		t.Fatalf("造数集群 %s: %v", name, err)
	}
	return c
}

// TestCreateClusterDB 集群注册：名称/kubeconfig 校验码、加密落库、重名 1502、
// agent 模式校验与落库、表删除后创建报存储码（重名计数原丢弃 → 收紧为显式返回）
func TestCreateClusterDB(t *testing.T) {
	t.Setenv(crypto.MasterKeyEnv, "k8s-db-test-master-key")
	base, db := newK8sTestBase(t, &model.K8sCluster{})
	s := &K8sClusterService{base}

	// 校验码：缺名称 1501 / 缺 kubeconfig 1503
	wantK8sCode(t, "缺名称", s.CreateCluster(&model.K8sCluster{}, testKubeconfig), ErrCodeClusterNameRequired)
	wantK8sCode(t, "缺 kubeconfig", s.CreateCluster(&model.K8sCluster{Name: "c1"}, ""), ErrCodeKubeconfigInvalid)

	// 正常注册：Server 取自 kubeconfig 解析，kubeconfig 加密落库（原文不落库）
	c1 := &model.K8sCluster{Name: "c1", Remark: "r1"}
	if err := s.CreateCluster(c1, testKubeconfig); err != nil {
		t.Fatalf("注册集群: %v", err)
	}
	if c1.ID == 0 || c1.Server != "https://127.0.0.1:6443" ||
		c1.KubeconfigCipher == "" || c1.KubeconfigCipher == testKubeconfig {
		t.Fatalf("注册字段不符: %+v", c1)
	}
	var row model.K8sCluster
	if err := db.First(&row, c1.ID).Error; err != nil || row.Server != c1.Server || row.KubeconfigCipher != c1.KubeconfigCipher {
		t.Fatalf("应落库: err=%v row=%+v", err, row)
	}

	// 重名 1502
	wantK8sCode(t, "重名集群", s.CreateCluster(&model.K8sCluster{Name: "c1"}, testKubeconfig), ErrCodeClusterDuplicate)

	// agent 模式：缺 assetId 1515；带 assetId 落库（连接测试 best-effort 失败记离线）
	wantK8sCode(t, "agent 缺资产", s.CreateCluster(&model.K8sCluster{Name: "ag", ViaAgent: true}, ""), ErrCodeK8sAgentAssetRequired)
	ag := &model.K8sCluster{Name: "ag", ViaAgent: true, AssetID: 7}
	if err := s.CreateCluster(ag, ""); err != nil {
		t.Fatalf("agent 模式注册: %v", err)
	}
	if ag.ID == 0 || ag.Server != "agent://asset-7" || ag.Status != model.K8sStatusOffline {
		t.Fatalf("agent 注册字段不符: %+v", ag)
	}

	// 存储故障码：表删除后创建 → 重名计数查询失败 1516（原丢弃错误收紧为显式返回的路径）
	if err := db.Migrator().DropTable(&model.K8sCluster{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	wantK8sCode(t, "表被删后创建", s.CreateCluster(&model.K8sCluster{Name: "c2"}, testKubeconfig), ErrCodeK8sStore)
}

// TestClusterListDB 集群列表：keyword 命中名称/备注、id 倒序、存储故障码
func TestClusterListDB(t *testing.T) {
	base, db := newK8sTestBase(t, &model.K8sCluster{})
	s := &K8sClusterService{base}

	first := k8sSeedCluster(t, db, "prod", "生产")
	second := k8sSeedCluster(t, db, "dev", "测试")

	// 全量 id 倒序
	list, err := s.GetClusterList("")
	if err != nil || len(list) != 2 {
		t.Fatalf("列表应 2 条: err=%v n=%d", err, len(list))
	}
	if list[0].ID != second.ID || list[1].ID != first.ID {
		t.Fatalf("应 id 倒序: %+v", list)
	}

	// keyword 命中名称 / 命中备注
	list, err = s.GetClusterList("prod")
	if err != nil || len(list) != 1 || list[0].Name != "prod" {
		t.Fatalf("keyword 应命中名称: err=%v %+v", err, list)
	}
	list, err = s.GetClusterList("测试")
	if err != nil || len(list) != 1 || list[0].Name != "dev" {
		t.Fatalf("keyword 应命中备注: err=%v %+v", err, list)
	}

	// 存储故障码
	if err := db.Migrator().DropTable(&model.K8sCluster{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	_, err = s.GetClusterList("")
	wantK8sCode(t, "表被删后列表", err, ErrCodeK8sStore)
}

// TestDeleteClusterDB 删除集群：落库可见性、表删除后报存储码
func TestDeleteClusterDB(t *testing.T) {
	base, db := newK8sTestBase(t, &model.K8sCluster{})
	s := &K8sClusterService{base}

	c := k8sSeedCluster(t, db, "gone", "")
	if err := s.DeleteCluster(c.ID); err != nil {
		t.Fatalf("删除集群: %v", err)
	}
	var n int64
	if err := db.Model(&model.K8sCluster{}).Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("删除后应 0 条: err=%v n=%d", err, n)
	}

	// 存储故障码
	if err := db.Migrator().DropTable(&model.K8sCluster{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	wantK8sCode(t, "表被删后删除", s.DeleteCluster(1), ErrCodeK8sStore)
}

// TestTestClusterDB 连接测试：「集群不存在」段报查询失败存储码（含底层 not found）、
// agent 离线为裸连接错误（非存储错误）、表删除后报存储码
func TestTestClusterDB(t *testing.T) {
	base, db := newK8sTestBase(t, &model.K8sCluster{})
	s := &K8sClusterService{base}

	// 「集群不存在」段：无此 id（1516，Wrap 保留底层 ErrRecordNotFound 链）
	_, err := s.TestCluster(999)
	wantK8sCode(t, "集群不存在", err, ErrCodeK8sStore)

	// agent 模式集群离线（本测试内 agent 注册表为空）：连接失败为裸错误，不带分段码
	ag := &model.K8sCluster{Name: "ag", ViaAgent: true, AssetID: 7, Status: model.K8sStatusOffline}
	if err := db.Create(ag).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}
	_, err = s.TestCluster(ag.ID)
	if err == nil || errx.CodeOf(err) != 0 || !strings.Contains(err.Error(), "集群连接失败") {
		t.Fatalf("agent 离线应裸连接错误: %v", err)
	}

	// 存储故障码
	if err := db.Migrator().DropTable(&model.K8sCluster{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	wantK8sCode(t, "表被删后连接测试", func() error { _, err := s.TestCluster(1); return err }(), ErrCodeK8sStore)
}
