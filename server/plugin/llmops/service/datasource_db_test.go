// Package service llmops：数据源 DB 路径单测（内存库注入）：
// 保存（查重/更新白名单列/密码密文）、列表、软删除、解密载入；连通测试外部依赖路径不测。
package service

import (
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/asset/crypto"
	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestSaveDataSourceDB 保存主流程：新建密文落库 / 更新不改密码 / 重名守卫
func TestSaveDataSourceDB(t *testing.T) {
	t.Setenv(crypto.MasterKeyEnv, "llmops-db-test-key")
	base, db := newLlmopsTestBase(t, &model.LlmopsDataSource{})
	s := &LlmopsServiceStruct{base}

	// 入参守卫
	if _, err := s.SaveDataSource(nil); err == nil || errx.CodeOf(err) != ErrCodeDsTypeBad {
		t.Fatalf("nil 入参应报 2212: %v", err)
	}
	if _, err := s.SaveDataSource(&DataSourceIn{Name: "x", Type: "oracle", Host: "h", Port: 3306}); err == nil || errx.CodeOf(err) != ErrCodeDsTypeBad {
		t.Fatalf("非法类型应报 2212: %v", err)
	}
	if _, err := s.SaveDataSource(&DataSourceIn{Name: "x", Type: "mysql", Host: "h", Port: 0}); err == nil || errx.CodeOf(err) != ErrCodeDsTypeBad {
		t.Fatalf("端口非法应报 2212: %v", err)
	}

	// 新建：密码密文落库（明文不入库）
	ds, err := s.SaveDataSource(&DataSourceIn{Name: "主库", Type: "mysql", Host: "10.0.0.1", Port: 3306,
		Database: "ops", User: "root", Password: "plain-pass", Notes: "备注"})
	if err != nil {
		t.Fatalf("新建: %v", err)
	}
	var row model.LlmopsDataSource
	if err := db.First(&row, ds.ID).Error; err != nil {
		t.Fatalf("回读: %v", err)
	}
	if row.PasswordEnc == "" || strings.Contains(row.PasswordEnc, "plain-pass") {
		t.Fatalf("密码应密文落库: %q", row.PasswordEnc)
	}

	// 重名（新建态）
	_, err = s.SaveDataSource(&DataSourceIn{Name: "主库", Type: "mysql", Host: "h", Port: 3306, Password: "p"})
	if err == nil || errx.CodeOf(err) != ErrCodeDsNameDup {
		t.Fatalf("重名应报 2214: %v", err)
	}

	// 更新：留空密码不改密文，其余列更新
	if _, err = s.SaveDataSource(&DataSourceIn{ID: ds.ID, Name: "主库2", Type: "mysql", Host: "10.0.0.2",
		Port: 3307, Database: "ops2", User: "admin", Notes: "改"}); err != nil {
		t.Fatalf("更新: %v", err)
	}
	if err := db.First(&row, ds.ID).Error; err != nil || row.Host != "10.0.0.2" || row.Port != 3307 || row.Name != "主库2" || row.User != "admin" {
		t.Fatalf("更新应落库: err=%v row=%+v", err, row)
	}
	if row.PasswordEnc == "" || strings.Contains(row.PasswordEnc, "admin") {
		t.Fatalf("留空密码不应改密文: %q", row.PasswordEnc)
	}

	// 更新缺失 ID → 2211（既有粗分支：读库失败一律按不存在）
	if _, err = s.SaveDataSource(&DataSourceIn{ID: 999, Name: "x", Type: "mysql", Host: "h", Port: 1, Password: "p"}); err == nil || errx.CodeOf(err) != ErrCodeDsNotFound {
		t.Fatalf("更新缺失应报 2211: %v", err)
	}

	// 列表
	list, err := s.GetDataSources()
	if err != nil || len(list) != 1 || list[0].Name != "主库2" {
		t.Fatalf("列表口径: err=%v n=%d", err, len(list))
	}

	// 删除：先成功后 2211
	if err := s.DeleteDataSource(ds.ID); err != nil {
		t.Fatalf("删除: %v", err)
	}
	if err := s.DeleteDataSource(ds.ID); err == nil || errx.CodeOf(err) != ErrCodeDsNotFound {
		t.Fatalf("重复删除应报 2211: %v", err)
	}
}

// TestLoadSourceWithPasswordDB 载入与解密：缺失 2211 / 表删后 2279（解密即用即弃，连通路径不触发网络）
func TestLoadSourceWithPasswordDB(t *testing.T) {
	t.Setenv(crypto.MasterKeyEnv, "llmops-db-test-key")
	base, db := newLlmopsTestBase(t, &model.LlmopsDataSource{})
	s := &LlmopsServiceStruct{base}

	enc, err := crypto.Encrypt("pw")
	if err != nil {
		t.Fatalf("加密: %v", err)
	}
	ds := &model.LlmopsDataSource{Name: "ds", Type: "mysql", Host: "127.0.0.99", Port: 1, PasswordEnc: enc}
	if err := db.Create(ds).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}

	// 不存在 → 2211
	if err := s.TestDataSource(999); err == nil || errx.CodeOf(err) != ErrCodeDsNotFound {
		t.Fatalf("缺失应报 2211: %v", err)
	}

	// 存储故障：loadSourceWithPassword 非缺失分支 → 2279（不触达网络）
	if err := db.Migrator().DropTable(&model.LlmopsDataSource{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	err = s.TestDataSource(ds.ID)
	wantLlmopsCode(t, "表删后载入", err, ErrCodeLlmopsStore)
	list, err := s.GetDataSources()
	if len(list) != 0 {
		t.Fatalf("表删后列表应为空: %d", len(list))
	}
	wantLlmopsCode(t, "表删后列表", err, ErrCodeLlmopsStore)
}

// TestSaveDataSourceDupCountStoreErrorDB 查重计数原丢弃错误收紧 → 2279
func TestSaveDataSourceDupCountStoreErrorDB(t *testing.T) {
	t.Setenv(crypto.MasterKeyEnv, "llmops-db-test-key")
	base, db := newLlmopsTestBase(t, &model.LlmopsDataSource{})
	s := &LlmopsServiceStruct{base}

	if err := db.Migrator().DropTable(&model.LlmopsDataSource{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	_, err := s.SaveDataSource(&DataSourceIn{Name: "x", Type: "mysql", Host: "h", Port: 1, Password: "p"})
	wantLlmopsCode(t, "表删后查重", err, ErrCodeLlmopsStore)
}
