// Package service eduadmin：数据脱敏 DB 路径单测（data.OpenMemory 内存库注入：
// 域白名单/批量预览逐条转换/坏负载按行回显错误/存储码 2841）
package service

import (
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// eduMaskRecord 造域内数据记录
func eduMaskRecord(t *testing.T, db *gorm.DB, domain, externalKey, payload string) model.EduRecord {
	t.Helper()
	rec := model.EduRecord{Domain: domain, ExternalKey: externalKey, PayloadJSON: payload, Source: "人事系统"}
	if err := db.Create(&rec).Error; err != nil {
		t.Fatalf("造记录 %s: %v", externalKey, err)
	}
	return rec
}

// TestEduMaskDB 批量脱敏预览（内存库）
func TestEduMaskDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduRecord{})

	// 域白名单外 → 2804
	if _, err := s.MaskEduRecordBatch("教务"); errx.CodeOf(err) != ErrCodeEduMask {
		t.Fatalf("域白名单外应 2804，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 三条记录：含身份证（机密+哈希）、含薪酬（敏感+金额取整）、坏 JSON（按行回显错误）
	eduMaskRecord(t, db, "人事", "HR-001", `{"name":"李四","idCard":"310101199001011234"}`)
	eduMaskRecord(t, db, "人事", "HR-002", `{"name":"王五","salary":8888.88,"note":"绩效优秀"}`)
	eduMaskRecord(t, db, "人事", "HR-003", `not-json`)
	// 其它域不入结果
	eduMaskRecord(t, db, "财务", "FI-001", `{"idCard":"310101199001011234"}`)

	out, err := s.MaskEduRecordBatch("人事")
	if err != nil || len(out) != 3 {
		t.Fatalf("人事域应预览 3 条: err=%v n=%d", err, len(out))
	}
	if out[0]["level"] != "机密" || len(out[0]["hashedFields"].([]string)) != 1 {
		t.Fatalf("身份证记录应机密+哈希: %+v", out[0])
	}
	if out[1]["level"] != "敏感" || len(out[1]["amountFields"].([]string)) != 1 {
		t.Fatalf("薪酬记录应敏感+金额: %+v", out[1])
	}
	if errMsg, _ := out[2]["error"].(string); !strings.Contains(errMsg, "payload 须为 JSON 对象") {
		t.Fatalf("坏负载应按行回显错误: %+v", out[2])
	}

	// 存储码 2841：记录表未迁移 → 查询失败
	s2, _ := newEduTestService(t)
	if _, err := s2.MaskEduRecordBatch("人事"); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("记录表缺失应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
