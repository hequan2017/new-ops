// Package service aiops：LLM 网关与 Pod AI 诊断服务聚合
package service

import (
	"gorm.io/gorm"

	"github.com/hequan2017/new-ops/server/global"
	"github.com/hequan2017/new-ops/server/plugin/aiops/repo"
	k8sSvc "github.com/hequan2017/new-ops/server/plugin/k8s/service"
)

// 错误码（aiops 段 2010-2015，agent 已占 2001-2004）
const (
	ErrCodeProviderNotFound  = 2010
	ErrCodeProviderInvalid   = 2011
	ErrCodeLLMCallFailed     = 2012
	ErrCodeDiagnosisFailed   = 2013
	ErrCodeDiagnosisNotFound = 2014
	ErrCodeProviderNameDup   = 2015
)

// ErrCodeProviderStore 存储与密钥加解密类失败统一码（aiops 段内首个未用码 2016）：
// 裸 gorm/crypto 错误经 errx.Wrap 携带分段码，替代此前落库/计数错误的静默丢弃
const ErrCodeProviderStore = 2016

// PodCollector k8s 采集依赖缝：解 aiops→k8s 具体服务耦合，
// 单测可注入假采集器验证「采集 → prompt → LLM → 留档」全链路。
type PodCollector interface {
	GetPodDetail(clusterID uint, namespace, pod string) (*k8sSvc.PodDetail, error)
	GetPodLogs(clusterID uint, namespace, pod, container string, tailLines int64) (string, error)
}

// AiopsServiceStruct aiops 服务（依赖注入：db 为 nil 时惰性回退底座全局库——
// 包级单例构造早于底座建库，禁止在构造期捕获 GVA_DB；collector 为 nil 时用默认 k8s 采集器）
type AiopsServiceStruct struct {
	db        *gorm.DB
	repo      repo.Repo
	collector PodCollector
}

// NewAiopsService 构造：显式传 db/collector 供单测注入，生产传 nil
func NewAiopsService(db *gorm.DB, collector PodCollector) *AiopsServiceStruct {
	return &AiopsServiceStruct{db: db, collector: collector}
}

// dbh 当前会话：显式注入优先，否则底座全局库
func (s *AiopsServiceStruct) dbh() *gorm.DB {
	if s.db != nil {
		return s.db
	}
	return global.GVA_DB
}

// pods 当前采集器：显式注入优先，否则 k8s 插件默认采集器（惰性解析）
func (s *AiopsServiceStruct) pods() PodCollector {
	if s.collector != nil {
		return s.collector
	}
	return &k8sSvc.Service.K8sClusterService
}

// AiopsService 服务单例出口（api 层引用标识不变）
var AiopsService = NewAiopsService(nil, nil)
