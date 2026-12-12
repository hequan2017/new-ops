// Package service exam：答题/判分发布/考生与调度/防作弊与实操 DB 路径单测（data.OpenMemory
// 内存库注入）。行锁经 data.WithRowLock 在 sqlite 豁免，保存/交卷/领券/分片分配四条行锁状态机
// 可在内存库真测。
package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/global"
	"github.com/hequan2017/new-ops/server/plugin/exam/model"
	oplibModel "github.com/hequan2017/new-ops/server/plugin/oplib/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/data"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// newExamService 内存库（全部 12 张表）+ 注入构造的 exam 服务
func newExamService(t *testing.T) (*ExamService, *gorm.DB) {
	t.Helper()
	db, err := data.OpenMemory(
		&model.ExamQuestion{}, &model.ExamPaper{}, &model.ExamExam{}, &model.ExamCandidate{},
		&model.ExamAnswerSheet{}, &model.ExamGrade{}, &model.ExamScore{}, &model.ExamLevelRule{},
		&model.ExamNode{}, &model.ExamShard{}, &model.ExamBehavior{}, &model.ExamPracticeLog{},
	)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	// 旁路日志（写回失败等）走底座 logger：注入空 logger 避免单测空指针
	oldLog := global.GVA_LOG
	global.GVA_LOG = zap.NewNop()
	t.Cleanup(func() { global.GVA_LOG = oldLog })
	return NewExamService(db), db
}

// examFixture 一套考试：单选 2 分 + 判断 1 分 + 简答 5 分，满分 8
type examFixture struct {
	exam   *model.ExamExam
	paper  *model.ExamPaper
	single *model.ExamQuestion
	judge  *model.ExamQuestion
	short  *model.ExamQuestion
}

// mkExam 造一套试卷与场次（开考 1 小时前、截止 1 小时后、单场 60 分钟）
func mkExam(t *testing.T, db *gorm.DB, name, status string) *examFixture {
	t.Helper()
	fx := &examFixture{
		single: &model.ExamQuestion{Type: "single", Stem: "1+1=?", OptionsJSON: `["1","2"]`, Answer: "B", Score: 2},
		judge:  &model.ExamQuestion{Type: "judge", Stem: "地球是圆的", Answer: "对", Score: 1},
		short:  &model.ExamQuestion{Type: "short", Stem: "简述闭包", Answer: "词法作用域", Score: 5},
	}
	for _, q := range []*model.ExamQuestion{fx.single, fx.judge, fx.short} {
		if err := db.Create(q).Error; err != nil {
			t.Fatalf("造数题目: %v", err)
		}
	}
	fx.paper = &model.ExamPaper{
		Name: name + "-paper", Status: "ready", TotalScore: 8,
		QuestionIds: fmt.Sprintf("%d,%d,%d", fx.single.ID, fx.judge.ID, fx.short.ID),
	}
	if err := db.Create(fx.paper).Error; err != nil {
		t.Fatalf("造数试卷: %v", err)
	}
	fx.exam = &model.ExamExam{
		Name: name, PaperId: fx.paper.ID, Status: status, DurationMin: 60,
		StartTime: time.Now().Add(-time.Hour), EndTime: time.Now().Add(time.Hour),
	}
	if err := db.Create(fx.exam).Error; err != nil {
		t.Fatalf("造数考试: %v", err)
	}
	return fx
}

// mkCandidate 直接落库一名考生（券码与考生标识均唯一）
func mkCandidate(t *testing.T, db *gorm.DB, examId uint, name, userKey, ticket string) *model.ExamCandidate {
	t.Helper()
	cand := &model.ExamCandidate{ExamId: examId, Name: name, UserKey: userKey, TicketCode: ticket, Status: "pending"}
	if err := db.Create(cand).Error; err != nil {
		t.Fatalf("造数考生: %v", err)
	}
	return cand
}

// wantCode 断言错误携带指定分段码
func wantCode(t *testing.T, where string, err error, code int) {
	t.Helper()
	if errx.CodeOf(err) != code {
		t.Fatalf("%s 应 %d，实际 code=%d err=%v", where, code, errx.CodeOf(err), err)
	}
}

// sheetOf 读回答卷
func sheetOf(t *testing.T, db *gorm.DB, id uint) *model.ExamAnswerSheet {
	t.Helper()
	var sheet model.ExamAnswerSheet
	if err := db.First(&sheet, id).Error; err != nil {
		t.Fatalf("读答卷 %d: %v", id, err)
	}
	return &sheet
}

