package supervisor

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/SkyMythos-ai/skybot/internal/domain"
	"github.com/SkyMythos-ai/skybot/internal/im"
	"github.com/SkyMythos-ai/skybot/internal/runtime"
	"github.com/SkyMythos-ai/skybot/internal/store"
)

// Engine coordinates employee routing, task execution, human approvals, IM events, and skill distillation.
type Engine struct {
	store   *store.Store
	runtime *runtime.Router
	imReg   *im.Registry
}

// NewEngine constructs a Supervisor Engine from persisted store and IM registry.
func NewEngine(st *store.Store, rt *runtime.Router, reg *im.Registry) *Engine {
	if rt == nil {
		rt = runtime.NewRouter()
	}
	if reg == nil {
		reg = im.NewRegistry()
	}
	return &Engine{store: st, runtime: rt, imReg: reg}
}

// State returns a snapshot of the persisted local workspace.
func (e *Engine) State() domain.State {
	return e.store.Snapshot()
}

// HomeDir returns the resolved SKYBOT_HOME directory backing this engine.
func (e *Engine) HomeDir() string {
	return e.store.HomeDir()
}

// IMRegistry exposes registered IM adapters.
func (e *Engine) IMRegistry() *im.Registry {
	return e.imReg
}

// DispatchInput specifies a task goal and optional routing overrides.
type DispatchInput struct {
	Goal       string `json:"goal"`
	EmployeeID string `json:"employeeId,omitempty"`
	ModelID    string `json:"modelId,omitempty"`
	Source     string `json:"source,omitempty"`
	IMChannel  string `json:"imChannel,omitempty"`
	Sender     string `json:"sender,omitempty"`
}

// validatedDispatchInput is the parsed, normalized L0 value produced once at DispatchTask.
type validatedDispatchInput struct {
	goal         string
	employeeID   string
	modelID      string
	source       string
	channel      string
	hasIMChannel bool
	sender       string
}

func parseDispatchInput(in DispatchInput) (validatedDispatchInput, error) {
	goal := strings.TrimSpace(in.Goal)
	if goal == "" {
		return validatedDispatchInput{}, fmt.Errorf("goal cannot be empty")
	}
	rawChannel := strings.TrimSpace(in.IMChannel)
	channel := rawChannel
	if channel == "" {
		channel = "feishu"
	}
	return validatedDispatchInput{
		goal:         goal,
		employeeID:   strings.TrimSpace(in.EmployeeID),
		modelID:      strings.TrimSpace(in.ModelID),
		source:       fallbackNonEmpty(in.Source, "cli"),
		channel:      channel,
		hasIMChannel: rawChannel != "",
		sender:       fallbackNonEmpty(in.Sender, "群成员"),
	}, nil
}

// DispatchTask routes the goal to an Employee, runs the model runtime, and records approvals or results.
func (e *Engine) DispatchTask(ctx context.Context, in DispatchInput) (domain.Task, error) {
	parsed, err := parseDispatchInput(in)
	if err != nil {
		return domain.Task{}, err
	}

	snap := e.store.Snapshot()
	emp := pickEmployee(snap.Employees, parsed.employeeID, parsed.goal)
	model := pickModel(snap.Models, parsed.modelID, emp.DefaultModelID)

	res, err := e.runtime.Execute(ctx, runtime.PlanRequest{
		Goal:     parsed.goal,
		Employee: emp,
		Profile:  model,
	})
	if err != nil {
		return domain.Task{}, err
	}

	now := time.Now().UTC()
	task := buildDispatchedTask(now, parsed, emp, model, res)

	err = e.store.Update(func(s *domain.State) error {
		recordDispatchedTask(s, task, emp.ID, parsed, now)
		return nil
	})
	return task, err
}

func fallbackNonEmpty(val, fallback string) string {
	if trimmed := strings.TrimSpace(val); trimmed != "" {
		return trimmed
	}
	return fallback
}

