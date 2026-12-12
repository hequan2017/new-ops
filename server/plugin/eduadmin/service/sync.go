// Package service eduadmin：数据同步接口（需求 3.6-29~33）
// 口径：适配器配置（source/protocol/endpoint/凭据 AES-GCM 密文，对齐 asset/crypto
// 口径不回显明文，同步频率 ≤5 分钟）；同步任务=HTTP GET 拉取 JSON 数组→域白名单/
// 唯一键校验→落库幂等（唯一键去重）→执行记录；人事/财务/资产/后勤/教学科研 五类种子。
package service

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/hequan2017/new-ops/server/plugin/asset/crypto"
	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（eduadmin 段 2800-2899）
const (
	ErrCodeEduSyncParam    = 2830
	ErrCodeEduSyncNotFound = 2831
)

// EduSyncSources 五类来源白名单
var EduSyncSources = []string{"人事", "财务", "资产", "后勤", "教学科研"}

// ValidEduSyncSource 来源白名单
func ValidEduSyncSource(s string) bool {
	for _, v := range EduSyncSources {
		if v == s {
			return true
		}
	}
	return false
}

// pullRows 拉取负载行
type pullRows []struct {
	ExternalKey string          `json:"externalKey"`
	Payload     json.RawMessage `json:"payload"`
}

// parsePull 解析拉取负载（纯函数，测试锚点）
func parsePull(body []byte) (pullRows, error) {
	var rows pullRows
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, errx.Wrap(ErrCodeEduSyncParam, "拉取负载须为 [{externalKey,payload}] 数组", err)
	}
	return rows, nil
}

// httpClientSync 同步用 HTTP 客户端（测试可替换）
var httpClientSync = &http.Client{Timeout: 30 * time.Second}

