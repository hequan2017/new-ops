// Package service eduadmin：数据同步 DB 路径单测（data.OpenMemory 内存库 + httptest 真端点：
// 适配器增改校验/停用跳过/拉取幂等落库/坏负载与非 200/凭据注入/执行记录分页/存储码 2841）
package service

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/asset/crypto"
	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// eduSyncSeedAdapter 直接经 db 造适配器行（返回 ID）
func eduSyncSeedAdapter(t *testing.T, db *gorm.DB, source, endpoint, status string) uint {
	t.Helper()
	adapter := &model.EduSyncAdapter{Source: source, Endpoint: endpoint, Status: status, SyncFreqMinutes: 5}
	if err := db.Create(adapter).Error; err != nil {
		t.Fatalf("造适配器: %v", err)
	}
	return adapter.ID
}

// TestEduSyncDB 数据同步主流程（内存库 + httptest 真端点）
func TestEduSyncDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduSyncAdapter{}, &model.EduSyncTask{}, &model.EduRecord{})

	// 适配器不存在 → 2831（执行/保存两路）
	if _, err := s.RunEduSyncTask(99); errx.CodeOf(err) != ErrCodeEduSyncNotFound {
		t.Fatalf("执行不存在适配器应 2831，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	ghost := &model.EduSyncAdapter{Source: "人事", Endpoint: "http://x"}
	ghost.ID = 99
	if _, err := s.SaveEduSyncAdapter(ghost, ""); errx.CodeOf(err) != ErrCodeEduSyncNotFound {
		t.Fatalf("更新不存在适配器应 2831，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 参数校验 → 2830
	if _, err := s.SaveEduSyncAdapter(&model.EduSyncAdapter{Source: "招生", Endpoint: "http://x"}, ""); errx.CodeOf(err) != ErrCodeEduSyncParam {
		t.Fatalf("白名单外来源应 2830，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveEduSyncAdapter(&model.EduSyncAdapter{Source: "人事"}, ""); errx.CodeOf(err) != ErrCodeEduSyncParam {
		t.Fatalf("端点缺失应 2830，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// httptest 真端点：1 新行 + 1 预置去重 + 2 坏行
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[
			{"externalKey":"HR-1","payload":{"name":"张三"}},
			{"externalKey":"HR-0","payload":{"name":"已存在"}},
			{"externalKey":"  ","payload":{"name":"空键"}},
			{"externalKey":"HR-BAD","payload":"not-json"}
		]`))
	}))
	defer srv.Close()

	// 新建：频率钳位 5、默认启用；再更新端点/状态
	created, err := s.SaveEduSyncAdapter(&model.EduSyncAdapter{Source: "人事", Endpoint: srv.URL}, "")
	if err != nil {
		t.Fatalf("新建适配器: %v", err)
	}
	if created.ID == 0 || created.SyncFreqMinutes != 5 || created.Status != "启用" {
		t.Fatalf("新建应钳位频率并默认启用: %+v", created)
	}
	created.Endpoint = srv.URL
	created.Status = "停用"
	if _, err := s.SaveEduSyncAdapter(created, ""); err != nil {
		t.Fatalf("更新适配器: %v", err)
	}
	var row model.EduSyncAdapter
	if err := db.First(&row, created.ID).Error; err != nil || row.Endpoint != srv.URL || row.Status != "停用" || row.CredentialEnc != "" {
		t.Fatalf("更新应落库且不带凭据不改密文: err=%v row=%+v", err, row)
	}

	// 停用适配器 → 跳过执行，任务落库
	task, err := s.RunEduSyncTask(created.ID)
	if err != nil || task.Message != "适配器已停用，跳过执行" || task.OK {
		t.Fatalf("停用适配器应跳过执行: err=%v task=%+v", err, task)
	}

	// 预置一条既有记录（HR-0 → 去重跳过）后启用执行
	if err := db.Create(&model.EduRecord{Domain: "人事", ExternalKey: "HR-0", PayloadJSON: `{"a":1}`, Source: "人事同步"}).Error; err != nil {
		t.Fatalf("造既有记录: %v", err)
	}
	created.Status = "启用"
	if _, err := s.SaveEduSyncAdapter(created, ""); err != nil {
		t.Fatalf("改回启用: %v", err)
	}
	task, err = s.RunEduSyncTask(created.ID)
	if err != nil {
		t.Fatalf("执行同步: %v", err)
	}
	if task.Pulled != 4 || task.Inserted != 1 || task.Skipped != 1 || task.Failed != 2 || task.OK {
		t.Fatalf("执行计数不符: %+v", task)
	}
	var recCount int64
	db.Model(&model.EduRecord{}).Where("domain = ?", "人事").Count(&recCount)
	if recCount != 2 { // HR-0 预置 + HR-1 新入库
		t.Fatalf("应落库 2 条人事记录: %d", recCount)
	}
	var rec model.EduRecord
	if err := db.Where("external_key = ?", "HR-1").First(&rec).Error; err != nil || rec.Source != "人事同步" || rec.Domain != "人事" {
		t.Fatalf("HR-1 应落库: err=%v rec=%+v", err, rec)
	}

	// 执行记录分页：adapterId 过滤 + 倒序；page<1→1、pageSize>200→20（此前已落 2 条任务）
	list, total, err := s.GetEduSyncTasks(created.ID, 0, 999)
	if err != nil || total != 2 || len(list) != 2 || list[0].ID < list[len(list)-1].ID {
		t.Fatalf("任务记录分页不符: err=%v total=%d n=%d", err, total, len(list))
	}
	if _, totalAll, err := s.GetEduSyncTasks(0, 1, 20); err != nil || totalAll != total {
		t.Fatalf("不过滤总数应一致: err=%v total=%d", err, totalAll)
	}

	// 拉取失败（不可达端点）→ 任务记录落库且不报错
	created.Endpoint = "http://127.0.0.1:1/pull"
	if _, err := s.SaveEduSyncAdapter(created, ""); err != nil {
		t.Fatalf("改端点: %v", err)
	}
	task, err = s.RunEduSyncTask(created.ID)
	if err != nil || !strings.HasPrefix(task.Message, "拉取失败: ") || task.OK {
		t.Fatalf("拉取失败应记任务: err=%v task=%+v", err, task)
	}

	// 坏负载 → 解析错误记入任务
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`not-json`))
	}))
	defer bad.Close()
	created.Endpoint = bad.URL
	if _, err := s.SaveEduSyncAdapter(created, ""); err != nil {
		t.Fatalf("改端点: %v", err)
	}
	task, err = s.RunEduSyncTask(created.ID)
	if err != nil || !strings.HasPrefix(task.Message, "拉取负载须为") {
		t.Fatalf("坏负载应记任务: err=%v task=%+v", err, task)
	}

	// 非 200 → 记响应异常
	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer errSrv.Close()
	created.Endpoint = errSrv.URL
	if _, err := s.SaveEduSyncAdapter(created, ""); err != nil {
		t.Fatalf("改端点: %v", err)
	}
	task, err = s.RunEduSyncTask(created.ID)
	if err != nil || !strings.HasPrefix(task.Message, "拉取响应异常: status=500") {
		t.Fatalf("非 200 应记任务: err=%v task=%+v", err, task)
	}

	// 凭据路径：坏密文 → 解密失败记任务（确定性）；好密文 → Bearer 头注入（主密钥可用时）
	t.Setenv(crypto.MasterKeyEnv, "edu-sync-db-test-key")
	created.CredentialEnc = "!!not-base64"
	created.Endpoint = srv.URL
	if _, err := s.SaveEduSyncAdapter(created, ""); err != nil {
		t.Fatalf("存坏密文: %v", err)
	}
	task, err = s.RunEduSyncTask(created.ID)
	if err != nil || !strings.HasPrefix(task.Message, "凭据解密失败: ") {
		t.Fatalf("坏密文应记解密失败: err=%v task=%+v", err, task)
	}
	var gotAuth string
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`[{"externalKey":"HR-9","payload":{"ok":true}}]`))
	}))
	defer authSrv.Close()
	if enc, encErr := crypto.Encrypt("tok-1"); encErr == nil {
		created.CredentialEnc = enc
		created.Endpoint = authSrv.URL
		if _, err := s.SaveEduSyncAdapter(created, ""); err != nil {
			t.Fatalf("存密文: %v", err)
		}
		if _, err = s.RunEduSyncTask(created.ID); err != nil {
			t.Fatalf("带凭据执行: %v", err)
		}
		if gotAuth != "Bearer tok-1" {
			t.Fatalf("应注入 Bearer 凭据: %q", gotAuth)
		}
	}

	// 存储码 2841：edu_record 表缺失 → 去重计数失败
	s2, db2 := newEduTestService(t, &model.EduSyncAdapter{}, &model.EduSyncTask{})
	id2 := eduSyncSeedAdapter(t, db2, "人事", srv.URL, "启用")
	_, err = s2.RunEduSyncTask(id2)
	wantEduCode(t, "缺 edu_record 表的去重计数", err, ErrCodeEduStore)

	// 存储码 2841：任务表缺失 → 停用分支落库任务失败
	s3, db3 := newEduTestService(t, &model.EduSyncAdapter{})
	id3 := eduSyncSeedAdapter(t, db3, "人事", srv.URL, "停用")
	_, err = s3.RunEduSyncTask(id3)
	wantEduCode(t, "缺 edu_sync_task 表的落库", err, ErrCodeEduStore)

	// 存储码 2841：适配器表缺失 → 新建失败
	s4, _ := newEduTestService(t)
	_, err = s4.SaveEduSyncAdapter(&model.EduSyncAdapter{Source: "人事", Endpoint: "http://x"}, "")
	wantEduCode(t, "缺 edu_sync_adapter 表的新建", err, ErrCodeEduStore)
}
