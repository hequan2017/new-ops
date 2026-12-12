// Package service llmops：编目治理（分类目录树、资产挂分类/打标签、生命周期事件流水）
package service

import (
	"fmt"
	"strings"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/global"
	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/llmops/repo"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（llmops 段续用）
const (
	ErrCodeCatNotFound  = 2218
	ErrCodeCatHasChild  = 2219
	ErrCodeCatCycle     = 2220
	ErrCodeCatInUse     = 2221
)

// AssetEventActions 生命周期事件动作白名单
var AssetEventActions = []string{"collect", "parse", "catalog", "tag", "update", "offline", "restore", "delete"}

// ValidAssetAction 事件动作白名单校验
func ValidAssetAction(a string) bool {
	for _, v := range AssetEventActions {
		if v == a {
			return true
		}
	}
	return false
}

// recordAssetEvent 写事件流水（失败仅记日志不阻断主流程）；db 由调用方显式传入（当前会话或事务 tx）
func recordAssetEvent(db *gorm.DB, assetId uint, action, detail string) {
	ev := &model.LlmopsAssetEvent{AssetId: assetId, Action: action, Detail: detail}
	// 旁路流水：失败仅记日志，不得中断采集/编目主流程
	var eventRepo repo.Repo
	if err := eventRepo.CreateAssetEvent(db, ev); err != nil {
		global.GVA_LOG.Error(fmt.Sprintf("llmops 资产事件写入失败 asset=%d action=%s: %v", assetId, action, err))
	}
}

// CategoryNode 分类树节点
type CategoryNode struct {
	model.LlmopsCategory
	Children []CategoryNode `json:"children"`
}

// BuildCategoryTree 平表→树（纯函数，测试锚点）：根节点正常建树；
// 孤儿（父缺失）与环引用成员挂根降级为平铺，数据不丢；depth 上限防超深递归。
func BuildCategoryTree(cats []model.LlmopsCategory) []CategoryNode {
	byId := make(map[uint]*model.LlmopsCategory, len(cats))
	for i := range cats {
		byId[cats[i].ID] = &cats[i]
	}
	childrenOf := make(map[uint][]uint)
	for _, c := range cats {
		childrenOf[c.ParentId] = append(childrenOf[c.ParentId], c.ID)
	}
	visited := make(map[uint]bool, len(cats))
	var build func(id uint, depth int) *CategoryNode
	build = func(id uint, depth int) *CategoryNode {
		if visited[id] || depth > 32 { // 环引用/超深防护
			return nil
		}
		visited[id] = true
		c := byId[id]
		node := &CategoryNode{LlmopsCategory: *c, Children: []CategoryNode{}}
		for _, cid := range childrenOf[id] {
			if child := build(cid, depth+1); child != nil {
				node.Children = append(node.Children, *child)
			}
		}
		return node
	}
	var roots []CategoryNode
	for _, c := range cats { // 第一遍：正常根
		if c.ParentId == 0 {
			if n := build(c.ID, 0); n != nil {
				roots = append(roots, *n)
			}
		}
	}
	for _, c := range cats { // 第二遍：孤儿与环引用成员挂根，不丢数据
		if !visited[c.ID] {
			if n := build(c.ID, 0); n != nil {
				roots = append(roots, *n)
			}
		}
	}
	return roots
}

// SaveCategory 新建/更新分类（名称必填；父分类存在性 + 环检测）
func (s *LlmopsServiceStruct) SaveCategory(cat *model.LlmopsCategory) error {
	if cat == nil || strings.TrimSpace(cat.Name) == "" {
		return codeErr(ErrCodeCatNotFound, "分类名不能为空")
	}
	if cat.ParentId != 0 {
		if _, err := s.repo.FindCategoryByID(s.dbh(), cat.ParentId); err != nil {
			return codeErr(ErrCodeCatNotFound, "父分类不存在")
		}
	}
	if cat.ID > 0 {
		// 环检测：沿父链上溯不得回到自身
		pid := cat.ParentId
		for i := 0; pid != 0 && i < 64; i++ {
			if pid == cat.ID {
				return codeErr(ErrCodeCatCycle, "父分类不可形成环")
			}
			p, err := s.repo.FindCategoryByID(s.dbh(), pid)
			if err != nil {
				break
			}
			pid = p.ParentId
		}
		if err := s.repo.UpdateCategoryColumns(s.dbh(), cat, map[string]any{
			"name": cat.Name, "parent_id": cat.ParentId, "sort": cat.Sort, "remark": cat.Remark,
		}); err != nil {
			return errx.Wrap(ErrCodeLlmopsStore, "更新分类失败", err)
		}
		return nil
	}
	if err := s.repo.CreateCategory(s.dbh(), cat); err != nil {
		return errx.Wrap(ErrCodeLlmopsStore, "创建分类失败", err)
	}
	return nil
}

// GetCategoryTree 分类树
func (s *LlmopsServiceStruct) GetCategoryTree() ([]CategoryNode, error) {
	cats, err := s.repo.CategoryList(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "查询分类列表失败", err)
	}
	return BuildCategoryTree(cats), nil
}

