// Package service crossauth：身份对接 DB 路径单测（data.OpenMemory 内存库注入：
// 同步任务停用跳过与落库/httptest 假端点拉取幂等 upsert/配置保存与更新守卫/
// 同步用户与任务分页口径冻结归一）
package service

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestRunCaSyncTaskDB 同步任务主流程（内存库 + httptest 假端点，无外部服务）
func TestRunCaSyncTaskDB(t *testing.T) {
	s, db := newCaTestService(t, &model.CaFederation{}, &model.CaSyncUser{}, &model.CaSyncTask{})

	// 配置不存在 → 2901
	if _, err := s.RunCaSyncTask(99); errx.CodeOf(err) != ErrCodeCaFedNotFound {
		t.Fatalf("配置不存在应 2901，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 停用配置：跳过拉取并落一条任务记录
	disabled := &model.CaFederation{School: "复旦大学", Protocol: "OAuth2.0", Endpoint: "http://127.0.0.1:1/x", Status: "停用"}
	if err := db.Create(disabled).Error; err != nil {
		t.Fatalf("造数停用配置: %v", err)
	}
	task, err := s.RunCaSyncTask(disabled.ID)
	if err != nil {
		t.Fatalf("停用配置同步应正常返回: %v", err)
	}
	if task.OK || task.Message != "对接配置已停用，跳过执行" {
		t.Fatalf("停用配置应跳过执行: ok=%v msg=%s", task.OK, task.Message)
	}
	var taskCount int64
	if err := db.Model(&model.CaSyncTask{}).Count(&taskCount).Error; err != nil {
		t.Fatalf("统计任务记录: %v", err)
	}
	if taskCount != 1 {
		t.Fatalf("停用跳过也应落任务记录 1 条，实际 %d", taskCount)
	}

	// 启用配置 + httptest 假端点：1 新入库 + 1 状态更新 + 1 校验失败行
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `[`+
			`{"name":"张三","userNo":"2026001","dept":"计算机学院","identityStatus":"在职"},`+
			`{"name":"李四","userNo":"2026002","dept":"机械学院","identityStatus":"在读"},`+
			`{"name":"王五","userNo":"","dept":"财务处","identityStatus":"在读"}`+
			`]`)
	}))
	defer srv.Close()
	oldClient := caHttpClient
	caHttpClient = &http.Client{Timeout: 5 * time.Second}
	t.Cleanup(func() { caHttpClient = oldClient })

	enabled := &model.CaFederation{School: "上海大学", Protocol: "SAML2.0", Endpoint: srv.URL, Status: "启用"}
	if err := db.Create(enabled).Error; err != nil {
		t.Fatalf("造数启用配置: %v", err)
	}
	if err := db.Create(&model.CaSyncUser{Name: "张三", UserNo: "2026001", School: "上海大学", Dept: "计算机学院", IdentityStatus: "在读"}).Error; err != nil {
		t.Fatalf("造数既有用户: %v", err)
	}

	task, err = s.RunCaSyncTask(enabled.ID)
	if err != nil {
		t.Fatalf("启用配置同步: %v", err)
	}
	if !task.OK || task.Pulled != 3 || task.Inserted != 1 || task.Updated != 1 {
		t.Fatalf("同步统计不符: ok=%v pulled=%d inserted=%d updated=%d", task.OK, task.Pulled, task.Inserted, task.Updated)
	}
	if task.Message != "拉取 3，新入库 1，状态更新 1" {
		t.Fatalf("汇总文案不符: %s", task.Message)
	}
	// 回读：既有用户状态被更新，新用户落库，任务记录共 2 条
	var zhang model.CaSyncUser
	if err := db.Where("school = ? AND user_no = ?", "上海大学", "2026001").First(&zhang).Error; err != nil {
		t.Fatalf("回读张三: %v", err)
	}
	if zhang.IdentityStatus != "在职" || zhang.Dept != "计算机学院" {
		t.Fatalf("既有用户应更新为在职: %+v", zhang)
	}
	var lisi model.CaSyncUser
	if err := db.Where("school = ? AND user_no = ?", "上海大学", "2026002").First(&lisi).Error; err != nil {
		t.Fatalf("新用户应落库: %v", err)
	}
	if err := db.Model(&model.CaSyncTask{}).Count(&taskCount).Error; err != nil || taskCount != 2 {
		t.Fatalf("任务记录应累计 2 条: err=%v n=%d", err, taskCount)
	}
}

