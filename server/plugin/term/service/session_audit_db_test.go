// Package service term：会话审计 DB 路径单测（data.OpenMemory 内存库注入）：
// 会话落库与收尾、流镜像/命令追加、列表过滤与分页口径、流镜像游标翻页、存储类错误统一 1104 码。
// SSH/SFTP 会话与命令抽取纯逻辑不在此覆盖（见 jump_test / session_audit_test / sftp_test）。
package service

import (
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/model/common/request"
	"github.com/hequan2017/new-ops/server/plugin/term/model"
)

// TestTermSessionAuditDB 会话落库/收尾、流镜像与命令追加、命令与流查询、列表过滤与分页
func TestTermSessionAuditDB(t *testing.T) {
	base, db := newTermTestBase(t, &model.TermSession{}, &model.TermSessionStream{}, &model.TermSessionCommand{})
	s := &TermAuditService{base}

	// 会话落库：自增主键回填，状态取模型默认「进行中」
	alice := &model.TermSession{Username: "alice", Hostname: "web-1", IP: "10.0.0.1"}
	if err := s.StartSession(alice); err != nil || alice.ID == 0 {
		t.Fatalf("落会话: err=%v id=%d", err, alice.ID)
	}
	var row model.TermSession
	if err := db.First(&row, alice.ID).Error; err != nil || row.Status != model.TermSessionActive || row.EndedAt != nil {
		t.Fatalf("新会话应进行中且无结束时间: err=%v row=%+v", err, row)
	}

	// 流镜像与命令追加
	for i, dir := range []uint8{model.StreamDirUp, model.StreamDirDown} {
		if err := s.AppendStream(alice.ID, int64(i+1), dir, "p"); err != nil {
			t.Fatalf("落流镜像 %d: %v", i+1, err)
		}
	}
	if err := s.AppendCommand(alice.ID, 1, "ls"); err != nil {
		t.Fatalf("落命令: %v", err)
	}
	if err := s.AppendCommand(alice.ID, 2, "cd /var"); err != nil {
		t.Fatalf("落命令: %v", err)
	}

	// 收尾：置「已结束」并写结束时间
	s.EndSession(alice.ID)
	if err := db.First(&row, alice.ID).Error; err != nil || row.Status != model.TermSessionFinished || row.EndedAt == nil {
		t.Fatalf("收尾后应已结束且有结束时间: err=%v row=%+v", err, row)
	}

	// 命令列表按 seq 升序；无命令的会话返回空
	cmds, err := s.GetSessionCommands(alice.ID)
	if err != nil || len(cmds) != 2 || cmds[0].Command != "ls" || cmds[1].Command != "cd /var" {
		t.Fatalf("命令列表不符: err=%v cmds=%+v", err, cmds)
	}
	if cmds, err = s.GetSessionCommands(alice.ID + 100); err != nil || len(cmds) != 0 {
		t.Fatalf("无命令会话应空: err=%v n=%d", err, len(cmds))
	}

	// 流镜像按 seq 升序；afterSeq 游标只取其后
	streams, hasMore, err := s.GetSessionStreams(alice.ID, 0)
	if err != nil || hasMore || len(streams) != 2 || streams[0].Seq != 1 || streams[1].Seq != 2 {
		t.Fatalf("流镜像不符: err=%v hasMore=%v streams=%+v", err, hasMore, streams)
	}
	if streams, hasMore, err = s.GetSessionStreams(alice.ID, 1); err != nil || hasMore || len(streams) != 1 || streams[0].Seq != 2 {
		t.Fatalf("游标续拉不符: err=%v hasMore=%v streams=%+v", err, hasMore, streams)
	}

	// 再造两条会话：bob 进行中、carol 已结束
	bob := &model.TermSession{Username: "bob", Hostname: "db-1", IP: "10.0.0.2"}
	carol := &model.TermSession{Username: "carol", Hostname: "web-2", IP: "10.0.0.3"}
	for _, sess := range []*model.TermSession{bob, carol} {
		if err := s.StartSession(sess); err != nil {
			t.Fatalf("落会话 %s: %v", sess.Username, err)
		}
	}
	s.EndSession(carol.ID)

	// 列表过滤：username 模糊、status 精确、keyword 匹配主机名或 IP
	for _, tc := range []struct {
		name               string
		username, status   string
		keyword            string
		wantTotal          int64
		wantFirst, wantLen int
	}{
		{name: "username 模糊", username: "ali", wantTotal: 1, wantLen: 1, wantFirst: int(alice.ID)},
		{name: "status 进行中", status: model.TermSessionActive, wantTotal: 1, wantLen: 1, wantFirst: int(bob.ID)},
		{name: "status 已结束", status: model.TermSessionFinished, wantTotal: 2, wantLen: 2, wantFirst: int(carol.ID)},
		{name: "keyword 主机名", keyword: "web", wantTotal: 2, wantLen: 2, wantFirst: int(carol.ID)},
		{name: "keyword IP", keyword: "10.0.0.2", wantTotal: 1, wantLen: 1, wantFirst: int(bob.ID)},
		{name: "无过滤首页", wantTotal: 3, wantLen: 2, wantFirst: int(carol.ID)},
	} {
		info := request.PageInfo{Page: 1, PageSize: 2}
		list, total, err := s.GetSessionList(info, tc.username, tc.status, tc.keyword)
		if err != nil || total != tc.wantTotal || len(list) != tc.wantLen || list[0].ID != uint(tc.wantFirst) {
			t.Fatalf("%s: err=%v total=%d list=%+v", tc.name, err, total, list)
		}
	}
	// 第二页只剩最早的一条
	list, total, err := s.GetSessionList(request.PageInfo{Page: 2, PageSize: 2}, "", "", "")
	if err != nil || total != 3 || len(list) != 1 || list[0].ID != alice.ID {
		t.Fatalf("第二页应只剩 alice: err=%v total=%d list=%+v", err, total, list)
	}
}

