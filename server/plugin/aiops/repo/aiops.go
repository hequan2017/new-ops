// Package repo aiops 数据访问层：只做查询与写库；业务规则（供应商入参校验/重名与默认
// 切换决策/密钥加解密/LLM 调用/诊断编排）留在 service。方法首参 db 为当前会话
// （全局库或事务 tx），由 service 决定传入哪一个。
package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/aiops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/data"
)

// Repo aiops 数据访问（无状态，可零值使用）
type Repo struct{}

// ---------- LLM 供应商 ----------

// ProviderList 供应商全量（默认优先，其后 id 升序）
func (Repo) ProviderList(db *gorm.DB) ([]model.AiopsLlmProvider, error) {
	var list []model.AiopsLlmProvider
	err := db.Order("is_default desc, id").Find(&list).Error
	return list, err
}

// ProviderCountByNameExcept 重名校验：同名供应商数，excludeID>0 时排除自身（更新口径）
func (Repo) ProviderCountByNameExcept(db *gorm.DB, name string, excludeID uint) (int64, error) {
	var count int64
	q := db.Model(&model.AiopsLlmProvider{}).Where("name = ?", name)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	err := q.Count(&count).Error
	return count, err
}

// ProviderCount 供应商总数（首个自动设默认的判定）
func (Repo) ProviderCount(db *gorm.DB) (int64, error) {
	var count int64
	err := db.Model(&model.AiopsLlmProvider{}).Count(&count).Error
	return count, err
}

// ClearDefault 清除全部默认标记
func (Repo) ClearDefault(db *gorm.DB) error {
	return db.Model(&model.AiopsLlmProvider{}).
		Where("is_default = ?", true).
		Update("is_default", false).Error
}

// CreateProvider 落库供应商
func (Repo) CreateProvider(db *gorm.DB, p *model.AiopsLlmProvider) error {
	return db.Create(p).Error
}

// UpdateProviderColumns 更新供应商指定列
func (Repo) UpdateProviderColumns(db *gorm.DB, id uint, cols map[string]any) error {
	return db.Model(&model.AiopsLlmProvider{}).Where("id = ?", id).Updates(cols).Error
}

// DeleteProvider 删除供应商
func (Repo) DeleteProvider(db *gorm.DB, id uint) error {
	return db.Delete(&model.AiopsLlmProvider{}, id).Error
}

// FindProvider 解析供应商：id>0 按 id 取，否则取默认（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindProvider(db *gorm.DB, id uint) (*model.AiopsLlmProvider, error) {
	var p model.AiopsLlmProvider
	if id > 0 {
		err := db.Where("id = ?", id).First(&p).Error
		return &p, err
	}
	err := db.Where("is_default = ?", true).First(&p).Error
	return &p, err
}

// ---------- Pod 诊断 ----------

// diagnosisListColumns 诊断历史列表列清单（快照大字段不查不回传）
const diagnosisListColumns = "id, created_at, updated_at, cluster_id, cluster, namespace, pod, analysis, provider, model"

// DiagnosisList 诊断历史分页（id 倒序；data.Page 统一口径）
func (Repo) DiagnosisList(db *gorm.DB, page, pageSize int) ([]model.AiopsDiagnosis, int64, error) {
	q := db.Model(&model.AiopsDiagnosis{}).
		Select(diagnosisListColumns).
		Order("id desc")
	var list []model.AiopsDiagnosis
	total, err := data.Page(q, page, pageSize, &list)
	return list, total, err
}

// FindDiagnosis 取诊断记录（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindDiagnosis(db *gorm.DB, id uint) (*model.AiopsDiagnosis, error) {
	var rec model.AiopsDiagnosis
	err := db.First(&rec, id).Error
	return &rec, err
}

// CreateDiagnosis 落库诊断记录
func (Repo) CreateDiagnosis(db *gorm.DB, rec *model.AiopsDiagnosis) error {
	return db.Create(rec).Error
}
