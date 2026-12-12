// Package service 白泽容器管理：Docker 接入点（M4 C1）
// 连接：unix socket 直连 / TCP+TLS（证书组合走凭据保险库 docker_tls，secret 为 JSON{ca,cert,key}）；
// 巡检：30s 合并巡检（单 goroutine 遍历全部接入点，tianqi 模式），状态/版本回写。
package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/docker/docker/client"
	agentSvc "github.com/hequan2017/new-ops/server/plugin/agent/service"
	assetModel "github.com/hequan2017/new-ops/server/plugin/asset/model"
	assetSvc "github.com/hequan2017/new-ops/server/plugin/asset/service"
	"github.com/hequan2017/new-ops/server/plugin/container/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
	"gorm.io/gorm"
)

// container 插件错误码段：1400-1499
const (
	ErrCodeEpNameRequired  = 1401
	ErrCodeEpDuplicate     = 1402
	ErrCodeEpAddrInvalid   = 1403
	ErrCodeEpNotFound      = 1404
	ErrCodeEpTLSInvalid    = 1405
	ErrCodeEpConnectFailed = 1406
	// 接入点 agent 模式两码原为 1412/1413，与应用模板两码（app_template.go，先定义）重复；
	// 让位到段内空号。此前错误码从未到达 HTTP 响应（api 一律回 7），前后端均无对具体数字的引用，重排无影响
	ErrCodeEpAgentAssetRequired = 1414
	ErrCodeEpAgentUnsupported   = 1415
)

// ContainerService 容器管理服务
type ContainerService struct{ serviceBase }

// EndpointService 接入点服务
type EndpointService struct{ serviceBase }

// Service 服务聚合出口
var Service = new(containerSvc)

type containerSvc struct {
	Endpoint EndpointService
	Compose  ComposeService
}

// containerError 带业务错误码的错误：类型别名为内核 errx.AppError，分段码经 errx.Respond 直达响应 code 字段
// （既有调用点与 errors.As / 类型断言零改动）
type containerError = errx.AppError

func newCtErr(code int, msg string) error { return errx.New(code, msg) }

// validateEndpoint 接入点校验（纯逻辑，可单测）
func validateEndpoint(ep *model.DockerEndpoint) error {
	if ep == nil || strings.TrimSpace(ep.Name) == "" {
		return newCtErr(ErrCodeEpNameRequired, "接入点名称不能为空")
	}
	if !strings.HasPrefix(ep.Addr, "unix://") && !strings.HasPrefix(ep.Addr, "tcp://") {
		return newCtErr(ErrCodeEpAddrInvalid, fmt.Sprintf("地址必须以 unix:// 或 tcp:// 开头: %s", ep.Addr))
	}
	if strings.HasPrefix(ep.Addr, "tcp://") && ep.TLSCredentialID != nil && *ep.TLSCredentialID == 0 {
		ep.TLSCredentialID = nil
	}
	if ep.ViaAgent && ep.AssetID == 0 {
		return newCtErr(ErrCodeEpAgentAssetRequired, "agent 模式必须关联资产（该主机上需运行 Agent）")
	}
	return nil
}

// requireDirect agent 通道接入点的能力守卫：流式端点（日志/exec/事件）与 compose CLI 不支持
func requireDirect(ep *model.DockerEndpoint) error {
	if ep.ViaAgent {
		return newCtErr(ErrCodeEpAgentUnsupported, "agent 模式暂不支持该操作（流式端点/compose CLI）")
	}
	return nil
}

