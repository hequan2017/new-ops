// Package service 白泽数据库工单：实例纳管与 SQL 工单（M6 dbops）
package service

import (
	"database/sql"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/asset/crypto"
	"github.com/hequan2017/new-ops/server/plugin/dbops/model"
	"github.com/hequan2017/new-ops/server/plugin/dbops/repo"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// orderActiveStatuses 未结束工单状态集合（删除实例的拦截口径）
var orderActiveStatuses = []string{model.OrderPending, model.OrderApproved, model.OrderExecuting}

// validateInstance 实例校验（纯逻辑，可单测）
func validateInstance(inst *model.DbopsInstance) error {
	if inst == nil || strings.TrimSpace(inst.Name) == "" {
		return errx.New(ErrCodeInstNameRequired, "实例名称不能为空")
	}
	if net.ParseIP(strings.TrimSpace(inst.Host)) == nil && strings.ContainsAny(inst.Host, "/\\") {
		return errx.New(ErrCodeInstAddrInvalid, "主机格式非法: "+inst.Host)
	}
	if inst.Port <= 0 || inst.Port > 65535 {
		inst.Port = 3306
	}
	return nil
}

// CreateInstance 创建实例（密码 AES-GCM 加密落库）
func (s *DbopsService) CreateInstance(inst *model.DbopsInstance) error {
	if err := validateInstance(inst); err != nil {
		return err
	}
	db := s.dbh()
	count, err := s.repo.InstanceCountByName(db, inst.Name)
	if err != nil {
		return errx.Wrap(ErrCodeDbopsStore, "查询实例失败", err)
	}
	if count > 0 {
		return errx.New(ErrCodeInstDuplicate, "实例已存在: "+inst.Name)
	}
	if inst.PasswordEnc != "" {
		enc, err := crypto.Encrypt(inst.PasswordEnc)
		if err != nil {
			return errx.Wrap(ErrCodeDbopsStore, "密码加密失败", err)
		}
		inst.PasswordEnc = enc
	}
	inst.Status = model.InstanceUnknown
	if err := s.repo.CreateInstance(db, inst); err != nil {
		return errx.Wrap(ErrCodeDbopsStore, "创建实例失败", err)
	}
	return nil
}

// UpdateInstance 更新实例（密码留空不改）
func (s *DbopsService) UpdateInstance(inst *model.DbopsInstance) error {
	if inst == nil || inst.ID == 0 {
		return errx.New(ErrCodeInstNameRequired, "实例ID不能为空")
	}
	if err := validateInstance(inst); err != nil {
		return err
	}
	updates := map[string]any{
		"name": inst.Name, "host": inst.Host, "port": inst.Port,
		"username": inst.Username, "database": inst.Database, "notes": inst.Notes,
	}
	if inst.PasswordEnc != "" {
		enc, err := crypto.Encrypt(inst.PasswordEnc)
		if err != nil {
			return errx.Wrap(ErrCodeDbopsStore, "密码加密失败", err)
		}
		updates["password_enc"] = enc
	}
	if err := s.repo.UpdateInstanceColumns(s.dbh(), inst.ID, updates); err != nil {
		return errx.Wrap(ErrCodeDbopsStore, "更新实例失败", err)
	}
	return nil
}

// DeleteInstance 删除实例（有未结束工单拒绝）
func (s *DbopsService) DeleteInstance(id uint) error {
	db := s.dbh()
	running, err := s.repo.OrderCountByStatus(db, id, orderActiveStatuses)
	if err != nil {
		return errx.Wrap(ErrCodeDbopsStore, "查询未结束工单失败", err)
	}
	if running > 0 {
		return errx.New(ErrCodeOrderInvalid, fmt.Sprintf("仍有 %d 个未结束工单，不可删除", running))
	}
	if err := s.repo.DeleteInstance(db, id); err != nil {
		return errx.Wrap(ErrCodeDbopsStore, "删除实例失败", err)
	}
	return nil
}

// GetInstanceList 实例列表
func (s *DbopsService) GetInstanceList(keyword, status string) ([]*model.DbopsInstance, error) {
	list, err := s.repo.InstanceList(s.dbh(), keyword, status)
	if err != nil {
		return nil, errx.Wrap(ErrCodeDbopsStore, "查询实例列表失败", err)
	}
	return list, nil
}

// GetInstance 详情（密码永不回显）
func (s *DbopsService) GetInstance(id uint) (*model.DbopsInstance, error) {
	inst, err := s.repo.FindInstance(s.dbh(), id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errx.New(ErrCodeInstNotFound, "实例不存在")
		}
		return nil, errx.Wrap(ErrCodeDbopsStore, "查询实例失败", err)
	}
	inst.PasswordEnc = ""
	return inst, nil
}

// GetInstanceCredential 取实例连接凭据（内部使用，密码解密即用即毁）
func (s *DbopsService) GetInstanceCredential(id uint) (host string, port int, user, password string, err error) {
	inst, err := s.repo.FindInstance(s.dbh(), id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", 0, "", "", errx.New(ErrCodeInstNotFound, "实例不存在")
		}
		return "", 0, "", "", errx.Wrap(ErrCodeInstNotFound, "查询实例失败", err)
	}
	password = ""
	if inst.PasswordEnc != "" {
		p, e := crypto.Decrypt(inst.PasswordEnc)
		if e != nil {
			return "", 0, "", "", errx.Wrap(ErrCodeDbopsStore, "密码解密失败", e)
		}
		password = p
	}
	return inst.Host, inst.Port, inst.Username, password, nil
}

