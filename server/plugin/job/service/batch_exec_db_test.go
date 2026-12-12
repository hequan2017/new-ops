// Package service job：批量执行 DB 路径单测（不触发 SSH 执行与 runBatch goroutine：
// CreateBatchExec 前置校验全段、批次记录与结果的 repo 落库、列表分页与状态/用户过滤、
// 详情与结果过滤、缺表/缺行自然触发存储码 1215）
package service

import (
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/model/common/request"
	assetModel "github.com/hequan2017/new-ops/server/plugin/asset/model"
	"github.com/hequan2017/new-ops/server/plugin/job/model"
	jobRequest "github.com/hequan2017/new-ops/server/plugin/job/model/request"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestJobBatchCreateValidationDB 发起执行的前置校验（全部在建批次与派生 goroutine 之前返回）
func TestJobBatchCreateValidationDB(t *testing.T) {
	base, db := newJobTestBase(t, &model.JobScript{}, &model.JobVariableGroup{}, &model.JobExecRecord{}, &assetModel.AssetHost{})
	s := &jobService{base}
	missing := uint(404)

	// 空命令且无脚本 1211
	if _, err := s.CreateBatchExec(jobRequest.BatchExecReq{HostIDs: []uint{1}}, 1, true, "op"); errx.CodeOf(err) != ErrCodeParamInvalid {
		t.Fatalf("空命令应 1211，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	// 空主机列表 1211
	if _, err := s.CreateBatchExec(jobRequest.BatchExecReq{Command: "ls"}, 1, true, "op"); errx.CodeOf(err) != ErrCodeParamInvalid {
		t.Fatalf("空主机应 1211，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	// 脚本不存在 1211
	if _, err := s.CreateBatchExec(jobRequest.BatchExecReq{HostIDs: []uint{1}, ScriptID: &missing}, 1, true, "op"); errx.CodeOf(err) != ErrCodeParamInvalid {
		t.Fatalf("脚本不存在应 1211，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	// 变量组不存在 1211
	if _, err := s.CreateBatchExec(jobRequest.BatchExecReq{HostIDs: []uint{1}, Command: "ls", VariableGroupID: &missing}, 1, true, "op"); errx.CodeOf(err) != ErrCodeParamInvalid {
		t.Fatalf("变量组不存在应 1211，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	// 变量组 JSON 非法 → 渲染失败 1207
	vg := &model.JobVariableGroup{Name: "bad", Variables: "{not-json"}
	if err := db.Create(vg).Error; err != nil {
		t.Fatalf("造变量组: %v", err)
	}
	badID := vg.ID
	if _, err := s.CreateBatchExec(jobRequest.BatchExecReq{HostIDs: []uint{1}, Command: "ls", VariableGroupID: &badID}, 1, true, "op"); errx.CodeOf(err) != ErrCodeVariablesInvalid {
		t.Fatalf("变量 JSON 非法应 1207，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	// 执行后端非法 1211
	if _, err := s.CreateBatchExec(jobRequest.BatchExecReq{HostIDs: []uint{1}, Command: "ls", ExecBackend: "telnet"}, 1, true, "op"); errx.CodeOf(err) != ErrCodeParamInvalid {
		t.Fatalf("非法后端应 1211，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	// 主机快照不存在 1211（asset_host 表存在但为空）
	if _, err := s.CreateBatchExec(jobRequest.BatchExecReq{HostIDs: []uint{9}, Command: "ls"}, 1, true, "op"); errx.CodeOf(err) != ErrCodeParamInvalid {
		t.Fatalf("主机不存在应 1211，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	// 以上失败路径均不应建批次
	var n int64
	db.Model(&model.JobExecRecord{}).Count(&n)
	if n != 0 {
		t.Fatalf("校验失败不应建批次: %d", n)
	}
}

// TestJobBatchSnapshotStoreErrDB asset_host 表缺失 → 主机快照查询走存储码 1215
func TestJobBatchSnapshotStoreErrDB(t *testing.T) {
	base, _ := newJobTestBase(t, &model.JobExecRecord{})
	s := &jobService{base}
	if _, err := s.CreateBatchExec(jobRequest.BatchExecReq{HostIDs: []uint{1}, Command: "ls"}, 1, true, "op"); errx.CodeOf(err) != ErrCodeJobStore {
		t.Fatalf("主机表缺失应 1215，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}

// TestJobBatchRecordStoreDB 批次记录与结果行的创建落库（经服务内 repo 方法直测；
// 服务层成功路径必派生 runBatch goroutine，按「goroutine 路径不测」约束不覆盖）
func TestJobBatchRecordStoreDB(t *testing.T) {
	base, db := newJobTestBase(t, &model.JobExecRecord{}, &model.JobExecResult{})
	s := &jobService{base}

	// 创建落库 + 回读
	now := time.Now()
	rec := &model.JobExecRecord{Command: "ls -l", Total: 2, Status: model.ExecStatusRunning, Operator: "op", UserID: 7, StartedAt: now}
	if err := s.repo.CreateJobExecRecord(db, rec); err != nil || rec.ID == 0 {
		t.Fatalf("创建批次: err=%v id=%d", err, rec.ID)
	}
	got, err := s.repo.FindJobExecRecord(db, rec.ID)
	if err != nil || got.Command != "ls -l" || got.Status != model.ExecStatusRunning {
		t.Fatalf("回读批次: err=%v got=%+v", err, got)
	}
	// 不存在 → gorm.ErrRecordNotFound
	if _, err := s.repo.FindJobExecRecord(db, 999); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("不存在应 ErrRecordNotFound: %v", err)
	}
	// 指定列更新（与批次状态推进同款语句）
	fin := now
	if err := s.repo.UpdateJobExecRecordColumns(db, rec.ID, map[string]any{
		"status": model.ExecStatusFinished, "success": 1, "failed": 1, "finished_at": &fin,
	}); err != nil {
		t.Fatalf("更新批次: %v", err)
	}
	got, _ = s.repo.FindJobExecRecord(db, rec.ID)
	if got.Status != model.ExecStatusFinished || got.Success != 1 || got.Failed != 1 || got.FinishedAt == nil {
		t.Fatalf("更新应落库: %+v", got)
	}
	// 更新不存在的批次：0 行不报错
	if err := s.repo.UpdateJobExecRecordColumns(db, 4321, map[string]any{"status": model.ExecStatusFinished}); err != nil {
		t.Fatalf("更新不存在批次应 0 行不报错: %v", err)
	}
	// 结果行落库
	for _, r := range []*model.JobExecResult{
		{RecordID: rec.ID, HostID: 1, Status: model.ResultSuccess, Output: "ok"},
		{RecordID: rec.ID, HostID: 2, Status: model.ResultFailed, Error: "boom"},
	} {
		if err := s.repo.CreateJobExecResult(db, r); err != nil {
			t.Fatalf("落结果: %v", err)
		}
	}
	var results []*model.JobExecResult
	if err := db.Where("record_id = ?", rec.ID).Order("id ASC").Find(&results).Error; err != nil || len(results) != 2 {
		t.Fatalf("结果应落库: err=%v n=%d", err, len(results))
	}
}

// TestJobBatchRecordPageDB 批次列表：分页/状态过滤/普通用户仅见本人
func TestJobBatchRecordPageDB(t *testing.T) {
	base, db := newJobTestBase(t, &model.JobExecRecord{})
	s := &jobService{base}

	recs := []model.JobExecRecord{
		{Command: "a", Status: model.ExecStatusFinished, UserID: 1},
		{Command: "b", Status: model.ExecStatusRunning, UserID: 1},
		{Command: "c", Status: model.ExecStatusFinished, UserID: 2},
	}
	for i := range recs {
		if err := db.Create(&recs[i]).Error; err != nil {
			t.Fatalf("造批次 %d: %v", i, err)
		}
	}

	// 888 全量：3 条 id 倒序
	list, total, err := s.GetRecordList(request.PageInfo{Page: 1, PageSize: 10}, 1, true, "")
	if err != nil || total != 3 || len(list) != 3 || list[0].ID != recs[2].ID {
		t.Fatalf("全量列表: err=%v total=%d n=%d", err, total, len(list))
	}
	// 状态过滤
	list, total, err = s.GetRecordList(request.PageInfo{Page: 1, PageSize: 10}, 1, true, model.ExecStatusFinished)
	if err != nil || total != 2 || len(list) != 2 {
		t.Fatalf("状态过滤: err=%v total=%d n=%d", err, total, len(list))
	}
	// 普通用户仅见本人批次
	list, total, err = s.GetRecordList(request.PageInfo{Page: 1, PageSize: 10}, 1, false, "")
	if err != nil || total != 2 || len(list) != 2 {
		t.Fatalf("本人批次: err=%v total=%d n=%d", err, total, len(list))
	}
	for _, r := range list {
		if r.UserID != 1 {
			t.Fatalf("不应含他人批次: %+v", r)
		}
	}
	// 分页：第 2 页每页 1 条 → 全量中倒数第二新
	list, total, err = s.GetRecordList(request.PageInfo{Page: 2, PageSize: 1}, 1, true, "")
	if err != nil || total != 3 || len(list) != 1 || list[0].ID != recs[1].ID {
		t.Fatalf("分页: err=%v total=%d got=%+v", err, total, list)
	}
}

// TestJobBatchRecordDetailDB 批次详情与结果过滤（不触发执行）；权限与非法状态走业务码 1212
func TestJobBatchRecordDetailDB(t *testing.T) {
	base, db := newJobTestBase(t, &model.JobExecRecord{}, &model.JobExecResult{})
	s := &jobService{base}

	rec := model.JobExecRecord{Command: "ls", Status: model.ExecStatusFinished, UserID: 7, Total: 3}
	if err := db.Create(&rec).Error; err != nil {
		t.Fatalf("造批次: %v", err)
	}
	for _, r := range []*model.JobExecResult{
		{RecordID: rec.ID, HostID: 1, Status: model.ResultSuccess},
		{RecordID: rec.ID, HostID: 2, Status: model.ResultFailed},
		{RecordID: rec.ID, HostID: 3, Status: model.ResultSuccess},
	} {
		if err := db.Create(r).Error; err != nil {
			t.Fatalf("造结果: %v", err)
		}
	}

	// 详情全量（结果 id 升序）
	record, results, err := s.GetRecordDetail(rec.ID, 7, false, "")
	if err != nil || record.ID != rec.ID || len(results) != 3 || results[0].HostID != 1 || results[2].HostID != 3 {
		t.Fatalf("详情: err=%v record=%+v n=%d", err, record, len(results))
	}
	// 888 可看他人批次
	if _, _, err := s.GetRecordDetail(rec.ID, 8, true, ""); err != nil {
		t.Fatalf("888 看他人: %v", err)
	}
	// 非本人且非 888 → 1212
	if _, _, err := s.GetRecordDetail(rec.ID, 8, false, ""); errx.CodeOf(err) != ErrCodeHostNotAuthorized {
		t.Fatalf("非本人应 1212，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	// 结果状态过滤
	if _, results, err := s.GetRecordDetail(rec.ID, 7, false, model.ResultSuccess); err != nil || len(results) != 2 {
		t.Fatalf("过滤成功应 2 条: err=%v n=%d", err, len(results))
	}
	if _, results, err := s.GetRecordDetail(rec.ID, 7, false, model.ResultCanceled); err != nil || len(results) != 0 {
		t.Fatalf("过滤取消应 0 条: err=%v n=%d", err, len(results))
	}
	// 非法状态值 → 1212
	if _, _, err := s.GetRecordDetail(rec.ID, 7, false, "ok"); errx.CodeOf(err) != ErrCodeHostNotAuthorized {
		t.Fatalf("非法状态应 1212，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	// 批次不存在 → 存储码 1215
	if _, _, err := s.GetRecordDetail(999, 7, true, ""); errx.CodeOf(err) != ErrCodeJobStore {
		t.Fatalf("批次不存在应 1215，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	// 取消不存在的批次 → 1214（cancelRegistry 无记录，不触库）
	if err := s.CancelBatchExec(999); errx.CodeOf(err) != ErrCodeBatchNotRunning {
		t.Fatalf("取消不存在批次应 1214，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}

// TestJobBatchPageStoreErrDB job_exec_records 表缺失 → 列表查询走存储码 1215
func TestJobBatchPageStoreErrDB(t *testing.T) {
	base, _ := newJobTestBase(t)
	s := &jobService{base}
	if _, _, err := s.GetRecordList(request.PageInfo{Page: 1, PageSize: 10}, 1, true, ""); errx.CodeOf(err) != ErrCodeJobStore {
		t.Fatalf("缺表应 1215，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
