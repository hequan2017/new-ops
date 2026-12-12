// Package service Agent 任务 DB 路径单测（data.OpenMemory 内存库注入）：
// 留痕落库（含超长输出截断）、分页/资产过滤/参数归一、存储类错误统一 2006 码。
// 任务下发→回传全链路需 WS 连接，不在此覆盖；状态判定纯逻辑由既有 task_test.go 覆盖。
package service

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/hequan2017/new-ops/server/plugin/agent/model"
)

// TestAgentTaskPersistDB 留痕落库：字段全量写入、超长输出按 UTF-8 边界截断到 60KB 内
func TestAgentTaskPersistDB(t *testing.T) {
	base, db := newAgentTestBase(t, &model.AgentTask{})
	s := &AgentService{base}

	s.persistTask("alice", 3, "exec", "uptime", TaskStatusSuccess,
		&TaskResult{TaskNo: "t-1", ExitCode: 0, Output: "ok", ElapsedMs: 12})
	var row model.AgentTask
	if err := db.Where("task_no = ?", "t-1").First(&row).Error; err != nil {
		t.Fatalf("留痕应落库: %v", err)
	}
	if row.AssetID != 3 || row.Type != "exec" || row.Command != "uptime" || row.Status != TaskStatusSuccess ||
		row.ExitCode != 0 || row.Output != "ok" || row.ErrMsg != "" || row.ElapsedMs != 12 ||
		row.Operator != "alice" || row.FinishedAt == nil {
		t.Fatalf("留痕字段不符: %+v", row)
	}

	long := strings.Repeat("好", 40000) // 120KB，超 60KB 上限
	s.persistTask("alice", 3, "exec", "big-output", TaskStatusFailed,
		&TaskResult{TaskNo: "t-2", ExitCode: 1, Output: long, ErrMsg: "boom"})
	var row2 model.AgentTask
	if err := db.Where("task_no = ?", "t-2").First(&row2).Error; err != nil {
		t.Fatalf("超长留痕应落库: %v", err)
	}
	if len(row2.Output) > maxTaskOutputBytes || !utf8.ValidString(row2.Output) {
		t.Fatalf("输出应截断到 %d 内且保持 UTF-8 合法: %d", maxTaskOutputBytes, len(row2.Output))
	}
	if row2.ExitCode != 1 || row2.ErrMsg != "boom" || row2.Status != TaskStatusFailed {
		t.Fatalf("失败留痕字段不符: %+v", row2)
	}
}

// TestAgentTaskListDB 留痕分页：id 倒序、assetId 过滤、分页取数、非法参数归一
func TestAgentTaskListDB(t *testing.T) {
	base, db := newAgentTestBase(t, &model.AgentTask{})
	s := &AgentService{base}

	// 资产 3 两条、资产 4 一条
	for i, asset := range []uint{3, 3, 4} {
		row := model.AgentTask{TaskNo: fmt.Sprintf("t-list-%d", i), AssetID: asset, Type: "exec", Status: TaskStatusSuccess}
		if err := db.Create(&row).Error; err != nil {
			t.Fatalf("造数: %v", err)
		}
	}

	list, total, err := s.ListAgentTasks(1, 10, 0)
	if err != nil || total != 3 || len(list) != 3 {
		t.Fatalf("全量: err=%v total=%d n=%d", err, total, len(list))
	}
	if list[0].TaskNo != "t-list-2" {
		t.Fatalf("应 id 倒序: %+v", list)
	}

	list, total, err = s.ListAgentTasks(1, 10, 3)
	if err != nil || total != 2 || len(list) != 2 {
		t.Fatalf("assetId 过滤: err=%v total=%d n=%d", err, total, len(list))
	}

	list, total, err = s.ListAgentTasks(2, 2, 0)
	if err != nil || total != 3 || len(list) != 1 {
		t.Fatalf("第 2 页每页 2 条应剩 1 条: err=%v total=%d n=%d", err, total, len(list))
	}

	list, total, err = s.ListAgentTasks(0, 500, 0)
	if err != nil || total != 3 || len(list) != 3 {
		t.Fatalf("page<=0/pageSize 越界应归一: err=%v total=%d n=%d", err, total, len(list))
	}
}

// TestAgentTaskStoreErrorDB 存储类错误统一 2006 码：表移除后列表查询携带分段码
func TestAgentTaskStoreErrorDB(t *testing.T) {
	base, db := newAgentTestBase(t, &model.AgentTask{})
	s := &AgentService{base}
	if err := db.Migrator().DropTable(&model.AgentTask{}); err != nil {
		t.Fatalf("删表: %v", err)
	}

	_, _, err := s.ListAgentTasks(1, 10, 0)
	wantAgentCode(t, "任务列表应 2006", err, ErrCodeAgentStore)
}
