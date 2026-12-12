// Package service asset：凭据保险库 DB 路径单测（data.OpenMemory 内存库注入：
// 校验错误码 / 真加密落库 / 更新保留与轮换密文 / 列表过滤 / 引用计数 / 在用拒删 / GetPlaintext）
package service

import (
	"testing"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/asset/crypto"
	"github.com/hequan2017/new-ops/server/plugin/asset/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// assetCredentialEnv 注入凭据主密钥环境变量。
// crypto 包经 sync.Once 惰性加载主密钥：本包既有测试均不触碰 crypto，
// 本文件首次触发即以本变量值派生密钥缓存，此后进程内加密/解密一致（-count=2 亦复用缓存）。
func assetCredentialEnv(t *testing.T) {
	t.Helper()
	t.Setenv(crypto.MasterKeyEnv, "asset-credential-db-test-master-key")
}

// assetCredentialNewService 内存库 + 注入构造的凭据服务（迁移集含历史/主机表，与生产建表对齐）
func assetCredentialNewService(t *testing.T) (*CredCredentialService, *gorm.DB) {
	t.Helper()
	base, db := newAssetTestBase(t, &model.CredCredential{}, &model.AssetHost{}, &model.AssetHostHistory{})
	return &CredCredentialService{base}, db
}

// assetCredentialRow 按 id 取凭据行（不存在时 Fail）
func assetCredentialRow(t *testing.T, db *gorm.DB, id uint) model.CredCredential {
	t.Helper()
	var row model.CredCredential
	if err := db.First(&row, id).Error; err != nil {
		t.Fatalf("取凭据 id=%d: %v", id, err)
	}
	return row
}

// TestAssetCredentialDB 凭据主流程（内存库，真加解密）
func TestAssetCredentialDB(t *testing.T) {
	assetCredentialEnv(t)
	s, db := assetCredentialNewService(t)

	// 校验错误码：名称必填 / 类型非法 / 密文为空
	if err := s.CreateCredential(&model.CredCredential{Type: model.CredTypeSSHPassword}, "sec"); errx.CodeOf(err) != ErrCodeCredNameRequired {
		t.Fatalf("名称为空应 %d，实际 code=%d err=%v", ErrCodeCredNameRequired, errx.CodeOf(err), err)
	}
	if err := s.CreateCredential(&model.CredCredential{Name: "x", Type: "nope"}, "sec"); errx.CodeOf(err) != ErrCodeCredTypeInvalid {
		t.Fatalf("类型非法应 %d，实际 code=%d err=%v", ErrCodeCredTypeInvalid, errx.CodeOf(err), err)
	}
	if err := s.CreateCredential(&model.CredCredential{Name: "x", Type: model.CredTypeSSHPassword}, ""); errx.CodeOf(err) != ErrCodeCredSecretEmpty {
		t.Fatalf("密文为空应 %d，实际 code=%d err=%v", ErrCodeCredSecretEmpty, errx.CodeOf(err), err)
	}

	// 新建：真加密落库，只存密文与末4位（明文不落库）
	cred := &model.CredCredential{Name: "生产SSH", Type: model.CredTypeSSHPassword, Username: "root", Remark: "核心机"}
	if err := s.CreateCredential(cred, "s3cret-pass"); err != nil {
		t.Fatalf("创建凭据: %v", err)
	}
	row := assetCredentialRow(t, db, cred.ID)
	if row.Cipher == "" || row.Cipher == "s3cret-pass" || row.SecretLast4 != "pass" {
		t.Fatalf("应存密文与末4位: cipher=%q last4=%q", row.Cipher, row.SecretLast4)
	}

	// 重名新建：撞唯一索引 → 存储错误统一码 1023
	if err := s.CreateCredential(&model.CredCredential{Name: "生产SSH", Type: model.CredTypeSSHKey}, "other"); errx.CodeOf(err) != ErrCodeAssetStore {
		t.Fatalf("重名新建应 %d，实际 code=%d err=%v", ErrCodeAssetStore, errx.CodeOf(err), err)
	}

	// 更新（secret 留空）：改名/用户名/备注，密文保持不变
	upd := &model.CredCredential{Name: "生产SSH-改名", Username: "deploy", Remark: "换端口"}
	upd.ID = cred.ID
	if err := s.UpdateCredential(upd, ""); err != nil {
		t.Fatalf("更新凭据(留空secret): %v", err)
	}
	row = assetCredentialRow(t, db, cred.ID)
	if row.Name != "生产SSH-改名" || row.Username != "deploy" || row.Remark != "换端口" || row.Cipher != cred.Cipher {
		t.Fatalf("留空 secret 更新应保留原密文: row=%+v", row)
	}

	// 更新校验：缺 ID/名称、类型非法
	if err := s.UpdateCredential(&model.CredCredential{Name: "x"}, "sec"); errx.CodeOf(err) != ErrCodeCredNameRequired {
		t.Fatalf("缺 ID 应 %d，实际 code=%d err=%v", ErrCodeCredNameRequired, errx.CodeOf(err), err)
	}
	badType := &model.CredCredential{Name: "x", Type: "nope"}
	badType.ID = cred.ID
	if err := s.UpdateCredential(badType, "sec"); errx.CodeOf(err) != ErrCodeCredTypeInvalid {
		t.Fatalf("更新类型非法应 %d，实际 code=%d err=%v", ErrCodeCredTypeInvalid, errx.CodeOf(err), err)
	}

	// 更新轮换密文：新明文可解出，末4位同步更新
	rot := &model.CredCredential{Name: "生产SSH-改名", Username: "deploy"}
	rot.ID = cred.ID
	if err := s.UpdateCredential(rot, "brand-new-key"); err != nil {
		t.Fatalf("更新凭据(轮换secret): %v", err)
	}
	row = assetCredentialRow(t, db, cred.ID)
	if row.SecretLast4 != "-key" {
		t.Fatalf("末4位应更新: %q", row.SecretLast4)
	}
	if plain, credType, username, err := s.GetPlaintext(cred.ID); err != nil || plain != "brand-new-key" ||
		credType != model.CredTypeSSHPassword || username != "deploy" {
		t.Fatalf("GetPlaintext 轮换后应解出新明文: plain=%q type=%q user=%q err=%v", plain, credType, username, err)
	}

	// GetPlaintext 不存在的凭据 → 存储错误码 1023
	if _, _, _, err := s.GetPlaintext(99999); errx.CodeOf(err) != ErrCodeAssetStore {
		t.Fatalf("GetPlaintext 缺记录应 %d，实际 code=%d err=%v", ErrCodeAssetStore, errx.CodeOf(err), err)
	}

	// 列表：keyword 匹配名称/用户名/备注，id 倒序
	if err := s.CreateCredential(&model.CredCredential{Name: "跳板AK", Type: model.CredTypeCloudAK, Username: "ops@aliyun", Remark: "阿里云主账号"}, "ak-9999"); err != nil {
		t.Fatalf("创建第二条凭据: %v", err)
	}
	list, err := s.GetCredentialList("")
	if err != nil || len(list) != 2 || list[0].Name != "跳板AK" {
		t.Fatalf("全量列表应 2 条且 id 倒序: err=%v list=%+v", err, list)
	}
	if list, err = s.GetCredentialList("跳板"); err != nil || len(list) != 1 || list[0].Name != "跳板AK" {
		t.Fatalf("按名称过滤应命中 1 条: err=%v list=%+v", err, list)
	}
	if list, err = s.GetCredentialList("aliyun"); err != nil || len(list) != 1 || list[0].Username != "ops@aliyun" {
		t.Fatalf("按用户名过滤应命中 1 条: err=%v list=%+v", err, list)
	}
	if list, err = s.GetCredentialList("主账号"); err != nil || len(list) != 1 || list[0].Remark != "阿里云主账号" {
		t.Fatalf("按备注过滤应命中 1 条: err=%v list=%+v", err, list)
	}
	if list, err = s.GetCredentialList("不存在的关键字xyz"); err != nil || len(list) != 0 {
		t.Fatalf("无命中应空列表: err=%v n=%d", err, len(list))
	}
}

// TestAssetCredentialRefDelete 引用计数维护与删除守卫（内存库）
func TestAssetCredentialRefDelete(t *testing.T) {
	assetCredentialEnv(t)
	s, db := assetCredentialNewService(t)
	cred := &model.CredCredential{Name: "引用计数", Type: model.CredTypeSSHKey, Username: "root"}
	if err := s.CreateCredential(cred, "key-pem-1234"); err != nil {
		t.Fatalf("创建凭据: %v", err)
	}

	// 增：连续 +1 → 2；减到 0 后再减：条件 ref_count>0 不命中，更新 0 行、无错误、保持 0
	for i := 0; i < 2; i++ {
		if err := s.IncrRefCount(db, cred.ID); err != nil {
			t.Fatalf("IncrRefCount: %v", err)
		}
	}
	if got := assetCredentialRow(t, db, cred.ID).RefCount; got != 2 {
		t.Fatalf("引用计数应 2，实际 %d", got)
	}
	for i := 0; i < 3; i++ {
		if err := s.DecrRefCount(db, cred.ID); err != nil {
			t.Fatalf("DecrRefCount(第%d次): %v", i+1, err)
		}
	}
	if got := assetCredentialRow(t, db, cred.ID).RefCount; got != 0 {
		t.Fatalf("引用计数应守恒为 0，实际 %d", got)
	}
	// 不存在的 id：更新 0 行、无错误（引用方按约定先查后计）
	if err := s.IncrRefCount(db, 99999); err != nil {
		t.Fatalf("IncrRefCount 不存在 id 应无错误: %v", err)
	}

	// 在用拒删：RefCount>0 → 1017，凭据仍在
	db.Model(&model.CredCredential{}).Where("id = ?", cred.ID).UpdateColumn("ref_count", 2)
	if err := s.DeleteCredential(cred.ID); errx.CodeOf(err) != ErrCodeCredInUse {
		t.Fatalf("被引用删除应 %d，实际 code=%d err=%v", ErrCodeCredInUse, errx.CodeOf(err), err)
	}
	if assetCredentialRow(t, db, cred.ID).ID != cred.ID {
		t.Fatalf("被引用凭据不应被删除")
	}

	// 删除不存在的凭据 → 存储错误码 1023
	if err := s.DeleteCredential(99999); errx.CodeOf(err) != ErrCodeAssetStore {
		t.Fatalf("删除缺记录应 %d，实际 code=%d err=%v", ErrCodeAssetStore, errx.CodeOf(err), err)
	}

	// 解除引用后可删
	db.Model(&model.CredCredential{}).Where("id = ?", cred.ID).UpdateColumn("ref_count", 0)
	if err := s.DeleteCredential(cred.ID); err != nil {
		t.Fatalf("删除凭据: %v", err)
	}
	var n int64
	db.Model(&model.CredCredential{}).Count(&n)
	if n != 0 {
		t.Fatalf("删除后应为空表，实际 %d 条", n)
	}
}
