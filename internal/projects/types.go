package projects

import "time"

// DiffFile describes a modified or newly added file inside a thread worktree.
type DiffFile struct {
	Path    string `json:"path"`
	Added   int    `json:"added"`
	Deleted int    `json:"deleted"`
	Patch   string `json:"patch,omitempty"`
}

// ExecThread represents an isolated execution thread dispatched by a Project's Pi coordinator (or directly).
type ExecThread struct {
	ID            string     `json:"id"`
	ProjectID     string     `json:"projectId"`
	Title         string     `json:"title"`
	Prompt        string     `json:"prompt"`
	CLI           string     `json:"cli"`
	EmployeeName  string     `json:"employeeName,omitempty"`
	WorktreePath  string     `json:"worktreePath"`
	WorktreeMode  string     `json:"worktreeMode"` // "worktree" | "direct"
	Branch        string     `json:"branch"`
	Status        string     `json:"status"`                // "running" | "done" | "failed" | "stopped"
	ReviewState   string     `json:"reviewState,omitempty"` // "pending_review" | "accepted" | "rejected"
	ReviewComment string     `json:"reviewComment,omitempty"`
	BoardColumn   string     `json:"boardColumn,omitempty"` // "backlog" | "in_progress" | "pending_review" | "done" | "blocked"
	Output        string     `json:"output"`
	DiffSummary   string     `json:"diffSummary,omitempty"`
	DiffFiles     []DiffFile `json:"diffFiles"`
	ExitCode      int        `json:"exitCode"`
	Error         string     `json:"error,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}

// SessionFileEntry represents a file or directory inside a workspace scope (inputs, artifacts, project, worktree).
type SessionFileEntry struct {
	Scope     string    `json:"scope"` // "inputs" | "artifacts" | "project" | "worktree"
	Path      string    `json:"path"`
	Name      string    `json:"name"`
	Kind      string    `json:"kind,omitempty"`      // "file" | "directory"
	MediaType string    `json:"mediaType,omitempty"` // MIME type for files
	Text      bool      `json:"text"`                // true when safe to edit as UTF-8 text
	Revision  string    `json:"revision,omitempty"`  // optimistic concurrency token
	Size      int64     `json:"size"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ProjectDiffResult describes live Git status and file diffs for a project directory or thread worktree.
type ProjectDiffResult struct {
	Branch  string     `json:"branch"`
	Head    string     `json:"head,omitempty"`
	Summary string     `json:"summary"`
	WorkDir string     `json:"workDir"`
	Files   []DiffFile `json:"files"`
}

// ToolCallRecord captures a Pi coordinator tool invocation inside a main-session message.
type ToolCallRecord struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Args    string `json:"args,omitempty"`
	Output  string `json:"output,omitempty"`
	IsError bool   `json:"isError,omitempty"`
	Done    bool   `json:"done"`
}

// ThreadReply represents a sub-thread reply attached to a specific MainMessage.
type ThreadReply struct {
	ID        string    `json:"id"`
	Sender    string    `json:"sender"`
	CLI       string    `json:"cli,omitempty"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"createdAt"`
}

// MainMessage represents a persisted message in a Project's Pi main session.
type MainMessage struct {
	ID        string           `json:"id"`
	Role      string           `json:"role"` // "user" | "assistant" | "system"
	Content   string           `json:"content"`
	Model     string           `json:"model,omitempty"`
	Tools     []ToolCallRecord `json:"tools,omitempty"`
	Replies   []ThreadReply    `json:"replies,omitempty"`
	Error     string           `json:"error,omitempty"`
	CreatedAt time.Time        `json:"createdAt"`
}

// ProjectState captures the persisted threads, main-session history, memory, AGENTS.md, and live Coordinator status of a Project.
type ProjectState struct {
	ProjectID               string        `json:"projectId"`
	ProjectDir              string        `json:"projectDir,omitempty"`
	CoordinatorCLI          string        `json:"coordinatorCli,omitempty"`
	CoordinatorRunning      bool          `json:"coordinatorRunning"`
	CoordinatorSessionID    string        `json:"coordinatorSessionId,omitempty"`
	CoordinatorCapabilities []string      `json:"coordinatorCapabilities,omitempty"`
	PiRunning               bool          `json:"piRunning"`
	PiSessionID             string        `json:"piSessionId,omitempty"`
	PiModel                 string        `json:"piModel,omitempty"`
	MainMessages            []MainMessage `json:"mainMessages"`
	Threads                 []ExecThread  `json:"threads"`
	Memory                  string        `json:"memory,omitempty"`
	AgentsMD                string        `json:"agentsMd,omitempty"`
	ContextStartAt          *time.Time    `json:"contextStartAt,omitempty"`
}

// MainInputRequest triggers or steers/queues the Coordinator session of a Project.
type MainInputRequest struct {
	ProjectID      string   `json:"projectId"`
	ProjectName    string   `json:"projectName"`
	ProjectDir     string   `json:"projectDir"`
	Message        string   `json:"message"`
	CoordinatorCLI string   `json:"coordinatorCli,omitempty"`
	Model          string   `json:"model,omitempty"`
	Effort         string   `json:"effort,omitempty"`
	Provider       string   `json:"provider,omitempty"`
	Attachments    []string `json:"attachments,omitempty"`
	MountedSkills  []string `json:"mountedSkills,omitempty"`
}

// MainInputResult describes whether the message started a new Coordinator turn, steered a Pi turn, or queued a follow-up.
type MainInputResult struct {
	Mode           string `json:"mode"` // "started" | "steered" | "queued"
	CoordinatorCLI string `json:"coordinatorCli,omitempty"`
	SessionID      string `json:"sessionId,omitempty"`
	Model          string `json:"model,omitempty"`
	PiVersion      string `json:"piVersion,omitempty"`
	ProjectID      string `json:"projectId"`
}

// DirectExecRequest runs a local CLI directly on an execution thread.
type DirectExecRequest struct {
	ProjectID     string   `json:"projectId"`
	ProjectDir    string   `json:"projectDir"`
	ThreadID      string   `json:"threadId,omitempty"`
	Title         string   `json:"title,omitempty"`
	Prompt        string   `json:"prompt"`
	CLI           string   `json:"cli,omitempty"`
	EmployeeName  string   `json:"employeeName,omitempty"`
	Async         bool     `json:"async,omitempty"`
	Attachments   []string `json:"attachments,omitempty"`
	MountedSkills []string `json:"mountedSkills,omitempty"`
}

// StreamEvent is pushed to SSE subscribers for real-time main-session & thread updates.
type StreamEvent struct {
	Type       string      `json:"type"` // "text_delta" | "tool_start" | "tool_end" | "turn_done" | "turn_error" | "thread_created" | "thread_updated" | "steer_ack" | "status" | "file_changed" | "artifact_written"
	ProjectID  string      `json:"projectId"`
	MessageID  string      `json:"messageId,omitempty"`
	Delta      string      `json:"delta,omitempty"`
	ToolCallID string      `json:"toolCallId,omitempty"`
	ToolName   string      `json:"toolName,omitempty"`
	Args       string      `json:"args,omitempty"`
	Output     string      `json:"output,omitempty"`
	IsError    bool        `json:"isError,omitempty"`
	Error      string      `json:"error,omitempty"`
	Thread     *ExecThread `json:"thread,omitempty"`
	Timestamp  time.Time   `json:"timestamp"`
}