// DeleteCategory 删除分类（有子分类或有资产引用则拒绝）
func (s *LlmopsServiceStruct) DeleteCategory(id uint) error {
	childCount, err := s.repo.CountCategoryChildren(s.dbh(), id)
	if err != nil {
		return errx.Wrap(ErrCodeLlmopsStore, "统计子分类数失败", err)
	}
	if childCount > 0 {
		return codeErr(ErrCodeCatHasChild, "存在子分类，不可删除")
	}
	assetCount, err := s.repo.CountDataAssetByCategory(s.dbh(), id)
	if err != nil {
		return errx.Wrap(ErrCodeLlmopsStore, "统计分类资产数失败", err)
	}
	if assetCount > 0 {
		return codeErrf(ErrCodeCatInUse, "分类下仍有 %d 个资产，请先移出", assetCount)
	}
	rows, err := s.repo.DeleteCategory(s.dbh(), id)
	if err != nil {
		return errx.Wrap(ErrCodeLlmopsStore, "删除分类失败", err)
	}
	if rows == 0 {
		return codeErr(ErrCodeCatNotFound, "分类不存在")
	}
	return nil
}

// AssignAssetCategory 资产挂分类/打标签（同时记 tag/catalog 事件流水）
func (s *LlmopsServiceStruct) AssignAssetCategory(assetId, categoryId uint, tags string) error {
	asset, err := s.repo.FindDataAssetByID(s.dbh(), assetId)
	if err != nil {
		return codeErr(ErrCodeAssetNotFound, "数据资产不存在")
	}
	if categoryId != 0 {
		if _, err := s.repo.FindCategoryByID(s.dbh(), categoryId); err != nil {
			return codeErr(ErrCodeCatNotFound, "分类不存在")
		}
	}
	updates := map[string]any{}
	if categoryId > 0 || categoryId == 0 {
		updates["category_id"] = categoryId
	}
	if tags != "" || asset.Tags != "" {
		updates["tags"] = strings.TrimSpace(tags)
	}
	if err := s.repo.UpdateDataAssetColumns(s.dbh(), asset, updates); err != nil {
		return errx.Wrap(ErrCodeLlmopsStore, "更新资产分类失败", err)
	}
	action := "tag"
	if categoryId > 0 {
		action = "catalog"
	}
	recordAssetEvent(s.dbh(), assetId, action, fmt.Sprintf("categoryId=%d tags=%s", categoryId, updates["tags"]))
	return nil
}

// GetAssetEvents 资产事件流水（倒序分页）
func (s *LlmopsServiceStruct) GetAssetEvents(assetId uint, page, pageSize int) ([]model.LlmopsAssetEvent, int64, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	list, total, err := s.repo.AssetEventPage(s.dbh(), assetId, (page-1)*pageSize, pageSize)
	if err != nil {
		return nil, 0, errx.Wrap(ErrCodeLlmopsStore, "查询资产事件失败", err)
	}
	return list, total, nil
}