func buildDispatchedTask(
	now time.Time,
	in validatedDispatchInput,
	emp domain.Employee,
	model domain.ModelProfile,
	res runtime.PlanResult,
) domain.Task {
	task := domain.Task{
		ID:             fmt.Sprintf("task-%d", now.UnixNano()/1e6),
		Title:          shortenTitle(in.goal),
		Goal:           in.goal,
		Source:         in.source,
		EmployeeID:     emp.ID,
		EmployeeName:   emp.Name,
		ModelID:        model.ID,
		Logs:           res.Logs,
		ResultSummary:  res.ResultSummary,
		SkillCandidate: &res.SkillCandidate,
		CreatedAt:      now,
		UpdatedAt:      now,
		Status:         domain.TaskCompleted,
	}
	if res.NeedsApproval {
		task.Status = domain.TaskWaitingApproval
		task.Approval = &domain.Approval{
			Action:      res.ApprovalAction,
			ImpactScope: res.ImpactScope,
			Channel:     in.channel,
		}
		task.Logs = append(task.Logs, fmt.Sprintf("[SkyBot] 检测到受控高风险动作，已通过 %s 发出审批卡并暂停等待确认", in.channel))
	}
	return task
}

func recordDispatchedTask(
	s *domain.State,
	task domain.Task,
	empID string,
	in validatedDispatchInput,
	now time.Time,
) {
	s.Tasks = append([]domain.Task{task}, s.Tasks...)
	if task.Status == domain.TaskCompleted {
		for i := range s.Employees {
			if s.Employees[i].ID == empID {
				s.Employees[i].CompletedCount++
				break
			}
		}
	}
	if strings.HasPrefix(in.source, "im:") || in.hasIMChannel {
		s.IMEvents = append([]domain.IMEvent{{
			ID:        fmt.Sprintf("ev-%d", now.UnixNano()),
			Channel:   in.channel,
			Direction: "inbound",
			Sender:    in.sender,
			Summary:   task.Goal,
			TaskID:    task.ID,
			CreatedAt: now,
		}}, s.IMEvents...)
	}
	if task.Status == domain.TaskWaitingApproval && task.Approval != nil {
		s.IMEvents = append([]domain.IMEvent{{
			ID:        fmt.Sprintf("ev-card-%d", now.UnixNano()),
			Channel:   in.channel,
			Direction: "outbound",
			Sender:    "SkyBot",
			Summary:   fmt.Sprintf("发送审批卡片：%s", task.Approval.Action),
			TaskID:    task.ID,
			CreatedAt: now,
		}}, s.IMEvents...)
	}
}

// ApproveTask resumes a waiting task, completes delivery, and increments employee counters.
func (e *Engine) ApproveTask(taskID, actor string) (domain.Task, error) {
	taskID = strings.TrimSpace(taskID)
	actor = fallbackNonEmpty(actor, "本地负责人")
	var updated domain.Task
	now := time.Now().UTC()
	err := e.store.Update(func(s *domain.State) error {
		idx := findTaskIdx(s.Tasks, taskID)
		if idx < 0 {
			return fmt.Errorf("task %s not found", taskID)
		}
		t := &s.Tasks[idx]
		if t.Status != domain.TaskWaitingApproval {
			return fmt.Errorf("task %s is %s, not waiting_approval", taskID, t.Status)
		}
		if t.Approval == nil {
			t.Approval = &domain.Approval{Channel: "feishu"}
		}
		t.Approval.DecidedBy = actor
		t.Approval.Decision = "approved"
		t.Approval.DecidedAt = &now
		t.Status = domain.TaskCompleted
		t.UpdatedAt = now
		t.Logs = append(t.Logs,
			fmt.Sprintf("[Approval] 已获 %s 批准执行，无缝恢复上下文", actor),
			fmt.Sprintf("[%s] 已完成受控交付动作并生成最终验收摘要", t.EmployeeName),
		)
		for i := range s.Employees {
			if s.Employees[i].ID == t.EmployeeID {
				s.Employees[i].CompletedCount++
				break
			}
		}
		s.IMEvents = append([]domain.IMEvent{{
			ID:        fmt.Sprintf("ev-done-%d", now.UnixNano()),
			Channel:   t.Approval.Channel,
			Direction: "outbound",
			Sender:    "SkyBot",
			Summary:   fmt.Sprintf("审批通过，任务 %s 已完成交付", t.ID),
			TaskID:    t.ID,
			CreatedAt: now,
		}}, s.IMEvents...)
		updated = *t
		return nil
	})
	return updated, err
}

