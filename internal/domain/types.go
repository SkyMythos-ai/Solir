package domain

import "time"

// TaskStatus represents the lifecycle state of a supervised task.
type TaskStatus string

const (
	TaskRunning         TaskStatus = "running"
	TaskWaitingApproval TaskStatus = "waiting_approval"
	TaskCompleted       TaskStatus = "completed"
	TaskRejected        TaskStatus = "rejected"
)

// Skill is a reusable operational capability confirmed by the user and bound to an Employee.
type Skill struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	WhenToUse    string    `json:"whenToUse"`
	Steps        []string  `json:"steps"`
	SourceTaskID string    `json:"sourceTaskId,omitempty"`
	ConfirmedAt  time.Time `json:"confirmedAt"`
}

// SkillCandidate is distilled after task completion and awaits explicit user confirmation.
type SkillCandidate struct {
	Name      string   `json:"name"`
	WhenToUse string   `json:"whenToUse"`
	Steps     []string `json:"steps"`
	Confirmed bool     `json:"confirmed"`
}

// Employee represents a specialized digital colleague coordinated by SkyBot.
type Employee struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Role           string    `json:"role"`
	Description    string    `json:"description"`
	Specialties    []string  `json:"specialties"`
	DefaultModelID string    `json:"defaultModelId"`
	Skills         []Skill   `json:"skills"`
	CompletedCount int       `json:"completedCount"`
	CreatedAt      time.Time `json:"createdAt"`
}

// Approval represents a high-risk action awaiting human confirmation.
type Approval struct {
	Action      string     `json:"action"`
	ImpactScope string     `json:"impactScope"`
	Channel     string     `json:"channel"`
	DecidedBy   string     `json:"decidedBy,omitempty"`
	Decision    string     `json:"decision,omitempty"`
	Comment     string     `json:"comment,omitempty"`
	DecidedAt   *time.Time `json:"decidedAt,omitempty"`
}

// Task captures one goal routed by SkyBot to an Employee.
type Task struct {
	ID             string          `json:"id"`
	Title          string          `json:"title"`
	Goal           string          `json:"goal"`
	Source         string          `json:"source"`
	EmployeeID     string          `json:"employeeId"`
	EmployeeName   string          `json:"employeeName"`
	ModelID        string          `json:"modelId"`
	Status         TaskStatus      `json:"status"`
	Logs           []string        `json:"logs"`
	Approval       *Approval       `json:"approval,omitempty"`
	ResultSummary  string          `json:"resultSummary,omitempty"`
	SkillCandidate *SkillCandidate `json:"skillCandidate,omitempty"`
	CreatedAt      time.Time       `json:"createdAt"`
	UpdatedAt      time.Time       `json:"updatedAt"`
}

// ModelProfile configures an LLM runtime endpoint (local demo or OpenAI-compatible).
type ModelProfile struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Provider  string `json:"provider"`
	BaseURL   string `json:"baseUrl"`
	ModelID   string `json:"modelId"`
	APIKeyEnv string `json:"apiKeyEnv,omitempty"`
	IsDefault bool   `json:"isDefault"`
}

// IMAdapterConfig stores local configuration for an enterprise IM channel.
type IMAdapterConfig struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Enabled     bool   `json:"enabled"`
	WebhookHint string `json:"webhookHint"`
	DefaultRoom string `json:"defaultRoom"`
}

// IMEvent records recent inbound/outbound collaboration events for observability.
type IMEvent struct {
	ID        string    `json:"id"`
	Channel   string    `json:"channel"`
	Direction string    `json:"direction"`
	Sender    string    `json:"sender"`
	Summary   string    `json:"summary"`
	TaskID    string    `json:"taskId,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// State is the persisted local workspace state stored under SKYBOT_HOME.
type State struct {
	Employees  []Employee        `json:"employees"`
	Tasks      []Task            `json:"tasks"`
	Models     []ModelProfile    `json:"models"`
	IMAdapters []IMAdapterConfig `json:"imAdapters"`
	IMEvents   []IMEvent         `json:"imEvents"`
}

// PortableBundle is the cross-edition export format (skybot.bundle/v1).
// Credentials and local secrets are intentionally excluded.
type PortableBundle struct {
	Schema     string    `json:"schema"`
	ExportedAt time.Time `json:"exportedAt"`
	Source     string    `json:"source"`
	Employee   Employee  `json:"employee"`
}
