// 干预机制数据访问：敏感词 CRUD 与会话接管状态更新。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
)

// UpdateAgentSessionColumns 更新会话指定列（接管/解除接管共用；以 sess 主键定位）
func (Repo) UpdateAgentSessionColumns(db *gorm.DB, sess *model.LlmopsAgentSession, cols map[string]any) error {
	return db.Model(sess).Updates(cols).Error
}

// SensitiveWordEnabledList 启用中的敏感词全量（chat 入口校验用）
func (Repo) SensitiveWordEnabledList(db *gorm.DB) ([]model.LlmopsSensitiveWord, error) {
	var words []model.LlmopsSensitiveWord
	err := db.Where("enabled = ?", true).Find(&words).Error
	return words, err
}

// SensitiveWordList 敏感词全量列表（id 正序）
func (Repo) SensitiveWordList(db *gorm.DB) ([]model.LlmopsSensitiveWord, error) {
	var list []model.LlmopsSensitiveWord
	err := db.Order("id").Find(&list).Error
	return list, err
}

// CountSensitiveWordByWord 按词内容计数敏感词（重名检查；excludeId>0 时排除该 ID）
func (Repo) CountSensitiveWordByWord(db *gorm.DB, word string, excludeId uint) (int64, error) {
	q := db.Model(&model.LlmopsSensitiveWord{}).Where("word = ?", word)
	if excludeId > 0 {
		q = q.Where("id <> ?", excludeId)
	}
	var count int64
	err := q.Count(&count).Error
	return count, err
}

// FindSensitiveWord 按主键取单个敏感词
func (Repo) FindSensitiveWord(db *gorm.DB, id uint) (model.LlmopsSensitiveWord, error) {
	var w model.LlmopsSensitiveWord
	err := db.First(&w, id).Error
	return w, err
}

// UpdateSensitiveWordColumns 更新敏感词指定列（以 w 主键定位）
func (Repo) UpdateSensitiveWordColumns(db *gorm.DB, w *model.LlmopsSensitiveWord, cols map[string]any) error {
	return db.Model(w).Updates(cols).Error
}

// CreateSensitiveWord 新建敏感词
func (Repo) CreateSensitiveWord(db *gorm.DB, w *model.LlmopsSensitiveWord) error {
	return db.Create(w).Error
}

// DeleteSensitiveWord 按主键删除敏感词（返回影响行数供 service 判不存在）
func (Repo) DeleteSensitiveWord(db *gorm.DB, id uint) (int64, error) {
	res := db.Delete(&model.LlmopsSensitiveWord{}, id)
	return res.RowsAffected, res.Error
}