// RejectTask marks a waiting task as rejected with a human comment.
func (e *Engine) RejectTask(taskID, actor, comment string) (domain.Task, error) {
	taskID = strings.TrimSpace(taskID)
	actor = fallbackNonEmpty(actor, "本地负责人")
	comment = fallbackNonEmpty(comment, "暂缓执行，等待补充说明")
	var updated domain.Task
	now := time.Now().UTC()
	err := e.store.Update(func(s *domain.State) error {
		idx := findTaskIdx(s.Tasks, taskID)
		if idx < 0 {
			return fmt.Errorf("task %s not found", taskID)
		}
		t := &s.Tasks[idx]
		if t.Status != domain.TaskWaitingApproval {
			return fmt.Errorf("task %s is %s, not waiting_approval", taskID, t.Status)
		}
		if t.Approval == nil {
			t.Approval = &domain.Approval{Channel: "feishu"}
		}
		t.Approval.DecidedBy = actor
		t.Approval.Decision = "rejected"
		t.Approval.Comment = comment
		t.Approval.DecidedAt = &now
		t.Status = domain.TaskRejected
		t.UpdatedAt = now
		t.Logs = append(t.Logs, fmt.Sprintf("[Approval] 已被 %s 暂缓驳回：%s", actor, comment))
		updated = *t
		return nil
	})
	return updated, err
}

// ConfirmSkill promotes a task's distilled SkillCandidate into the owning Employee's permanent Skills.
func (e *Engine) ConfirmSkill(taskID string) (domain.Skill, error) {
	var promoted domain.Skill
	now := time.Now().UTC()
	err := e.store.Update(func(s *domain.State) error {
		idx := findTaskIdx(s.Tasks, taskID)
		if idx < 0 {
			return fmt.Errorf("task %s not found", taskID)
		}
		t := &s.Tasks[idx]
		if t.Status != domain.TaskCompleted {
			return fmt.Errorf("only completed tasks can promote skills (current: %s)", t.Status)
		}
		if t.SkillCandidate == nil {
			return fmt.Errorf("task %s has no skill candidate", taskID)
		}
		if t.SkillCandidate.Confirmed {
			return fmt.Errorf("skill from task %s already confirmed", taskID)
		}

		promoted = domain.Skill{
			ID:           fmt.Sprintf("skill-%d", now.UnixNano()/1e6),
			Name:         t.SkillCandidate.Name,
			WhenToUse:    t.SkillCandidate.WhenToUse,
			Steps:        append([]string(nil), t.SkillCandidate.Steps...),
			SourceTaskID: t.ID,
			ConfirmedAt:  now,
		}
		t.SkillCandidate.Confirmed = true
		t.UpdatedAt = now
		t.Logs = append(t.Logs, fmt.Sprintf("[Skill] 已确认沉淀为「%s」的永久技能：%s", t.EmployeeName, promoted.Name))

		for i := range s.Employees {
			if s.Employees[i].ID == t.EmployeeID {
				s.Employees[i].Skills = append(s.Employees[i].Skills, promoted)
				break
			}
		}
		return nil
	})
	return promoted, err
}

// CreateEmployee registers a new specialized digital employee locally.
func (e *Engine) CreateEmployee(name, role, description string, specialties []string) (domain.Employee, error) {
	name = strings.TrimSpace(name)
	role = strings.TrimSpace(role)
	if name == "" || role == "" {
		return domain.Employee{}, fmt.Errorf("employee name and role are required")
	}
	now := time.Now().UTC()
	emp := domain.Employee{
		ID:             slugify(name),
		Name:           name,
		Role:           role,
		Description:    strings.TrimSpace(description),
		Specialties:    specialties,
		DefaultModelID: "local-demo",
		Skills:         []domain.Skill{},
		CreatedAt:      now,
	}
	err := e.store.Update(func(s *domain.State) error {
		for _, existing := range s.Employees {
			if existing.ID == emp.ID {
				emp.ID = fmt.Sprintf("%s-%d", emp.ID, now.Unix()%1000)
				break
			}
		}
		s.Employees = append(s.Employees, emp)
		return nil
	})
	return emp, err
}

