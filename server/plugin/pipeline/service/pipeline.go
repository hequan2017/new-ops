// Package service 白泽流水线：定义 CRUD（三层嵌套，事务内整体替换）
// pipeline 插件错误码段：1300-1399
package service

import (
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/hequan2017/new-ops/server/global"
	"github.com/hequan2017/new-ops/server/plugin/pipeline/model"
	"github.com/hequan2017/new-ops/server/plugin/pipeline/repo"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
	"gorm.io/gorm"
)

// 错误码
const (
	ErrCodePlNameRequired  = 1301
	ErrCodePlDuplicate     = 1302
	ErrCodePlStructInvalid = 1303
	ErrCodePlNotFound      = 1304
)

// PipelineService 流水线服务
type PipelineService struct{ serviceBase }

// validatePipeline 定义结构校验（纯逻辑，可单测）：名称必填、阶段/步骤结构与类型合法性
func validatePipeline(p *model.Pipeline) error {
	if p == nil || strings.TrimSpace(p.Name) == "" {
		return newPlErr(ErrCodePlNameRequired, "流水线名称不能为空")
	}
	if p.CronEnabled && strings.TrimSpace(p.CronSpec) == "" {
		return newPlErr(ErrCodePlStructInvalid, "启用定时触发必须填写 cron 表达式")
	}
	for si := range p.Stages {
		st := &p.Stages[si]
		if strings.TrimSpace(st.Name) == "" {
			return newPlErr(ErrCodePlStructInvalid, fmt.Sprintf("第 %d 个阶段缺少名称", si+1))
		}
		if len(st.Steps) == 0 {
			return newPlErr(ErrCodePlStructInvalid, fmt.Sprintf("阶段「%s」至少需要一个步骤", st.Name))
		}
		for ti := range st.Steps {
			sp := &st.Steps[ti]
			if strings.TrimSpace(sp.Name) == "" {
				return newPlErr(ErrCodePlStructInvalid, fmt.Sprintf("阶段「%s」第 %d 个步骤缺少名称", st.Name, ti+1))
			}
			if !model.ValidStepTypes()[sp.Type] {
				return newPlErr(ErrCodePlStructInvalid, fmt.Sprintf("步骤「%s」类型非法: %s", sp.Name, sp.Type))
			}
			switch sp.Type {
			case model.StepTypeShell:
				if strings.TrimSpace(sp.ShellContent) == "" {
					return newPlErr(ErrCodePlStructInvalid, fmt.Sprintf("shell 步骤「%s」内容不能为空", sp.Name))
				}
				if sp.HostID == 0 {
					return newPlErr(ErrCodePlStructInvalid, fmt.Sprintf("shell 步骤「%s」必须绑定目标主机（SSH 执行）", sp.Name))
				}
			case model.StepTypeHTTP:
				if !strings.HasPrefix(sp.HTTPURL, "http://") && !strings.HasPrefix(sp.HTTPURL, "https://") {
					return newPlErr(ErrCodePlStructInvalid, fmt.Sprintf("http 步骤「%s」地址必须以 http(s):// 开头", sp.Name))
				}
				if sp.HTTPMethod == "" {
					sp.HTTPMethod = "GET"
				}
			}
			if sp.TimeoutSec < 0 {
				return newPlErr(ErrCodePlStructInvalid, fmt.Sprintf("步骤「%s」超时不能为负", sp.Name))
			}
		}
	}
	return nil
}

// pipelineError 带业务错误码的错误：类型别名为内核 errx.AppError，分段码经 errx.Respond 直达响应 code 字段
// （既有调用点与 errors.As / 类型断言零改动）
type pipelineError = errx.AppError

func newPlErr(code int, msg string) error { return errx.New(code, msg) }

