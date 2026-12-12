// Package service 白泽 Agent 通道：网关（M9 A1）
// 职责：接入令牌签发/校验、WS 注册-心跳-指标上报接入、连接注册表（A2 任务下发预留）、
// 在线状态按心跳时效计算（心跳 30s，90s 无心跳判离线，不落库）。
// 指标直接落 monitor_metric（复用 30 天留存与前端 PerfChart 链路）。
package service

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hequan2017/new-ops/server/global"
	model "github.com/hequan2017/new-ops/server/plugin/agent/model"
	"github.com/hequan2017/new-ops/server/plugin/agent/repo"
	monitorModel "github.com/hequan2017/new-ops/server/plugin/monitor/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
	"gorm.io/gorm"
)

// agent 错误码段：2000-2199（agent/org/aiops 共用段）
const (
	ErrCodeAgentParamInvalid = 2001
	ErrCodeAgentAssetMissing = 2002
	ErrCodeAgentTokenInvalid = 2003
	ErrCodeAgentUnauthorized = 2004
)

// Agent 在线判定：心跳间隔 30s，3 个周期无心跳判离线
const (
	AgentHeartbeatInterval = 30 * time.Second
	AgentOnlineTTL         = 90 * time.Second
	registerTimeout        = 5 * time.Second
)

var agentUpgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

// AgentService Agent 网关服务
type AgentService struct{ serviceBase }

var AgentSvc = new(AgentService)

// agentConn 已注册连接（A2 任务下发预留路由位）
type agentConn struct {
	AssetID uint
	Conn    *websocket.Conn
	WriteMu sync.Mutex
}

// registry 连接注册表
var registry = struct {
	sync.Mutex
	conns map[uint]*agentConn
}{conns: map[uint]*agentConn{}}

// registerConn 登记连接；同资产重连时返回被顶替的旧连接（调用方主动关闭促其读循环收尾）
func registerConn(assetID uint, ac *agentConn) (displaced *agentConn) {
	registry.Lock()
	defer registry.Unlock()
	old := registry.conns[assetID]
	registry.conns[assetID] = ac
	return old
}

// unregisterConn 摘除连接——仅当注册表仍指向本连接：网络闪断重连后旧连接的退出清理
// 不得误删顶替它的新连接注册项（否则 agent 实际在线而注册表显示离线，任务下发全失效）
func unregisterConn(assetID uint, ac *agentConn) {
	registry.Lock()
	defer registry.Unlock()
	if registry.conns[assetID] == ac {
		delete(registry.conns, assetID)
	}
}

// ---- 消息信封（agent ⇄ server JSON 帧） ----

type agentFrame struct {
	Type   string       `json:"type"` // register / heartbeat / metric / register_ok / register_fail / task / task_result / file_push / file_chunk / file_end / docker_req / docker_resp
	Token  string       `json:"token,omitempty"`
	TS     int64        `json:"ts,omitempty"`
	Msg    string       `json:"msg,omitempty"`
	Agent  agentMeta    `json:"agent,omitempty"`
	Points []agentPoint `json:"points,omitempty"`
	// A2 任务下发（task）/ 回传（task_result）
	TaskNo      string `json:"taskNo,omitempty"`
	Payload     string `json:"payload,omitempty"`     // 下发：命令内容 / 文件目标绝对路径
	TaskTimeout int    `json:"taskTimeout,omitempty"` // 下发：执行超时秒
	ExitCode    int    `json:"exitCode,omitempty"`    // 回传：退出码（0=成功，omitempty 省略不影响解析）
	Output      string `json:"output,omitempty"`      // 回传：输出（截断后）
	// A2 文件分发（file_push/file_chunk/file_end）
	FileName   string `json:"fileName,omitempty"`
	FileSize   int64  `json:"fileSize,omitempty"`
	FileSHA256 string `json:"fileSha256,omitempty"`
	FileMode   string `json:"fileMode,omitempty"`
	FileData   string `json:"fileData,omitempty"` // base64 分块
	// A4 Docker HTTP 代理（docker_req/docker_resp）
	ReqMethod  string              `json:"reqMethod,omitempty"`
	ReqPath    string              `json:"reqPath,omitempty"` // 含 query
	ReqHeader  map[string][]string `json:"reqHeader,omitempty"`
	ReqBody    string              `json:"reqBody,omitempty"`    // base64
	RespStatus int                 `json:"respStatus,omitempty"` // 0=代理层错误（见 Msg）
	RespHeader map[string][]string `json:"respHeader,omitempty"`
	RespBody   string              `json:"respBody,omitempty"` // base64
}

