// Package service exam：考生管理（名单导入 + 券码发放）
// 口径：券码 12 位大写字母数字（剔除易混淆 0/O/1/I）；发券走 DB 行锁（FOR UPDATE）+
// (examId,userKey) 唯一约束双保险，重复领取幂等返回已有券码。
package service

import (
	"errors"
	"math/rand"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/plugin/exam/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（exam 段续用）
const (
	ErrCodeCandBad     = 2410
	ticketCodeLen      = 12
	ticketCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

// GenerateTicketCodes 批量生成券码（纯函数注入 rand，测试锚点）
func GenerateTicketCodes(n int, rng *rand.Rand) []string {
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		b := make([]byte, ticketCodeLen)
		for j := range b {
			b[j] = ticketCodeAlphabet[rng.Intn(len(ticketCodeAlphabet))]
		}
		out = append(out, string(b))
	}
	return out
}

// filterDupCandidates 名单去重（纯函数：跳过空串、批次内重名、库内已存在姓名）
func filterDupCandidates(existingNames map[string]bool, names []string) (valid []string, skipped int) {
	seen := map[string]bool{}
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] || existingNames[name] {
			skipped++
			continue
		}
		seen[name] = true
		valid = append(valid, name)
	}
	return valid, skipped
}

// ImportCandidates 名单导入（自动发券；同批次与库内重名跳过）
func (s *ExamService) ImportCandidates(examId uint, names []string) (imported, skipped int, err error) {
	db := s.dbh()
	if _, err = s.repo.FindExam(db, examId); err != nil {
		return 0, 0, examErr(ErrCodeExamNotFound, "考试不存在")
	}
	existRows, err := s.repo.CandidatesByExam(db, examId)
	if err != nil {
		return 0, 0, errx.Wrap(ErrCodeExamStore, "查询考生失败", err)
	}
	existingNames := map[string]bool{}
	for _, c := range existRows {
		existingNames[c.Name] = true
	}
	validNames, skipped := filterDupCandidates(existingNames, names)
	if len(validNames) == 0 {
		return 0, skipped, nil
	}
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	codes := GenerateTicketCodes(len(validNames), rng)
	rows := make([]model.ExamCandidate, len(validNames))
	for i, name := range validNames {
		rows[i] = model.ExamCandidate{ExamId: examId, Name: name, TicketCode: codes[i], Status: "pending"}
	}
	if err = s.repo.CreateCandidatesBatch(db, rows); err != nil {
		return 0, skipped, errx.Wrap(ErrCodeExamStore, "考生落库失败", err)
	}
	return len(rows), skipped, nil
}

// ClaimTicket 发券（自助领取；行锁 + 唯一约束幂等）
func (s *ExamService) ClaimTicket(examId uint, userKey, name string) (*model.ExamCandidate, error) {
	if strings.TrimSpace(userKey) == "" {
		return nil, examErr(ErrCodeCandBad, "考生标识不能为空")
	}
	var result *model.ExamCandidate
	err := s.dbh().Transaction(func(tx *gorm.DB) error {
		exist, err := s.repo.FindCandidateByExamUser(tx, examId, userKey, true)
		if err == nil {
			// 幂等：已领取直接返回
			if name != "" {
				_ = s.repo.UpdateCandidateColumns(tx, exist.ID, map[string]any{"name": name})
				exist.Name = name
			}
			result = exist
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return errx.Wrap(ErrCodeExamStore, "查询考生失败", err)
		}
		// 新发券：随机码 + 唯一索引兜底（落库错误原样上抛——调用方以"事务失败"触发幂等重查）
		rng := rand.New(rand.NewSource(time.Now().UnixNano() + int64(examId)))
		code := GenerateTicketCodes(1, rng)[0]
		row := &model.ExamCandidate{ExamId: examId, Name: name, UserKey: userKey, TicketCode: code, Status: "pending"}
		if err := s.repo.CreateCandidate(tx, row); err != nil {
			return err
		}
		result = row
		return nil
	})
	if err != nil {
		// 唯一约束冲突 = 并发重复领取，重查一次幂等返回
		exist, qerr := s.repo.FindCandidateByExamUser(s.dbh(), examId, userKey, false)
		if qerr == nil {
			return exist, nil
		}
		return nil, err
	}
	return result, nil
}

// GetCandidates 考生列表（examId 过滤，id 升序）
func (s *ExamService) GetCandidates(examId uint, page, pageSize int) ([]model.ExamCandidate, int64, error) {
	// 分页口径冻结：page 下限 1、pageSize 钳位 [1,100] 缺省 20——归一后与 data.Page 语义等价
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	list, total, err := s.repo.CandidateList(s.dbh(), examId, page, pageSize)
	if err != nil {
		return nil, 0, errx.Wrap(ErrCodeExamStore, "查询考生列表失败", err)
	}
	return list, total, nil
}

// DeleteCandidate 删除考生
func (s *ExamService) DeleteCandidate(id uint) error {
	affected, err := s.repo.DeleteCandidate(s.dbh(), id)
	if err != nil {
		return errx.Wrap(ErrCodeExamStore, "删除考生失败", err)
	}
	if affected == 0 {
		return examErr(ErrCodeCandBad, "考生不存在")
	}
	return nil
}

// CandImportIn 名单导入请求
type CandImportIn struct {
	ExamId uint     `json:"examId" binding:"required"`
	Names  []string `json:"names" binding:"required,min=1"`
}

// ClaimIn 领券请求
type ClaimIn struct {
	ExamId  uint   `json:"examId" binding:"required"`
	UserKey string `json:"userKey" binding:"required"`
	Name    string `json:"name"`
}
