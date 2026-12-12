// 构建聚合（PipelineBuild/BuildLog）与 webhook 取定义的数据访问：只做查询与写库；
// 构建状态机、审批与取消、步骤执行等业务规则留在 service。
// 方法首参 db 为当前会话（全局库或事务 tx），由 service 决定传入哪一个。

package repo

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/pipeline/model"
)

// BuildNextNo 取流水线下一构建序号（MAX(build_no)+1；该流水线无构建时为 1）
func (Repo) BuildNextNo(db *gorm.DB, pipelineID uint) (int, error) {
	var no int
	err := db.Model(&model.PipelineBuild{}).
		Where("pipeline_id = ?", pipelineID).
		Select("COALESCE(MAX(build_no),0)+1").Scan(&no).Error
	return no, err
}

// CreateBuild 落库构建记录
func (Repo) CreateBuild(db *gorm.DB, b *model.PipelineBuild) error {
	return db.Create(b).Error
}

// FindBuild 按主键取构建记录（记录不存在返回 gorm.ErrRecordNotFound）
func (Repo) FindBuild(db *gorm.DB, buildID uint) (*model.PipelineBuild, error) {
	var b model.PipelineBuild
	err := db.First(&b, buildID).Error
	return &b, err
}

// FindBuildStatus 取构建状态列（记录不存在返回 gorm.ErrRecordNotFound，状态为空串）
func (Repo) FindBuildStatus(db *gorm.DB, buildID uint) (string, error) {
	var b model.PipelineBuild
	err := db.Select("status").First(&b, buildID).Error
	return b.Status, err
}

// UpdateBuildColumns 更新构建指定列（状态推进/阶段进度写回；按主键定位）
func (Repo) UpdateBuildColumns(db *gorm.DB, buildID uint, cols map[string]any) error {
	return db.Model(&model.PipelineBuild{}).Where("id = ?", buildID).Updates(cols).Error
}

// BuildOwnerCount 统计用户名下指定构建的记录数（属主校验；无权或不存在为 0）
func (Repo) BuildOwnerCount(db *gorm.DB, buildID, userID uint) (int64, error) {
	var count int64
	err := db.Model(&model.PipelineBuild{}).Where("id = ? AND user_id = ?", buildID, userID).Count(&count).Error
	return count, err
}

// CreateBuildLog 落一条构建日志
func (Repo) CreateBuildLog(db *gorm.DB, l *model.BuildLog) error {
	return db.Create(l).Error
}

// BuildFilter 构建分页过滤条件（pipelineID/status/operator 模糊 + 普通用户仅本人）
type BuildFilter struct {
	PipelineID   *uint
	Status       string
	Username     string
	UserID       uint
	IsSuperAdmin bool
	Page         int
	PageSize     int
}

// BuildPage 构建分页列表（先 Count 后查行，id 倒序；page/pageSize 由 service 归一后传入；
// 无匹配返回空列表、total 0）
func (Repo) BuildPage(db *gorm.DB, f BuildFilter) ([]*model.PipelineBuild, int64, error) {
	q := db.Model(&model.PipelineBuild{})
	if f.PipelineID != nil && *f.PipelineID > 0 {
		q = q.Where("pipeline_id = ?", *f.PipelineID)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if !f.IsSuperAdmin {
		q = q.Where("user_id = ?", f.UserID)
	}
	if f.Username != "" {
		q = q.Where("operator LIKE ?", "%"+f.Username+"%")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []*model.PipelineBuild
	err := q.Order("id DESC").Offset((f.Page - 1) * f.PageSize).Limit(f.PageSize).Find(&list).Error
	return list, total, err
}

// BuildLogsPage 构建日志升序分页（先 Count 后查行，id 升序；page/pageSize 由 service 归一后传入；
// 无日志返回空列表、total 0）
func (Repo) BuildLogsPage(db *gorm.DB, buildID uint, page, pageSize int) ([]*model.BuildLog, int64, error) {
	q := db.Model(&model.BuildLog{}).Where("build_id = ?", buildID)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []*model.BuildLog
	err := q.Order("id ASC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}

// BuildLogsAfter 取构建日志增量（id > afterID 升序上限 200；无增量返回空列表）
func (Repo) BuildLogsAfter(db *gorm.DB, buildID, afterID uint) ([]*model.BuildLog, error) {
	var list []*model.BuildLog
	err := db.Where("build_id = ? AND id > ?", buildID, afterID).
		Order("id ASC").Limit(200).Find(&list).Error
	return list, err
}

// FindPipelineByWebhookToken 按「已开启 webhook 且流水线启用中」的令牌取定义
// （未命中/未开启/停用返回 gorm.ErrRecordNotFound）
func (Repo) FindPipelineByWebhookToken(db *gorm.DB, token string) (*model.Pipeline, error) {
	var p model.Pipeline
	err := db.Where("webhook_token = ? AND webhook_enabled = ? AND enabled = ?",
		token, true, true).First(&p).Error
	return &p, err
}
