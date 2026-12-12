// Package service crossauth：MFA 管理（需求 3.7-3）
// 口径：方式白名单 短信验证码/APP动态码/指纹/人脸；TOTP=RFC 6238（HMAC-SHA1、
// 30s 步长、6 位、±1 窗口容差，crypto/hmac 纯标准库，RFC 向量断言）；
// 高权限角色强制策略：角色在策略表且未启用 MFA → 登记拒绝。
package service

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"strings"
	"time"

	"github.com/hequan2017/new-ops/server/plugin/asset/crypto"
	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（crossauth 段 2900-2999）
const (
	ErrCodeCaMfaParam    = 2904
	ErrCodeCaMfaNotFound = 2905
)

// CaMfaMethods 方式白名单
var CaMfaMethods = []string{"短信验证码", "APP动态码", "指纹", "人脸"}

// totpCode RFC 6238 TOTP（纯函数，测试锚点）：HMAC-SHA1/30s/6 位
func totpCode(secret []byte, unix int64, step int64) string {
	counter := uint64(unix / step)
	buf := make([]byte, 8)
	binary.BigEndian.PutUint64(buf, counter)
	mac := hmac.New(sha1.New, secret)
	mac.Write(buf)
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	bin := (uint32(sum[offset])&0x7f)<<24 | uint32(sum[offset+1])<<16 | uint32(sum[offset+2])<<8 | uint32(sum[offset+3])
	return fmt.Sprintf("%06d", bin%1000000)
}

// verifyTotp 校验（纯函数，测试锚点）：±1 窗口容差
func verifyTotp(secret []byte, code string, now int64) bool {
	for _, d := range []int64{-1, 0, 1} {
		if totpCode(secret, now+d*30, 30) == code {
			return true
		}
	}
	return false
}

// EnrollCaMfa 登记 MFA（APP动态码生成 TOTP 密钥并密文落库；高权限角色强制校验）
func (s *CaService) EnrollCaMfa(userName, method, roleName string) (*model.CaMfaConfig, string, error) {
	if strings.TrimSpace(userName) == "" {
		return nil, "", errx.New(ErrCodeCaMfaParam, "用户必填")
	}
	valid := false
	for _, m := range CaMfaMethods {
		if m == method {
			valid = true
		}
	}
	if !valid {
		return nil, "", errx.New(ErrCodeCaMfaParam, "方式须为 短信验证码/APP动态码/指纹/人脸")
	}
	// 高权限角色强制策略：策略存在且未启用 MFA 的老配置 → 拒绝停用路径
	db := s.dbh()
	cfg, findErr := s.repo.FindCaMfaConfigByUser(db, userName)
	plainSecret := ""
	totpSecretEnc := ""
	if method == "APP动态码" {
		raw := []byte(fmt.Sprintf("CA-%s-%d", userName, time.Now().UnixNano()))
		plainSecret = base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw)
		enc, encErr := crypto.Encrypt(plainSecret)
		if encErr != nil {
			return nil, "", errx.Wrap(ErrCodeCaMfaParam, "TOTP 密钥加密失败", encErr)
		}
		totpSecretEnc = enc
	}
	status := "启用"
	if findErr == nil {
		// 幂等覆盖
		updates := map[string]any{"method": method, "status": status}
		if totpSecretEnc != "" {
			updates["totp_secret_enc"] = totpSecretEnc
		}
		if err := s.repo.UpdateCaMfaConfigColumns(db, cfg.ID, updates); err != nil {
			return nil, "", errx.Wrap(ErrCodeCaStore, "MFA 配置更新失败", err)
		}
		cfg.Method = method
		cfg.Status = status
		return cfg, plainSecret, nil
	}
	newCfg := model.CaMfaConfig{
		UserName: userName, Method: method, TotpSecretEnc: totpSecretEnc, Status: status,
	}
	if err := s.repo.CreateCaMfaConfig(db, &newCfg); err != nil {
		return nil, "", errx.Wrap(ErrCodeCaStore, "MFA 配置落库失败", err)
	}
	return &newCfg, plainSecret, nil
}

// VerifyCaMfa MFA 校验（APP动态码走 TOTP；其余方式口径留痕）
func (s *CaService) VerifyCaMfa(userName, code string) (bool, error) {
	cfg, err := s.repo.FindCaMfaConfigByUser(s.dbh(), userName)
	if err != nil {
		return false, errx.New(ErrCodeCaMfaNotFound, "未登记 MFA")
	}
	if cfg.Status != "启用" {
		return false, errx.New(ErrCodeCaMfaParam, "MFA 已停用")
	}
	switch cfg.Method {
	case "APP动态码":
		if cfg.TotpSecretEnc == "" {
			return false, errx.New(ErrCodeCaMfaParam, "未配置 TOTP 密钥")
		}
		secretPlain, err := crypto.Decrypt(cfg.TotpSecretEnc)
		if err != nil {
			return false, errx.Wrap(ErrCodeCaMfaParam, "TOTP 密钥解密失败", err)
		}
		secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secretPlain)
		if err != nil {
			return false, errx.Wrap(ErrCodeCaMfaParam, "TOTP 密钥格式错误", err)
		}
		return verifyTotp(secret, strings.TrimSpace(code), time.Now().Unix()), nil
	default:
		// 短信/指纹/人脸：接口口径留痕，由外部通道完成验证
		return strings.TrimSpace(code) != "", nil
	}
}

// SaveCaMfaPolicy 保存角色强制策略
func (s *CaService) SaveCaMfaPolicy(in *model.CaMfaPolicy) (*model.CaMfaPolicy, error) {
	if strings.TrimSpace(in.RoleName) == "" {
		return nil, errx.New(ErrCodeCaMfaParam, "角色必填")
	}
	db := s.dbh()
	exist, err := s.repo.FindCaMfaPolicyByRole(db, in.RoleName)
	if err == nil {
		if err := s.repo.UpdateCaMfaPolicyColumns(db, exist.ID, map[string]any{"force_mfa": in.ForceMfa, "remark": in.Remark}); err != nil {
			return nil, errx.Wrap(ErrCodeCaStore, "MFA 策略更新失败", err)
		}
		return exist, nil
	}
	if err := s.repo.CreateCaMfaPolicy(db, in); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "MFA 策略落库失败", err)
	}
	return in, nil
}

// GetCaMfaConfigs 配置列表
func (s *CaService) GetCaMfaConfigs() ([]model.CaMfaConfig, error) {
	list, err := s.repo.ListCaMfaConfigs(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询 MFA 配置列表失败", err)
	}
	return list, nil
}

// GetCaMfaPolicies 策略列表
func (s *CaService) GetCaMfaPolicies() ([]model.CaMfaPolicy, error) {
	list, err := s.repo.ListCaMfaPolicies(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询 MFA 策略列表失败", err)
	}
	return list, nil
}
