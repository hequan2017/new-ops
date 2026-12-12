// Package service crossauth：MFA DB 路径单测（newCaTestService 内存库：登记入参与白名单/
// 幂等覆盖/校验守卫/留痕方式/策略幂等/列表上限。APP动态码签发与 TOTP 解密路径依赖
// asset/crypto 主密钥（sync.Once 缓存），按约定不在本文件触发加解密）
package service

import (
	"fmt"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestCaMfaEnrollVerifyDB 登记与校验守卫（内存库，不触发加解密）
func TestCaMfaEnrollVerifyDB(t *testing.T) {
	s, db := newCaTestService(t, &model.CaMfaConfig{}, &model.CaMfaPolicy{})

	// 入参：空用户 / 白名单外方式 → 2904
	if _, _, err := s.EnrollCaMfa("  ", "指纹", ""); errx.CodeOf(err) != ErrCodeCaMfaParam {
		t.Fatalf("空用户应 2904，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, _, err := s.EnrollCaMfa("张三", "短信", ""); errx.CodeOf(err) != ErrCodeCaMfaParam {
		t.Fatalf("白名单外方式应 2904，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 指纹登记（无 TOTP 密钥，不触发加密）→ 落库启用
	cfg, secret, err := s.EnrollCaMfa("张三", "指纹", "运维管理员")
	if err != nil || cfg.ID == 0 || cfg.Status != "启用" || secret != "" {
		t.Fatalf("指纹登记: err=%v cfg=%+v secret=%q", err, cfg, secret)
	}

	// 幂等覆盖：同用户换方式 → 更新不新增
	cfg2, _, err := s.EnrollCaMfa("张三", "短信验证码", "")
	if err != nil || cfg2.Method != "短信验证码" || cfg2.ID != cfg.ID {
		t.Fatalf("同用户换方式应幂等覆盖: err=%v cfg=%+v", err, cfg2)
	}
	var cnt int64
	if err := db.Model(&model.CaMfaConfig{}).Where("user_name = ?", "张三").Count(&cnt).Error; err != nil || cnt != 1 {
		t.Fatalf("同用户应仍 1 行: err=%v cnt=%d", err, cnt)
	}
	var row model.CaMfaConfig
	if err := db.Where("user_name = ?", "张三").First(&row).Error; err != nil || row.Method != "短信验证码" {
		t.Fatalf("方式覆盖未落库: err=%v row=%+v", err, row)
	}

	// 校验守卫：未登记 2905 / 已停用 2904
	if _, err := s.VerifyCaMfa("李四", "123456"); errx.CodeOf(err) != ErrCodeCaMfaNotFound {
		t.Fatalf("未登记应 2905，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if err := db.Model(&model.CaMfaConfig{}).Where("user_name = ?", "张三").Update("status", "停用").Error; err != nil {
		t.Fatalf("造停用: %v", err)
	}
	if _, err := s.VerifyCaMfa("张三", "123456"); errx.CodeOf(err) != ErrCodeCaMfaParam {
		t.Fatalf("已停用应 2904，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if err := db.Model(&model.CaMfaConfig{}).Where("user_name = ?", "张三").Update("status", "启用").Error; err != nil {
		t.Fatalf("恢复启用: %v", err)
	}

	// 留痕方式（短信验证码/指纹/人脸口径）：非空码通过、空白码拒绝
	if ok, err := s.VerifyCaMfa("张三", "  "); err != nil || ok {
		t.Fatalf("空白码应不通过: ok=%v err=%v", ok, err)
	}
	if ok, err := s.VerifyCaMfa("张三", "123456"); err != nil || !ok {
		t.Fatalf("非空码应通过: ok=%v err=%v", ok, err)
	}

	// APP动态码未配置密钥 2904（直造空密文行，不触发解密）
	if err := db.Create(&model.CaMfaConfig{UserName: "王五", Method: "APP动态码", Status: "启用"}).Error; err != nil {
		t.Fatalf("造 APP动态码空密文配置: %v", err)
	}
	if _, err := s.VerifyCaMfa("王五", "123456"); errx.CodeOf(err) != ErrCodeCaMfaParam {
		t.Fatalf("未配置 TOTP 密钥应 2904，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}

// TestCaMfaPolicyListDB 策略保存与列表上限（内存库）
func TestCaMfaPolicyListDB(t *testing.T) {
	s, db := newCaTestService(t, &model.CaMfaConfig{}, &model.CaMfaPolicy{})

	// 空角色 2904
	if _, err := s.SaveCaMfaPolicy(&model.CaMfaPolicy{RoleName: " "}); errx.CodeOf(err) != ErrCodeCaMfaParam {
		t.Fatalf("空角色应 2904，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 新建策略
	p1, err := s.SaveCaMfaPolicy(&model.CaMfaPolicy{RoleName: "运维管理员", ForceMfa: true, Remark: "强制"})
	if err != nil || p1.ID == 0 || !p1.ForceMfa {
		t.Fatalf("新建策略: err=%v p=%+v", err, p1)
	}
	// 同角色再保存走更新不新增（force_mfa=false, remark 清空落库）
	if _, err := s.SaveCaMfaPolicy(&model.CaMfaPolicy{RoleName: "运维管理员"}); err != nil {
		t.Fatalf("重复保存: %v", err)
	}
	var cnt int64
	if err := db.Model(&model.CaMfaPolicy{}).Where("role_name = ?", "运维管理员").Count(&cnt).Error; err != nil || cnt != 1 {
		t.Fatalf("同角色应仍 1 行: err=%v cnt=%d", err, cnt)
	}
	var prow model.CaMfaPolicy
	if err := db.Where("role_name = ?", "运维管理员").First(&prow).Error; err != nil || prow.ForceMfa || prow.Remark != "" {
		t.Fatalf("策略更新未落库: err=%v row=%+v", err, prow)
	}

	// 配置列表上限 200、策略列表上限 100
	for i := 0; i < 201; i++ {
		if err := db.Create(&model.CaMfaConfig{UserName: fmt.Sprintf("u%03d", i), Method: "指纹", Status: "启用"}).Error; err != nil {
			t.Fatalf("造配置 %d: %v", i, err)
		}
	}
	cfgs, err := s.GetCaMfaConfigs()
	if err != nil || len(cfgs) != 200 {
		t.Fatalf("配置列表应上限 200: err=%v len=%d", err, len(cfgs))
	}
	if cfgs[0].UserName != "u000" {
		t.Fatalf("配置列表应 id 升序: first=%s", cfgs[0].UserName)
	}
	for i := 0; i < 101; i++ {
		if err := db.Create(&model.CaMfaPolicy{RoleName: fmt.Sprintf("r%03d", i)}).Error; err != nil {
			t.Fatalf("造策略 %d: %v", i, err)
		}
	}
	pols, err := s.GetCaMfaPolicies()
	if err != nil || len(pols) != 100 {
		t.Fatalf("策略列表应上限 100: err=%v len=%d", err, len(pols))
	}
}