// SetDefaultModel switches the default model profile used by SkyBot.
func (e *Engine) SetDefaultModel(modelID string) error {
	return e.store.Update(func(s *domain.State) error {
		found := false
		for i := range s.Models {
			if s.Models[i].ID == modelID {
				s.Models[i].IsDefault = true
				found = true
			} else {
				s.Models[i].IsDefault = false
			}
		}
		if !found {
			return fmt.Errorf("model profile %q not found", modelID)
		}
		return nil
	})
}

func parseModelProfile(p domain.ModelProfile) (domain.ModelProfile, error) {
	p.Name = strings.TrimSpace(p.Name)
	p.BaseURL = strings.TrimSpace(p.BaseURL)
	p.ModelID = strings.TrimSpace(p.ModelID)
	if p.Name == "" || p.BaseURL == "" || p.ModelID == "" {
		return domain.ModelProfile{}, fmt.Errorf("name, baseUrl, and modelId are required")
	}
	p.Provider = fallbackNonEmpty(p.Provider, "openai-compatible")
	p.ID = strings.TrimSpace(p.ID)
	if p.ID == "" {
		p.ID = fmt.Sprintf("model-%d", time.Now().UnixNano()/1e6)
	}
	p.APIKeyEnv = strings.TrimSpace(p.APIKeyEnv)
	return p, nil
}

// AddModel adds a new OpenAI-compatible model profile locally.
func (e *Engine) AddModel(p domain.ModelProfile) (domain.ModelProfile, error) {
	parsed, err := parseModelProfile(p)
	if err != nil {
		return domain.ModelProfile{}, err
	}
	err = e.store.Update(func(s *domain.State) error {
		if parsed.IsDefault {
			for i := range s.Models {
				s.Models[i].IsDefault = false
			}
		}
		s.Models = append(s.Models, parsed)
		return nil
	})
	return parsed, err
}

// ToggleIMAdapter enables or disables a specific enterprise IM channel.
func (e *Engine) ToggleIMAdapter(id string, enabled bool) (domain.IMAdapterConfig, error) {
	var out domain.IMAdapterConfig
	err := e.store.Update(func(s *domain.State) error {
		for i := range s.IMAdapters {
			if s.IMAdapters[i].ID == id {
				s.IMAdapters[i].Enabled = enabled
				out = s.IMAdapters[i]
				return nil
			}
		}
		return fmt.Errorf("IM adapter %q not found", id)
	})
	return out, err
}

// SimulateIMInbound parses a message through the target IMPlugin and dispatches a supervised task.
func (e *Engine) SimulateIMInbound(ctx context.Context, channel, sender, text string) (domain.Task, im.InboundMessage, error) {
	plugin, err := e.imReg.Get(channel)
	if err != nil {
		return domain.Task{}, im.InboundMessage{}, err
	}
	raw, _ := json.Marshal(map[string]string{
		"sender":       sender,
		"senderNick":   sender,
		"FromUserName": sender,
		"user_name":    sender,
		"text":         text,
		"Content":      text,
		"message":      text,
	})
	msg, err := plugin.ParseInbound(raw)
	if err != nil {
		return domain.Task{}, im.InboundMessage{}, err
	}
	if msg.Text == "" {
		return domain.Task{}, im.InboundMessage{}, fmt.Errorf("inbound message text is empty")
	}
	task, err := e.DispatchTask(ctx, DispatchInput{
		Goal:      msg.Text,
		Source:    "im:" + channel,
		IMChannel: channel,
		Sender:    msg.Sender,
	})
	return task, msg, err
}

