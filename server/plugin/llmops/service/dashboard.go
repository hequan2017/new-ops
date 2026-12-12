// Package service llmops：数据看板（要求(8) 基础管控——各域统计聚合）
// 口径：本插件各域直接计数；exam/oplib 跨插件以表名计数（防 import 环）；
// 趋势取近 7 日 llmops 模型调用按日聚合，缺口日补零。
package service

import (
	"time"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/llmops/repo"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// DashboardStats 看板统计
type DashboardStats struct {
	Assets       int64           `json:"assets"`
	Knowledge    int64           `json:"knowledge"`
	Models       int64           `json:"models"`
	TrainJobs    int64           `json:"trainJobs"`
	Agents       int64           `json:"agents"`
	Datasets     int64           `json:"datasets"`
	Exams        int64           `json:"exams"`
	Operators    int64           `json:"operators"`
	CallsToday   int64           `json:"callsToday"`
	AgentCallsToday int64        `json:"agentCallsToday"`
	SheetsSubmitted int64        `json:"sheetsSubmitted"`
	Trend        []TrendPoint    `json:"trend"`
}

// TrendPoint 趋势点
type TrendPoint struct {
	Date  string `json:"date"`
	Calls int64  `json:"calls"`
}

// buildTrend 趋势补零（纯函数，测试锚点）：rows 为 DB 按日聚合结果，补齐 days 窗口缺口
func buildTrend(rows []struct {
	Day  string
	Cnt  int64
}, days int) []TrendPoint {
	if days <= 0 {
		days = 7
	}
	cntMap := map[string]int64{}
	for _, r := range rows {
		cntMap[r.Day] = r.Cnt
	}
	today := time.Now()
	out := make([]TrendPoint, 0, days)
	for i := days - 1; i >= 0; i-- {
		d := today.AddDate(0, 0, -i).Format("2006-01-02")
		out = append(out, TrendPoint{Date: d, Calls: cntMap[d]})
	}
	return out
}

// countTable 表名计数（跨插件防 import 环）
func countTable(db *gorm.DB, table string) int64 {
	// 看板装饰统计：计数失败按 0 展示，不阻断聚合
	n, _ := repo.Repo{}.CountTableUnscoped(db, table)
	return n
}

// GetDashboard 看板聚合
func (s *LlmopsServiceStruct) GetDashboard() (*DashboardStats, error) {
	st := &DashboardStats{}
	counters := []struct {
		dst  *int64
		def  bool // true=本插件 model 计数，false=跨插件表名计数
		key  any
	}{
		{&st.Assets, true, &model.LlmopsDataAsset{}},
		{&st.Knowledge, true, &model.LlmopsKnowledge{}},
		{&st.Models, true, &model.LlmopsModel{}},
		{&st.TrainJobs, true, &model.LlmopsTrainJob{}},
		{&st.Agents, true, &model.LlmopsAgent{}},
		{&st.Datasets, true, &model.LlmopsDataset{}},
	}
	for _, c := range counters {
		n, err := s.repo.CountModelRows(s.dbh(), c.key)
		if err != nil {
			return nil, errx.Wrap(ErrCodeLlmopsStore, "看板统计失败", err)
		}
		*c.dst = n
	}
	st.Exams = countTable(s.dbh(), "exam_exam")
	st.Operators = countTable(s.dbh(), "oplib_operator")
	// 近 24h 调用量
	since := time.Now().Add(-24 * time.Hour)
	callsToday, err := s.repo.CountModelRowsSince(s.dbh(), &model.LlmopsModelCallLog{}, since)
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "看板统计失败", err)
	}
	st.CallsToday = callsToday
	agentCallsToday, err := s.repo.CountTableSince(s.dbh(), "llmops_agent_call_log", since)
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "看板统计失败", err)
	}
	st.AgentCallsToday = agentCallsToday
	sheetsSubmitted, err := s.repo.CountSubmittedAnswerSheets(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "看板统计失败", err)
	}
	st.SheetsSubmitted = sheetsSubmitted
	// 近 7 日模型调用趋势
	weekAgo := time.Now().AddDate(0, 0, -6)
	rows, err := s.repo.ModelCallLogDayCounts(s.dbh(), weekAgo)
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "看板统计失败", err)
	}
	st.Trend = buildTrend(rows, 7)
	return st, nil
}

// timeNowDash 测试辅助（趋势日期基准）
func timeNowDash() time.Time { return time.Now() }