type agentMeta struct {
	Version   string `json:"version"`
	Os        string `json:"os"`
	Arch      string `json:"arch"`
	Hostname  string `json:"hostname"`
	UptimeSec int64  `json:"uptimeSec"` // 进程运行时长（旧版本 agent 无此字段则不更新启动时刻）
}

type agentPoint struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
}

// ---- 纯逻辑（可单测） ----

// HashAgentToken 接入令牌 SHA256（存储口径）
func HashAgentToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// AgentStatusByHeartbeat 按最近心跳计算状态（纯逻辑）
func AgentStatusByHeartbeat(last *time.Time, now time.Time) string {
	if last == nil || now.Sub(*last) > AgentOnlineTTL {
		return "离线"
	}
	return "在线"
}

// agentMetricWhitelist 指标白名单：只接收与 monitor 约定的指标名
var agentMetricWhitelist = map[string]bool{
	monitorModel.MetricCPUPercent:  true,
	monitorModel.MetricMemPercent:  true,
	monitorModel.MetricDiskPercent: true,
	monitorModel.MetricLoad1:       true,
	monitorModel.MetricNetRxKBs:    true,
	monitorModel.MetricNetTxKBs:    true,
}

// sanitizeMetricPoints 指标白名单过滤 + 数值有限性校验（纯逻辑）
func sanitizeMetricPoints(points []agentPoint) []agentPoint {
	out := make([]agentPoint, 0, len(points))
	for _, p := range points {
		if !agentMetricWhitelist[strings.ToLower(strings.TrimSpace(p.Name))] {
			continue
		}
		if p.Value != p.Value || p.Value > 1e12 || p.Value < -1e12 { // NaN / 越界防护
			continue
		}
		out = append(out, agentPoint{Name: strings.ToLower(strings.TrimSpace(p.Name)), Value: p.Value})
	}
	return out
}

// GenerateAgentToken 生成 32 字节随机接入令牌
func GenerateAgentToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// ---- 业务接口 ----

// IssueAgentToken 为资产签发/重置接入令牌（明文仅本次返回，落库仅哈希）
func (s *AgentService) IssueAgentToken(assetID uint, labels string) (*model.AgentInstance, string, error) {
	if assetID == 0 {
		return nil, "", newAgentErr(ErrCodeAgentParamInvalid, "assetId 必填")
	}
	var inst model.AgentInstance
	err := s.repo.FindAgentInstanceByAssetID(s.dbh(), assetID, &inst)
	if err != nil && err != gorm.ErrRecordNotFound {
		return nil, "", errx.Wrap(ErrCodeAgentStore, "查询接入实例失败", err)
	}
	token, gerr := GenerateAgentToken()
	if gerr != nil {
		return nil, "", gerr
	}
	if err == gorm.ErrRecordNotFound {
		inst = model.AgentInstance{AssetID: assetID, Labels: labels}
	} else if labels != "" {
		inst.Labels = labels
	}
	inst.TokenHash = HashAgentToken(token)
	inst.TokenHint = token[len(token)-4:]
	inst.Version = ""
	inst.LastHeartbeat = nil
	if err := s.repo.SaveAgentInstance(s.dbh(), &inst); err != nil {
		return nil, "", errx.Wrap(ErrCodeAgentStore, "保存接入实例失败", err)
	}
	return &inst, token, nil
}

// RevokeAgentToken 吊销注册（删除实例登记，Agent 下次注册即被拒）
func (s *AgentService) RevokeAgentToken(id uint) error {
	if err := s.repo.DeleteAgentInstance(s.dbh(), id); err != nil {
		return errx.Wrap(ErrCodeAgentStore, "吊销接入实例失败", err)
	}
	return nil
}