// RunEduSyncTask 执行同步任务（拉取-校验-幂等落库-执行记录）
func (s *EduadminService) RunEduSyncTask(adapterId uint) (*model.EduSyncTask, error) {
	adapter, err := s.repo.FindEduSyncAdapter(s.dbh(), adapterId)
	if err != nil {
		return nil, errx.New(ErrCodeEduSyncNotFound, "适配器不存在")
	}
	if !ValidEduSyncSource(adapter.Source) {
		return nil, errx.New(ErrCodeEduSyncParam, "来源须为人事/财务/资产/后勤/教学科研")
	}
	task := &model.EduSyncTask{AdapterId: adapterId}
	if adapter.Status != "启用" {
		task.Message = "适配器已停用，跳过执行"
		if err := s.repo.CreateEduSyncTask(s.dbh(), task); err != nil {
			return nil, errx.Wrap(ErrCodeEduStore, "落库同步任务失败", err)
		}
		return task, nil
	}
	// 凭据解密注入（密文校验，不回显明文）
	token := ""
	if adapter.CredentialEnc != "" {
		plain, err := crypto.Decrypt(adapter.CredentialEnc)
		if err != nil {
			task.Message = "凭据解密失败: " + err.Error()
			if err := s.repo.CreateEduSyncTask(s.dbh(), task); err != nil {
				return nil, errx.Wrap(ErrCodeEduStore, "落库同步任务失败", err)
			}
			return task, nil
		}
		token = plain
	}
	req, err := http.NewRequest(http.MethodGet, adapter.Endpoint, nil)
	if err != nil {
		return nil, errx.Wrap(ErrCodeEduSyncParam, "端点非法", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := httpClientSync.Do(req)
	if err != nil {
		task.Message = "拉取失败: " + err.Error()
		if err := s.repo.CreateEduSyncTask(s.dbh(), task); err != nil {
			return nil, errx.Wrap(ErrCodeEduStore, "落库同步任务失败", err)
		}
		return task, nil
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil || resp.StatusCode != http.StatusOK {
		task.Message = fmt.Sprintf("拉取响应异常: status=%d", resp.StatusCode)
		if err := s.repo.CreateEduSyncTask(s.dbh(), task); err != nil {
			return nil, errx.Wrap(ErrCodeEduStore, "落库同步任务失败", err)
		}
		return task, nil
	}
	rows, err := parsePull(body)
	if err != nil {
		task.Message = err.Error()
		if err := s.repo.CreateEduSyncTask(s.dbh(), task); err != nil {
			return nil, errx.Wrap(ErrCodeEduStore, "落库同步任务失败", err)
		}
		return task, nil
	}
	task.Pulled = len(rows)
	for _, r := range rows {
		payload := strings.TrimSpace(string(r.Payload))
		if strings.TrimSpace(r.ExternalKey) == "" || !validPayloadJSON(payload) {
			task.Failed++
			continue
		}
		count, err := s.repo.CountEduRecordByDomainKey(s.dbh(), adapter.Source, r.ExternalKey)
		if err != nil {
			return nil, errx.Wrap(ErrCodeEduStore, "查询记录去重计数失败", err)
		}
		if count > 0 {
			task.Skipped++
			continue
		}
		rec := model.EduRecord{
			Domain: adapter.Source, ExternalKey: r.ExternalKey,
			PayloadJSON: payload, Source: adapter.Source + "同步",
		}
		// 单行落库失败按业务口径计失败数后继续，不中断整批同步（沿用原行为）
		if err := s.repo.CreateEduRecord(s.dbh(), &rec); err != nil {
			task.Failed++
			continue
		}
		task.Inserted++
	}
	task.OK = task.Failed == 0
	task.Message = fmt.Sprintf("拉取 %d，新入库 %d，去重跳过 %d，失败 %d", task.Pulled, task.Inserted, task.Skipped, task.Failed)
	if err := s.repo.CreateEduSyncTask(s.dbh(), task); err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "落库同步任务失败", err)
	}
	return task, nil
}

// SaveEduSyncAdapter 新建/更新适配器（凭据明文入口→密文落库）
func (s *EduadminService) SaveEduSyncAdapter(in *model.EduSyncAdapter, credentialPlain string) (*model.EduSyncAdapter, error) {
	if !ValidEduSyncSource(in.Source) {
		return nil, errx.New(ErrCodeEduSyncParam, "来源须为人事/财务/资产/后勤/教学科研")
	}
	if strings.TrimSpace(in.Endpoint) == "" {
		return nil, errx.New(ErrCodeEduSyncParam, "端点必填")
	}
	if in.SyncFreqMinutes < 1 || in.SyncFreqMinutes > 5 {
		in.SyncFreqMinutes = 5 // 需求口径：同步频率 ≤5 分钟
	}
	if in.Status == "" {
		in.Status = "启用"
	}
	if credentialPlain != "" {
		enc, err := crypto.Encrypt(credentialPlain)
		if err != nil {
			return nil, errx.Wrap(ErrCodeEduSyncParam, "凭据加密失败", err)
		}
		in.CredentialEnc = enc
	}
	if in.ID > 0 {
		exist, err := s.repo.FindEduSyncAdapter(s.dbh(), in.ID)
		if err != nil {
			return nil, errx.New(ErrCodeEduSyncNotFound, "适配器不存在")
		}
		updates := map[string]any{
			"source": in.Source, "protocol": in.Protocol, "endpoint": in.Endpoint,
			"sync_freq_minutes": in.SyncFreqMinutes, "status": in.Status,
		}
		if in.CredentialEnc != "" {
			updates["credential_enc"] = in.CredentialEnc
		}
		if err := s.repo.UpdateEduSyncAdapterColumns(s.dbh(), exist, updates); err != nil {
			return nil, errx.Wrap(ErrCodeEduStore, "更新适配器失败", err)
		}
		return exist, nil
	}
	if err := s.repo.CreateEduSyncAdapter(s.dbh(), in); err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "创建适配器失败", err)
	}
	return in, nil
}

// GetEduSyncAdapters 适配器列表（凭据不回显）
func (s *EduadminService) GetEduSyncAdapters() ([]model.EduSyncAdapter, error) {
	list, err := s.repo.EduSyncAdapterList(s.dbh())
	if err != nil {
		return nil, errx.Wrap(ErrCodeEduStore, "查询适配器列表失败", err)
	}
	return list, nil
}

// GetEduSyncTasks 任务执行记录（适配器过滤，倒序分页）
func (s *EduadminService) GetEduSyncTasks(adapterId uint, page, pageSize int) ([]model.EduSyncTask, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 20
	}
	list, total, err := s.repo.EduSyncTaskPage(s.dbh(), adapterId, page, pageSize)
	if err != nil {
		return nil, 0, errx.Wrap(ErrCodeEduStore, "查询同步任务失败", err)
	}
	return list, total, nil
}