// TestTermSessionStreamsCursorDB 流镜像游标翻页：单批上限 2000 条，满批提示 hasMore，游标续拉取余量；
// 只取指定会话的流
func TestTermSessionStreamsCursorDB(t *testing.T) {
	base, db := newTermTestBase(t, &model.TermSession{}, &model.TermSessionStream{}, &model.TermSessionCommand{})
	s := &TermAuditService{base}
	const sid, other uint = 1, 2

	rows := make([]*model.TermSessionStream, 0, sessionStreamPageSize+2)
	for i := 1; i <= sessionStreamPageSize+1; i++ {
		rows = append(rows, &model.TermSessionStream{SessionID: sid, Seq: int64(i), Direction: model.StreamDirDown, Payload: "x"})
	}
	rows = append(rows, &model.TermSessionStream{SessionID: other, Seq: 1, Direction: model.StreamDirDown, Payload: "y"})
	if err := db.CreateInBatches(rows, 100).Error; err != nil {
		t.Fatalf("造流镜像: %v", err)
	}

	list, hasMore, err := s.GetSessionStreams(sid, 0)
	if err != nil || !hasMore || len(list) != sessionStreamPageSize || list[0].Seq != 1 || list[len(list)-1].Seq != sessionStreamPageSize {
		t.Fatalf("首批应满 2000 且 hasMore: err=%v hasMore=%v n=%d first=%d last=%d",
			err, hasMore, len(list), list[0].Seq, list[len(list)-1].Seq)
	}
	list, hasMore, err = s.GetSessionStreams(sid, list[len(list)-1].Seq)
	if err != nil || hasMore || len(list) != 1 || list[0].Seq != sessionStreamPageSize+1 {
		t.Fatalf("续拉应只剩 1 条且无后续: err=%v hasMore=%v list=%+v", err, hasMore, list)
	}
	if list, _, err = s.GetSessionStreams(other, 0); err != nil || len(list) != 1 || list[0].Payload != "y" {
		t.Fatalf("应只取指定会话的流: err=%v list=%+v", err, list)
	}
}

// TestTermSessionStoreErrorDB 存储类错误统一 1104 码：表移除后落库/查询均携带分段码与「动作: 原因」消息；
// EndSession 为附随写，表缺失时不 panic
func TestTermSessionStoreErrorDB(t *testing.T) {
	base, db := newTermTestBase(t, &model.TermSession{}, &model.TermSessionStream{}, &model.TermSessionCommand{})
	s := &TermAuditService{base}

	if err := db.Migrator().DropTable(&model.TermSessionStream{}); err != nil {
		t.Fatalf("删流镜像表: %v", err)
	}
	err := s.AppendStream(1, 1, model.StreamDirUp, "ls")
	wantTermCode(t, "落流镜像应 1104", err, ErrCodeTermStore)
	if !strings.HasPrefix(err.Error(), "落流镜像失败: ") {
		t.Fatalf("消息应为「动作: 原因」: %q", err.Error())
	}
	_, _, err = s.GetSessionStreams(1, 0)
	wantTermCode(t, "查流镜像应 1104", err, ErrCodeTermStore)

	if err := db.Migrator().DropTable(&model.TermSessionCommand{}); err != nil {
		t.Fatalf("删命令表: %v", err)
	}
	wantTermCode(t, "落命令应 1104", s.AppendCommand(1, 1, "ls"), ErrCodeTermStore)
	_, err = s.GetSessionCommands(1)
	wantTermCode(t, "查命令应 1104", err, ErrCodeTermStore)

	if err := db.Migrator().DropTable(&model.TermSession{}); err != nil {
		t.Fatalf("删会话表: %v", err)
	}
	wantTermCode(t, "落会话应 1104", s.StartSession(&model.TermSession{Username: "alice"}), ErrCodeTermStore)
	_, _, err = s.GetSessionList(request.PageInfo{Page: 1, PageSize: 10}, "", "", "")
	wantTermCode(t, "查会话列表应 1104", err, ErrCodeTermStore)
	s.EndSession(1)
}