// nodeOf 按机器码读回节点
func nodeOf(t *testing.T, db *gorm.DB, nodeKey string) *model.ExamNode {
	t.Helper()
	var node model.ExamNode
	if err := db.Where("node_key = ?", nodeKey).First(&node).Error; err != nil {
		t.Fatalf("读节点 %s: %v", nodeKey, err)
	}
	return &node
}

// loginSheet 券码登录取得进行中答卷
func loginSheet(t *testing.T, s *ExamService, ticket, userKey string) *model.ExamAnswerSheet {
	t.Helper()
	sheet, _, err := s.LoginByTicket(ticket, userKey)
	if err != nil {
		t.Fatalf("券码登录 %s: %v", ticket, err)
	}
	return sheet
}

// TestAnswerChainServiceDB 答题链路（内存库）：券码登录幂建答卷 → 拉题脱敏 → 乐观锁保存 → 交卷幂等 → 续考
func TestAnswerChainServiceDB(t *testing.T) {
	s, db := newExamService(t)
	fx := mkExam(t, db, "e1", "ongoing")
	cand := mkCandidate(t, db, fx.exam.ID, "张三", "u-a", "ABCDEF")

	_, _, err := s.LoginByTicket("  ", "u-a")
	wantCode(t, "空券码", err, ErrCodeSheetBad)
	_, _, err = s.LoginByTicket("NOPE", "u-a")
	wantCode(t, "无效券码", err, ErrCodeSheetBad)

	// 券码小写归一；首次登录幂建答卷，考生状态推进已入场
	sheet, gotExam, err := s.LoginByTicket("abcdef", "u-a")
	if err != nil || sheet == nil || sheet.ID == 0 || sheet.Status != "ongoing" || sheet.AnswersJSON != "{}" {
		t.Fatalf("券码登录不符: err=%v sheet=%+v", err, sheet)
	}
	if gotExam == nil || gotExam.ID != fx.exam.ID {
		t.Fatalf("应返回对应考试: %+v", gotExam)
	}
	var freshCand model.ExamCandidate
	if err := db.First(&freshCand, cand.ID).Error; err != nil || freshCand.Status != "entered" {
		t.Fatalf("登录后考生应已入场: err=%v cand=%+v", err, freshCand)
	}
	// 再次登录复用同一答卷
	if again, _, err := s.LoginByTicket("ABCDEF", "u-a"); err != nil || again.ID != sheet.ID {
		t.Fatalf("重复登录应复用答卷: err=%v first=%d again=%+v", err, sheet.ID, again)
	}

	// 拉题：试卷三题且标准答案全部脱敏；已存答案为空
	qs, sheetRow, answers, err := s.GetSheetQuestions(sheet.ID)
	if err != nil || len(qs) != 3 || sheetRow.ID != sheet.ID || len(answers) != 0 {
		t.Fatalf("拉题不符: err=%v len=%d sheet=%+v answers=%v", err, len(qs), sheetRow, answers)
	}
	for _, q := range qs {
		if q.Answer != "" {
			t.Fatalf("拉题不得泄露标准答案: %+v", q)
		}
	}
	_, _, _, err = s.GetSheetQuestions(9999)
	wantCode(t, "答卷不存在", err, ErrCodeSheetBad)

	// 保存：版本推进；旧版本重提 2413（消息保留 [码] 前缀）；version=-1 强制保存
	saved, err := s.SaveAnswers(sheet.ID, map[string]string{"1": "B"}, 0)
	if err != nil || saved.Version != 1 {
		t.Fatalf("保存后版本应 1: err=%v sheet=%+v", err, saved)
	}
	if fresh := sheetOf(t, db, sheet.ID); fresh.Version != 1 || !strings.Contains(fresh.AnswersJSON, `"1":"B"`) {
		t.Fatalf("保存未回写: %+v", fresh)
	}
	_, err = s.SaveAnswers(sheet.ID, map[string]string{"1": "A"}, 0)
	wantCode(t, "旧版本重提", err, ErrCodeSheetVer)
	if !strings.Contains(err.Error(), fmt.Sprintf("[%d]", ErrCodeSheetVer)) {
		t.Fatalf("业务错误消息应保留 [码] 前缀（exam 包内约定）: %q", err.Error())
	}
	if _, err = s.SaveAnswers(sheet.ID, map[string]string{"1": "B", "2": "对"}, -1); err != nil {
		t.Fatalf("强制保存应放行: %v", err)
	}
	_, err = s.SaveAnswers(9999, map[string]string{}, -1)
	wantCode(t, "保存不存在答卷", err, ErrCodeSheetBad)

	// 交卷：落交卷时间、考生状态推进；重复交卷幂等；交卷后不可再保存
	submitted, err := s.SubmitSheet(sheet.ID)
	if err != nil || submitted.Status != "submitted" || submitted.SubmittedAt == nil {
		t.Fatalf("交卷不符: err=%v sheet=%+v", err, submitted)
	}
	if err := db.First(&freshCand, cand.ID).Error; err != nil || freshCand.Status != "submitted" {
		t.Fatalf("交卷后考生应为已交卷: err=%v cand=%+v", err, freshCand)
	}
	if again, err := s.SubmitSheet(sheet.ID); err != nil || again.ID != sheet.ID || again.Status != "submitted" {
		t.Fatalf("重复交卷应幂等: err=%v sheet=%+v", err, again)
	}
	_, err = s.SaveAnswers(sheet.ID, map[string]string{"1": "B"}, -1)
	wantCode(t, "交卷后保存", err, ErrCodeSheetBad)
	_, err = s.SubmitSheet(9999)
	wantCode(t, "交卷不存在答卷", err, ErrCodeSheetBad)

	// 非进行中场次不可登录；进行中则可续考恢复题目与剩余时长
	setStatus := func(status string) {
		t.Helper()
		if err := db.Model(&model.ExamExam{}).Where("id = ?", fx.exam.ID).Update("status", status).Error; err != nil {
			t.Fatalf("造数改场次状态 %q: %v", status, err)
		}
	}
	setStatus("draft")
	_, _, err = s.LoginByTicket("ABCDEF", "u-a")
	wantCode(t, "非进行中场次登录", err, ErrCodeSheetWindow)
	setStatus("ongoing")
	mkCandidate(t, db, fx.exam.ID, "王五", "u-b", "KLMNPQ")
	rq, rsheet, ranswers, remain, err := s.ResumeSession("KLMNPQ", "u-b")
	if err != nil || len(rq) != 3 || rsheet == nil || rsheet.Status != "ongoing" || ranswers == nil || remain <= 0 || remain > 3600 {
		t.Fatalf("续考不符: err=%v len=%d sheet=%+v answers=%v remain=%d", err, len(rq), rsheet, ranswers, remain)
	}
}

