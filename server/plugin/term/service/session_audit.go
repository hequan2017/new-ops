// Package service 终端会话审计服务
package service

import (
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/hequan2017/new-ops/server/model/common/request"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
	"github.com/hequan2017/new-ops/server/plugin/term/model"
)

// TermAuditService 会话审计服务
type TermAuditService struct{ serviceBase }

// TermAudit 审计服务实例（桥接与 API 查询共用）
var TermAudit = new(TermAuditService)

// StartSession 创建会话记录
func (s *TermAuditService) StartSession(sess *model.TermSession) error {
	if err := s.repo.CreateSession(s.dbh(), sess); err != nil {
		return errx.Wrap(ErrCodeTermStore, "创建会话记录失败", err)
	}
	return nil
}

// EndSession 结束会话
func (s *TermAuditService) EndSession(id uint) {
	now := time.Now()
	// 会话收尾为附随写（无返回值通道）：落库失败不改变断开流程，沿用原实现的忽略口径
	_ = s.repo.UpdateSessionEnded(s.dbh(), id, model.TermSessionFinished, &now)
}

// AppendStream 落一条流镜像（桥接侧直接调用，量可控）
func (s *TermAuditService) AppendStream(sessionID uint, seq int64, direction uint8, payload string) error {
	if err := s.repo.CreateSessionStream(s.dbh(), &model.TermSessionStream{
		SessionID: sessionID, Seq: seq, Direction: direction, Payload: payload,
	}); err != nil {
		return errx.Wrap(ErrCodeTermStore, "落流镜像失败", err)
	}
	return nil
}

// AppendCommand 落一条命令抽取
func (s *TermAuditService) AppendCommand(sessionID uint, seq int64, command string) error {
	if err := s.repo.CreateSessionCommand(s.dbh(), &model.TermSessionCommand{
		SessionID: sessionID, Seq: seq, Command: command,
	}); err != nil {
		return errx.Wrap(ErrCodeTermStore, "落命令记录失败", err)
	}
	return nil
}

// GetSessionList 会话分页列表
func (s *TermAuditService) GetSessionList(info request.PageInfo, username, status, keyword string) (list []*model.TermSession, total int64, err error) {
	list, total, err = s.repo.SessionPage(s.dbh(), info, username, status, keyword)
	if err != nil {
		return nil, 0, errx.Wrap(ErrCodeTermStore, "查询会话列表失败", err)
	}
	return list, total, nil
}

const sessionStreamPageSize = 2000 // 流镜像单批上限

// GetSessionStreams 会话流镜像（回放：seq 升序游标分页，afterSeq 为续拉游标，hasMore 提示是否还有后续批）。
// 原一次性 Limit(20000) 静默截断：刷屏几分钟即超限，超出部分丢失且一次性
// Find+序列化内存峰值可达百 MB 级；改为按 sessionStreamPageSize 游标翻页。
func (s *TermAuditService) GetSessionStreams(sessionID uint, afterSeq int64) (list []*model.TermSessionStream, hasMore bool, err error) {
	// 多取 1 条判断是否还有后续批
	rows, err := s.repo.SessionStreamBatch(s.dbh(), sessionID, afterSeq, sessionStreamPageSize+1)
	if err != nil {
		return nil, false, errx.Wrap(ErrCodeTermStore, "查询会话流镜像失败", err)
	}
	if len(rows) > sessionStreamPageSize {
		return rows[:sessionStreamPageSize], true, nil
	}
	return rows, false, nil
}

// GetSessionCommands 会话命令列表
func (s *TermAuditService) GetSessionCommands(sessionID uint) (list []*model.TermSessionCommand, err error) {
	list, err = s.repo.SessionCommandList(s.dbh(), sessionID, 5000)
	if err != nil {
		return nil, errx.Wrap(ErrCodeTermStore, "查询会话命令失败", err)
	}
	return list, nil
}

// ---------- 命令抽取纯逻辑（可单测） ----------

var ansiRe = regexp.MustCompile("\x1b\\[[0-9;?]*[a-zA-Z]|\x1b][^\x07]*\x07")

// inputAccumulator 上行输入累积器：剥离 ANSI 序列与退格，按 \r 切命令
type inputAccumulator struct {
	mu  sync.Mutex
	buf strings.Builder
}

func newInputAccumulator() *inputAccumulator { return &inputAccumulator{} }

// feed 喂入一段上行输入，返回本次抽出的命令（按出现顺序）
func (a *inputAccumulator) feed(s string) []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	var commands []string
	for _, r := range s {
		switch {
		case r == '\r' || r == '\n':
			cmd := strings.TrimSpace(stripControl(a.buf.String()))
			a.buf.Reset()
			if cmd != "" {
				commands = append(commands, cmd)
			}
		case r == '\x7f' || r == '\b':
			b := []rune(a.buf.String())
			if len(b) > 0 {
				a.buf.Reset()
				a.buf.WriteString(string(b[:len(b)-1]))
			}
		default:
			a.buf.WriteRune(r)
		}
	}
	return commands
}

// flush 结束会话时取出残留未回车的缓冲
func (a *inputAccumulator) flush() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	cmd := strings.TrimSpace(stripControl(a.buf.String()))
	a.buf.Reset()
	return cmd
}

// stripControl 去除 ANSI 转义序列与其余控制字符（保留可打印字符与空格）
func stripControl(s string) string {
	s = ansiRe.ReplaceAllString(s, "")
	var b strings.Builder
	for _, r := range s {
		if r >= 32 && r != 127 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ---------- API 层查询入口（挂在 TermService 统一出口） ----------

// GetSessionList 会话分页列表（username/status/keyword 过滤，keyword 匹配主机名/IP）
func (t *termService) GetSessionList(info request.PageInfo, username, status, keyword string) ([]*model.TermSession, int64, error) {
	return TermAudit.GetSessionList(info, username, status, keyword)
}

// GetSessionStreams 会话流镜像（审计回放数据；afterSeq 游标分页）
func (t *termService) GetSessionStreams(sessionID uint, afterSeq int64) ([]*model.TermSessionStream, bool, error) {
	return TermAudit.GetSessionStreams(sessionID, afterSeq)
}

// GetSessionCommands 会话命令列表
func (t *termService) GetSessionCommands(sessionID uint) ([]*model.TermSessionCommand, error) {
	return TermAudit.GetSessionCommands(sessionID)
}