// NewDockerClient 按接入点构造 Docker 客户端（TCP+TLS 时从凭据保险库取证书；
// agent 模式经 AgentDockerTransport 把 HTTP 请求转发到 agent 所在主机 daemon，M9 A4）
func (s *EndpointService) NewDockerClient(ep *model.DockerEndpoint) (*client.Client, error) {
	opts := []client.Opt{client.WithAPIVersionNegotiation()}
	if ep.ViaAgent {
		// M9 A4：HTTP 请求经 agent WS 通道转发至 agent 所在主机 daemon；
		// 不设 WithHost（SDK 会尝试改写 *http.Transport），默认 host 仅参与 URL 拼装、被 transport 忽略
		opts = append(opts, client.WithHTTPClient(&http.Client{Transport: &agentSvc.AgentDockerTransport{AssetID: ep.AssetID}}))
		return client.NewClientWithOpts(opts...)
	}
	if strings.HasPrefix(ep.Addr, "unix://") {
		opts = append(opts, client.WithHost(ep.Addr))
	} else {
		opts = append(opts, client.WithHost(ep.Addr))
		if ep.TLSCredentialID != nil && *ep.TLSCredentialID != 0 {
			caPEM, certPEM, keyPEM, err := s.loadTLSPEMs(*ep.TLSCredentialID)
			if err != nil {
				return nil, err
			}
			// docker SDK v28：直接接收 PEM 三件套
			opts = append(opts, client.WithTLSClientConfig(caPEM, certPEM, keyPEM))
		}
	}
	return client.NewClientWithOpts(opts...)
}

// loadTLSPEMs 从凭据保险库解密 docker_tls 组合（secret=JSON{ca,cert,key}）返回 PEM 三件套
func (s *EndpointService) loadTLSPEMs(credentialID uint) (ca, cert, key string, err error) {
	secret, credType, _, err := assetSvc.Service.CredCredentialService.GetPlaintext(credentialID)
	if err != nil {
		return "", "", "", fmt.Errorf("TLS凭据读取失败(id=%d): %w", credentialID, err)
	}
	if credType != assetModel.CredTypeDockerTLS {
		return "", "", "", newCtErr(ErrCodeEpTLSInvalid, fmt.Sprintf("凭据 id=%d 非 docker_tls 类型", credentialID))
	}
	var bundle struct {
		CA   string `json:"ca"`
		Cert string `json:"cert"`
		Key  string `json:"key"`
	}
	if err := json.Unmarshal([]byte(secret), &bundle); err != nil {
		return "", "", "", newCtErr(ErrCodeEpTLSInvalid, "TLS凭据内容不合法（应为 {ca,cert,key} JSON）")
	}
	if bundle.CA == "" || bundle.Cert == "" || bundle.Key == "" {
		return "", "", "", newCtErr(ErrCodeEpTLSInvalid, "TLS凭据缺少 ca/cert/key 之一")
	}
	return bundle.CA, bundle.Cert, bundle.Key, nil
}

// PingEndpoint 连通巡检：Ping 并回写状态/版本/时间
func (s *EndpointService) PingEndpoint(ep *model.DockerEndpoint) (bool, string, error) {
	cl, err := s.NewDockerClient(ep)
	if err != nil {
		s.markStatus(ep.ID, model.EndpointOffline, "")
		return false, "", err
	}
	defer cl.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ping, err := cl.Ping(ctx)
	if err != nil {
		s.markStatus(ep.ID, model.EndpointOffline, "")
		return false, "", err
	}
	version := ping.APIVersion
	s.markStatus(ep.ID, model.EndpointOnline, version)
	return true, version, nil
}

// markStatus 巡检结果回写
func (s *EndpointService) markStatus(id uint, status, version string) {
	updates := map[string]any{"status": status, "last_check_at": time.Now()}
	if version != "" {
		updates["docker_version"] = version
	}
	// 回写失败仅丢一轮状态展示（旁路写，下轮巡检会再回写），不改变巡检结论，保持忽略口径
	_ = s.repo.UpdateEndpointColumns(s.dbh(), id, updates)
}

