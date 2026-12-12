// Package service container：容器事件 DB 路径单测（data.OpenMemory 内存库注入）：
// 事件列表（occurred_at 倒序 / Limit 200 / 接入点与动作过滤 / 存储 1416）、
// 事件批量落库与过期清理（旁路口径：失败不 panic 不上抛）、事件水位回写（PullEvents
// 正常收尾所用的纯写库路径；拉流本身依赖真实 daemon，不在单测范围）。
package service

import (
	"testing"
	"time"

	"github.com/hequan2017/new-ops/server/plugin/container/model"
)

// TestEventLogListDB 事件列表：全量倒序 / 接入点过滤 / 动作过滤 / 上限 200 / 存储故障 1416
func TestEventLogListDB(t *testing.T) {
	base, db := newCtTestBase(t, &model.DockerEventLog{})
	s := &EndpointService{base}

	now := time.Now()
	evs := []model.DockerEventLog{
		{EndpointID: 1, Action: "start", ContainerID: "aaaaaaaaaaaa", ContainerNm: "web", OccurredAt: now.Add(-3 * time.Minute)},
		{EndpointID: 1, Action: "die", ContainerID: "bbbbbbbbbbbb", ContainerNm: "web", OccurredAt: now.Add(-2 * time.Minute)},
		{EndpointID: 2, Action: "start", ContainerID: "cccccccccccc", ContainerNm: "db", OccurredAt: now.Add(-1 * time.Minute)},
	}
	if err := db.Create(&evs).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}

	// 全量：occurred_at 倒序
	list, err := s.GetEventList(0, "")
	if err != nil || len(list) != 3 {
		t.Fatalf("全量应 3 条: err=%v n=%d", err, len(list))
	}
	if list[0].ContainerID != "cccccccccccc" || list[2].ContainerID != "aaaaaaaaaaaa" {
		t.Fatalf("应 occurred_at 倒序: %+v", list)
	}

	// 按接入点过滤
	if list, err = s.GetEventList(1, ""); err != nil || len(list) != 2 || list[0].ContainerID != "bbbbbbbbbbbb" {
		t.Fatalf("接入点过滤应 2 条且倒序: err=%v n=%d", err, len(list))
	}
	// 按动作过滤（endpointId=0 表示全部）
	if list, err = s.GetEventList(0, "die"); err != nil || len(list) != 1 || list[0].ContainerID != "bbbbbbbbbbbb" {
		t.Fatalf("动作过滤应 1 条: err=%v n=%d", err, len(list))
	}

	// 上限 200：造 205 条取最新 200 条
	bulk := make([]model.DockerEventLog, 205)
	for i := range bulk {
		bulk[i] = model.DockerEventLog{EndpointID: 9, Action: "start", ContainerID: "dddddddddddd", OccurredAt: now.Add(-2 * time.Hour).Add(time.Duration(i) * time.Second)}
	}
	if err := db.Create(&bulk).Error; err != nil {
		t.Fatalf("批量造数: %v", err)
	}
	if list, err = s.GetEventList(9, ""); err != nil || len(list) != 200 {
		t.Fatalf("应截到 200 条: err=%v n=%d", err, len(list))
	}
	if list[0].OccurredAt.Unix() != now.Add(-2*time.Hour).Add(204*time.Second).Unix() {
		t.Fatalf("截断后首条应为最新: %v", list[0].OccurredAt)
	}

	// 存储故障携带分段码
	if err := db.Migrator().DropTable(&model.DockerEventLog{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	if _, err = s.GetEventList(0, ""); err == nil {
		t.Fatal("删表后事件列表应报错")
	}
	wantCtCode(t, "删表后事件列表", err, ErrCodeCtStore)
}

// TestStoreEventBatchDB 事件批量落库（storeEventBatch，PullEvents 500 条分批与收尾所用的纯写库路径）：
// 正常落库字段完整、空批 no-op、落库失败仅记日志不上抛不 panic（旁路口径）
func TestStoreEventBatchDB(t *testing.T) {
	_, db := newCtTestBase(t, &model.DockerEventLog{})

	batch := []model.DockerEventLog{
		{EndpointID: 1, Action: "start", ContainerID: "aaaaaaaaaaaa", ContainerNm: "web", OccurredAt: time.Now()},
		{EndpointID: 1, Action: "die", ContainerID: "bbbbbbbbbbbb", ContainerNm: "web", OccurredAt: time.Now()},
	}
	storeEventBatch(db, 1, batch)
	var n int64
	if err := db.Model(&model.DockerEventLog{}).Count(&n).Error; err != nil || n != 2 {
		t.Fatalf("批量落库应 2 行: err=%v n=%d", err, n)
	}

	// 空批 no-op
	storeEventBatch(db, 1, nil)
	if err := db.Model(&model.DockerEventLog{}).Count(&n).Error; err != nil || n != 2 {
		t.Fatalf("空批不应落库: err=%v n=%d", err, n)
	}

	// 表被删后失败仅记日志（旁路写：不中断事件流与巡检），不得 panic
	if err := db.Migrator().DropTable(&model.DockerEventLog{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	storeEventBatch(db, 1, batch)
}

// TestPruneEventLogsDB 过期事件清理：仅删 occurred_at 早于 7 天的；失败不 panic（旁路清理）
func TestPruneEventLogsDB(t *testing.T) {
	base, db := newCtTestBase(t, &model.DockerEventLog{})
	s := &EndpointService{base}

	now := time.Now()
	evs := []model.DockerEventLog{
		{EndpointID: 1, Action: "start", OccurredAt: now.Add(-8 * 24 * time.Hour)},
		{EndpointID: 1, Action: "die", OccurredAt: now.Add(-1 * time.Hour)},
	}
	if err := db.Create(&evs).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}

	s.pruneEventLogs()
	var list []model.DockerEventLog
	if err := db.Find(&list).Error; err != nil || len(list) != 1 || list[0].Action != "die" {
		t.Fatalf("清理后应剩 1 条新鲜事件: err=%v n=%d", err, len(list))
	}

	// 表被删后清理失败仅忽略（下轮巡检顺带重试），不得 panic
	if err := db.Migrator().DropTable(&model.DockerEventLog{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	s.pruneEventLogs()
}

// TestEndpointLastEventAtDB 事件水位回写（PullEvents 正常收尾所用的纯写库路径）：
// 落库口径 last_event_at=until；失败不 panic（旁路写）
func TestEndpointLastEventAtDB(t *testing.T) {
	base, db := newCtTestBase(t, &model.DockerEndpoint{})
	s := &EndpointService{base}

	ep := epSeed(t, s, "ep-ev", "unix:///var/run/docker.sock")

	until := time.Now().Add(-30 * time.Second)
	if err := s.repo.UpdateEndpointLastEventAt(db, ep.ID, until); err != nil {
		t.Fatalf("水位回写: %v", err)
	}
	var row model.DockerEndpoint
	if err := db.First(&row, ep.ID).Error; err != nil || row.LastEventAt == nil || row.LastEventAt.Unix() != until.Unix() {
		t.Fatalf("水位应落库为 until: err=%v row=%+v", err, row)
	}

	// 表被删后回写失败仅忽略（下轮重复拉取少量事件），不得 panic
	if err := db.Migrator().DropTable(&model.DockerEndpoint{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	_ = s.repo.UpdateEndpointLastEventAt(db, ep.ID, until)
}
