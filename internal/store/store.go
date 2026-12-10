package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/SkyMythos-ai/skybot/internal/domain"
)

const StateFileName = "state.json"

// Store manages atomic JSON state persistence under SKYBOT_HOME.
type Store struct {
	mu      sync.RWMutex
	homeDir string
	state   domain.State
}

// ResolveHome returns SOLIR_HOME or SKYBOT_HOME if set, otherwise ~/.solir
// (falling back to ~/.skybot if an existing legacy directory is present).
func ResolveHome() (string, error) {
	if env := os.Getenv("SOLIR_HOME"); env != "" {
		return env, nil
	}
	if env := os.Getenv("SKYBOT_HOME"); env != "" {
		return env, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	legacy := filepath.Join(home, ".skybot")
	if _, err := os.Stat(legacy); err == nil {
		return legacy, nil
	}
	return filepath.Join(home, ".solir"), nil
}

// Open initializes or loads the local SkyBot store from homeDir.
func Open(homeDir string) (*Store, error) {
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{homeDir: homeDir}
	statePath := filepath.Join(homeDir, StateFileName)
	data, err := os.ReadFile(statePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.state = defaultState(time.Now().UTC())
			if saveErr := s.saveLocked(); saveErr != nil {
				return nil, saveErr
			}
			return s, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(data, &s.state); err != nil {
		return nil, err
	}
	return s, nil
}

// HomeDir returns the resolved data directory path.
func (s *Store) HomeDir() string {
	return s.homeDir
}

// Snapshot returns a deep copy of the current workspace state.
func (s *Store) Snapshot() domain.State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	raw, _ := json.Marshal(s.state)
	var out domain.State
	_ = json.Unmarshal(raw, &out)
	return out
}

// Update mutates the persisted state inside an exclusive lock and writes atomically.
func (s *Store) Update(fn func(*domain.State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, _ := json.Marshal(s.state)
	var draft domain.State
	_ = json.Unmarshal(raw, &draft)
	if err := fn(&draft); err != nil {
		return err
	}
	s.state = draft
	return s.saveLocked()
}

func (s *Store) saveLocked() error {
	payload, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	target := filepath.Join(s.homeDir, StateFileName)
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, payload, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}

func defaultState(now time.Time) domain.State {
	return domain.State{
		Employees: []domain.Employee{
			{
				ID:             "backend-engineer",
				Name:           "后端研发专员",
				Role:           "Backend & API Engineer",
				Description:    "负责接口实现、重构、单元测试与变更提交准备",
				Specialties:    []string{"golang", "api", "后端", "接口", "订单", "结算", "重构", "开发", "测试"},
				DefaultModelID: "local-demo",
				Skills: []domain.Skill{
					{
						ID:          "skill-safe-migration",
						Name:        "接口变更前先核对兼容契约与回归测试",
						WhenToUse:   "修改核心交易或接口字段前",
						Steps:       []string{"定位受影响调用方", "补充边界回归单测", "提交前生成变更影响摘要"},
						ConfirmedAt: now,
					},
				},
				CompletedCount: 2,
				CreatedAt:      now,
			},
			{
				ID:             "code-reviewer",
				Name:           "质量与规范审查专员",
				Role:           "Code & Architecture Reviewer",
				Description:    "负责代码审查、安全风险扫描、规范对齐与门禁验收",
				Specialties:    []string{"review", "审查", "规范", "安全", "门禁", "漏洞", "质量"},
				DefaultModelID: "local-demo",
				Skills:         []domain.Skill{},
				CompletedCount: 1,
				CreatedAt:      now,
			},
			{
				ID:             "ops-analyst",
				Name:           "运维与业务分析专员",
				Role:           "Ops & Business Analyst",
				Description:    "负责告警根因排查、日报核对、文档整理与跨群协作",
				Specialties:    []string{"告警", "故障", "运维", "日志", "日报", "报表", "核对", "文档", "分析", "ops"},
				DefaultModelID: "local-demo",
				Skills:         []domain.Skill{},
				CompletedCount: 1,
				CreatedAt:      now,
			},
		},
		Models: []domain.ModelProfile{
			{
				ID:        "local-demo",
				Name:      "Local Demo (Zero-Config)",
				Provider:  "local-demo",
				BaseURL:   "builtin://local-demo",
				ModelID:   "skybot-demo-v1",
				IsDefault: true,
			},
			{
				ID:        "deepseek-chat",
				Name:      "DeepSeek V3 (OpenAI-Compatible)",
				Provider:  "openai-compatible",
				BaseURL:   "https://api.deepseek.com/v1",
				ModelID:   "deepseek-chat",
				APIKeyEnv: "DEEPSEEK_API_KEY",
			},
			{
				ID:        "qwen-plus",
				Name:      "Qwen Plus (DashScope Compatible)",
				Provider:  "openai-compatible",
				BaseURL:   "https://dashscope.aliyuncs.com/compatible-mode/v1",
				ModelID:   "qwen-plus",
				APIKeyEnv: "DASHSCOPE_API_KEY",
			},
			{
				ID:        "ollama-local",
				Name:      "Ollama Local (qwen2.5-coder)",
				Provider:  "openai-compatible",
				BaseURL:   "http://127.0.0.1:11434/v1",
				ModelID:   "qwen2.5-coder:14b",
				APIKeyEnv: "",
			},
		},
		IMAdapters: []domain.IMAdapterConfig{
			{ID: "feishu", Name: "飞书 / Lark", Enabled: true, WebhookHint: "POST /api/v1/im/webhook/feishu", DefaultRoom: "研发交付协作群"},
			{ID: "dingtalk", Name: "钉钉 DingTalk", Enabled: true, WebhookHint: "POST /api/v1/im/webhook/dingtalk", DefaultRoom: "产研敏捷交付群"},
			{ID: "wecom", Name: "企业微信 WeCom", Enabled: true, WebhookHint: "POST /api/v1/im/webhook/wecom", DefaultRoom: "线上运维值守群"},
			{ID: "slack", Name: "Slack", Enabled: true, WebhookHint: "POST /api/v1/im/webhook/slack", DefaultRoom: "#engineering-skybot"},
		},
		Tasks:    []domain.Task{},
		IMEvents: []domain.IMEvent{},
	}
}
