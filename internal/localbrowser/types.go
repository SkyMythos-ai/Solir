package localbrowser

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"
)

const (
	ModeEmbedded = "embedded"
	ModeAttach   = "attach"
	ModeIsolated = "isolated"
)

// ActionInput describes one browser automation command compatible with fusion-harness CDP / embedded WKWebView contracts.
type ActionInput struct {
	Action     string   `json:"action"`
	TargetID   string   `json:"targetId,omitempty"`
	URL        string   `json:"url,omitempty"`
	Ref        string   `json:"ref,omitempty"`
	Selector   string   `json:"selector,omitempty"`
	Role       string   `json:"role,omitempty"`
	Name       string   `json:"name,omitempty"`
	Text       string   `json:"text,omitempty"`
	Key        string   `json:"key,omitempty"`
	X          *float64 `json:"x,omitempty"`
	Y          *float64 `json:"y,omitempty"`
	DeltaX     float64  `json:"deltaX,omitempty"`
	DeltaY     float64  `json:"deltaY,omitempty"`
	Screenshot bool     `json:"screenshot,omitempty"`
}

// TabInfo describes a page tab in either the embedded WKWebView or local Chrome.
type TabInfo struct {
	TargetID string `json:"targetId"`
	Title    string `json:"title,omitempty"`
	URL      string `json:"url"`
}

// ActionResult is the compact structured result returned by browser actions.
type ActionResult struct {
	Action     string    `json:"action"`
	TargetID   string    `json:"targetId,omitempty"`
	URL        string    `json:"url,omitempty"`
	Title      string    `json:"title,omitempty"`
	SnapshotID string    `json:"snapshotId,omitempty"`
	Snapshot   string    `json:"snapshot,omitempty"`
	Screenshot string    `json:"screenshot,omitempty"`
	MIMEType   string    `json:"mimeType,omitempty"`
	Tabs       []TabInfo `json:"tabs,omitempty"`
	Error      string    `json:"error,omitempty"`
}

// TraceEntry records a single browser action execution in the live trace ring buffer.
type TraceEntry struct {
	ID        string    `json:"id"`
	Timestamp time.Time `json:"timestamp"`
	Mode      string    `json:"mode"`
	ProjectID string    `json:"projectId,omitempty"`
	Action    string    `json:"action"`
	Summary   string    `json:"summary"`
	URL       string    `json:"url,omitempty"`
	Title     string    `json:"title,omitempty"`
	IsError   bool      `json:"isError,omitempty"`
	Error     string    `json:"error,omitempty"`
}

// Status describes the current browser engine state exposed to the desktop UI.
type Status struct {
	Mode               string       `json:"mode"`
	AgentControl       bool         `json:"agentControl"`
	EmbeddedConnected  bool         `json:"embeddedConnected"`
	AttachAvailable    bool         `json:"attachAvailable"`
	IsolatedRunning    bool         `json:"isolatedRunning"`
	ChromeFound        bool         `json:"chromeFound"`
	ChromePath         string       `json:"chromePath,omitempty"`
	Tabs               []TabInfo    `json:"tabs"`
	LatestScreenshotAt *time.Time   `json:"latestScreenshotAt,omitempty"`
	Trace              []TraceEntry `json:"trace"`
	SetupHint          string       `json:"setupHint,omitempty"`
}

// CommandEnvelope wraps a command dispatched over SSE to the embedded WKWebView host.
type CommandEnvelope struct {
	ID        string      `json:"id"`
	ProjectID string      `json:"projectId,omitempty"`
	Input     ActionInput `json:"input"`
	CreatedAt time.Time   `json:"createdAt"`
}

// BrowserEvent is pushed over SSE to keep the desktop UI synchronized with agent browser actions.
type BrowserEvent struct {
	Type    string           `json:"type"` // "browser_command" | "browser_trace" | "browser_status"
	Command *CommandEnvelope `json:"command,omitempty"`
	Trace   *TraceEntry      `json:"trace,omitempty"`
	Status  *Status          `json:"status,omitempty"`
}

