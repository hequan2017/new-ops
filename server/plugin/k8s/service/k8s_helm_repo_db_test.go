// Package service k8s：Helm chart 仓库聚合 DB 路径单测（内存库注入）：URL/名称校验码、
// 登记（TrimSpace 落库）、重名 1502、列表 id 倒序、删除、按 id 取仓库不存在段、
// 存储故障统一分段码（含原被丢弃的重名计数错误收紧为显式返回的路径）。
package service

import (
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/k8s/model"
	"gorm.io/gorm"
)

// k8sSeedHelmRepo 直插一条仓库登记（造数辅助）
func k8sSeedHelmRepo(t *testing.T, db *gorm.DB, name, url string) *model.K8sHelmRepo {
	t.Helper()
	r := &model.K8sHelmRepo{Name: name, URL: url}
	if err := db.Create(r).Error; err != nil {
		t.Fatalf("造数仓库 %s: %v", name, err)
	}
	return r
}

// TestCreateHelmRepoDB 仓库登记：名称/URL 校验码、TrimSpace 落库、重名 1502、
// 表删除后登记报存储码（重名计数原丢弃 → 收紧为显式返回）
func TestCreateHelmRepoDB(t *testing.T) {
	base, db := newK8sTestBase(t, &model.K8sHelmRepo{})
	s := &K8sClusterService{base}

	// 校验码：缺名称 1506 / 非法协议 1512 / 缺主机 1512
	wantK8sCode(t, "缺仓库名", s.CreateHelmRepo(&model.K8sHelmRepo{URL: "https://charts.example.com"}), ErrCodeNamespaceReq)
	wantK8sCode(t, "非法协议", s.CreateHelmRepo(&model.K8sHelmRepo{Name: "r", URL: "ftp://charts.example.com"}), ErrCodeRepoURLInvalid)
	wantK8sCode(t, "缺主机", s.CreateHelmRepo(&model.K8sHelmRepo{Name: "r", URL: "https://"}), ErrCodeRepoURLInvalid)

	// 正常登记：Name/URL TrimSpace 后落库
	r := &model.K8sHelmRepo{Name: "  bitnami  ", URL: " https://charts.example.com "}
	if err := s.CreateHelmRepo(r); err != nil {
		t.Fatalf("登记仓库: %v", err)
	}
	if r.Name != "bitnami" || r.URL != "https://charts.example.com" {
		t.Fatalf("应 TrimSpace: %q %q", r.Name, r.URL)
	}
	var row model.K8sHelmRepo
	if err := db.First(&row, r.ID).Error; err != nil || row.Name != "bitnami" {
		t.Fatalf("应落库: err=%v row=%+v", err, row)
	}

	// 重名 1502
	wantK8sCode(t, "重名仓库", s.CreateHelmRepo(&model.K8sHelmRepo{Name: "bitnami", URL: "https://x.example.com"}), ErrCodeClusterDuplicate)

	// 存储故障码：表删除后登记 → 重名计数查询失败 1516（原丢弃错误收紧为显式返回的路径）
	if err := db.Migrator().DropTable(&model.K8sHelmRepo{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	wantK8sCode(t, "表被删后登记", s.CreateHelmRepo(&model.K8sHelmRepo{Name: "n", URL: "https://n.example.com"}), ErrCodeK8sStore)
}

// TestHelmRepoListDB 仓库列表：id 倒序、存储故障码
func TestHelmRepoListDB(t *testing.T) {
	base, db := newK8sTestBase(t, &model.K8sHelmRepo{})
	s := &K8sClusterService{base}

	first := k8sSeedHelmRepo(t, db, "a", "https://a.example.com")
	k8sSeedHelmRepo(t, db, "b", "https://b.example.com")
	last := k8sSeedHelmRepo(t, db, "c", "https://c.example.com")

	list, err := s.GetHelmRepoList()
	if err != nil || len(list) != 3 {
		t.Fatalf("列表应 3 条: err=%v n=%d", err, len(list))
	}
	if list[0].ID != last.ID || list[2].ID != first.ID {
		t.Fatalf("应 id 倒序: %+v", list)
	}

	// 存储故障码
	if err := db.Migrator().DropTable(&model.K8sHelmRepo{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	_, err = s.GetHelmRepoList()
	wantK8sCode(t, "表被删后列表", err, ErrCodeK8sStore)
}

// TestDeleteHelmRepoDB 删除仓库：落库可见性、存储故障码
func TestDeleteHelmRepoDB(t *testing.T) {
	base, db := newK8sTestBase(t, &model.K8sHelmRepo{})
	s := &K8sClusterService{base}

	r := k8sSeedHelmRepo(t, db, "gone", "https://g.example.com")
	if err := s.DeleteHelmRepo(r.ID); err != nil {
		t.Fatalf("删除仓库: %v", err)
	}
	var n int64
	if err := db.Model(&model.K8sHelmRepo{}).Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("删除后应 0 条: err=%v n=%d", err, n)
	}

	// 存储故障码
	if err := db.Migrator().DropTable(&model.K8sHelmRepo{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	wantK8sCode(t, "表被删后删除", s.DeleteHelmRepo(1), ErrCodeK8sStore)
}

// TestHelmRepoFindMissingDB 按 id 取仓库的「仓库不存在」段：读库无行原样映射 1504
// （既有粗分支口径保持：读库失败一律报仓库不存在，安装与元数据两条路径同口径）
func TestHelmRepoFindMissingDB(t *testing.T) {
	base, _ := newK8sTestBase(t, &model.K8sHelmRepo{})
	s := &K8sClusterService{base}

	// 仓库模式安装：必填校验通过后按 id 取仓库，不存在报 1504（未触达网络）
	_, err := s.InstallHelmFromRepo(1, 999, "default", "rel", "chart", "", "")
	wantK8sCode(t, "安装取仓库不存在", err, ErrCodeClusterNotFound)

	// chart 元数据读取：同口径 1504
	_, err = s.GetHelmChartMetaFromRepo(999, "chart", "")
	wantK8sCode(t, "元数据取仓库不存在", err, ErrCodeClusterNotFound)
}
