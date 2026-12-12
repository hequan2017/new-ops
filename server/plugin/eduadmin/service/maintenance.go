// Package service eduadmin：设施维护（需求 3.6-22）
// 口径：故障预测联动——按 P12 EduMaintPlan 等级自动派发（严重→机电班组，轻微→综合
// 维修班组）；描述关键字路由（水电/漏水/断电→水电班组，优先级高于等级路由）；
// 状态机 待派→处理中→已闭环；工单号 EDU-年月日-序号。
package service

import (
	"fmt"
	"strings"
	"time"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（eduadmin 段 2800-2899）
const (
	ErrCodeEduRepairParam    = 2821
	ErrCodeEduRepairNotFound = 2822
)

// routeTeam 班组路由规则（纯函数，测试锚点）：关键字 > 等级 > 默认综合维修
func routeTeam(level, description string) string {
	d := description
	if strings.Contains(d, "水电") || strings.Contains(d, "漏水") || strings.Contains(d, "断电") || strings.Contains(d, "水管") {
		return "水电班组"
	}
	switch level {
	case "严重":
		return "机电班组"
	case "轻微":
		return "综合维修班组"
	default:
		return "综合维修班组"
	}
}

// genRepairOrderNo 工单号：EDU-yyyyMMdd-序号（当日序号递增；计数失败按存储类错误上抛，
// 避免撞 order_no 唯一索引）
func (s *EduadminService) genRepairOrderNo() (string, error) {
	today := time.Now().Format("20060102")
	count, err := s.repo.EduRepairOrderCountByNoPrefix(s.dbh(), "EDU-"+today+"-")
	if err != nil {
		return "", errx.Wrap(ErrCodeEduStore, "统计当日工单数失败", err)
	}
	return fmt.Sprintf("EDU-%s-%03d", today, count+1), nil
}

// CreateEduRepairOrder 创建工单（故障预测联动自动派发）
func (s *EduadminService) CreateEduRepairOrder(assetId uint, description string) (*model.EduRepairOrder, error) {
	if strings.TrimSpace(description) == "" {
		return nil, errx.New(ErrCodeEduRepairParam, "故障描述必填")
	}
	order := &model.EduRepairOrder{
		AssetId: assetId, Description: description, Status: "待派",
	}
	if assetId > 0 {
		if plan, err := s.repo.FindEduMaintPlanByAsset(s.dbh(), assetId); err == nil {
			order.Level = plan.Level
		}
	}
	if order.Level == "" {
		order.Level = "常规"
	}
	order.Team = routeTeam(order.Level, description)
	if order.Level != "常规" {
		order.Status = "处理中" // 预测等级联动：跳过人工待派
	}
	orderNo, err := s.genRepairOrderNo()
	if err != nil {
		return nil, err
	}
	order.OrderNo = orderNo
	if err := s.repo.CreateEduRepairOrder(s.dbh(), order); err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "落库维修工单失败", err)
	}
	return order, nil
}

// AssignEduRepairOrder 人工派单（待派→处理中）
func (s *EduadminService) AssignEduRepairOrder(id uint, team string) (*model.EduRepairOrder, error) {
	if strings.TrimSpace(team) == "" {
		return nil, errx.New(ErrCodeEduRepairParam, "班组必填")
	}
	order, err := s.repo.FindEduRepairOrder(s.dbh(), id)
	if err != nil {
		return nil, errx.New(ErrCodeEduRepairNotFound, "工单不存在")
	}
	if order.Status != "待派" {
		return nil, errx.New(ErrCodeEduRepairParam, fmt.Sprintf("仅待派工单可派发，当前 %s", order.Status))
	}
	if err := s.repo.UpdateEduRepairOrderColumns(s.dbh(), order, map[string]any{"team": team, "status": "处理中"}); err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "更新维修工单失败", err)
	}
	return order, nil
}

// CloseEduRepairOrder 闭环（处理中→已闭环）
func (s *EduadminService) CloseEduRepairOrder(id uint) (*model.EduRepairOrder, error) {
	order, err := s.repo.FindEduRepairOrder(s.dbh(), id)
	if err != nil {
		return nil, errx.New(ErrCodeEduRepairNotFound, "工单不存在")
	}
	if order.Status != "处理中" {
		return nil, errx.New(ErrCodeEduRepairParam, fmt.Sprintf("仅处理中工单可闭环，当前 %s", order.Status))
	}
	if err := s.repo.UpdateEduRepairOrderColumns(s.dbh(), order, map[string]any{"status": "已闭环"}); err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "更新维修工单失败", err)
	}
	return order, nil
}

// GetEduRepairOrders 工单列表（状态过滤，倒序分页）
func (s *EduadminService) GetEduRepairOrders(status string, page, pageSize int) ([]model.EduRepairOrder, int64, error) {
	if status != "" && status != "待派" && status != "处理中" && status != "已闭环" {
		return nil, 0, errx.New(ErrCodeEduRepairParam, "状态须为 待派/处理中/已闭环")
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 20
	}
	list, total, err := s.repo.EduRepairOrderList(s.dbh(), status, page, pageSize)
	if err != nil {
		return nil, 0, errx.Wrap(ErrCodeEduStore, "查询维修工单失败", err)
	}
	return list, total, nil
}