// NormalizeMode coerces an unknown mode string to ModeEmbedded.
func NormalizeMode(mode string) string {
	switch strings.TrimSpace(strings.ToLower(mode)) {
	case ModeAttach:
		return ModeAttach
	case ModeIsolated:
		return ModeIsolated
	default:
		return ModeEmbedded
	}
}

type viewportPoint struct {
	x float64
	y float64
}

// validatedActionInput is the parsed, normalized L0 representation of ActionInput.
// Inner L2/L3 execution helpers accept this unexported type and trust its invariants.
type validatedActionInput struct {
	raw   ActionInput
	point *viewportPoint
}

func (v validatedActionInput) hasTarget() bool {
	return v.raw.Ref != "" || v.raw.Selector != "" || v.raw.Role != "" || v.raw.Name != "" || v.point != nil
}

// ValidateActionInput validates the shared browser action contract.
func ValidateActionInput(in ActionInput) error {
	_, err := parseActionInput(in)
	return err
}

func parseActionInput(in ActionInput) (validatedActionInput, error) {
	pt, err := parseViewportAndScroll(in)
	if err != nil {
		return validatedActionInput{}, err
	}
	norm := ActionInput{
		Action:     strings.TrimSpace(in.Action),
		TargetID:   strings.TrimSpace(in.TargetID),
		URL:        strings.TrimSpace(in.URL),
		Ref:        strings.TrimSpace(in.Ref),
		Selector:   strings.TrimSpace(in.Selector),
		Role:       strings.TrimSpace(in.Role),
		Name:       strings.TrimSpace(in.Name),
		Text:       in.Text,
		Key:        strings.TrimSpace(in.Key),
		X:          in.X,
		Y:          in.Y,
		DeltaX:     in.DeltaX,
		DeltaY:     in.DeltaY,
		Screenshot: in.Screenshot,
	}
	parsed := validatedActionInput{raw: norm, point: pt}
	switch norm.Action {
	case "tabs", "observe", "screenshot", "type":
		return parsed, nil
	case "navigate":
		if err := validateNavigateURL(norm.URL); err != nil {
			return validatedActionInput{}, err
		}
		return parsed, nil
	case "click":
		if !parsed.hasTarget() {
			return validatedActionInput{}, errors.New("click requires ref, selector, role+name, or x/y")
		}
		return parsed, nil
	case "key":
		if norm.Key == "" {
			return validatedActionInput{}, errors.New("key requires non-empty key name")
		}
		return parsed, nil
	case "scroll":
		if norm.DeltaX == 0 && norm.DeltaY == 0 {
			return validatedActionInput{}, errors.New("scroll requires non-zero deltaX or deltaY")
		}
		return parsed, nil
	default:
		return validatedActionInput{}, fmt.Errorf("unsupported browser action: %s", norm.Action)
	}
}

func parseViewportAndScroll(in ActionInput) (*viewportPoint, error) {
	if (in.X == nil) != (in.Y == nil) {
		return nil, errors.New("x and y must both be provided")
	}
	var pt *viewportPoint
	if in.X != nil {
		if !finite(*in.X) || !finite(*in.Y) || *in.X < 0 || *in.Y < 0 {
			return nil, errors.New("invalid viewport coordinates")
		}
		pt = &viewportPoint{x: *in.X, y: *in.Y}
	}
	if !finite(in.DeltaX) || !finite(in.DeltaY) || math.Abs(in.DeltaX) > 10000 || math.Abs(in.DeltaY) > 10000 {
		return nil, errors.New("invalid scroll delta")
	}
	return pt, nil
}

func validateNavigateURL(trimmedURL string) error {
	if trimmedURL == "about:blank" {
		return nil
	}
	parsed, err := url.Parse(trimmedURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
		return errors.New("navigate requires valid http:// or https:// url")
	}
	return nil
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
