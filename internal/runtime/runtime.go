package runtime

import (
	"context"
	"fmt"
	"strings"

	"github.com/SkyMythos-ai/skybot/internal/domain"
)

// PlanRequest holds context passed by SkyBot to the selected model runtime.
type PlanRequest struct {
	Goal     string
	Employee domain.Employee
	Profile  domain.ModelProfile
}

// PlanResult contains structured execution steps, optional approval request, and final distillation.
type PlanResult struct {
	Logs           []string
	NeedsApproval  bool
	ApprovalAction string
	ImpactScope    string
	ResultSummary  string
	SkillCandidate domain.SkillCandidate
}

// Runtime executes task reasoning against a local demo or external OpenAI-compatible model.
type Runtime interface {
	Execute(ctx context.Context, req PlanRequest) (PlanResult, error)
}

// Router dispatches execution to the appropriate Runtime based on ModelProfile.Provider.
type Router struct {
	openAI *OpenAICompatible
	demo   *DemoRuntime
}

// NewRouter creates a runtime router with built-in demo and OpenAI-compatible HTTP drivers.
func NewRouter() *Router {
	return &Router{
		openAI: NewOpenAICompatible(nil),
		demo:   &DemoRuntime{},
	}
}

// Execute selects the runtime matching req.Profile.
func (r *Router) Execute(ctx context.Context, req PlanRequest) (PlanResult, error) {
	if req.Profile.Provider == "" || req.Profile.Provider == "local-demo" {
		return r.demo.Execute(ctx, req)
	}
	return r.openAI.Execute(ctx, req)
}

// DemoRuntime provides a zero-config deterministic workflow so anyone can test SkyBot in 10 seconds.
type DemoRuntime struct{}

func (d *DemoRuntime) Execute(_ context.Context, req PlanRequest) (PlanResult, error) {
	skillLine := "暂无前置沉淀技能，按通用工程基线执行"
	if len(req.Employee.Skills) > 0 {
		skillLine = fmt.Sprintf("已加载历史沉淀技能「%s」并对齐团队约束", req.Employee.Skills[0].Name)
	}

	logs := []string{
		fmt.Sprintf("[SkyBot] 已指派给「%s」（模型：%s）", req.Employee.Name, req.Profile.Name),
		fmt.Sprintf("[%s] %s", req.Employee.Name, skillLine),
		fmt.Sprintf("[%s] 拆解目标：%s", req.Employee.Name, req.Goal),
		fmt.Sprintf("[%s] 已完成本地代码与影响面分析，回归检查全绿", req.Employee.Name),
	}

	needsApproval, action, scope := detectHighRisk(req.Goal)
	res := PlanResult{
		Logs:           logs,
		NeedsApproval:  needsApproval,
		ApprovalAction: action,
		ImpactScope:    scope,
		ResultSummary:  fmt.Sprintf("已由「%s」完成交付：%s。附带影响面核验与检查摘要，可随时沉淀为长期技能。", req.Employee.Name, req.Goal),
		SkillCandidate: domain.SkillCandidate{
			Name:      summarizeSkillName(req.Goal),
			WhenToUse: fmt.Sprintf("处理与「%s」同类的日常交付任务时", req.Employee.Role),
			Steps: []string{
				"对齐上下文意图与关联模块影响范围",
				"执行实现并完成本地回归自检",
				"关键变更前发起 IM 审批卡片确认",
			},
		},
	}
	return res, nil
}

func detectHighRisk(goal string) (bool, string, string) {
	lower := strings.ToLower(goal)
	triggers := []string{"提交", "合并", "mr", "pr", "推送", "发布", "上线", "迁移", "删除", "写回", "变更", "deploy", "commit", "push", "merge", "delete", "migrate"}
	for _, kw := range triggers {
		if strings.Contains(lower, kw) {
			return true,
				fmt.Sprintf("执行受控交付动作：%s", goal),
				"涉及仓库写入或外部系统状态变更，需人类负责人确认后继续"
		}
	}
	return false, "", ""
}

func summarizeSkillName(goal string) string {
	trimmed := strings.TrimSpace(goal)
	runes := []rune(trimmed)
	if len(runes) > 18 {
		return string(runes[:18]) + "…标准流程"
	}
	if len(runes) == 0 {
		return "通用任务标准流程"
	}
	return trimmed + " · 标准流程"
}