// TestConnection 实例连通检测：TCP 探活 → 成功后尝试 SELECT VERSION() 回填版本（凭据/权限问题仅忽略版本，不影响在线判定）
func (s *DbopsService) TestConnection(id uint) (bool, string, error) {
	inst, err := s.GetInstance(id)
	if err != nil {
		return false, "", err
	}
	conn, err := net.DialTimeout("tcp",
		net.JoinHostPort(inst.Host, strconv.Itoa(inst.Port)), 2*time.Second)
	now := time.Now()
	if err != nil {
		// 状态回写为旁路留痕：失败不覆盖探活结论（与原口径一致）
		_ = s.repo.UpdateInstanceColumns(s.dbh(), id, map[string]any{"status": model.InstanceOffline, "last_check_at": now})
		return false, "", errx.Wrap(ErrCodeInstOffline, "实例离线", err)
	}
	_ = conn.Close()

	detail := "TCP 可达"
	updates := map[string]any{"status": model.InstanceOnline, "last_check_at": now}
	if v, vErr := s.fetchVersion(inst); vErr == nil && v != "" {
		updates["version"] = v
		detail = "TCP 可达，MySQL " + v
	}
	_ = s.repo.UpdateInstanceColumns(s.dbh(), id, updates)
	return true, detail, nil
}

// fetchVersion 连接 MySQL 执行 SELECT VERSION()（2s 连接/读取超时，密码解密即用即毁）
func (s *DbopsService) fetchVersion(inst *model.DbopsInstance) (string, error) {
	host, port, user, password, err := s.GetInstanceCredential(inst.ID)
	if err != nil {
		return "", err
	}
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/?timeout=2s&readTimeout=2s", user, password, host, port)
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return "", err
	}
	defer db.Close()
	var v string
	if err = db.QueryRow("SELECT VERSION()").Scan(&v); err != nil {
		return "", err
	}
	return v, nil
}

// ---------- SQL 工单 ----------

// CreateOrder 创建 SQL 工单（待审核）
func (s *DbopsService) CreateOrder(instID uint, title, sqlText, creator string, userID uint) (*model.DbopsOrder, error) {
	if strings.TrimSpace(title) == "" || strings.TrimSpace(sqlText) == "" {
		return nil, errx.New(ErrCodeOrderInvalid, "标题与 SQL 不能为空")
	}
	db := s.dbh()
	inst, err := s.repo.FindInstance(db, instID)
	if err != nil {
		return nil, errx.New(ErrCodeInstNotFound, "实例不存在")
	}
	order := &model.DbopsOrder{
		InstanceID: instID, InstanceNm: inst.Name,
		Title: title, AuditPayload: sqlText,
		Status: model.OrderPending, Creator: creator, UserID: userID,
	}
	if err := s.repo.CreateOrder(db, order); err != nil {
		return nil, errx.Wrap(ErrCodeDbopsStore, "创建工单失败", err)
	}
	return order, nil
}

// AuditOrder 已迁移至 inception.go（goInception 接入，M6 收官）

// CancelOrder 取消工单（待审核可取消；乐观锁防与审核/执行并发互相覆盖）
func (s *DbopsService) CancelOrder(orderID uint, operator string) error {
	db := s.dbh()
	order, err := s.repo.FindOrder(db, orderID)
	if err != nil {
		return errx.New(ErrCodeOrderNotFound, "工单不存在")
	}
	if order.Status != model.OrderPending {
		return errx.New(ErrCodeOrderInvalid, "仅待审核工单可取消")
	}
	now := time.Now()
	affected, err := s.repo.UpdateOrderIfStatus(db, orderID, model.OrderPending, map[string]any{
		"status": model.OrderCanceled, "finished_at": &now,
	})
	if err != nil {
		return errx.Wrap(ErrCodeDbopsStore, "取消工单失败", err)
	}
	if affected == 0 {
		return errx.New(ErrCodeOrderInvalid, "工单状态已变化，请刷新后重试")
	}
	return nil
}

// GetOrderList 工单分页（普通用户仅本人；creator 模糊、status 精确过滤）
func (s *DbopsService) GetOrderList(page, pageSize int, creator, status string, userID uint, isSuperAdmin bool) ([]*model.DbopsOrder, int64, error) {
	// 分页口径冻结：page 下限 1、pageSize 钳位 [1,100] 缺省 10——归一后与 data.Page 语义等价
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 10
	}
	list, total, err := s.repo.OrderList(s.dbh(), repo.OrderFilter{
		Creator: creator, Status: status, UserID: userID, OnlyOwner: !isSuperAdmin,
		Page: page, PageSize: pageSize,
	})
	if err != nil {
		return nil, 0, errx.Wrap(ErrCodeDbopsStore, "查询工单列表失败", err)
	}
	return list, total, nil
}