// TestGradingAndPublishServiceDB 判分与成绩发布（内存库）：客观自动判分落库、重判幂等、
// 等级规则考试级覆盖默认、发布幂等 upsert、成绩列表与 CSV 导出
func TestGradingAndPublishServiceDB(t *testing.T) {
	s, db := newExamService(t)
	fx := mkExam(t, db, "e1", "ongoing")
	sid, jid, shid := fmt.Sprintf("%d", fx.single.ID), fmt.Sprintf("%d", fx.judge.ID), fmt.Sprintf("%d", fx.short.ID)
	newSheet := func(candId uint, answers string) *model.ExamAnswerSheet {
		sh := &model.ExamAnswerSheet{
			ExamId: fx.exam.ID, CandidateId: candId, AnswersJSON: answers,
			StartedAt: time.Now(), Status: "submitted",
		}
		if err := db.Create(sh).Error; err != nil {
			t.Fatalf("造数答卷: %v", err)
		}
		return sh
	}
	candA := mkCandidate(t, db, fx.exam.ID, "张三", "u-a", "AAAAAA")
	candB := mkCandidate(t, db, fx.exam.ID, "李四", "u-b", "BBBBBB")
	sheetA := newSheet(candA.ID, fmt.Sprintf(`{%q:"B",%q:"对",%q:""}`, sid, jid, shid))
	newSheet(candB.ID, fmt.Sprintf(`{%q:"A",%q:"错"}`, sid, jid))

	// 整卷判分：客观题自动判分（单选 2 + 判断 1）；简答未配置评判模型记 0 分
	total, err := s.GradeSheet(sheetA.ID, 0, false)
	if err != nil || total != 3 {
		t.Fatalf("判分总分应 3: err=%v total=%v", err, total)
	}
	grades, err := s.GetExamGrades(sheetA.ID)
	if err != nil || len(grades) != 3 {
		t.Fatalf("判分明细应 3 条: err=%v len=%d", err, len(grades))
	}
	want := []struct {
		typ, method, detail string
		score               float64
	}{{"single", "auto", "命中标准答案", 2}, {"judge", "auto", "判断正确", 1}, {"short", "llm", "未配置评判模型", 0}}
	for i, w := range want {
		if grades[i].Type != w.typ || grades[i].Method != w.method || grades[i].Detail != w.detail || grades[i].Score != w.score {
			t.Fatalf("明细第 %d 条不符（应按题目 ID 升序）: %+v want=%+v", i, grades[i], w)
		}
	}
	if grades[0].Answer != "B" || grades[0].Standard != "B" || grades[0].SheetId != sheetA.ID {
		t.Fatalf("明细应记录考生答案与标准答案: %+v", grades[0])
	}
	// 重判幂等：旧明细先清，不累加
	if _, err = s.GradeSheet(sheetA.ID, 0, false); err != nil {
		t.Fatalf("重判: %v", err)
	}
	if grades, err = s.GetExamGrades(sheetA.ID); err != nil || len(grades) != 3 {
		t.Fatalf("重判后明细仍应 3 条: err=%v len=%d", err, len(grades))
	}
	_, err = s.GradeSheet(9999, 0, false)
	wantCode(t, "判分答卷不存在", err, ErrCodeSheetBad)

	// 首次发布：无等级规则走默认分数线（3/8 不足 0.6 → 不及格）；成绩单按总分降序
	if n, err := s.PublishScores(fx.exam.ID, 0, false); err != nil || n != 2 {
		t.Fatalf("发布应 2 卷: err=%v n=%d", err, n)
	}
	list, cnt, err := s.GetScores(fx.exam.ID, 1, 10)
	if err != nil || cnt != 2 || len(list) != 2 || list[0].CandidateId != candA.ID || list[0].Total != 3 || list[0].Full != 8 {
		t.Fatalf("成绩单应按总分降序: err=%v total=%d list=%+v", err, cnt, list)
	}
	if list[0].Level != "不及格" || list[1].CandidateId != candB.ID || list[1].Total != 0 || list[1].Level != "不及格" {
		t.Fatalf("默认分数线下均应不及格: %+v", list)
	}

	// 考试级等级规则覆盖默认；再发布按答卷幂等 upsert（不新增行）
	if err := db.Create(&model.ExamLevelRule{ExamId: fx.exam.ID, Level: "合格", MinRatio: 0.3}).Error; err != nil {
		t.Fatalf("造数等级规则: %v", err)
	}
	if n, err := s.PublishScores(fx.exam.ID, 0, false); err != nil || n != 2 {
		t.Fatalf("再发布应 2 卷: err=%v n=%d", err, n)
	}
	if list, cnt, err = s.GetScores(fx.exam.ID, 1, 10); err != nil || cnt != 2 || list[0].Level != "合格" || list[1].Level != "不及格" {
		t.Fatalf("考试级规则应覆盖默认且不新增成绩行: err=%v total=%d list=%+v", err, cnt, list)
	}

	// CSV 导出：总分降序带考生姓名
	csvText, err := s.ExportScores(fx.exam.ID)
	wantCSV := "考生,总分,满分,等级\n张三,3.0,8.0,合格\n李四,0.0,8.0,不及格\n"
	if err != nil || csvText != wantCSV {
		t.Fatalf("导出不符: err=%v\n got=%q\nwant=%q", err, csvText, wantCSV)
	}
	// 无已交卷答卷 / 无成绩 / 场次不存在
	empty := mkExam(t, db, "e2", "ongoing")
	_, err = s.PublishScores(empty.exam.ID, 0, false)
	wantCode(t, "无已交卷答卷发布", err, ErrCodeScoreBad)
	_, err = s.ExportScores(empty.exam.ID)
	wantCode(t, "无成绩导出", err, ErrCodeScoreBad)
	_, err = s.PublishScores(9999, 0, false)
	wantCode(t, "发布不存在场次", err, ErrCodeExamNotFound)
}

