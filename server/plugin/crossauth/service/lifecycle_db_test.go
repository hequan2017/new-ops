// Package service crossauth：权限生命周期 DB 路径单测（newCaTestService 内存库：登记入参
// 三重校验/幂等覆盖/回收后重登新行/扫描三档与幂等/列表过滤）
package service

import (
	"testing"
	"time"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestCaLifecycleSaveDB 有效期登记（内存库）
func TestCaLifecycleSaveDB(t *testing.T) {
	s, db := newCaTestService(t, &model.CaGrantExpiry{}, &model.CaExpiryReminder{})

	// 入参三重校验 2913：空用户 / 坏日期 / 新登记直接置回收
	if _, err := s.SaveCaGrantExpiry(&model.CaGrantExpiry{UserName: " "}); errx.CodeOf(err) != ErrCodeCaLifecycleParam {
		t.Fatalf("空用户应 2913，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveCaGrantExpiry(&model.CaGrantExpiry{UserName: "张三", ExpiredAt: "2026/01/01"}); errx.CodeOf(err) != ErrCodeCaLifecycleParam {
		t.Fatalf("坏日期应 2913，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveCaGrantExpiry(&model.CaGrantExpiry{UserName: "张三", ExpiredAt: "2026-01-01", Revoked: true}); errx.CodeOf(err) != ErrCodeCaLifecycleParam {
		t.Fatalf("新登记置回收应 2913，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 新建 + 同 user+role 幂等覆盖（不新增行，school/expired_at 落新值）
	g1, err := s.SaveCaGrantExpiry(&model.CaGrantExpiry{UserName: "张三", RoleName: "跨校教师", School: "上海大学", ExpiredAt: "2099-01-01"})
	if err != nil || g1.ID == 0 || g1.Revoked {
		t.Fatalf("新建有效期: err=%v g=%+v", err, g1)
	}
	g2, err := s.SaveCaGrantExpiry(&model.CaGrantExpiry{UserName: "张三", RoleName: "跨校教师", School: "同济大学", ExpiredAt: "2098-06-01"})
	if err != nil || g2.ID != g1.ID {
		t.Fatalf("同键登记应幂等覆盖: err=%v g=%+v", err, g2)
	}
	var cnt int64
	if err := db.Model(&model.CaGrantExpiry{}).Where("user_name = ? AND role_name = ?", "张三", "跨校教师").Count(&cnt).Error; err != nil || cnt != 1 {
		t.Fatalf("同键应仍 1 行: err=%v cnt=%d", err, cnt)
	}
	var grow model.CaGrantExpiry
	if err := db.Where("user_name = ? AND role_name = ?", "张三", "跨校教师").First(&grow).Error; err != nil || grow.School != "同济大学" || grow.ExpiredAt != "2098-06-01" {
		t.Fatalf("覆盖未落库: err=%v row=%+v", err, grow)
	}

	// 已回收后同键再登记 → 新行（查找仅圈定 revoked=false）
	if err := db.Model(&model.CaGrantExpiry{}).Where("user_name = ?", "张三").Update("revoked", true).Error; err != nil {
		t.Fatalf("造回收: %v", err)
	}
	if _, err = s.SaveCaGrantExpiry(&model.CaGrantExpiry{UserName: "张三", RoleName: "跨校教师", School: "上海大学", ExpiredAt: "2099-01-01"}); err != nil {
		t.Fatalf("回收后重登: %v", err)
	}
	if err = db.Model(&model.CaGrantExpiry{}).Where("user_name = ? AND role_name = ?", "张三", "跨校教师").Count(&cnt).Error; err != nil || cnt != 2 {
		t.Fatalf("回收后重登应新起 1 行（共 2）: err=%v cnt=%d", err, cnt)
	}
}

// TestCaLifecycleScanDB 到期扫描三档与幂等（内存库）
func TestCaLifecycleScanDB(t *testing.T) {
	s, db := newCaTestService(t, &model.CaGrantExpiry{}, &model.CaExpiryReminder{})
	d := func(days int) string { return time.Now().AddDate(0, 0, days).Format("2006-01-02") }

	// 造五路数据：超期回收 / 窗口提醒 / 未到期 / 坏日期跳过 / 已回收不参与
	seeds := []model.CaGrantExpiry{
		{UserName: "u-recycle", RoleName: "r1", ExpiredAt: d(-30)},
		{UserName: "u-remind", RoleName: "r2", ExpiredAt: d(-2)},
		{UserName: "u-future", RoleName: "r3", ExpiredAt: d(10)},
		{UserName: "u-bad", RoleName: "r4", ExpiredAt: "not-a-date"},
		{UserName: "u-revoked", RoleName: "r5", ExpiredAt: d(-30), Revoked: true},
	}
	for i := range seeds {
		if err := db.Create(&seeds[i]).Error; err != nil {
			t.Fatalf("造数据 %d: %v", i, err)
		}
	}

	// 首次扫描：回收 1 / 提醒 1（剩余天数钳 0）
	reminders, revoked, err := s.ScanCaGrantExpiry()
	if err != nil {
		t.Fatalf("ScanCaGrantExpiry: %v", err)
	}
	if len(revoked) != 1 || revoked[0].UserName != "u-recycle" || !revoked[0].Revoked {
		t.Fatalf("超期应回收 1 条: %+v", revoked)
	}
	if len(reminders) != 1 || reminders[0].UserName != "u-remind" || reminders[0].DaysLeft != 0 {
		t.Fatalf("窗口内应提醒 1 条且天数钳 0: %+v", reminders)
	}
	var rrow model.CaGrantExpiry
	if err := db.Where("user_name = ?", "u-recycle").First(&rrow).Error; err != nil || !rrow.Revoked || rrow.RevokedAt == "" {
		t.Fatalf("回收置位应落库: err=%v row=%+v", err, rrow)
	}

	// 幂等：二次扫描无新增回收与提醒
	reminders2, revoked2, err := s.ScanCaGrantExpiry()
	if err != nil || len(reminders2) != 0 || len(revoked2) != 0 {
		t.Fatalf("二次扫描应无新增: err=%v reminders=%d revoked=%d", err, len(reminders2), len(revoked2))
	}
	var reCnt int64
	if err := db.Model(&model.CaExpiryReminder{}).Where("user_name = ?", "u-remind").Count(&reCnt).Error; err != nil || reCnt != 1 {
		t.Fatalf("提醒应恰好 1 条: err=%v cnt=%d", err, reCnt)
	}

	// 列表：用户过滤 / 全量 id 倒序 / 提醒列表
	list, err := s.GetCaGrantExpiries("u-future")
	if err != nil || len(list) != 1 || list[0].UserName != "u-future" {
		t.Fatalf("用户过滤应 1 条: err=%v list=%+v", err, list)
	}
	if list, err = s.GetCaGrantExpiries(""); err != nil || len(list) != 5 || list[0].ID < list[4].ID {
		t.Fatalf("全量应 5 条且 id 倒序: err=%v len=%d", err, len(list))
	}
	rems, err := s.GetCaExpiryReminders()
	if err != nil || len(rems) != 1 || rems[0].UserName != "u-remind" {
		t.Fatalf("提醒列表应 1 条: err=%v rems=%+v", err, rems)
	}
}
