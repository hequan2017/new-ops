// Package service eduadmin：全场景数据接入 DB 路径单测（data.OpenMemory 内存库注入：
// 域/唯一键校验 2800、记录不存在 2802、导入格式 2801、唯一键去重与冲突拒绝、
// 分页口径、存储码 2841 透出）
package service

import (
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestEduRecordDB 全场景数据接入主流程（内存库）
func TestEduRecordDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduRecord{})

	// 保存校验 → 2800：域白名单外 / 唯一键空 / payload 非对象
	if _, err := s.SaveEduRecord(&model.EduRecord{Domain: "教务", ExternalKey: "K1", PayloadJSON: "{}"}); errx.CodeOf(err) != ErrCodeEduParam {
		t.Fatalf("域白名单外应 2800，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveEduRecord(&model.EduRecord{Domain: "人事", ExternalKey: " ", PayloadJSON: "{}"}); errx.CodeOf(err) != ErrCodeEduParam {
		t.Fatalf("唯一键空应 2800，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveEduRecord(&model.EduRecord{Domain: "人事", ExternalKey: "K1", PayloadJSON: "[1]"}); errx.CodeOf(err) != ErrCodeEduParam {
		t.Fatalf("payload 非对象应 2800，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 新建落库；唯一键冲突 → 2800
	in := &model.EduRecord{Domain: "人事", ExternalKey: "HR-001", Source: "人事系统", PayloadJSON: `{"name":"张三"}`}
	if _, err := s.SaveEduRecord(in); err != nil || in.ID == 0 {
		t.Fatalf("新建记录: err=%v id=%d", err, in.ID)
	}
	if _, err := s.SaveEduRecord(&model.EduRecord{Domain: "人事", ExternalKey: "HR-001", PayloadJSON: "{}"}); errx.CodeOf(err) != ErrCodeEduParam {
		t.Fatalf("唯一键冲突应 2800，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 更新：不存在 → 2802（既有口径：任意查找错误都当记录不存在）；存在 → 库内列更新
	miss := &model.EduRecord{Domain: "人事", ExternalKey: "X", PayloadJSON: "{}"}
	miss.ID = 9999
	if _, err := s.SaveEduRecord(miss); errx.CodeOf(err) != ErrCodeEduNotFound {
		t.Fatalf("更新不存在记录应 2802，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	upd := &model.EduRecord{Domain: "财务", ExternalKey: "FIN-9", Source: "财务系统", PayloadJSON: `{"amt":1}`}
	upd.ID = in.ID
	if _, err := s.SaveEduRecord(upd); err != nil {
		t.Fatalf("更新记录: %v", err)
	}
	var row model.EduRecord
	if err := db.First(&row, in.ID).Error; err != nil || row.ExternalKey != "FIN-9" || row.Domain != "财务" {
		t.Fatalf("更新应落库: err=%v row=%+v", err, row)
	}

	// 删除：不存在 → 2802；存在 → 软删除
	if err := s.DeleteEduRecord(9999); errx.CodeOf(err) != ErrCodeEduNotFound {
		t.Fatalf("删除不存在记录应 2802，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	other := &model.EduRecord{Domain: "后勤", ExternalKey: "LOG-1", Source: "宿舍系统", PayloadJSON: "{}"}
	if _, err := s.SaveEduRecord(other); err != nil {
		t.Fatalf("造第二条记录: %v", err)
	}
	if err := s.DeleteEduRecord(other.ID); err != nil {
		t.Fatalf("删除记录: %v", err)
	}

	// 列表：域白名单外 → 2800；域精确过滤 + 来源关键字 LIKE + 分页归一
	if _, _, err := s.GetEduRecords("教务", "", 1, 20); errx.CodeOf(err) != ErrCodeEduParam {
		t.Fatalf("列表域白名单外应 2800，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	list, total, err := s.GetEduRecords("财务", "", 0, 999)
	if err != nil || total != 1 || len(list) != 1 || list[0].ID != in.ID {
		t.Fatalf("财务域应 1 条: err=%v total=%d", err, total)
	}
	if list, total, err = s.GetEduRecords("", "人事", 1, 20); err != nil || total != 0 {
		t.Fatalf("来源关键字不过滤软删行应 0 条: err=%v total=%d", err, total)
	}
	if _, err := s.SaveEduRecord(&model.EduRecord{Domain: "资产", ExternalKey: "ZC-1", Source: "资产系统-老校区", PayloadJSON: "{}"}); err != nil {
		t.Fatalf("造资产记录: %v", err)
	}
	if list, total, err = s.GetEduRecords("", "资产", 1, 20); err != nil || total != 1 || list[0].Domain != "资产" {
		t.Fatalf("来源 LIKE 过滤应命中 1 条: err=%v total=%d", err, total)
	}

	// 导入：格式非法 → 2801；JSON 逐行校验 + 库内去重；CSV 表头跳过
	if _, err := s.ImportEduRecords("xml", "[]"); errx.CodeOf(err) != ErrCodeEduImport {
		t.Fatalf("格式非法应 2801，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.ImportEduRecords("json", "{bad"); errx.CodeOf(err) != ErrCodeEduImport {
		t.Fatalf("JSON 解析失败应 2801，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	jsonContent := `[
		{"domain":"财务","externalKey":"FIN-9","payload":{"x":1}},
		{"domain":"资产","externalKey":"ZC-2","payload":{"y":2}},
		{"domain":"教务","externalKey":"JX-1","payload":{}},
		{"domain":"资产","externalKey":"ZC-2","payload":{}}
	]`
	out, err := s.ImportEduRecords("json", jsonContent)
	if err != nil {
		t.Fatalf("JSON 导入: %v", err)
	}
	// 首行与库内唯一键重复（deduped）、第三行域白名单外（failedRows）、第四行文件内重复；
	// 仅第二行插入
	if out["inserted"] != 1 || out["deduped"] != 1 {
		t.Fatalf("导入计数应为 inserted=1 deduped=1: %+v", out)
	}
	failed := out["failedRows"].([]EduRowError)
	if len(failed) != 2 {
		t.Fatalf("应报 2 行错误: %+v", failed)
	}
	csvContent := "domain,externalKey,source,payloadJSON\n资产,ZC-3,资产系统,\"{\"\"k\"\":1}\"\n"
	if out, err = s.ImportEduRecords("csv", csvContent); err != nil || out["inserted"] != 1 {
		t.Fatalf("CSV 导入: err=%v out=%+v", err, out)
	}

	// 存储码 2841 自然触发：不迁移 edu_record 表
	s2, _ := newEduTestService(t)
	if _, _, err := s2.GetEduRecords("", "", 1, 20); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("查表失败应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s2.SaveEduRecord(&model.EduRecord{Domain: "人事", ExternalKey: "K", PayloadJSON: "{}"}); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("唯一键计数查表失败应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