// AgentInstanceView 实例视图（状态按心跳计算）
type AgentInstanceView struct {
	model.AgentInstance
	Status        string `json:"status"`
	AssetHostname string `json:"assetHostname"`
	AssetIP       string `json:"assetIp"`
}

// ListAgentInstances 实例列表（联资产主机名/IP，状态计算）
func (s *AgentService) ListAgentInstances() ([]AgentInstanceView, error) {
	list, err := s.repo.AgentInstanceList(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeAgentStore, "查询接入实例列表失败", err)
	}
	// 主机简表只用于回显主机名/IP，读不到时留空即可，不让整个实例列表失败（沿用原实现的忽略口径）
	hosts, _ := s.repo.AgentHostBriefList(s.dbh())
	hostMap := map[uint]repo.AgentHostBrief{}
	for _, h := range hosts {
		hostMap[h.ID] = h
	}
	now := time.Now()
	out := make([]AgentInstanceView, 0, len(list))
	for _, a := range list {
		h := hostMap[a.AssetID]
		out = append(out, AgentInstanceView{
			AgentInstance: a,
			Status:        AgentStatusByHeartbeat(a.LastHeartbeat, now),
			AssetHostname: h.Hostname,
			AssetIP:       h.IP,
		})
	}
	return out, nil
}

// ---- WS 网关 ----

// HandleWS Agent WebSocket 接入（鉴权=首帧 register 携带接入令牌，5s 内完成）
func (s *AgentService) HandleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := agentUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(registerTimeout))
	var first agentFrame
	if err := conn.ReadJSON(&first); err != nil {
		return
	}
	if first.Type != "register" || first.Token == "" {
		writeRegisterAck(conn, agentFrame{Type: "register_fail", TS: time.Now().Unix(), Msg: "首帧必须为携带令牌的 register"})
		return
	}
	var inst model.AgentInstance
	if err := s.repo.FindAgentInstanceByTokenHash(s.dbh(), HashAgentToken(first.Token), &inst); err != nil {
		writeRegisterAck(conn, agentFrame{Type: "register_fail", TS: time.Now().Unix(), Msg: "令牌无效或已吊销"})
		return
	}
	now := time.Now()
	updates := map[string]any{
		"version": first.Agent.Version, "os_arch": first.Agent.Os + "/" + first.Agent.Arch,
		"hostname": first.Agent.Hostname, "last_heartbeat": &now,
	}
	if first.Agent.UptimeSec > 0 {
		// 进程启动时刻 = 注册时刻 - 运行时长（旧版本 agent 不上报则保持原值）
		startedAt := now.Add(-time.Duration(first.Agent.UptimeSec) * time.Second)
		updates["started_at"] = &startedAt
	}
	// 注册信息更新失败不阻断注册（agent 已通过令牌鉴权，WS 连接流程不受影响）——保持忽略
	_ = s.repo.UpdateAgentInstanceColumns(s.dbh(), &inst, updates)
	if err := writeRegisterAck(conn, agentFrame{Type: "register_ok", TS: now.Unix()}); err != nil {
		return
	}
	global.GVA_LOG.Info(fmt.Sprintf("agent 注册成功: asset=%d version=%s os_arch=%s hostname=%s",
		inst.AssetID, first.Agent.Version, first.Agent.Os+"/"+first.Agent.Arch, first.Agent.Hostname))

	ac := &agentConn{AssetID: inst.AssetID, Conn: conn}
	if old := registerConn(inst.AssetID, ac); old != nil {
		_ = old.Conn.Close() // 顶替旧连接：主动关闭促其读循环立即退出
	}
	defer unregisterConn(inst.AssetID, ac)

	// 服务端周期 ping 保活（客户端自动 pong）；读超时=2 个心跳周期
	pingDone := make(chan struct{})
	defer close(pingDone)
	go pingLoop(ac, pingDone)
	_ = conn.SetReadDeadline(time.Now().Add(2 * AgentHeartbeatInterval))
	for {
		var f agentFrame
		if err := conn.ReadJSON(&f); err != nil {
			global.GVA_LOG.Warn(fmt.Sprintf("agent 连接断开: asset=%d（将触发重连注册）", inst.AssetID))
			return
		}
		now := time.Now()
		switch f.Type {
		case "heartbeat":
			s.touchHeartbeat(&inst, now)
		case "metric":
			s.touchHeartbeat(&inst, now)
			s.storeMetrics(inst.AssetID, f.Points)
		case "task_result":
			resolveTaskResult(f.TaskNo, f)
		case "docker_resp", "k8s_resp":
			resolveTaskResult(f.TaskNo, f)
		default:
			// 未知类型忽略（向前兼容）
		}
		_ = conn.SetReadDeadline(time.Now().Add(2 * AgentHeartbeatInterval))
	}
}