// TestCandidateAndScheduleServiceDB 考生与调度（内存库）：名单导入去重、领券行锁幂等、
// 节点 upsert/心跳自动注册、分片分配择优与幂等、滞留离线、终端白名单与可考列表
func TestCandidateAndScheduleServiceDB(t *testing.T) {
	s, db := newExamService(t)
	fx := mkExam(t, db, "e1", "ongoing")

	// 名单导入：空串与批次内重名跳过；库内重名再导入全部跳过
	_, _, err := s.ImportCandidates(9999, []string{"张三"})
	wantCode(t, "导入不存在场次", err, ErrCodeExamNotFound)
	imported, skipped, err := s.ImportCandidates(fx.exam.ID, []string{" 张三 ", "张三", "", "  "})
	if err != nil || imported != 1 || skipped != 3 {
		t.Fatalf("导入应 1 人跳过 3: err=%v imported=%d skipped=%d", err, imported, skipped)
	}
	if imported, skipped, err = s.ImportCandidates(fx.exam.ID, []string{"张三"}); err != nil || imported != 0 || skipped != 1 {
		t.Fatalf("库内重名应跳过: err=%v imported=%d skipped=%d", err, imported, skipped)
	}
	// 领券：空标识拒绝；首次领取发 12 位券码，重复领取幂等返回同一考生并可更新姓名
	_, err = s.ClaimTicket(fx.exam.ID, "  ", "x")
	wantCode(t, "空考生标识", err, ErrCodeCandBad)
	claimed, err := s.ClaimTicket(fx.exam.ID, "u-claim", "王五")
	if err != nil || claimed.ID == 0 || len(claimed.TicketCode) != 12 || claimed.Status != "pending" {
		t.Fatalf("领券不符: err=%v cand=%+v", err, claimed)
	}
	if reclaimed, err := s.ClaimTicket(fx.exam.ID, "u-claim", "赵六"); err != nil || reclaimed.ID != claimed.ID || reclaimed.Name != "赵六" {
		t.Fatalf("重复领券应幂等并可更新姓名: err=%v cand=%+v", err, reclaimed)
	}
	// 考生列表（场次过滤、缺省分页归一）与删除
	if list, total, err := s.GetCandidates(fx.exam.ID, 0, 0); err != nil || total != 2 || len(list) != 2 {
		t.Fatalf("考生应 2 人: err=%v total=%d len=%d", err, total, len(list))
	}
	if err = s.DeleteCandidate(claimed.ID); err != nil {
		t.Fatalf("DeleteCandidate: %v", err)
	}
	wantCode(t, "删除不存在考生", s.DeleteCandidate(claimed.ID), ErrCodeCandBad)
	if _, total, err := s.GetCandidates(fx.exam.ID, 1, 10); err != nil || total != 1 {
		t.Fatalf("删除后考生应 1 人: err=%v total=%d", err, total)
	}

	// 节点：注册 upsert（同机器码不重复建，区域更新回写）；心跳对未注册节点自动注册并回传负载
	_, err = s.RegisterNode("", "n", "r")
	wantCode(t, "空节点标识", err, ErrCodeNodeBad)
	n1, err := s.RegisterNode("k1", "n1", "east")
	if err != nil || n1.ID == 0 || n1.Status != "online" || n1.Region != "east" {
		t.Fatalf("注册不符: err=%v node=%+v", err, n1)
	}
	if again, err := s.RegisterNode("k1", "n1", "west"); err != nil || again.ID != n1.ID {
		t.Fatalf("重复注册应 upsert 同一节点: err=%v node=%+v", err, again)
	}
	if got := nodeOf(t, db, "k1"); got.Region != "west" {
		t.Fatalf("重复注册应回写区域: %+v", got)
	}
	if _, err := s.RegisterNode("k2", "n2", "east"); err != nil {
		t.Fatalf("注册 k2: %v", err)
	}
	// 未注册机器码心跳：自动注册（空名空区域）；已注册后心跳回传负载
	if hb, err := s.NodeHeartbeat("k3", 7); err != nil || hb.ID == 0 || hb.Status != "online" {
		t.Fatalf("心跳自动注册不符: err=%v node=%+v", err, hb)
	}
	if _, err = s.NodeHeartbeat("k3", 7); err != nil {
		t.Fatalf("已注册节点心跳: %v", err)
	}
	if got := nodeOf(t, db, "k3"); got.Load != 7 || got.Status != "online" {
		t.Fatalf("心跳应回传负载: %+v", got)
	}
	if nodes, err := s.GetNodes(); err != nil || len(nodes) != 3 {
		t.Fatalf("节点应 3 个: err=%v len=%d", err, len(nodes))
	}

	// 分片分配：区域优先、无匹配时负载最低（同负载按机器码序）；同卷重复领取幂等（不重复计负载）
	shard1, err := s.AssignShard(fx.exam.ID, 100, "north")
	if err != nil || shard1.ID == 0 || shard1.NodeKey != "k1" {
		t.Fatalf("无区域匹配应落负载最低的 k1: err=%v shard=%+v", err, shard1)
	}
	if again, err := s.AssignShard(fx.exam.ID, 100, "north"); err != nil || again.ID != shard1.ID {
		t.Fatalf("同卷重复领取应幂等: err=%v shard=%+v", err, again)
	}
	if shard2, err := s.AssignShard(fx.exam.ID, 101, "west"); err != nil || shard2.NodeKey != "k1" {
		t.Fatalf("区域匹配应优先 k1: err=%v shard=%+v", err, shard2)
	}
	if shard3, err := s.AssignShard(fx.exam.ID, 102, "east"); err != nil || shard3.NodeKey != "k2" {
		t.Fatalf("区域匹配应优先 k2: err=%v shard=%+v", err, shard3)
	}
	if k1, k2, k3 := nodeOf(t, db, "k1").Load, nodeOf(t, db, "k2").Load, nodeOf(t, db, "k3").Load; k1 != 2 || k2 != 1 || k3 != 7 {
		t.Fatalf("分配应各计一次负载（幂等不重复计）: k1=%d k2=%d k3=%d", k1, k2, k3)
	}

	// 滞留离线：心跳早于阈值的节点批量离线
	if err := db.Model(&model.ExamNode{}).Where("node_key = ?", "k1").
		Update("last_heartbeat", time.Now().Add(-10*time.Minute)).Error; err != nil {
		t.Fatalf("造数改心跳: %v", err)
	}
	if n, err := s.MarkStaleNodesOffline(5); err != nil || n != 1 {
		t.Fatalf("应离线 1 个节点: err=%v n=%d", err, n)
	}
	if k1, k2, k3 := nodeOf(t, db, "k1").Status, nodeOf(t, db, "k2").Status, nodeOf(t, db, "k3").Status; k1 != "offline" || k2 != "online" || k3 != "online" {
		t.Fatalf("仅滞留节点应离线: k1=%s k2=%s k3=%s", k1, k2, k3)
	}

	// 终端白名单：缺失/未注册/离线均 2419；在线节点放行
	for _, key := range []string{"", "ghost", "k1"} {
		if _, err := s.VerifyTerminalKey(key); err == nil {
			t.Fatalf("终端 %q 应被拒绝", key)
		} else {
			wantCode(t, "终端 "+key, err, ErrCodeTermAuth)
		}
	}
	if node, err := s.VerifyTerminalKey("k2"); err != nil || node.NodeKey != "k2" {
		t.Fatalf("在线终端应放行: err=%v node=%+v", err, node)
	}
	// 离线节点不再参与分配：负载最低的在线节点 k2 接单
	if shard, err := s.AssignShard(fx.exam.ID, 103, "west"); err != nil || shard.NodeKey != "k2" {
		t.Fatalf("应分给在线节点中负载最低的 k2: err=%v shard=%+v", err, shard)
	}
	// 全部离线后无可分配节点 2417
	if err := db.Model(&model.ExamNode{}).Where("node_key IN ?", []string{"k2", "k3"}).
		Update("last_heartbeat", time.Now().Add(-10*time.Minute)).Error; err != nil {
		t.Fatalf("造数改心跳: %v", err)
	}
	if n, err := s.MarkStaleNodesOffline(5); err != nil || n != 2 {
		t.Fatalf("应离线 2 个节点: err=%v n=%d", err, n)
	}
	_, err = s.AssignShard(fx.exam.ID, 104, "")
	wantCode(t, "无在线节点分配", err, ErrCodeNodeBad)

	// 终端可考列表：仅进行中且时间窗内的场次（已结束的进行中场次与草稿场次的记录均不可见）
	mkExam(t, db, "e-ended", "ongoing")
	if err := db.Model(&model.ExamExam{}).Where("name = ?", "e-ended").
		Updates(map[string]any{"start_time": time.Now().Add(-2 * time.Hour), "end_time": time.Now().Add(-time.Hour)}).Error; err != nil {
		t.Fatalf("造数已结束场次: %v", err)
	}
	mkExam(t, db, "e-draft", "draft")
	exams, err := s.ListTerminalExams()
	if err != nil || len(exams) != 1 || exams[0].ExamId != fx.exam.ID {
		t.Fatalf("可考列表应仅进行中且时间窗内的 1 场: err=%v list=%+v", err, exams)
	}
}

