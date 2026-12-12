package service

import (
	"fmt"

	"github.com/hequan2017/new-ops/server/plugin/asset/crypto"
	"github.com/hequan2017/new-ops/server/plugin/asset/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
	"gorm.io/gorm"
)

// asset 插件错误码补充（凭据）
const (
	ErrCodeCredNameRequired = 1014
	ErrCodeCredTypeInvalid  = 1015
	ErrCodeCredSecretEmpty  = 1016
	ErrCodeCredInUse        = 1017
)

// CredCredentialService 凭据保险库服务
type CredCredentialService struct{ serviceBase }

// validateCredential 凭据校验（纯逻辑）
func validateCredential(c *model.CredCredential, secret string) error {
	if c == nil || c.Name == "" {
		return newServiceErr(ErrCodeCredNameRequired, "凭据名称不能为空")
	}
	if !model.ValidCredTypes()[c.Type] {
		return newServiceErr(ErrCodeCredTypeInvalid, fmt.Sprintf("非法的凭据类型: %s", c.Type))
	}
	if secret == "" {
		return newServiceErr(ErrCodeCredSecretEmpty, "凭据内容不能为空")
	}
	return nil
}

// CreateCredential 创建凭据（加密落库，只存密文与末4位）
func (s *CredCredentialService) CreateCredential(c *model.CredCredential, secret string) error {
	if err := validateCredential(c, secret); err != nil {
		return err
	}
	cipherText, err := crypto.Encrypt(secret)
	if err != nil {
		return errx.Wrap(ErrCodeAssetStore, "凭据加密失败", err)
	}
	c.Cipher = cipherText
	c.SecretLast4 = crypto.Last4(secret)
	if err := s.repo.CreateCredCredential(s.dbh(), c); err != nil {
		return errx.Wrap(ErrCodeAssetStore, "创建凭据失败", err)
	}
	return nil
}

// UpdateCredential 更新凭据（secret 为空则保留原密文，仅改名称/备注/用户名）
func (s *CredCredentialService) UpdateCredential(c *model.CredCredential, secret string) error {
	if c == nil || c.ID == 0 || c.Name == "" {
		return newServiceErr(ErrCodeCredNameRequired, "凭据ID与名称不能为空")
	}
	if c.Type != "" && !model.ValidCredTypes()[c.Type] {
		return newServiceErr(ErrCodeCredTypeInvalid, fmt.Sprintf("非法的凭据类型: %s", c.Type))
	}
	updates := map[string]any{
		"name":     c.Name,
		"username": c.Username,
		"remark":   c.Remark,
	}
	if secret != "" {
		cipherText, err := crypto.Encrypt(secret)
		if err != nil {
			return errx.Wrap(ErrCodeAssetStore, "凭据加密失败", err)
		}
		updates["cipher"] = cipherText
		updates["secret_last4"] = crypto.Last4(secret)
	}
	if err := s.repo.UpdateCredCredentialColumns(s.dbh(), c.ID, updates); err != nil {
		return errx.Wrap(ErrCodeAssetStore, "更新凭据失败", err)
	}
	return nil
}

// DeleteCredential 删除凭据（被引用时拒绝）
func (s *CredCredentialService) DeleteCredential(id uint) error {
	cred, err := s.repo.FindCredCredentialByID(s.dbh(), id)
	if err != nil {
		return errx.Wrap(ErrCodeAssetStore, "查询凭据失败", err)
	}
	if cred.RefCount > 0 {
		return newServiceErr(ErrCodeCredInUse, fmt.Sprintf("凭据「%s」被引用 %d 次，请先解除引用", cred.Name, cred.RefCount))
	}
	if err := s.repo.DeleteCredCredential(s.dbh(), cred); err != nil {
		return errx.Wrap(ErrCodeAssetStore, "删除凭据失败", err)
	}
	return nil
}

// GetCredentialList 凭据列表（密文与明文均不返回，模型 Cipher 已 json:"-"）
func (s *CredCredentialService) GetCredentialList(keyword string) (list []*model.CredCredential, err error) {
	list, err = s.repo.CredCredentialList(s.dbh(), keyword)
	if err != nil {
		return nil, errx.Wrap(ErrCodeAssetStore, "查询凭据列表失败", err)
	}
	return list, err
}

// GetPlaintext 取凭据明文（仅服务端内部使用：SSH 采集/容器接入等；不经过 HTTP 响应）
func (s *CredCredentialService) GetPlaintext(id uint) (plaintext, credType, username string, err error) {
	var cred *model.CredCredential
	cred, err = s.repo.FindCredCredentialByID(s.dbh(), id)
	if err != nil {
		return "", "", "", errx.Wrap(ErrCodeAssetStore, "查询凭据失败", err)
	}
	plaintext, err = crypto.Decrypt(cred.Cipher)
	if err != nil {
		return "", cred.Type, cred.Username, errx.Wrap(ErrCodeAssetStore, "凭据解密失败", err)
	}
	return plaintext, cred.Type, cred.Username, err
}

// IncrRefCount / DecrRefCount 引用计数维护（引用方创建/删除绑定关系时调用）
// 跨插件契约方法（monitor/pipeline/term/container/job 经事务 tx 调用），错误原样返回不入 errx 链
func (s *CredCredentialService) IncrRefCount(tx *gorm.DB, id uint) error {
	return s.repo.IncrCredRefCount(tx, id)
}

func (s *CredCredentialService) DecrRefCount(tx *gorm.DB, id uint) error {
	return s.repo.DecrCredRefCount(tx, id)
}
