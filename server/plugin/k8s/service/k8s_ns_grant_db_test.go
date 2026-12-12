// Package service k8s：命名空间授权聚合 DB 路径单测（内存库注入）：授权写入字段、软删残留清理后
// 幂等重授、重复授权 1502、按集群清单与排序、sys_users 装饰读忽略口径、grantedNamespaces 纯查库段、
// scopedList 过滤聚合、存储故障统一分段码（含原被丢弃的清理写/重名计数收紧为显式返回的路径）。
package service

import (
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/k8s/model"
)

// TestCreateNsGrantDB 授权写入：必填校验 1506、字段落库、重复授权 1502、
// 软删残留清理后幂等重授（清理写原丢弃 → 收紧为检查）、表删除后授权报存储码
func TestCreateNsGrantDB(t *testing.T) {
	base, db := newK8sTestBase(t, &model.K8sNsGrant{})
	s := &K8sClusterService{base}

	// 必填校验 1506
	wantK8sCode(t, "缺字段", s.CreateNsGrant(&model.K8sNsGrant{ClusterID: 1, Namespace: "ns-a"}), ErrCodeNamespaceReq)

	// 正常授权：三元组字段落库
	g := &model.K8sNsGrant{ClusterID: 1, Namespace: "ns-a", UserID: 10}
	if err := s.CreateNsGrant(g); err != nil {
		t.Fatalf("授权: %v", err)
	}
	var row model.K8sNsGrant
	if err := db.First(&row, g.ID).Error; err != nil || row.ClusterID != 1 || row.Namespace != "ns-a" || row.UserID != 10 {
		t.Fatalf("应落库: err=%v row=%+v", err, row)
	}

	// 重复授权 1502
	wantK8sCode(t, "重复授权", s.CreateNsGrant(&model.K8sNsGrant{ClusterID: 1, Namespace: "ns-a", UserID: 10}), ErrCodeClusterDuplicate)

	// 幂等重授：软删残留被硬清后同键可再次授权（清理写收紧路径的成功面）
	if err := s.DeleteNsGrant(g.ID); err != nil {
		t.Fatalf("收回授权: %v", err)
	}
	g2 := &model.K8sNsGrant{ClusterID: 1, Namespace: "ns-a", UserID: 10}
	if err := s.CreateNsGrant(g2); err != nil {
		t.Fatalf("软删残留后重新授权应成功: %v", err)
	}

	// 存储故障码：表删除后授权 → 清理写失败 1516（原丢弃错误收紧为显式返回的路径）
	if err := db.Migrator().DropTable(&model.K8sNsGrant{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	wantK8sCode(t, "表被删后授权", s.CreateNsGrant(&model.K8sNsGrant{ClusterID: 2, Namespace: "b", UserID: 3}), ErrCodeK8sStore)
}

// TestNsGrantListDB 授权清单：按集群过滤、namespace,user_id 升序、sys_users 装饰读
// 在无该表的内存库按忽略口径留空（列表仍可用）、存储故障码
func TestNsGrantListDB(t *testing.T) {
	base, db := newK8sTestBase(t, &model.K8sNsGrant{})
	s := &K8sClusterService{base}

	rows := []model.K8sNsGrant{
		{ClusterID: 1, Namespace: "ns-b", UserID: 2},
		{ClusterID: 1, Namespace: "ns-a", UserID: 2},
		{ClusterID: 1, Namespace: "ns-a", UserID: 1},
		{ClusterID: 2, Namespace: "other", UserID: 1},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}

	list, err := s.ListNsGrants(1)
	if err != nil || len(list) != 3 {
		t.Fatalf("集群 1 应 3 条: err=%v n=%d", err, len(list))
	}
	// namespace,user_id 升序
	if list[0].Namespace != "ns-a" || list[0].UserID != 1 ||
		list[1].Namespace != "ns-a" || list[1].UserID != 2 ||
		list[2].Namespace != "ns-b" {
		t.Fatalf("应按 namespace,user_id 升序: %+v", list)
	}
	// 内存库无 sys_users 表：旁路装饰读被忽略，用户名/昵称留空、清单仍可用（原实现口径）
	if list[0].Username != "" || list[0].NickName != "" {
		t.Fatalf("无 sys_users 表应留空: %+v", list[0])
	}

	// 存储故障码
	if err := db.Migrator().DropTable(&model.K8sNsGrant{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	_, err = s.ListNsGrants(1)
	wantK8sCode(t, "表被删后清单", err, ErrCodeK8sStore)
}

// TestDeleteNsGrantDB 收回授权：落库可见性、存储故障码
func TestDeleteNsGrantDB(t *testing.T) {
	base, db := newK8sTestBase(t, &model.K8sNsGrant{})
	s := &K8sClusterService{base}

	g := &model.K8sNsGrant{ClusterID: 3, Namespace: "ns-x", UserID: 5}
	if err := db.Create(g).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}
	if err := s.DeleteNsGrant(g.ID); err != nil {
		t.Fatalf("收回授权: %v", err)
	}
	var n int64
	if err := db.Model(&model.K8sNsGrant{}).Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("收回后应 0 条: err=%v n=%d", err, n)
	}

	// 存储故障码
	if err := db.Migrator().DropTable(&model.K8sNsGrant{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	wantK8sCode(t, "表被删后收回", s.DeleteNsGrant(1), ErrCodeK8sStore)
}

// TestGrantedNamespacesDB grantedNamespaces 纯查库段：按集群+用户过滤、
// namespaceVisible 超管恒真与普通用户授权判定、存储故障码（查库失败对普通用户不可见为原实现口径）
func TestGrantedNamespacesDB(t *testing.T) {
	_, db := newK8sTestBase(t, &model.K8sNsGrant{})

	rows := []model.K8sNsGrant{
		{ClusterID: 5, Namespace: "a", UserID: 9},
		{ClusterID: 5, Namespace: "b", UserID: 9},
		{ClusterID: 5, Namespace: "a", UserID: 8},
		{ClusterID: 6, Namespace: "c", UserID: 9},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}

	// 纯查库段：按集群+用户过滤
	got, err := grantedNamespaces(db, 5, 9)
	if err != nil || len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("授权 ns 应 2 条: err=%v %+v", err, got)
	}

	// 超管恒可见；普通用户按授权判定
	if !namespaceVisible(db, 5, 9, 888, "any") {
		t.Fatal("超管应恒可见")
	}
	if !namespaceVisible(db, 5, 9, 9528, "b") || namespaceVisible(db, 5, 9, 9528, "c") {
		t.Fatal("普通用户应按授权判定可见性")
	}

	// 存储故障码
	if err := db.Migrator().DropTable(&model.K8sNsGrant{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	_, err = grantedNamespaces(db, 5, 9)
	wantK8sCode(t, "表被删后授权查询", err, ErrCodeK8sStore)
	if namespaceVisible(db, 5, 9, 9528, "a") {
		t.Fatal("查库失败对普通用户应不可见（原实现拒绝口径）")
	}
}

// TestScopedListDB scopedList 过滤聚合（stub fetch 不触网）：普通用户空 ns 聚合全部授权 ns、
// 显式未授权 ns 空结果、超管透传原语义、存储故障码
func TestScopedListDB(t *testing.T) {
	_, db := newK8sTestBase(t, &model.K8sNsGrant{})

	rows := []model.K8sNsGrant{
		{ClusterID: 5, Namespace: "a", UserID: 9},
		{ClusterID: 5, Namespace: "b", UserID: 9},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}
	fetch := func(ns string) ([]string, error) { return []string{"pods@" + ns}, nil }

	// 普通用户空 ns：聚合全部授权 ns（保持授权排序）
	got, err := scopedList(db, 5, 9, 9528, "", fetch)
	if err != nil || len(got) != 2 || got[0] != "pods@a" || got[1] != "pods@b" {
		t.Fatalf("应聚合授权 ns: err=%v %+v", err, got)
	}

	// 显式未授权 ns：空结果
	got, err = scopedList(db, 5, 9, 9528, "zzz", fetch)
	if err != nil || len(got) != 0 {
		t.Fatalf("未授权 ns 应空结果: err=%v %+v", err, got)
	}

	// 超管：透传原语义（空=全部，fetch 原样收到空 ns）
	got, err = scopedList(db, 5, 9, 888, "", fetch)
	if err != nil || len(got) != 1 || got[0] != "pods@" {
		t.Fatalf("超管应透传原语义: err=%v %+v", err, got)
	}

	// 存储故障码
	if err := db.Migrator().DropTable(&model.K8sNsGrant{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	_, err = scopedList(db, 5, 9, 9528, "", fetch)
	wantK8sCode(t, "表被删后过滤", err, ErrCodeK8sStore)
}