// CreatePipeline 创建定义（嵌套创建阶段与步骤）
func (s *PipelineService) CreatePipeline(p *model.Pipeline) error {
	if err := validatePipeline(p); err != nil {
		return err
	}
	count, err := s.repo.PipelineCountByName(s.dbh(), p.Name)
	if err != nil {
		return errx.Wrap(ErrCodePlStore, "查询流水线重名失败", err)
	}
	if count > 0 {
		return newPlErr(ErrCodePlDuplicate, fmt.Sprintf("流水线已存在: %s", p.Name))
	}
	return s.dbh().Transaction(func(tx *gorm.DB) error {
		p.WebhookToken = webhookTokenFor(p)
		if err := s.repo.CreatePipeline(tx, p); err != nil {
			return errx.Wrap(ErrCodePlStore, "创建流水线失败", err)
		}
		if err := replaceStages(tx, p.ID, p.Stages); err != nil {
			return err
		}
		s.SyncPipelineCron(p)
		return nil
	})
}

// webhookTokenFor 开启 webhook 且无令牌时生成（令牌即凭据，仅管理端可见）
func webhookTokenFor(p *model.Pipeline) string {
	if !p.WebhookEnabled {
		return ""
	}
	if p.WebhookToken != "" {
		return p.WebhookToken
	}
	return strings.ReplaceAll(uuid.NewString(), "-", "")
}

// pipelineCronName / pipelineCronTask 底座定时任务的 cron 名与任务名约定
const (
	pipelineCronName = "pipeline"
	cronTaskPrefix   = "pipeline-cron-"
)

// SyncPipelineCron 将流水线的定时触发同步到底座 timer（幂等：先移除旧任务再按需注册）
func (s *PipelineService) SyncPipelineCron(pl *model.Pipeline) {
	taskName := fmt.Sprintf("%s%d", cronTaskPrefix, pl.ID)
	global.GVA_Timer.RemoveTaskByName(pipelineCronName, taskName)
	if !pl.CronEnabled || pl.CronSpec == "" || !pl.Enabled {
		return
	}
	buildSvcCron := new(PipelineBuildService)
	_, err := global.GVA_Timer.AddTaskByFunc(pipelineCronName, pl.CronSpec, func() {
		if _, err := buildSvcCron.CreateBuild(pl.ID, nil, "cron", 0, ""); err != nil {
			global.GVA_LOG.Error(fmt.Sprintf("cron 触发流水线 %s 失败: %v", pl.Name, err))
		}
	}, taskName)
	if err != nil {
		global.GVA_LOG.Error(fmt.Sprintf("注册流水线 %s cron(%s) 失败: %v", pl.Name, pl.CronSpec, err))
	}
}

// UpdatePipeline 更新定义（阶段/步骤整体替换；执行快照语义由构建侧保证，改定义不影响历史构建）
func (s *PipelineService) UpdatePipeline(p *model.Pipeline) error {
	if p == nil || p.ID == 0 {
		return newPlErr(ErrCodePlNameRequired, "流水线ID不能为空")
	}
	if err := validatePipeline(p); err != nil {
		return err
	}
	count, err := s.repo.PipelineCountByNameExclude(s.dbh(), p.Name, p.ID)
	if err != nil {
		return errx.Wrap(ErrCodePlStore, "查询流水线重名失败", err)
	}
	if count > 0 {
		return newPlErr(ErrCodePlDuplicate, fmt.Sprintf("流水线已存在: %s", p.Name))
	}
	return s.dbh().Transaction(func(tx *gorm.DB) error {
		exist, err := s.repo.FindPipeline(tx, p.ID)
		if err != nil {
			return newPlErr(ErrCodePlNotFound, "流水线不存在")
		}
		if err := s.repo.UpdatePipelineColumns(tx, exist, map[string]any{
			"name": p.Name, "description": p.Description, "enabled": p.Enabled,
			"webhook_enabled": p.WebhookEnabled, "webhook_token": webhookTokenFor(p),
			"cron_enabled": p.CronEnabled, "cron_spec": p.CronSpec,
		}); err != nil {
			return errx.Wrap(ErrCodePlStore, "更新流水线失败", err)
		}
		// 整体替换：先删旧（步骤→阶段），再插新
		oldStages, err := s.repo.FindStagesByPipeline(tx, p.ID)
		if err != nil {
			return errx.Wrap(ErrCodePlStore, "查询旧阶段失败", err)
		}
		for _, st := range oldStages {
			if err := s.repo.DeleteStepsByStage(tx, st.ID); err != nil {
				return errx.Wrap(ErrCodePlStore, "删除旧步骤失败", err)
			}
		}
		if err := s.repo.DeleteStagesByPipeline(tx, p.ID); err != nil {
			return errx.Wrap(ErrCodePlStore, "删除旧阶段失败", err)
		}
		if err := replaceStages(tx, p.ID, p.Stages); err != nil {
			return err
		}
		p.ID = exist.ID
		s.SyncPipelineCron(p)
		return nil
	})
}