// hbSyncMap 心跳 UPDATE 节流水位（实例 ID → 上次落库时间；键量受实例数约束）
var hbSyncMap sync.Map

// touchHeartbeat 更新心跳时间：心跳与指标双帧各自同步 UPDATE（30s 内 2 次/agent 且都在
// WS 读循环内执行，DB 抖动会反压读循环）——15s 内已更新过则跳过本帧的 UPDATE
func (s *AgentService) touchHeartbeat(inst *model.AgentInstance, now time.Time) {
	if v, ok := hbSyncMap.Load(inst.ID); ok {
		if last, ok2 := v.(time.Time); ok2 && now.Sub(last) < 15*time.Second {
			return
		}
	}
	hbSyncMap.Store(inst.ID, now)
	// 心跳热路径：落库失败不改变连接处理流程（15s 节流后的下个心跳帧会再更新）——保持忽略
	_ = s.repo.UpdateAgentInstanceColumns(s.dbh(), inst, map[string]any{"last_heartbeat": &now})
}

// writeRegisterAck 注册阶段应答（写入前 10s 超时，防僵死对端把网关协程挂死——与业务帧同口径）
func writeRegisterAck(conn *websocket.Conn, f agentFrame) error {
	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return conn.WriteJSON(f)
}

// pingLoop 周期 ping 保活（经 WriteMu 与业务帧互斥）
func pingLoop(ac *agentConn, done <-chan struct{}) {
	ticker := time.NewTicker(AgentHeartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			ac.WriteMu.Lock()
			_ = ac.Conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			_ = ac.Conn.WriteMessage(websocket.PingMessage, nil)
			ac.WriteMu.Unlock()
		}
	}
}

// storeMetrics 指标批量落 monitor_metric（白名单过滤；本批时间统一，排序仅用于稳定写入）
func (s *AgentService) storeMetrics(assetID uint, points []agentPoint) {
	clean := sanitizeMetricPoints(points)
	if len(clean) == 0 {
		return
	}
	sort.Slice(clean, func(i, j int) bool { return clean[i].Name < clean[j].Name })
	now := time.Now()
	rows := make([]monitorModel.MonitorMetric, 0, len(clean))
	for _, p := range clean {
		rows = append(rows, monitorModel.MonitorMetric{AssetID: assetID, Name: p.Name, Value: p.Value, TS: now})
	}
	if err := s.repo.CreateAgentMetrics(s.dbh(), rows); err != nil {
		// 原静默丢弃：指标消失无任何痕迹，排障无从下手
		global.GVA_LOG.Error(fmt.Sprintf("agent 指标落库失败（asset %d, %d 点）: %v", assetID, len(rows), err))
	}
}

// WriteToAgent 向已注册连接下发 JSON 帧（A2 任务下发预留出口；A1 仅心跳链路无服务端推送）
func WriteToAgent(assetID uint, v any) error {
	registry.Lock()
	ac := registry.conns[assetID]
	registry.Unlock()
	if ac == nil {
		return fmt.Errorf("agent 未在线: asset %d", assetID)
	}
	ac.WriteMu.Lock()
	defer ac.WriteMu.Unlock()
	_ = ac.Conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return ac.Conn.WriteJSON(v)
}

// agentError 带业务错误码的错误：类型别名为内核 errx.AppError，分段码经 errx.Respond 直达响应 code 字段
// （既有调用点与 errors.As / 类型断言零改动）
type agentError = errx.AppError

func newAgentErr(code int, msg string) error { return errx.New(code, msg) }