// TestSaveCaFederationDB 对接配置保存（校验/新建/更新守卫/列表）
func TestSaveCaFederationDB(t *testing.T) {
	s, db := newCaTestService(t, &model.CaFederation{})

	// 协议白名单外 → 2900
	if _, err := s.SaveCaFederation(&model.CaFederation{School: "上海大学", Protocol: "LDAP", Endpoint: "http://x"}, ""); errx.CodeOf(err) != ErrCodeCaFedParam {
		t.Fatalf("协议非法应 2900，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	// 高校缺失 → 2900
	if _, err := s.SaveCaFederation(&model.CaFederation{Protocol: "SAML2.0", Endpoint: "http://x"}, ""); errx.CodeOf(err) != ErrCodeCaFedParam {
		t.Fatalf("高校缺失应 2900，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 新建：状态缺省启用并落库
	in := &model.CaFederation{School: "上海大学", Protocol: "SAML2.0", Endpoint: "http://id.shu.edu pull"}
	out, err := s.SaveCaFederation(in, "")
	if err != nil {
		t.Fatalf("新建配置: %v", err)
	}
	if out.ID == 0 || out.Status != "启用" {
		t.Fatalf("新建应落库且状态缺省启用: %+v", out)
	}

	// 更新不存在的 ID → 2901
	miss := &model.CaFederation{School: "复旦大学", Protocol: "OAuth2.0", Endpoint: "http://x"}
	miss.ID = 999
	if _, err := s.SaveCaFederation(miss, ""); errx.CodeOf(err) != ErrCodeCaFedNotFound {
		t.Fatalf("更新不存在配置应 2901，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 更新既有配置（密钥留空不改密文）
	upd := &model.CaFederation{School: "上海大学", Protocol: "OAuth2.0", Endpoint: "http://new.shu.edu"}
	upd.ID = out.ID
	if _, err := s.SaveCaFederation(upd, ""); err != nil {
		t.Fatalf("更新既有配置: %v", err)
	}
	var re model.CaFederation
	if err := db.First(&re, out.ID).Error; err != nil {
		t.Fatalf("回读配置: %v", err)
	}
	if re.Protocol != "OAuth2.0" || re.Endpoint != "http://new.shu.edu" || re.SecretEnc != "" {
		t.Fatalf("更新结果不符: %+v", re)
	}

	// 列表（id 升序，密钥不回显）
	list, err := s.GetCaFederations()
	if err != nil || len(list) != 1 {
		t.Fatalf("列表应 1 条: err=%v n=%d", err, len(list))
	}
}

// TestGetCaSyncUsersDB 同步用户过滤与分页口径（冻结口径归一）
func TestGetCaSyncUsersDB(t *testing.T) {
	s, db := newCaTestService(t, &model.CaSyncUser{})

	// 身份状态白名单外 → 2900
	if _, _, err := s.GetCaSyncUsers("", "毕业", 1, 20); errx.CodeOf(err) != ErrCodeCaFedParam {
		t.Fatalf("身份状态非法应 2900，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 造数：上海大学 在读 3 + 在职 1，复旦大学 1，同济大学 25
	for i := 1; i <= 3; i++ {
		if err := db.Create(&model.CaSyncUser{Name: fmt.Sprintf("读%d", i), UserNo: fmt.Sprintf("S%03d", i), School: "上海大学", IdentityStatus: "在读"}).Error; err != nil {
			t.Fatalf("造数: %v", err)
		}
	}
	if err := db.Create(&model.CaSyncUser{Name: "职1", UserNo: "S101", School: "上海大学", IdentityStatus: "在职"}).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}
	if err := db.Create(&model.CaSyncUser{Name: "复1", UserNo: "F001", School: "复旦大学", IdentityStatus: "在读"}).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}
	for i := 1; i <= 25; i++ {
		if err := db.Create(&model.CaSyncUser{Name: fmt.Sprintf("同%d", i), UserNo: fmt.Sprintf("T%03d", i), School: "同济大学", IdentityStatus: "在职"}).Error; err != nil {
			t.Fatalf("造数: %v", err)
		}
	}

	// page=0/pageSize=0 归一为第 1 页缺省 20：无过滤 total=30，但只回 20 条
	list, total, err := s.GetCaSyncUsers("", "", 0, 0)
	if err != nil || total != 30 || len(list) != 20 {
		t.Fatalf("无过滤分页不符: err=%v total=%d n=%d", err, total, len(list))
	}
	// 院校过滤
	if _, total, err = s.GetCaSyncUsers("上海大学", "", 1, 20); err != nil || total != 4 {
		t.Fatalf("院校过滤应 total=4: err=%v total=%d", err, total)
	}
	// 院校+状态过滤
	list, total, err = s.GetCaSyncUsers("上海大学", "在职", 1, 20)
	if err != nil || total != 1 || len(list) != 1 {
		t.Fatalf("状态过滤应 1 条: err=%v total=%d n=%d", err, total, len(list))
	}
	// pageSize>200 归一为 20（口径冻结：非 data.Page 的钳位 100）
	list, total, err = s.GetCaSyncUsers("同济大学", "", 1, 999)
	if err != nil || total != 25 || len(list) != 20 {
		t.Fatalf("pageSize>200 应归一 20: err=%v total=%d n=%d", err, total, len(list))
	}
	// 第 2 页 pageSize=10：id 倒序，offset 10 → 首条为第 11 新（T015）
	list, total, err = s.GetCaSyncUsers("同济大学", "", 2, 10)
	if err != nil || total != 25 || len(list) != 10 {
		t.Fatalf("第 2 页应 10 条: err=%v total=%d n=%d", err, total, len(list))
	}
	if list[0].UserNo != "T015" || list[9].UserNo != "T006" {
		t.Fatalf("倒序分页窗口不符: first=%s last=%s", list[0].UserNo, list[9].UserNo)
	}
}

// TestGetCaSyncTasksDB 任务记录过滤与分页
func TestGetCaSyncTasksDB(t *testing.T) {
	s, db := newCaTestService(t, &model.CaSyncTask{})

	for _, fid := range []uint{1, 1, 2} {
		if err := db.Create(&model.CaSyncTask{FederationId: fid, OK: true, Message: "拉取 0，新入库 0，状态更新 0"}).Error; err != nil {
			t.Fatalf("造数任务: %v", err)
		}
	}

	// 对接配置过滤
	if _, total, err := s.GetCaSyncTasks(1, 1, 20); err != nil || total != 2 {
		t.Fatalf("federationId=1 应 total=2: err=%v total=%d", err, total)
	}
	// 不过滤
	list, total, err := s.GetCaSyncTasks(0, 0, 0)
	if err != nil || total != 3 || len(list) != 3 {
		t.Fatalf("不过滤应 3 条: err=%v total=%d n=%d", err, total, len(list))
	}
	// 第 2 页 pageSize=2 → 剩 1 条（id 倒序）
	list, total, err = s.GetCaSyncTasks(0, 2, 2)
	if err != nil || total != 3 || len(list) != 1 {
		t.Fatalf("第 2 页应剩 1 条: err=%v total=%d n=%d", err, total, len(list))
	}
}
