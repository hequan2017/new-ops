// Package service llmops：业务系统连接器（要求(6)）——ERP/CRM/OA/SCM 配置 + 连通测试
// 口径：四类系统 + 四种鉴权（none/bearer/basic/apikey，值 AES-GCM 密文不回显即用即弃）；
// 字段映射 JSON（本地字段↔系统字段）供跨系统工作流编排引用；连通测试带鉴权头探测。
package service

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/hequan2017/new-ops/server/plugin/asset/crypto"
	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"

	"gorm.io/gorm"
)

// 错误码（llmops 段续用）
const (
	ErrCodeConnNotFound = 2289
	ErrCodeConnBad      = 2290
	connProbeTimeout    = 5 * time.Second
)

// ConnectorTypes 系统类型白名单
var ConnectorTypes = []string{"erp", "crm", "oa", "scm"}

// ValidConnectorType 类型白名单
func ValidConnectorType(t string) bool {
	for _, v := range ConnectorTypes {
		if v == t {
			return true
		}
	}
	return false
}

// ValidAuthType 鉴权类型白名单
func ValidAuthType(t string) bool {
	switch t {
	case "none", "bearer", "basic", "apikey":
		return true
	}
	return false
}

// buildAuthHeaders 鉴权头构造（纯函数，测试锚点）
func buildAuthHeaders(authType, authValue string) map[string]string {
	switch authType {
	case "bearer":
		return map[string]string{"Authorization": "Bearer " + authValue}
	case "basic":
		return map[string]string{"Authorization": "Basic " + authValue}
	case "apikey":
		return map[string]string{"X-API-Key": authValue}
	default:
		return map[string]string{}
	}
}

// ParseFieldMap 字段映射解析（纯函数）
func ParseFieldMap(raw string) (map[string]string, error) {
	if strings.TrimSpace(raw) == "" {
		return map[string]string{}, nil
	}
	var m map[string]string
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return nil, codeWrapf(ErrCodeConnBad, "字段映射须为 JSON 对象", err)
	}
	return m, nil
}

// probeConnector 连通测试（带鉴权头，任意 HTTP 响应视为可达）
func probeConnector(baseUrl string, headers map[string]string) error {
	base := strings.TrimRight(strings.TrimSpace(baseUrl), "/")
	if base == "" {
		return codeErr(ErrCodeConnBad, "未配置系统地址")
	}
	req, err := http.NewRequest(http.MethodGet, base, nil)
	if err != nil {
		return codeWrapf(ErrCodeConnBad, "地址非法", err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := &http.Client{Timeout: connProbeTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return codeWrapf(ErrCodeConnBad, "连通测试失败", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	return nil
}

// GetConnectors 连接器列表
func (s *LlmopsServiceStruct) GetConnectors() ([]model.LlmopsConnector, error) {
	list, err := s.repo.ConnectorList(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "查询连接器列表失败", err)
	}
	return list, nil
}

// ConnectorIn 连接器保存入参（authValue 明文独立传输）
type ConnectorIn struct {
	model.LlmopsConnector
	AuthValue string `json:"authValue"`
}

// SaveConnector 新建/更新连接器（authValue 留空不改）
func (s *LlmopsServiceStruct) SaveConnector(in *ConnectorIn) (*model.LlmopsConnector, error) {
	if in == nil || strings.TrimSpace(in.Name) == "" || !ValidConnectorType(in.Type) || !ValidAuthType(in.AuthType) {
		return nil, codeErr(ErrCodeConnBad, "名称必填且类型须为 erp/crm/oa/scm、鉴权 none/bearer/basic/apikey")
	}
	if err := ValidateModelBaseURL(in.BaseUrl); err != nil {
		// 原形态为 [码]%w 重编码：消息逐字保留为「[2290]」+原因文案（codeWrapf 会插入「: 」分隔，故走 %s）
		return nil, codeErrf(ErrCodeConnBad, "%s", err)
	}
	if _, err := ParseFieldMap(in.FieldMap); err != nil {
		return nil, err
	}
	count, err := s.repo.CountConnectorByName(s.dbh(), in.Name, in.ID)
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "统计连接器重名失败", err)
	}
	if count > 0 {
		return nil, codeErr(ErrCodeConnBad, "连接器名已存在")
	}
	encAuth := ""
	if strings.TrimSpace(in.AuthValue) != "" {
		e, err := crypto.Encrypt(in.AuthValue)
		if err != nil {
			return nil, fmt.Errorf("鉴权值加密失败: %w", err)
		}
		encAuth = e
	}
	if in.ID > 0 {
		c, err := s.repo.FindConnectorByID(s.dbh(), in.ID)
		if err != nil {
			return nil, codeErr(ErrCodeConnNotFound, "连接器不存在")
		}
		updates := map[string]any{
			"name": in.Name, "type": in.Type, "base_url": in.BaseUrl, "auth_type": in.AuthType,
			"field_map": in.FieldMap, "status": in.Status, "notes": in.Notes,
		}
		if encAuth != "" {
			updates["auth_value"] = encAuth
		}
		if err := s.repo.UpdateConnectorColumns(s.dbh(), c, updates); err != nil {
			return nil, errx.Wrap(ErrCodeLlmopsStore, "更新连接器失败", err)
		}
		return c, nil
	}
	c := &model.LlmopsConnector{
		Name: in.Name, Type: in.Type, BaseUrl: in.BaseUrl, AuthType: in.AuthType,
		AuthValue: encAuth, FieldMap: in.FieldMap, Status: in.Status, Notes: in.Notes,
	}
	if c.Status == "" {
		c.Status = "enabled"
	}
	if err := s.repo.CreateConnector(s.dbh(), c); err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "创建连接器失败", err)
	}
	return c, nil
}

// TestConnector 连通测试（解密鉴权值即用即弃）
func (s *LlmopsServiceStruct) TestConnector(id uint) error {
	c, err := s.repo.FindConnectorByID(s.dbh(), id)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return codeErr(ErrCodeConnNotFound, "连接器不存在")
		}
		return errx.Wrap(ErrCodeLlmopsStore, "查询连接器失败", err)
	}
	authValue := ""
	if strings.TrimSpace(c.AuthValue) != "" {
		plain, err := crypto.Decrypt(c.AuthValue)
		if err != nil {
			return fmt.Errorf("鉴权值解密失败: %w", err)
		}
		authValue = plain
	}
	return probeConnector(c.BaseUrl, buildAuthHeaders(c.AuthType, authValue))
}

// DeleteConnector 删除连接器
func (s *LlmopsServiceStruct) DeleteConnector(id uint) error {
	rows, err := s.repo.DeleteConnector(s.dbh(), id)
	if err != nil {
		return errx.Wrap(ErrCodeLlmopsStore, "删除连接器失败", err)
	}
	if rows == 0 {
		return codeErr(ErrCodeConnNotFound, "连接器不存在")
	}
	return nil
}
