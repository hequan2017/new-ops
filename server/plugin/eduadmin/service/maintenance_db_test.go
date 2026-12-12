// Package service eduadmin：设施维护 DB 路径单测（data.OpenMemory 内存库注入：
// 工单号递增/维护计划等级联动/关键字路由/派单闭环状态机/列表过滤分页/存储码 2841）
package service

import (
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// eduMaintenanceRepair 重读维修工单
func eduMaintenanceRepair(t *testing.T, db *gorm.DB, id uint) model.EduRepairOrder {
	t.Helper()
	var order model.EduRepairOrder
	if err := db.First(&order, id).Error; err != nil {
		t.Fatalf("重读维修工单: %v", err)
	}
	return order
}

// TestEduMaintenanceDB 设施维护主流程（内存库）
func TestEduMaintenanceDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduRepairOrder{}, &model.EduMaintPlan{})

	// 描述空白 → 2821
	if _, err := s.CreateEduRepairOrder(0, "  "); errx.CodeOf(err) != ErrCodeEduRepairParam {
		t.Fatalf("描述空白应 2821，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 无设备关联：常规等级 → 综合维修班组、待派、工单号当日序号 001
	first, err := s.CreateEduRepairOrder(0, "走廊灯更换")
	if err != nil || first.Status != "待派" || first.Team != "综合维修班组" || first.Level != "常规" {
		t.Fatalf("常规工单应待派+综合班组: err=%v order=%+v", err, first)
	}
	if !strings.HasPrefix(first.OrderNo, "EDU-") || !strings.HasSuffix(first.OrderNo, "-001") {
		t.Fatalf("工单号应 EDU-yyyyMMdd-001: %s", first.OrderNo)
	}

	// 有维护计划：严重等级 → 机电班组、跳过待派直接处理中
	if err := db.Create(&model.EduMaintPlan{AssetId: 42, Level: "严重"}).Error; err != nil {
		t.Fatalf("造维护计划: %v", err)
	}
	second, err := s.CreateEduRepairOrder(42, "空调压缩机烧毁")
	if err != nil || second.Level != "严重" || second.Team != "机电班组" || second.Status != "处理中" {
		t.Fatalf("严重计划应联动处理中+机电班组: err=%v order=%+v", err, second)
	}
	if !strings.HasSuffix(second.OrderNo, "-002") {
		t.Fatalf("当日序号应递增到 002: %s", second.OrderNo)
	}

	// 关键字路由优先于等级：轻微计划 + 描述「漏水」→ 水电班组
	if err := db.Create(&model.EduMaintPlan{AssetId: 43, Level: "轻微"}).Error; err != nil {
		t.Fatalf("造维护计划2: %v", err)
	}
	third, err := s.CreateEduRepairOrder(43, "教学楼漏水")
	if err != nil || third.Team != "水电班组" || third.Level != "轻微" {
		t.Fatalf("关键字路由应优先: err=%v order=%+v", err, third)
	}

	// 派单：班组空白 → 2821；不存在 → 2822；非待派 → 2821
	if _, err := s.AssignEduRepairOrder(first.ID, " "); errx.CodeOf(err) != ErrCodeEduRepairParam {
		t.Fatalf("班组空白应 2821，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.AssignEduRepairOrder(9999, "水电班组"); errx.CodeOf(err) != ErrCodeEduRepairNotFound {
		t.Fatalf("派单不存在应 2822，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.AssignEduRepairOrder(second.ID, "机电班组"); errx.CodeOf(err) != ErrCodeEduRepairParam {
		t.Fatalf("非待派派单应 2821，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	// 正常派单：库内 处理中+班组
	if _, err := s.AssignEduRepairOrder(first.ID, "综合维修班组"); err != nil {
		t.Fatalf("AssignEduRepairOrder: %v", err)
	}
	if row := eduMaintenanceRepair(t, db, first.ID); row.Status != "处理中" || row.Team != "综合维修班组" {
		t.Fatalf("派单应落库: %+v", row)
	}

	// 闭环：不存在 → 2822；非处理中（待派）→ 2821；正常 → 已闭环
	if _, err := s.CloseEduRepairOrder(9999); errx.CodeOf(err) != ErrCodeEduRepairNotFound {
		t.Fatalf("闭环不存在应 2822，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	pending, err := s.CreateEduRepairOrder(0, "门禁失灵")
	if err != nil || pending.Status != "待派" {
		t.Fatalf("再造待派工单: err=%v order=%+v", err, pending)
	}
	if _, err := s.CloseEduRepairOrder(pending.ID); errx.CodeOf(err) != ErrCodeEduRepairParam {
		t.Fatalf("待派工单闭环应 2821，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.CloseEduRepairOrder(first.ID); err != nil {
		t.Fatalf("CloseEduRepairOrder: %v", err)
	}
	if row := eduMaintenanceRepair(t, db, first.ID); row.Status != "已闭环" {
		t.Fatalf("闭环后库内应 已闭环，实际 %s", row.Status)
	}

	// 列表：状态白名单外 → 2821；全量 3 条；状态过滤 待派 1 条；分页钳位
	if _, _, err := s.GetEduRepairOrders("已取消", 1, 20); errx.CodeOf(err) != ErrCodeEduRepairParam {
		t.Fatalf("状态白名单外应 2821，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	list, total, err := s.GetEduRepairOrders("", 0, 999)
	if err != nil || total != 4 || len(list) != 4 || list[0].ID <= list[1].ID {
		t.Fatalf("全量应 4 条且倒序: err=%v total=%d list=%+v", err, total, list)
	}
	if _, total, err = s.GetEduRepairOrders("处理中", 1, 20); err != nil || total != 2 {
		t.Fatalf("处理中应 2 条: err=%v total=%d", err, total)
	}

	// 存储码 2841：工单表未迁移 → 当日序号计数失败
	s2, _ := newEduTestService(t, &model.EduMaintPlan{})
	if _, err := s2.CreateEduRepairOrder(0, "门锁损坏"); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("工单表缺失应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
