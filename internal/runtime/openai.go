package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/SkyMythos-ai/skybot/internal/domain"
)

// OpenAICompatible calls any OpenAI-compatible /chat/completions endpoint
// (DeepSeek, DashScope Qwen, OpenAI, local Ollama, etc.) using stdlib net/http.
type OpenAICompatible struct {
	client *http.Client
}

// NewOpenAICompatible constructs a driver with an optional custom http.Client.
func NewOpenAICompatible(client *http.Client) *OpenAICompatible {
	if client == nil {
		client = &http.Client{Timeout: 45 * time.Second}
	}
	return &OpenAICompatible{client: client}
}

type chatCompletionReq struct {
	Model          string              `json:"model"`
	Messages       []chatMessage       `json:"messages"`
	Temperature    float64             `json:"temperature"`
	ResponseFormat *chatResponseFormat `json:"response_format,omitempty"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponseFormat struct {
	Type string `json:"type"`
}

type chatCompletionResp struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

type structuredLLMOutput struct {
	Summary        string   `json:"summary"`
	Steps          []string `json:"steps"`
	NeedsApproval  bool     `json:"needsApproval"`
	ApprovalAction string   `json:"approvalAction"`
	ImpactScope    string   `json:"impactScope"`
	SkillName      string   `json:"skillName"`
	SkillWhenToUse string   `json:"skillWhenToUse"`
	SkillSteps     []string `json:"skillSteps"`
}

func (o *OpenAICompatible) Execute(ctx context.Context, req PlanRequest) (PlanResult, error) {
	apiKey, err := resolveModelAPIKey(req.Profile)
	if err != nil {
		return PlanResult{}, err
	}
	httpReq, err := buildCompletionHTTPRequest(ctx, req, apiKey)
	if err != nil {
		return PlanResult{}, err
	}
	content, err := o.doCompletion(httpReq, req.Profile.ModelID)
	if err != nil {
		return PlanResult{}, err
	}
	return parseCompletionOutput(req, content), nil
}

func resolveModelAPIKey(profile domain.ModelProfile) (string, error) {
	if profile.APIKeyEnv == "" {
		return "", nil
	}
	apiKey := strings.TrimSpace(os.Getenv(profile.APIKeyEnv))
	if apiKey == "" {
		return "", fmt.Errorf("missing environment variable %s for model %s", profile.APIKeyEnv, profile.Name)
	}
	return apiKey, nil
}

func buildCompletionHTTPRequest(ctx context.Context, req PlanRequest, apiKey string) (*http.Request, error) {
	endpoint := strings.TrimRight(req.Profile.BaseURL, "/") + "/chat/completions"
	systemPrompt := fmt.Sprintf(
		"You are %s (%s). Description: %s. Respond strictly in JSON with fields: summary (string), steps (array of strings), needsApproval (bool), approvalAction (string), impactScope (string), skillName (string), skillWhenToUse (string), skillSteps (array of strings).",
		req.Employee.Name, req.Employee.Role, req.Employee.Description,
	)
	payload := chatCompletionReq{
		Model:       req.Profile.ModelID,
		Temperature: 0.2,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: req.Goal},
		},
		ResponseFormat: &chatResponseFormat{Type: "json_object"},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	}
	return httpReq, nil
}

func (o *OpenAICompatible) doCompletion(httpReq *http.Request, modelID string) (string, error) {
	resp, err := o.client.Do(httpReq)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("upstream model HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}
	var parsed chatCompletionResp
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("empty choices returned from model %s", modelID)
	}
	return strings.TrimSpace(parsed.Choices[0].Message.Content), nil
}

func parseCompletionOutput(req PlanRequest, content string) PlanResult {
	var out structuredLLMOutput
	if err := json.Unmarshal([]byte(content), &out); err != nil {
		needs, action, scope := detectHighRisk(req.Goal)
		return PlanResult{
			Logs: []string{
				fmt.Sprintf("[SkyBot] 已通过真实模型 %s 完成推理", req.Profile.ModelID),
				content,
			},
			NeedsApproval:  needs,
			ApprovalAction: action,
			ImpactScope:    scope,
			ResultSummary:  content,
			SkillCandidate: domain.SkillCandidate{
				Name:      summarizeSkillName(req.Goal),
				WhenToUse: fmt.Sprintf("处理与「%s」类似任务时", req.Employee.Role),
				Steps:     []string{"解析目标", "执行模型方案", "人工复核交付"},
			},
		}
	}
	logs := make([]string, 0, len(out.Steps)+1)
	logs = append(logs, fmt.Sprintf("[SkyBot] 已指派给「%s」（真实模型：%s）", req.Employee.Name, req.Profile.ModelID))
	for _, s := range out.Steps {
		logs = append(logs, fmt.Sprintf("[%s] %s", req.Employee.Name, s))
	}
	skillName := out.SkillName
	if skillName == "" {
		skillName = summarizeSkillName(req.Goal)
	}
	skillSteps := out.SkillSteps
	if len(skillSteps) == 0 {
		skillSteps = out.Steps
	}
	return PlanResult{
		Logs:           logs,
		NeedsApproval:  out.NeedsApproval,
		ApprovalAction: out.ApprovalAction,
		ImpactScope:    out.ImpactScope,
		ResultSummary:  out.Summary,
		SkillCandidate: domain.SkillCandidate{
			Name:      skillName,
			WhenToUse: out.SkillWhenToUse,
			Steps:     skillSteps,
		},
	}
}
