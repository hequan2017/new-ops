// Package service container：容器统计历史 DB 路径单测（data.OpenMemory 内存库注入）：
// 历史查询（hours 归一、窗口过滤、倒序截 2000 后反转正序、存储 1416）、
// 采样点落库与过期清理的纯写库路径、CollectStatsAll 的查询+清理路径
// （全部接入点离线时循环体不触 Docker，采样主路径依赖真实 daemon 不在单测范围）。
package service

import (
	"testing"
	"time"

	"github.com/hequan2017/new-ops/server/plugin/container/model"
)

// statsSeedRows 构造统计采样点并显式错开 created_at（保证排序与窗口口径确定）
func statsSeedRows(n int, endpointID uint, containerID string, start time.Time, step time.Duration) []model.DockerStatsSample {
	rows := make([]model.DockerStatsSample, n)
	for i := range rows {
		rows[i] = model.DockerStatsSample{EndpointID: endpointID, ContainerID: containerID, CPUPercent: float64(i)}
		rows[i].CreatedAt = start.Add(time.Duration(i) * step)
	}
	return rows
}

// TestStatsHistoryDB 统计历史：窗口过滤 / 反转正序 / hours 归一（缺省与越界均收 24）/ 存储 1416
func TestStatsHistoryDB(t *testing.T) {
	base, db := newCtTestBase(t, &model.DockerStatsSample{})
	s := &EndpointService{base}

	now := time.Now()
	evs := []model.DockerStatsSample{
		{EndpointID: 1, ContainerID: "c1", Name: "web", CPUPercent: 1},
		{EndpointID: 1, ContainerID: "c1", Name: "web", CPUPercent: 2},
		{EndpointID: 1, ContainerID: "c1", Name: "web", CPUPercent: 3},
		{EndpointID: 1, ContainerID: "c2", Name: "db", CPUPercent: 4},
		{EndpointID: 2, ContainerID: "c1", Name: "cache", CPUPercent: 5},
		{EndpointID: 1, ContainerID: "c1", Name: "web", CPUPercent: 6}, // 24h 窗口外（25h 前）
	}
	for i, at := range []time.Duration{-8 * time.Hour, -7 * time.Hour, -6 * time.Hour, -5 * time.Hour, -4 * time.Hour, -25 * time.Hour} {
		evs[i].CreatedAt = now.Add(at)
	}
	if err := db.Create(&evs).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}

	// 默认窗口（hours<=0 归一 24h）：endpoint1+c1 三点（25h 前的点被窗口滤除），反转后按时间正序
	list, err := s.GetStatsHistory(1, "c1", 0)
	if err != nil || len(list) != 3 {
		t.Fatalf("默认窗口应 3 点: err=%v n=%d", err, len(list))
	}
	if list[0].CPUPercent != 1 || list[1].CPUPercent != 2 || list[2].CPUPercent != 3 {
		t.Fatalf("应反转为正序供绘图: %+v", list)
	}
	// hours 越界（>168）同样归一 24h，与缺省口径一致
	if list2, err := s.GetStatsHistory(1, "c1", 9999); err != nil || len(list2) != 3 {
		t.Fatalf("越界 hours 应归一 24h: err=%v n=%d", err, len(list2))
	}
	// 小窗口（hours 单位）：近 7 小时仅 -6h 一点（-7h 与窗口起点同刻，被严格大于滤除）
	if list, err = s.GetStatsHistory(1, "c1", 7); err != nil || len(list) != 1 || list[0].CPUPercent != 3 {
		t.Fatalf("7 小时窗口应 1 点: err=%v n=%d", err, len(list))
	}
	// endpoint/container 维度过滤
	if list, err = s.GetStatsHistory(2, "c1", 24); err != nil || len(list) != 1 || list[0].Name != "cache" {
		t.Fatalf("endpoint 维度过滤应 1 点: err=%v n=%d", err, len(list))
	}

	// 存储故障携带分段码
	if err := db.Migrator().DropTable(&model.DockerStatsSample{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	if _, err = s.GetStatsHistory(1, "c1", 24); err == nil {
		t.Fatal("删表后历史查询应报错")
	}
	wantCtCode(t, "删表后统计历史", err, ErrCodeCtStore)
}

// TestStatsHistoryCap2000 历史上限 2000 点：倒序截断后反转，丢最旧 10 点
func TestStatsHistoryCap2000(t *testing.T) {
	base, db := newCtTestBase(t, &model.DockerStatsSample{})
	s := &EndpointService{base}

	total := 2010
	bulk := statsSeedRows(total, 1, "c1", time.Now().Add(-2*time.Hour), time.Second)
	// 分批落库（贴近真实写入节奏）
	for off := 0; off < total; off += 500 {
		end := off + 500
		if end > total {
			end = total
		}
		chunk := bulk[off:end]
		if err := db.Create(&chunk).Error; err != nil {
			t.Fatalf("批量造数: %v", err)
		}
	}

	list, err := s.GetStatsHistory(1, "c1", 24)
	if err != nil || len(list) != 2000 {
		t.Fatalf("应截到 2000 点: err=%v n=%d", err, len(list))
	}
	// 反转正序且单调不减；被截掉的是最旧 10 点（首点为第 11 个采样）
	for i := 1; i < len(list); i++ {
		if list[i].CreatedAt.Unix() < list[i-1].CreatedAt.Unix() {
			t.Fatalf("应时间正序: i=%d", i)
		}
	}
	if want := bulk[10].CreatedAt.Unix(); list[0].CreatedAt.Unix() != want {
		t.Fatalf("截断应丢最旧 10 点: got=%d want=%d", list[0].CreatedAt.Unix(), want)
	}
}

// TestStatsSampleWritePathsDB 采样写库纯路径：单点落库字段完整、过期清理口径
// （collectEndpointStats 的采样主体依赖真实 daemon，此处只测其落库与清理两步）
func TestStatsSampleWritePathsDB(t *testing.T) {
	base, db := newCtTestBase(t, &model.DockerStatsSample{})
	s := &EndpointService{base}

	sample := &model.DockerStatsSample{
		EndpointID: 1, ContainerID: "aaaaaaaaaaaa", Name: "web",
		CPUPercent: 12.5, MemUsedMB: 100, MemLimitMB: 500, MemPercent: 20,
		NetRxMB: 1.5, NetTxMB: 2.5, Pids: 9,
	}
	if err := s.repo.CreateStatsSample(db, sample); err != nil {
		t.Fatalf("采样落库: %v", err)
	}
	var row model.DockerStatsSample
	if err := db.First(&row, sample.ID).Error; err != nil || row.Name != "web" || row.Pids != 9 || row.MemPercent != 20 {
		t.Fatalf("采样点应完整落库: err=%v row=%+v", err, row)
	}

	// 过期清理：created_at 早于 cutoff 删、新的留
	old := model.DockerStatsSample{EndpointID: 1, ContainerID: "bbbbbbbbbbbb"}
	old.CreatedAt = time.Now().Add(-8 * 24 * time.Hour)
	if err := db.Create(&old).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}
	if err := s.repo.DeleteStatsSamplesBefore(db, time.Now().AddDate(0, 0, -statsRetentionDays)); err != nil {
		t.Fatalf("过期清理: %v", err)
	}
	var list []model.DockerStatsSample
	if err := db.Find(&list).Error; err != nil || len(list) != 1 || list[0].ContainerID == "bbbbbbbbbbbb" {
		t.Fatalf("清理后应剩 1 个新鲜采样: err=%v n=%d", err, len(list))
	}
}