// CheckAll 30s 合并巡检入口：并发 5 遍历全部接入点（Ping + 事件区间拉取）
func (s *EndpointService) CheckAll() {
	list, err := s.repo.EndpointList(s.dbh())
	if err != nil {
		return
	}
	sem := make(chan struct{}, 5)
	var wg sync.WaitGroup
	for i := range list {
		wg.Add(1)
		go func(ep model.DockerEndpoint) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			_, _, _ = s.PingEndpoint(&ep)
			s.PullEvents(&ep)
		}(list[i])
	}
	wg.Wait()
	s.pruneEventLogs()
}

// StartInspectLoop 启动 30s 合并巡检循环（进程生命周期）
func (s *EndpointService) StartInspectLoop(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.CheckAll()
			}
		}
	}()
}

// CreateEndpoint 创建接入点（校验+重名拦截+连通试测不阻断）
func (s *EndpointService) CreateEndpoint(ep *model.DockerEndpoint) error {
	if err := validateEndpoint(ep); err != nil {
		return err
	}
	// 重名计数是重名拦截的依据：查询失败不再被吞掉（会绕过拦截重复落库），改显式返回
	count, err := s.repo.CountEndpointByName(s.dbh(), ep.Name)
	if err != nil {
		return errx.Wrap(ErrCodeCtStore, "查询接入点重名失败", err)
	}
	if count > 0 {
		return newCtErr(ErrCodeEpDuplicate, fmt.Sprintf("接入点已存在: %s", ep.Name))
	}
	ep.Status = model.EndpointUnknown
	if err := s.repo.CreateEndpoint(s.dbh(), ep); err != nil {
		return errx.Wrap(ErrCodeCtStore, "创建接入点失败", err)
	}
	return nil
}

// UpdateEndpoint 更新接入点
func (s *EndpointService) UpdateEndpoint(ep *model.DockerEndpoint) error {
	if ep == nil || ep.ID == 0 {
		return newCtErr(ErrCodeEpNameRequired, "接入点ID不能为空")
	}
	if err := validateEndpoint(ep); err != nil {
		return err
	}
	// 重名计数是重名拦截的依据：查询失败不再被吞掉（会绕过拦截造成重名），改显式返回
	count, err := s.repo.CountEndpointByNameExclude(s.dbh(), ep.Name, ep.ID)
	if err != nil {
		return errx.Wrap(ErrCodeCtStore, "查询接入点重名失败", err)
	}
	if count > 0 {
		return newCtErr(ErrCodeEpDuplicate, fmt.Sprintf("接入点已存在: %s", ep.Name))
	}
	if err := s.repo.UpdateEndpointColumns(s.dbh(), ep.ID, map[string]any{
		"name": ep.Name, "addr": ep.Addr, "tls_credential_id": ep.TLSCredentialID,
		"via_agent": ep.ViaAgent, "asset_id": ep.AssetID, "notes": ep.Notes,
	}); err != nil {
		return errx.Wrap(ErrCodeCtStore, "更新接入点失败", err)
	}
	return nil
}

// DeleteEndpoint 删除接入点
func (s *EndpointService) DeleteEndpoint(id uint) error {
	if err := s.repo.DeleteEndpoint(s.dbh(), id); err != nil {
		return errx.Wrap(ErrCodeCtStore, "删除接入点失败", err)
	}
	return nil
}

// GetEndpointList 接入点列表（keyword/status 过滤）
func (s *EndpointService) GetEndpointList(keyword, status string) (list []*model.DockerEndpoint, err error) {
	list, err = s.repo.EndpointFilterList(s.dbh(), keyword, status)
	if err != nil {
		return nil, errx.Wrap(ErrCodeCtStore, "查询接入点列表失败", err)
	}
	return list, nil
}

// GetEndpoint 详情
func (s *EndpointService) GetEndpoint(id uint) (*model.DockerEndpoint, error) {
	ep, err := s.repo.FindEndpoint(s.dbh(), id)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, newCtErr(ErrCodeEpNotFound, "接入点不存在")
		}
		return nil, errx.Wrap(ErrCodeCtStore, "查询接入点失败", err)
	}
	return ep, nil
}