// replaceStages 写入阶段与步骤（Sort 按下标归一）
func replaceStages(tx *gorm.DB, pipelineID uint, stages []model.PipelineStage) error {
	var r repo.Repo // 无状态，零值即用
	for i := range stages {
		st := &stages[i]
		st.PipelineID = pipelineID
		st.Sort = i + 1
		st.ID = 0
		steps := make([]model.PipelineStep, len(st.Steps))
		copy(steps, st.Steps)
		for j := range steps {
			steps[j].StageID = 0
			steps[j].Sort = j + 1
			steps[j].ID = 0
		}
		st.Steps = nil
		if err := r.CreateStage(tx, st); err != nil {
			return errx.Wrap(ErrCodePlStore, "写入阶段失败", err)
		}
		for j := range steps {
			steps[j].StageID = st.ID
		}
		if len(steps) > 0 {
			if err := r.CreateSteps(tx, &steps); err != nil {
				return errx.Wrap(ErrCodePlStore, "写入步骤失败", err)
			}
		}
	}
	return nil
}

// DeletePipeline 删除定义（级联清理阶段与步骤，并摘除定时任务）
func (s *PipelineService) DeletePipeline(id uint) error {
	global.GVA_Timer.RemoveTaskByName(pipelineCronName, fmt.Sprintf("%s%d", cronTaskPrefix, id))
	return s.dbh().Transaction(func(tx *gorm.DB) error {
		stages, err := s.repo.FindStagesByPipeline(tx, id)
		if err != nil {
			return errx.Wrap(ErrCodePlStore, "查询阶段失败", err)
		}
		for _, st := range stages {
			if err := s.repo.DeleteStepsByStage(tx, st.ID); err != nil {
				return errx.Wrap(ErrCodePlStore, "删除步骤失败", err)
			}
		}
		if err := s.repo.DeleteStagesByPipeline(tx, id); err != nil {
			return errx.Wrap(ErrCodePlStore, "删除阶段失败", err)
		}
		if err := s.repo.DeletePipeline(tx, id); err != nil {
			return errx.Wrap(ErrCodePlStore, "删除流水线失败", err)
		}
		return nil
	})
}

// GetPipelineList 列表（keyword 过滤，含嵌套定义）
func (s *PipelineService) GetPipelineList(keyword string) (list []*model.Pipeline, err error) {
	list, err = s.repo.PipelineList(s.dbh(), keyword)
	if err != nil {
		return nil, errx.Wrap(ErrCodePlStore, "查询流水线列表失败", err)
	}
	return list, nil
}

// GetPipelineDetail 详情（嵌套预载，阶段/步骤按 Sort 排序）
func (s *PipelineService) GetPipelineDetail(id uint) (*model.Pipeline, error) {
	p, err := s.repo.FindPipelineDetail(s.dbh(), id)
	if err != nil {
		return nil, newPlErr(ErrCodePlNotFound, "流水线不存在")
	}
	return p, nil
}
