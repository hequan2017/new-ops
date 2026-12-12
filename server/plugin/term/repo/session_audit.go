package repo

import (
	"time"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/model/common/request"
	"github.com/hequan2017/new-ops/server/plugin/term/model"
)

// ---------- 会话审计（service/session_audit.go） ----------

// CreateSession 落一条会话记录
func (Repo) CreateSession(db *gorm.DB, sess *model.TermSession) error {
	return db.Create(sess).Error
}

// UpdateSessionEnded 结束会话：置终态并写结束时间
func (Repo) UpdateSessionEnded(db *gorm.DB, id uint, status string, endedAt *time.Time) error {
	return db.Model(&model.TermSession{}).Where("id = ?", id).
		Updates(map[string]any{"status": status, "ended_at": endedAt}).Error
}

// CreateSessionStream 落一条流镜像
func (Repo) CreateSessionStream(db *gorm.DB, row *model.TermSessionStream) error {
	return db.Create(row).Error
}

// CreateSessionCommand 落一条命令抽取
func (Repo) CreateSessionCommand(db *gorm.DB, row *model.TermSessionCommand) error {
	return db.Create(row).Error
}

// SessionPage 会话分页列表：username 模糊、status 精确、keyword 匹配主机名/IP，id 倒序。
// 计数与取数复用同一条过滤链（其间只加分页与排序，不新增 Where/Group，子句不会累加）
func (Repo) SessionPage(db *gorm.DB, info request.PageInfo, username, status, keyword string) (list []*model.TermSession, total int64, err error) {
	q := db.Model(&model.TermSession{})
	if username != "" {
		q = q.Where("username LIKE ?", "%"+username+"%")
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if keyword != "" {
		kw := "%" + keyword + "%"
		q = q.Where("hostname LIKE ? OR ip LIKE ?", kw, kw)
	}
	if err = q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err = q.Scopes(info.Paginate()).Order("id DESC").Find(&list).Error
	return list, total, err
}

// SessionStreamBatch 会话流镜像（seq 升序，取 afterSeq 之后至多 limit 条；limit 由 service 决定，
// 多取的一条用于判断是否还有后续批）
func (Repo) SessionStreamBatch(db *gorm.DB, sessionID uint, afterSeq int64, limit int) (list []*model.TermSessionStream, err error) {
	q := db.Where("session_id = ?", sessionID)
	if afterSeq > 0 {
		q = q.Where("seq > ?", afterSeq)
	}
	err = q.Order("seq ASC").Limit(limit).Find(&list).Error
	return list, err
}

// SessionCommandList 会话命令列表（seq 升序，至多 limit 条）
func (Repo) SessionCommandList(db *gorm.DB, sessionID uint, limit int) (list []*model.TermSessionCommand, err error) {
	err = db.Where("session_id = ?", sessionID).Order("seq ASC").Limit(limit).Find(&list).Error
	return list, err
}