// BuildApprovalCard renders a platform-specific approval card for a waiting task.
func (e *Engine) BuildApprovalCard(taskID, channelOverride string) (im.ApprovalCard, error) {
	snap := e.store.Snapshot()
	idx := findTaskIdx(snap.Tasks, taskID)
	if idx < 0 {
		return im.ApprovalCard{}, fmt.Errorf("task %s not found", taskID)
	}
	t := snap.Tasks[idx]
	ch := channelOverride
	if ch == "" && t.Approval != nil && t.Approval.Channel != "" {
		ch = t.Approval.Channel
	}
	if ch == "" {
		ch = "feishu"
	}
	plugin, err := e.imReg.Get(ch)
	if err != nil {
		return im.ApprovalCard{}, err
	}
	return plugin.BuildApprovalCard(t), nil
}

// ExportEmployeeBundle exports an employee and confirmed skills into a portable skybot.bundle/v1 JSON file.
func (e *Engine) ExportEmployeeBundle(employeeID string) (domain.PortableBundle, string, error) {
	snap := e.store.Snapshot()
	var target *domain.Employee
	for i := range snap.Employees {
		if snap.Employees[i].ID == employeeID {
			target = &snap.Employees[i]
			break
		}
	}
	if target == nil {
		return domain.PortableBundle{}, "", fmt.Errorf("employee %q not found", employeeID)
	}

	bundle := domain.PortableBundle{
		Schema:     "skybot.bundle/v1",
		ExportedAt: time.Now().UTC(),
		Source:     "skybot-local",
		Employee:   *target,
	}
	exportsDir := filepath.Join(e.store.HomeDir(), "exports")
	if err := os.MkdirAll(exportsDir, 0o755); err != nil {
		return bundle, "", err
	}
	outPath := filepath.Join(exportsDir, fmt.Sprintf("%s.skybot.bundle.json", target.ID))
	raw, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		return bundle, "", err
	}
	if err := os.WriteFile(outPath, raw, 0o644); err != nil {
		return bundle, "", err
	}
	return bundle, outPath, nil
}

func pickEmployee(employees []domain.Employee, explicitID, goal string) domain.Employee {
	if explicitID != "" {
		for _, emp := range employees {
			if emp.ID == explicitID {
				return emp
			}
		}
	}
	lower := strings.ToLower(goal)
	bestIdx := 0
	bestScore := -1
	for i, emp := range employees {
		score := 0
		for _, kw := range emp.Specialties {
			if strings.Contains(lower, strings.ToLower(kw)) {
				score++
			}
		}
		if score > bestScore {
			bestScore = score
			bestIdx = i
		}
	}
	if len(employees) > 0 {
		return employees[bestIdx]
	}
	return domain.Employee{ID: "general", Name: "通用数字专员", Role: "Generalist", DefaultModelID: "local-demo"}
}

func pickModel(models []domain.ModelProfile, explicitID, empDefault string) domain.ModelProfile {
	if explicitID != "" {
		for _, m := range models {
			if m.ID == explicitID {
				return m
			}
		}
	}
	for _, m := range models {
		if m.IsDefault {
			return m
		}
	}
	if empDefault != "" {
		for _, m := range models {
			if m.ID == empDefault {
				return m
			}
		}
	}
	if len(models) > 0 {
		return models[0]
	}
	return domain.ModelProfile{ID: "local-demo", Name: "Local Demo", Provider: "local-demo"}
}

func findTaskIdx(tasks []domain.Task, id string) int {
	for i := range tasks {
		if tasks[i].ID == id {
			return i
		}
	}
	return -1
}

func shortenTitle(trimmedGoal string) string {
	r := []rune(trimmedGoal)
	if len(r) <= 28 {
		return trimmedGoal
	}
	return string(r[:28]) + "…"
}

func slugify(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if r == ' ' || r == '-' || r == '_' {
			b.WriteByte('-')
		}
	}
	res := strings.Trim(b.String(), "-")
	if res == "" {
		return fmt.Sprintf("emp-%d", time.Now().Unix()%10000)
	}
	return res
}
