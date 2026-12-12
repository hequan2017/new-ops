// 技能鉴权限流聚合数据访问：令牌 CRUD、启用令牌校验装载与审计日志倒序分页。
// 只做查询与写库；哈希比对、令牌桶限流与审计脱敏留在 service。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// CountSkillTokenByName 统计同名令牌数（重名判断用）
func (Repo) CountSkillTokenByName(db *gorm.DB, name string) (int64, error) {
	var count int64
	err := db.Model(&model.LlmopsSkillToken{}).Where("name = ?", name).Count(&count).Error
	return count, err
}

// CreateSkillToken 落库技能令牌（哈希与前缀由 service 计算）
func (Repo) CreateSkillToken(db *gorm.DB, t *model.LlmopsSkillToken) error {
	return db.Create(t).Error
}

// FindSkillTokenList 令牌列表（id 升序；无数据返回空切片）
func (Repo) FindSkillTokenList(db *gorm.DB) ([]model.LlmopsSkillToken, error) {
	var list []model.LlmopsSkillToken
	err := db.Order("id").Find(&list).Error
	return list, err
}

// FindSkillTokenEnabledList 启用中的令牌全量（开放调用哈希校验用；无数据返回空切片）
func (Repo) FindSkillTokenEnabledList(db *gorm.DB) ([]model.LlmopsSkillToken, error) {
	var list []model.LlmopsSkillToken
	err := db.Where("status = 'enabled'").Find(&list).Error
	return list, err
}

// UpdateSkillTokenStatus 按主键更新令牌状态列（返回影响行数，0 表示不存在）
func (Repo) UpdateSkillTokenStatus(db *gorm.DB, id uint, status string) (int64, error) {
	res := db.Model(&model.LlmopsSkillToken{}).Where("id = ?", id).Update("status", status)
	return res.RowsAffected, res.Error
}

// CreateSkillCallLog 落库技能调用审计日志
func (Repo) CreateSkillCallLog(db *gorm.DB, log *model.LlmopsSkillCallLog) error {
	return db.Create(log).Error
}

// SkillCallLogPage 审计日志倒序分页（tokenId>0 按令牌过滤；page/pageSize 为调用方归一后的值；
// 同一链 Count 后 Find；count 或 find 失败原样返回错误）
func (Repo) SkillCallLogPage(db *gorm.DB, tokenId uint, page, pageSize int) ([]model.LlmopsSkillCallLog, int64, error) {
	db = db.Model(&model.LlmopsSkillCallLog{})
	if tokenId > 0 {
		db = db.Where("token_id = ?", tokenId)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.LlmopsSkillCallLog
	err := db.Order("id desc").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}