// TestAnticheatAndPracticeServiceDB 防作弊与实操（内存库）：行为上报留痕与计数、相似度抽查、
// 实操双通道（假算子/假网关）留痕并写回答卷
func TestAnticheatAndPracticeServiceDB(t *testing.T) {
	s, db := newExamService(t)
	fx := mkExam(t, db, "e1", "ongoing")
	mkCandidate(t, db, fx.exam.ID, "张三", "u-a", "AAAAAA")
	mkCandidate(t, db, fx.exam.ID, "李四", "u-b", "BBBBBB")
	mkCandidate(t, db, fx.exam.ID, "王五", "u-c", "CCCCCC")
	const shortAnswer = "完全相同的主观题回答内容"
	submitWithShort := func(ticket, userKey string) *model.ExamAnswerSheet {
		t.Helper()
		sheet := loginSheet(t, s, ticket, userKey)
		if _, err := s.SaveAnswers(sheet.ID, map[string]string{fmt.Sprintf("%d", fx.short.ID): shortAnswer}, -1); err != nil {
			t.Fatalf("保存简答 %s: %v", ticket, err)
		}
		if _, err := s.SubmitSheet(sheet.ID); err != nil {
			t.Fatalf("交卷 %s: %v", ticket, err)
		}
		return sheet
	}
	sheetA := submitWithShort("AAAAAA", "u-a")
	sheetB := submitWithShort("BBBBBB", "u-b")

	// 行为上报：白名单外 2418；答卷不存在 2411；按事件聚合计数
	if err := s.ReportBehavior(sheetA.ID, "hack", ""); err == nil {
		t.Fatal("白名单外事件应拒绝")
	} else {
		wantCode(t, "白名单外事件", err, ErrCodeCheatBad)
	}
	if err := s.ReportBehavior(9999, "blur", ""); err == nil {
		t.Fatal("答卷不存在应拒绝")
	} else {
		wantCode(t, "上报答卷不存在", err, ErrCodeSheetBad)
	}
	for _, e := range []string{"blur", "paste", "blur"} {
		if err := s.ReportBehavior(sheetA.ID, e, "d"); err != nil {
			t.Fatalf("ReportBehavior %s: %v", e, err)
		}
	}
	if stats, err := s.GetBehaviorStats(sheetA.ID); err != nil || len(stats) != 2 || stats["blur"] != 2 || stats["paste"] != 1 {
		t.Fatalf("行为计数不符: err=%v stats=%v", err, stats)
	}

	// 相似度抽查：两卷简答完全相同 → 一对可疑（答卷 ID 归一升序）
	pairs, err := s.CheckSimilarity(fx.exam.ID, 10)
	if err != nil || len(pairs) != 1 {
		t.Fatalf("相似度抽查应 1 对: err=%v pairs=%+v", err, pairs)
	}
	lo, hi := sheetA.ID, sheetB.ID
	if lo > hi {
		lo, hi = hi, lo
	}
	if pairs[0].SheetA != lo || pairs[0].SheetB != hi || pairs[0].Ratio != 1 {
		t.Fatalf("可疑对不符: %+v (sheets %d/%d)", pairs[0], sheetA.ID, sheetB.ID)
	}

	// 实操：注入假算子与假网关（默认实现走 oplib/llmops 真实单测外依赖）
	sheetC := loginSheet(t, s, "CCCCCC", "u-c")
	oldOp, oldAgent := operatorRunFn, agentChatFn
	t.Cleanup(func() { operatorRunFn, agentChatFn = oldOp, oldAgent })
	var gotOperator uint
	operatorRunFn = func(operatorId uint, argsJSON string) (*oplibModel.OplibRunLog, error) {
		gotOperator = operatorId
		return &oplibModel.OplibRunLog{Ok: true, ResultJSON: `{"result":"ok"}`}, nil
	}
	agentChatFn = func(context.Context, string) (string, error) { return "智能体回答", nil }
	savedAnswers := func() map[string]string {
		t.Helper()
		_, _, answers, err := s.GetSheetQuestions(sheetC.ID)
		if err != nil {
			t.Fatalf("读回答卷: %v", err)
		}
		return answers
	}

	// operator 通道：目标解析为算子 ID；输出留痕并写回答卷；强制保存使答卷版本推进
	versionBefore := sheetOf(t, db, sheetC.ID).Version
	log, err := s.RunPractice(sheetC.ID, 77, "operator", " 12 ", "in")
	if err != nil || log == nil || !log.Ok || log.Output != `{"result":"ok"}` || log.Channel != "operator" {
		t.Fatalf("operator 通道留痕不符: err=%v log=%+v", err, log)
	}
	if gotOperator != 12 {
		t.Fatalf("算子目标应解析为 12，实际 %d", gotOperator)
	}
	if answers := savedAnswers(); answers["77"] != `{"result":"ok"}` {
		t.Fatalf("实操输出应写回答卷: %v", answers)
	}
	if got := sheetOf(t, db, sheetC.ID); got.Version != versionBefore+1 {
		t.Fatalf("写回应推进答卷版本: before=%d after=%d", versionBefore, got.Version)
	}
	// agent 通道
	if log, err = s.RunPractice(sheetC.ID, 78, "agent", "m1", "问"); err != nil || log == nil || !log.Ok || log.Output != "智能体回答" {
		t.Fatalf("agent 通道留痕不符: err=%v log=%+v", err, log)
	}
	if answers := savedAnswers(); answers["78"] != "智能体回答" {
		t.Fatalf("智能体输出应写回答卷: %v", answers)
	}
	// 执行失败：留痕记失败与错误摘要，不写回答卷
	operatorRunFn = func(uint, string) (*oplibModel.OplibRunLog, error) { return nil, errors.New("boom") }
	if log, err = s.RunPractice(sheetC.ID, 79, "operator", "1", "in"); err != nil || log == nil || log.Ok || log.ErrMsg != "boom" {
		t.Fatalf("执行失败应留痕失败摘要: err=%v log=%+v", err, log)
	}
	if _, written := savedAnswers()["79"]; written {
		t.Fatal("执行失败不应写回答卷")
	}
	// 超长输出写回按 1000 rune 截断（截断标注「…(截断)」为 5 个 rune）
	operatorRunFn = func(uint, string) (*oplibModel.OplibRunLog, error) {
		return &oplibModel.OplibRunLog{Ok: true, ResultJSON: strings.Repeat("长", 1500)}, nil
	}
	if _, err = s.RunPractice(sheetC.ID, 80, "operator", "1", "in"); err != nil {
		t.Fatalf("超长输出执行: %v", err)
	}
	got := []rune(savedAnswers()["80"])
	if len(got) != 1005 || !strings.HasSuffix(string(got), "…(截断)") {
		t.Fatalf("超长输出应截断为 1000 rune 加标注: len=%d", len(got))
	}
	// 入参与状态守卫
	_, err = s.RunPractice(sheetC.ID, 81, "shell", "x", "in")
	wantCode(t, "非法通道", err, ErrCodePracticeBad)
	_, err = s.RunPractice(sheetC.ID, 81, "operator", "  ", "in")
	wantCode(t, "空执行目标", err, ErrCodePracticeBad)
	_, err = s.RunPractice(9999, 81, "operator", "1", "in")
	wantCode(t, "答卷不存在", err, ErrCodeSheetBad)
	_, err = s.RunPractice(sheetA.ID, 81, "operator", "1", "in")
	wantCode(t, "已交卷答卷", err, ErrCodeSheetBad)

	// 过程日志：倒序、按题过滤
	logs, err := s.GetPracticeLogs(sheetC.ID, 0)
	if err != nil || len(logs) != 4 || logs[0].QuestionId != 80 || logs[3].QuestionId != 77 {
		t.Fatalf("实操日志应 4 条且倒序: err=%v logs=%+v", err, logs)
	}
	if logs, err = s.GetPracticeLogs(sheetC.ID, 78); err != nil || len(logs) != 1 || logs[0].QuestionId != 78 {
		t.Fatalf("按题过滤应 1 条: err=%v logs=%+v", err, logs)
	}
}
