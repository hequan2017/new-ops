// Package service crossauth：权限生命周期（需求 3.7-8）
// 口径：有效期=到期日(yyyy-MM-dd)；扫描两档——已到期=回收（Revoked 置位+CST 时间）
// /剩余 ≤7 天=提醒（用户×角色幂等）；决策纯函数可测。
package service

import (
	"strings"
	"time"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（crossauth 段 2900-2999）
const ErrCodeCaLifecycleParam = 2913

// expiryAction 生命周期决策（纯函数，测试锚点）："回收"/"提醒"/"无"
func expiryAction(now, expiredAt time.Time) string {
	switch {
	case !expiredAt.Before(now):
		return "无" // 未到期（含当日）
	case now.Sub(expiredAt) <= 7*24*time.Hour && now.Sub(expiredAt) >= 0:
		return "提醒" // 到期前 7 天窗口（含当日到期后顺延语义：剩余 ≤7 天）
	default:
		return "回收"
	}
}

// daysLeft 剩余天数（纯函数辅助，向下取整）
func daysLeft(now, expiredAt time.Time) int {
	d := int(expiredAt.Sub(now).Hours() / 24)
	if d < 0 {
		d = 0
	}
	return d
}

// SaveCaGrantExpiry 登记有效期
func (s *CaService) SaveCaGrantExpiry(in *model.CaGrantExpiry) (*model.CaGrantExpiry, error) {
	if strings.TrimSpace(in.UserName) == "" {
		return nil, errx.New(ErrCodeCaLifecycleParam, "用户必填")
	}
	if _, err := time.ParseInLocation("2006-01-02", in.ExpiredAt, time.Local); err != nil {
		return nil, errx.New(ErrCodeCaLifecycleParam, "到期日格式须为 yyyy-MM-dd")
	}
	if in.Revoked {
		return nil, errx.New(ErrCodeCaLifecycleParam, "新登记不可直接置回收")
	}
	db := s.dbh()
	exist, err := s.repo.FindCaGrantExpiryActive(db, in.UserName, in.RoleName)
	if err == nil {
		if err := s.repo.UpdateCaGrantExpiryColumns(db, exist.ID, map[string]any{
			"school": in.School, "expired_at": in.ExpiredAt,
		}); err != nil {
			return nil, errx.Wrap(ErrCodeCaStore, "有效期更新失败", err)
		}
		return exist, nil
	}
	if err := s.repo.CreateCaGrantExpiry(db, in); err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "有效期落库失败", err)
	}
	return in, nil
}

// ScanCaGrantExpiry 到期扫描（回收+7 天提醒，幂等）
func (s *CaService) ScanCaGrantExpiry() ([]model.CaExpiryReminder, []model.CaGrantExpiry, error) {
	db := s.dbh()
	grants, err := s.repo.ListCaGrantExpiriesActive(db)
	if err != nil {
		return nil, nil, errx.Wrap(ErrCodeCaStore, "查询有效期列表失败", err)
	}
	now := time.Now()
	cst := time.FixedZone("CST", 8*3600)
	reminders := make([]model.CaExpiryReminder, 0)
	revoked := make([]model.CaGrantExpiry, 0)
	for _, g := range grants {
		expiredAt, err := time.ParseInLocation("2006-01-02", g.ExpiredAt, time.Local)
		if err != nil {
			continue
		}
		switch expiryAction(now, expiredAt) {
		case "回收":
			if err := s.repo.UpdateCaGrantExpiryColumns(db, g.ID, map[string]any{
				"revoked": true, "revoked_at": now.In(cst).Format("2006-01-02 15:04"),
			}); err != nil {
				return nil, nil, errx.Wrap(ErrCodeCaStore, "回收置位失败", err)
			}
			g.Revoked = true
			revoked = append(revoked, g)
		case "提醒":
			count, err := s.repo.CountCaExpiryReminders(db, g.UserName, g.RoleName)
			if err != nil {
				return nil, nil, errx.Wrap(ErrCodeCaStore, "查询到期提醒失败", err)
			}
			if count > 0 {
				continue
			}
			reminder := model.CaExpiryReminder{
				UserName: g.UserName, RoleName: g.RoleName,
				DaysLeft: daysLeft(now, expiredAt),
				RemindedAt: now.In(cst).Format("2006-01-02 15:04"),
			}
			if err := s.repo.CreateCaExpiryReminder(db, &reminder); err != nil {
				return nil, nil, errx.Wrap(ErrCodeCaStore, "提醒落库失败", err)
			}
			reminders = append(reminders, reminder)
		}
	}
	return reminders, revoked, nil
}

// GetCaGrantExpiries 有效期列表（用户过滤）
func (s *CaService) GetCaGrantExpiries(userName string) ([]model.CaGrantExpiry, error) {
	list, err := s.repo.ListCaGrantExpiries(s.dbh(), userName)
	if err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询有效期列表失败", err)
	}
	return list, nil
}

// GetCaExpiryReminders 提醒列表
func (s *CaService) GetCaExpiryReminders() ([]model.CaExpiryReminder, error) {
	list, err := s.repo.ListCaExpiryReminders(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeCaStore, "查询提醒列表失败", err)
	}
	return list, nil
}