// TestCollectStatsAllOfflineOnlyDB 一轮采样的查询+清理路径：全部接入点离线时
// 循环体跳过（不构造 Docker 客户端、不触网络），仅执行接入点列表与过期采样清理
func TestCollectStatsAllOfflineOnlyDB(t *testing.T) {
	base, db := newCtTestBase(t, &model.DockerEndpoint{}, &model.DockerStatsSample{})
	s := &EndpointService{base}

	ep := &model.DockerEndpoint{Name: "ep-off", Addr: "unix:///var/run/docker.sock", Status: model.EndpointOffline}
	if err := db.Create(ep).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}
	old := model.DockerStatsSample{EndpointID: ep.ID, ContainerID: "cccccccccccc"}
	old.CreatedAt = time.Now().Add(-8 * 24 * time.Hour)
	fresh := model.DockerStatsSample{EndpointID: ep.ID, ContainerID: "dddddddddddd"}
	if err := db.Create(&old).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}
	if err := db.Create(&fresh).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}

	s.CollectStatsAll()
	var list []model.DockerStatsSample
	if err := db.Find(&list).Error; err != nil || len(list) != 1 || list[0].ContainerID != "dddddddddddd" {
		t.Fatalf("一轮采样后过期点应被清理: err=%v n=%d", err, len(list))
	}
}
