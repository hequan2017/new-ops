package repo

import (
	"strings"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
)

// CreateEduTicketReview 落库工单满意度评价
func (Repo) CreateEduTicketReview(db *gorm.DB, review *model.EduTicketReview) error {
	return db.Create(review).Error
}

// EduTicketReviewList 评价列表（score 去空白后非空时按评分过滤，id 倒序分页；先 Count 后 Offset/Limit，返回总数）
func (Repo) EduTicketReviewList(db *gorm.DB, score string, page, pageSize int) ([]model.EduTicketReview, int64, error) {
	q := db.Model(&model.EduTicketReview{})
	if strings.TrimSpace(score) != "" {
		q = q.Where("score = ?", score)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.EduTicketReview
	err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}
