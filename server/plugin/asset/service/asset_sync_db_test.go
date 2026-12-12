// Package service asset：阿里云 ECS 同步 DB 路径单测（data.OpenMemory 内存库注入，
// 全程不访问外网：同步入参/凭据守卫分支 + upsertFromECS 新建/更新/IP 冲突逐台路径
// + SN/IP 预取 repo 的 Unscoped 语义）
package service

import (
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/asset/crypto"
	"github.com/hequan2017/new-ops/server/plugin/asset/model"
	"github.com/hequan2017/new-ops/server/plugin/asset/repo"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// assetSyncEnv 注入凭据主密钥环境变量（凭据类型守卫需真解密通过后才到达，
// crypto 包 sync.Once 首次加载即以本值派生并缓存，详见 assetCredentialEnv 注释）
func assetSyncEnv(t *testing.T) {
	t.Helper()
	t.Setenv(crypto.MasterKeyEnv, "asset-credential-db-test-master-key")
}

// assetSyncNewService 内存库 + 注入构造的主机服务（含凭据/主机/历史表）
func assetSyncNewService(t *testing.T) (*AssetHostService, *gorm.DB) {
	t.Helper()
	base, db := newAssetTestBase(t, &model.CredCredential{}, &model.AssetHost{}, &model.AssetHostHistory{})
	return &AssetHostService{base}, db
}

// assetSyncHostBySN 按SN取存活主机行（不存在时 Fail）
func assetSyncHostBySN(t *testing.T, db *gorm.DB, sn string) model.AssetHost {
	t.Helper()
	var row model.AssetHost
	if err := db.Where("sn = ?", sn).First(&row).Error; err != nil {
		t.Fatalf("按 SN=%s 取主机: %v", sn, err)
	}
	return row
}

// assetSyncHistoryCount 统计某主机某动作的历史条数
func assetSyncHistoryCount(t *testing.T, db *gorm.DB, hostID uint, action string) int64 {
	t.Helper()
	var n int64
	if err := db.Model(&model.AssetHostHistory{}).Where("host_id = ? AND action = ?", hostID, action).Count(&n).Error; err != nil {
		t.Fatalf("统计历史: %v", err)
	}
	return n
}

// TestAssetSyncDB 同步入口守卫分支（不触外网）
func TestAssetSyncDB(t *testing.T) {
	assetSyncEnv(t)
	s, db := assetSyncNewService(t)

	// 入参校验：地域必填（先于任何取数）
	if _, err := s.SyncFromAliyunECS(1, "", "op"); errx.CodeOf(err) != ErrCodeSyncRegionEmpty {
		t.Fatalf("地域为空应 %d，实际 code=%d err=%v", ErrCodeSyncRegionEmpty, errx.CodeOf(err), err)
	}

	// 凭据不存在：GetPlaintext 查询失败（存储码 1023）经「凭据读取失败」包装透出同码
	if _, err := s.SyncFromAliyunECS(999, "cn-beijing", "op"); errx.CodeOf(err) != ErrCodeAssetStore {
		t.Fatalf("凭据不存在应 %d，实际 code=%d err=%v", ErrCodeAssetStore, errx.CodeOf(err), err)
	}

	// 凭据类型不符：非 cloud_ak → 1018（守卫在解密成功之后，走真解密路径，同时验证子服务经注入库读取）
	cipher, err := crypto.Encrypt("placeholder-secret")
	if err != nil {
		t.Fatalf("加密占位密文: %v", err)
	}
	cred := &model.CredCredential{Name: "SSH凭据", Type: model.CredTypeSSHPassword, Cipher: cipher}
	if err := db.Create(cred).Error; err != nil {
		t.Fatalf("造凭据: %v", err)
	}
	if _, err := s.SyncFromAliyunECS(cred.ID, "cn-beijing", "op"); errx.CodeOf(err) != ErrCodeSyncCredInvalid {
		t.Fatalf("非云AK凭据应 %d，实际 code=%d err=%v", ErrCodeSyncCredInvalid, errx.CodeOf(err), err)
	}
}

// TestAssetSyncUpsert upsertFromECS 逐台路径（内存库直测，等价于同步循环内单台处理）
func TestAssetSyncUpsert(t *testing.T) {
	assetSyncEnv(t)
	s, db := assetSyncNewService(t)
	existingBySN := map[string]model.AssetHost{}
	ipOwner := map[string]uint{}

	// 新建：HostName 为空回退 InstanceID；字段映射；回写 ipOwner；记创建历史
	it := ecsInstance{InstanceID: "i-abc", InnerIP: "10.0.0.5", PublicIP: "47.1.2.3",
		OSName: "Ubuntu 22.04 64位", CPU: 8, MemoryMB: 16384, Status: "Running"}
	created, err := s.upsertFromECS(it, "op-张", existingBySN, ipOwner)
	if err != nil || !created {
		t.Fatalf("新建实例应成功: created=%v err=%v", created, err)
	}
	row := assetSyncHostBySN(t, db, "i-abc")
	if row.Hostname != "i-abc" || row.IP != "10.0.0.5" || row.PublicIP != "47.1.2.3" ||
		row.OS != "ubuntu" || row.OSVersion != "Ubuntu 22.04 64位" ||
		row.CPUCores != 8 || row.MemGB != 16 || row.Status != model.AssetStatusRunning || row.Vendor != "阿里云" {
		t.Fatalf("新建字段映射不符: %+v", row)
	}
	if ipOwner["10.0.0.5"] != row.ID || len(existingBySN) != 0 {
		t.Fatalf("新建应回写 ipOwner 而不动 existingBySN: ipOwner=%v", ipOwner)
	}
	if n := assetSyncHistoryCount(t, db, row.ID, model.HostHistoryCreate); n != 1 {
		t.Fatalf("应记 1 条创建历史，实际 %d", n)
	}

	// 更新（SN 命中）：HostName 用云侧值；内存换算 MB→GB；状态映射；public_ip 按云侧值（此处为空）覆盖；ip 未变更不查占用
	existingBySN["i-abc"] = row
	it = ecsInstance{InstanceID: "i-abc", Hostname: "web-02", InnerIP: "10.0.0.5",
		OSName: "CentOS 7.9 64位", CPU: 16, MemoryMB: 32768, Status: "Stopped"}
	created, err = s.upsertFromECS(it, "op-张", existingBySN, ipOwner)
	if err != nil || created {
		t.Fatalf("更新实例应成功且非新建: created=%v err=%v", created, err)
	}
	row = assetSyncHostBySN(t, db, "i-abc")
	if row.Hostname != "web-02" || row.OS != "centos" || row.CPUCores != 16 || row.MemGB != 32 ||
		row.Status != model.AssetStatusStopped || row.PublicIP != "" {
		t.Fatalf("更新字段映射不符: %+v", row)
	}
	if n := assetSyncHistoryCount(t, db, row.ID, model.HostHistoryUpdate); n != 1 {
		t.Fatalf("应记 1 条更新历史，实际 %d", n)
	}

	// 更新撞占用：新内网 IP 被其他主机占用 → 跳过 ip 更新并显式报错，整行不落库
	ipOwner["10.0.9.9"] = 42
	it = ecsInstance{InstanceID: "i-abc", Hostname: "web-03", InnerIP: "10.0.9.9", CPU: 32, Status: "Running"}
	created, err = s.upsertFromECS(it, "op-张", existingBySN, ipOwner)
	if created || err == nil || !strings.Contains(err.Error(), "10.0.9.9 已被主机 id=42 占用") {
		t.Fatalf("更新撞占用应报错且非新建: created=%v err=%v", created, err)
	}
	if got := assetSyncHostBySN(t, db, "i-abc"); got.Hostname != "web-02" || got.CPUCores != 16 {
		t.Fatalf("冲突时不应写库: %+v", got)
	}

	// 新建撞占用：同批另一实例的内网 IP 已在占用表（含软删行）→ 拒绝导入
	it = ecsInstance{InstanceID: "i-new", Hostname: "h1", InnerIP: "10.0.0.5", Status: "Running"}
	created, err = s.upsertFromECS(it, "op-张", existingBySN, ipOwner)
	if created || err == nil || !strings.Contains(err.Error(), "已被主机 id=") || !strings.Contains(err.Error(), "无法导入") {
		t.Fatalf("新建撞占用应报错: created=%v err=%v", created, err)
	}
	var n int64
	db.Model(&model.AssetHost{}).Where("sn = ?", "i-new").Count(&n)
	if n != 0 {
		t.Fatalf("被拒实例不应落库，实际 %d 条", n)
	}

	// 新建无 IP：InnerIP/PublicIP 均空 → validateHost 内网IP格式不合法 1002
	it = ecsInstance{InstanceID: "i-noip", Hostname: "h2"}
	if _, err = s.upsertFromECS(it, "op-张", existingBySN, ipOwner); errx.CodeOf(err) != ErrCodeIPInvalid {
		t.Fatalf("无 IP 新建应 %d，实际 code=%d err=%v", ErrCodeIPInvalid, errx.CodeOf(err), err)
	}

	// SN/IP 预取 repo：Unscoped 含软删行（唯一索引对软删行同样生效）
	gone := &model.AssetHost{Hostname: "gone", IP: "10.9.9.9", SN: "i-del", Status: model.AssetStatusRetired}
	if err := db.Create(gone).Error; err != nil {
		t.Fatalf("造软删样本: %v", err)
	}
	if err := db.Delete(gone).Error; err != nil {
		t.Fatalf("软删样本: %v", err)
	}
	rows, err := repo.Repo{}.FindHostsBySNs(db, []string{"i-del", "i-none"})
	if err != nil || len(rows) != 1 || rows[0].SN != "i-del" || !rows[0].DeletedAt.Valid {
		t.Fatalf("按 SN 预取应含软删行: err=%v rows=%+v", err, rows)
	}
	ipRows, err := repo.Repo{}.ListHostIPRows(db)
	if err != nil || len(ipRows) < 2 {
		t.Fatalf("IP 占用预取应含存活与软删行: err=%v n=%d", err, len(ipRows))
	}
	seen := map[string]bool{}
	for _, r := range ipRows {
		seen[r.IP] = true
	}
	if !seen["10.0.0.5"] || !seen["10.9.9.9"] {
		t.Fatalf("IP 占用表应同时含存活与软删行 IP: %v", seen)
	}
}
