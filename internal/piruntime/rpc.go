package piruntime

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	maxRPCLineBytes   = 12 << 20
	handshakeTimeout  = 30 * time.Second
	defaultCmdTimeout = 30 * time.Second
)

// StartConfig configures a long-lived `pi --mode rpc` subprocess.
type StartConfig struct {
	NodePath      string
	PiCLIPath     string
	ExtensionPath string
	PromptPath    string
	SessionDir    string
	SessionFile   string
	Model         string
	Provider      string
	Cwd           string
	Env           map[string]string
	BridgeURL     string
	BridgeToken   string
	OnEvent       func(Event)
}

// Event represents a decoded JSONL record emitted by Pi RPC stdout.
type Event struct {
	Type                  string          `json:"type"`
	ID                    string          `json:"id,omitempty"`
	Command               string          `json:"command,omitempty"`
	Success               bool            `json:"success,omitempty"`
	Error                 string          `json:"error,omitempty"`
	Data                  json.RawMessage `json:"data,omitempty"`
	Method                string          `json:"method,omitempty"`
	Message               json.RawMessage `json:"message,omitempty"`
	AssistantMessageEvent json.RawMessage `json:"assistantMessageEvent,omitempty"`
	ToolCallID            string          `json:"toolCallId,omitempty"`
	ToolName              string          `json:"toolName,omitempty"`
	Args                  json.RawMessage `json:"args,omitempty"`
	PartialResult         json.RawMessage `json:"partialResult,omitempty"`
	Result                json.RawMessage `json:"result,omitempty"`
	IsError               bool            `json:"isError,omitempty"`
	Raw                   json.RawMessage `json:"-"`
}

// StateSnapshot holds key fields returned by Pi's `get_state` command.
type StateSnapshot struct {
	SessionID           string     `json:"sessionId"`
	SessionFile         string     `json:"sessionFile,omitempty"`
	IsStreaming         bool       `json:"isStreaming"`
	IsCompacting        bool       `json:"isCompacting"`
	PendingMessageCount int        `json:"pendingMessageCount"`
	ThinkingLevel       string     `json:"thinkingLevel,omitempty"`
	Model               *ModelInfo `json:"model,omitempty"`
}

// ModelInfo describes a model reported by Pi RPC.
type ModelInfo struct {
	Provider      string `json:"provider"`
	ID            string `json:"id"`
	Name          string `json:"name,omitempty"`
	ContextWindow int    `json:"contextWindow,omitempty"`
}

type rpcResponse struct {
	Success bool
	Error   string
	Data    json.RawMessage
}

type settlementState struct {
	done         chan struct{}
	agentStarted bool
	settled      bool
	err          error
}

type stderrRing struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (r *stderrRing) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.buf.Write(p)
	if r.buf.Len() > 4096 {
		b := r.buf.Bytes()
		r.buf.Reset()
		r.buf.Write(b[len(b)-4096:])
	}
	return len(p), nil
}

func (r *stderrRing) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.TrimSpace(r.buf.String())
}

// Client manages a `pi --mode rpc` subprocess over strict LF JSONL.
type Client struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	stderr  *stderrRing
	onEvent func(Event)

	writeMu sync.Mutex
	seq     atomic.Uint64

	pendingMu sync.Mutex
	pending   map[string]chan rpcResponse

	settleMu sync.Mutex
	settle   *settlementState

	readyOnce sync.Once
	readyCh   chan struct{}
	doneCh    chan struct{}

	failMu  sync.Mutex
	failErr error
	closing atomic.Bool
}

// validatedStartConfig is parsed once at StartClient L0 so command/arg/env builders trust normalized paths.
type validatedStartConfig struct {
	nodePath      string
	piCLIPath     string
	usesNode      bool
	extensionPath string
	promptPath    string
	sessionDir    string
	sessionFile   string
	model         string
	provider      string
	cwd           string
	env           map[string]string
	bridgeURL     string
	bridgeToken   string
	onEvent       func(Event)
}

func parseStartConfig(cfg StartConfig) (validatedStartConfig, error) {
	piCLIPath := strings.TrimSpace(cfg.PiCLIPath)
	if piCLIPath == "" {
		return validatedStartConfig{}, errors.New("pi cli path is required")
	}
	nodePath := strings.TrimSpace(cfg.NodePath)
	usesNode := strings.HasSuffix(piCLIPath, ".js") || strings.HasSuffix(piCLIPath, ".mjs")
	if usesNode && nodePath == "" {
		return validatedStartConfig{}, errors.New("node binary is required for js pi cli")
	}
	return validatedStartConfig{
		nodePath:      nodePath,
		piCLIPath:     piCLIPath,
		usesNode:      usesNode,
		extensionPath: strings.TrimSpace(cfg.ExtensionPath),
		promptPath:    strings.TrimSpace(cfg.PromptPath),
		sessionDir:    strings.TrimSpace(cfg.SessionDir),
		sessionFile:   strings.TrimSpace(cfg.SessionFile),
		model:         strings.TrimSpace(cfg.Model),
		provider:      strings.TrimSpace(cfg.Provider),
		cwd:           strings.TrimSpace(cfg.Cwd),
		env:           cfg.Env,
		bridgeURL:     strings.TrimSpace(cfg.BridgeURL),
		bridgeToken:   strings.TrimSpace(cfg.BridgeToken),
		onEvent:       cfg.OnEvent,
	}, nil
}

// StartClient launches `pi --mode rpc` and waits for the coordinator extension handshake.
func StartClient(ctx context.Context, cfg StartConfig) (*Client, error) {
	parsed, err := parseStartConfig(cfg)
	if err != nil {
		return nil, err
	}
	cmd := buildPiCommand(parsed)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	errRing := &stderrRing{}
	cmd.Stderr = errRing

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start pi rpc: %w", err)
	}
	c := &Client{
		cmd:     cmd,
		stdin:   stdin,
		stderr:  errRing,
		onEvent: parsed.onEvent,
		pending: make(map[string]chan rpcResponse),
		readyCh: make(chan struct{}),
		doneCh:  make(chan struct{}),
	}
	go c.readLoop(stdout)
	go c.waitLoop()

	if err := c.awaitHandshake(ctx, errRing); err != nil {
		return nil, err
	}
	return c, nil
}

func buildPiCommand(cfg validatedStartConfig) *exec.Cmd {
	args := buildPiArgs(cfg)
	var cmd *exec.Cmd
	if cfg.usesNode {
		cmd = exec.Command(cfg.nodePath, append([]string{cfg.piCLIPath}, args...)...)
	} else {
		cmd = exec.Command(cfg.piCLIPath, args...)
	}
	if cfg.cwd != "" {
		cmd.Dir = cfg.cwd
	}
	cmd.Env = buildPiEnv(cmd.Environ(), cfg)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd
}

func buildPiArgs(cfg validatedStartConfig) []string {
	args := []string{"--mode", "rpc", "--no-extensions", "--no-mcp", "--tools", "read,grep,find,ls"}
	pairs := [][2]string{
		{"--extension", cfg.extensionPath},
		{"--session-dir", cfg.sessionDir},
		{"--session", cfg.sessionFile},
		{"--append-system-prompt", cfg.promptPath},
		{"--model", cfg.model},
		{"--provider", cfg.provider},
	}
	for _, p := range pairs {
		if p[1] != "" {
			args = append(args, p[0], p[1])
		}
	}
	return args
}

func buildPiEnv(base []string, cfg validatedStartConfig) []string {
	env := append([]string(nil), base...)
	for k, v := range cfg.env {
		env = setEnvVar(env, k, v)
	}
	if cfg.bridgeURL != "" {
		env = setEnvVar(env, "SKYBOT_PI_BRIDGE_URL", cfg.bridgeURL)
	}
	if cfg.bridgeToken != "" {
		env = setEnvVar(env, "SKYBOT_PI_BRIDGE_TOKEN", cfg.bridgeToken)
	}
	return env
}

func (c *Client) awaitHandshake(ctx context.Context, errRing *stderrRing) error {
	hCtx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	select {
	case <-c.readyCh:
		if err := c.AliveErr(); err != nil {
			_ = c.Close()
			return err
		}
		return nil
	case <-c.doneCh:
		msg := errRing.String()
		if err := c.AliveErr(); err != nil {
			if msg != "" {
				return fmt.Errorf("%w (%s)", err, msg)
			}
			return err
		}
		return fmt.Errorf("pi rpc exited before handshake (%s)", msg)
	case <-hCtx.Done():
		_ = c.Close()
		msg := errRing.String()
		if msg != "" {
			return fmt.Errorf("pi rpc handshake timeout: %w (%s)", hCtx.Err(), msg)
		}
		return fmt.Errorf("pi rpc handshake timeout: %w", hCtx.Err())
	}
}

func (c *Client) readLoop(r io.Reader) {
	reader := bufio.NewReaderSize(r, 64*1024)
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > maxRPCLineBytes {
			c.fail(errors.New("PI_RPC_RESPONSE_TOO_LARGE"))
			return
		}
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) > 0 {
			var ev Event
			if uErr := json.Unmarshal(trimmed, &ev); uErr != nil {
				c.fail(fmt.Errorf("PI_RPC_INVALID_JSON: %w", uErr))
				return
			}
			ev.Raw = append(json.RawMessage(nil), trimmed...)
			c.handleRecord(ev)
		}
		if err != nil {
			if !errors.Is(err, io.EOF) && !c.closing.Load() {
				c.fail(fmt.Errorf("PI_RPC_READ_FAILED: %w", err))
			}
			return
		}
	}
}

func (c *Client) waitLoop() {
	err := c.cmd.Wait()
	if !c.closing.Load() {
		if err != nil {
			c.fail(fmt.Errorf("PI_CLI_EXITED: %w", err))
		} else {
			c.fail(errors.New("PI_CLI_EXITED"))
		}
	}
	close(c.doneCh)
}

func (c *Client) handleRecord(ev Event) {
	switch ev.Type {
	case "response":
		c.handleRPCResponse(ev)
		return
	case "extension_error":
		c.fail(errors.New("PI_CLI_EXTENSION_FAILED"))
		return
	case "extension_ui_request":
		c.handleExtensionUIRequest(ev)
		return
	case "agent_start":
		c.markAgentStarted()
	}
	if c.onEvent != nil {
		c.onEvent(ev)
	}
	if ev.Type == "agent_settled" {
		c.resolveSettle(nil)
	}
}

func (c *Client) handleRPCResponse(ev Event) {
	if ev.ID == "" {
		return
	}
	c.pendingMu.Lock()
	ch, ok := c.pending[ev.ID]
	if ok {
		delete(c.pending, ev.ID)
	}
	c.pendingMu.Unlock()
	if ok {
		ch <- rpcResponse{Success: ev.Success, Error: ev.Error, Data: ev.Data}
	}
}

func (c *Client) handleExtensionUIRequest(ev Event) {
	if ev.Method == "notify" {
		var msg string
		if json.Unmarshal(ev.Message, &msg) == nil && msg == "skybot_pi_bridge_ready" {
			c.readyOnce.Do(func() { close(c.readyCh) })
		}
		return
	}
	if ev.ID != "" && !isFireAndForgetUIMethod(ev.Method) {
		_ = c.writeJSON(map[string]any{
			"type":      "extension_ui_response",
			"id":        ev.ID,
			"cancelled": true,
		})
	}
}

func (c *Client) markAgentStarted() {
	c.settleMu.Lock()
	if c.settle != nil {
		c.settle.agentStarted = true
	}
	c.settleMu.Unlock()
}

func isFireAndForgetUIMethod(method string) bool {
	switch method {
	case "notify", "setStatus", "setWidget", "setTitle", "set_editor_text":
		return true
	default:
		return false
	}
}

func (c *Client) resolveSettle(err error) {
	c.settleMu.Lock()
	st := c.settle
	if st == nil || st.settled {
		c.settleMu.Unlock()
		return
	}
	st.settled = true
	st.err = err
	close(st.done)
	c.settleMu.Unlock()
}

func (c *Client) fail(err error) {
	if err == nil {
		return
	}
	c.failMu.Lock()
	if c.failErr == nil {
		c.failErr = err
	}
	first := c.failErr
	c.failMu.Unlock()

	c.pendingMu.Lock()
	for id, ch := range c.pending {
		delete(c.pending, id)
		ch <- rpcResponse{Success: false, Error: first.Error()}
	}
	c.pendingMu.Unlock()
	c.resolveSettle(first)
}

// AliveErr returns any fatal subprocess error or nil if the RPC process is healthy.
func (c *Client) AliveErr() error {
	c.failMu.Lock()
	defer c.failMu.Unlock()
	if c.failErr != nil {
		return c.failErr
	}
	if c.closing.Load() {
		return errors.New("PI_CLI_CLOSED")
	}
	return nil
}

// IsRunning reports whether a prompt turn is currently executing inside Pi.
func (c *Client) IsRunning() bool {
	if c.AliveErr() != nil {
		return false
	}
	c.settleMu.Lock()
	defer c.settleMu.Unlock()
	return c.settle != nil && !c.settle.settled
}

func (c *Client) writeJSON(v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_, err = c.stdin.Write(raw)
	return err
}

// Command sends one RPC command and waits for its correlated response.
func (c *Client) Command(ctx context.Context, cmdType string, fields map[string]any) (json.RawMessage, error) {
	if err := c.AliveErr(); err != nil {
		return nil, err
	}
	id := fmt.Sprintf("skybot-%d", c.seq.Add(1))
	payload := make(map[string]any, len(fields)+2)
	maps.Copy(payload, fields)
	payload["type"] = cmdType
	payload["id"] = id

	respCh := make(chan rpcResponse, 1)
	c.pendingMu.Lock()
	c.pending[id] = respCh
	c.pendingMu.Unlock()

	if err := c.writeJSON(payload); err != nil {
		c.pendingMu.Lock()
		delete(c.pending, id)
		c.pendingMu.Unlock()
		c.fail(fmt.Errorf("PI_RPC_WRITE_FAILED: %w", err))
		return nil, err
	}

	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultCmdTimeout)
		defer cancel()
	}

	select {
	case resp := <-respCh:
		if !resp.Success {
			if resp.Error != "" {
				return nil, fmt.Errorf("PI_RPC_FAILED:%s: %s", cmdType, resp.Error)
			}
			return nil, fmt.Errorf("PI_RPC_FAILED:%s", cmdType)
		}
		return resp.Data, nil
	case <-ctx.Done():
		c.pendingMu.Lock()
		delete(c.pending, id)
		c.pendingMu.Unlock()
		return nil, fmt.Errorf("PI_RPC_TIMEOUT:%s: %w", cmdType, ctx.Err())
	}
}

// GetState queries Pi's current session state.
func (c *Client) GetState(ctx context.Context) (StateSnapshot, error) {
	data, err := c.Command(ctx, "get_state", nil)
	if err != nil {
		return StateSnapshot{}, err
	}
	var st StateSnapshot
	if err := json.Unmarshal(data, &st); err != nil {
		return StateSnapshot{}, err
	}
	return st, nil
}

// GetAvailableModels returns the models configured inside Pi.
func (c *Client) GetAvailableModels(ctx context.Context) ([]ModelInfo, error) {
	data, err := c.Command(ctx, "get_available_models", nil)
	if err != nil {
		return nil, err
	}
	var res struct {
		Models []ModelInfo `json:"models"`
	}
	if err := json.Unmarshal(data, &res); err != nil {
		return nil, err
	}
	return res.Models, nil
}

// Prompt starts a turn on an idle Pi session and blocks until `agent_settled` or cancellation.
func (c *Client) Prompt(ctx context.Context, message string) error {
	st, err := c.beginPromptSettlement()
	if err != nil {
		return err
	}
	defer c.clearPromptSettlement(st)

	data, err := c.Command(ctx, "prompt", map[string]any{"message": message})
	if err != nil {
		c.resolveSettle(err)
		return err
	}
	if isHandledPromptAck(data) {
		c.resolveSettle(nil)
		return nil
	}
	c.settleIfAlreadyIdle(ctx, st)

	select {
	case <-st.done:
		if st.err != nil {
			return st.err
		}
		return c.AliveErr()
	case <-ctx.Done():
		_ = c.Abort(context.WithoutCancel(ctx))
		return ctx.Err()
	}
}

func (c *Client) beginPromptSettlement() (*settlementState, error) {
	if err := c.AliveErr(); err != nil {
		return nil, err
	}
	st := &settlementState{done: make(chan struct{})}
	c.settleMu.Lock()
	defer c.settleMu.Unlock()
	if c.settle != nil && !c.settle.settled {
		return nil, errors.New("PI_PROMPT_ALREADY_RUNNING")
	}
	c.settle = st
	return st, nil
}

func (c *Client) clearPromptSettlement(st *settlementState) {
	c.settleMu.Lock()
	if c.settle == st {
		c.settle = nil
	}
	c.settleMu.Unlock()
}

func isHandledPromptAck(data json.RawMessage) bool {
	var promptAck struct {
		Disposition string `json:"disposition"`
	}
	return json.Unmarshal(data, &promptAck) == nil && promptAck.Disposition == "handled"
}

func (c *Client) settleIfAlreadyIdle(ctx context.Context, st *settlementState) {
	c.settleMu.Lock()
	started := st.agentStarted
	c.settleMu.Unlock()
	if started {
		return
	}
	snap, sErr := c.GetState(ctx)
	if sErr == nil && !snap.IsStreaming && !snap.IsCompacting && snap.PendingMessageCount == 0 {
		c.resolveSettle(nil)
	}
}

// Steer injects mid-run steering input while a Pi prompt is running.
func (c *Client) Steer(ctx context.Context, message string) error {
	if !c.IsRunning() {
		return errors.New("PI_STEERING_NOT_RUNNING")
	}
	_, err := c.Command(ctx, "steer", map[string]any{"message": message})
	return err
}

// Abort cancels the currently executing Pi turn.
func (c *Client) Abort(ctx context.Context) error {
	if err := c.AliveErr(); err != nil {
		return nil
	}
	_, err := c.Command(ctx, "abort", nil)
	return err
}

// Close gracefully shuts down the Pi RPC child process group without leaving orphans.
func (c *Client) Close() error {
	if c == nil {
		return nil
	}
	c.closing.Store(true)
	c.fail(errors.New("PI_CLI_CLOSED"))

	c.writeMu.Lock()
	if c.stdin != nil {
		_ = c.stdin.Close()
	}
	c.writeMu.Unlock()

	if c.cmd != nil && c.cmd.Process != nil {
		_ = syscall.Kill(-c.cmd.Process.Pid, syscall.SIGTERM)
		select {
		case <-c.doneCh:
		case <-time.After(1500 * time.Millisecond):
			_ = syscall.Kill(-c.cmd.Process.Pid, syscall.SIGKILL)
			select {
			case <-c.doneCh:
			case <-time.After(500 * time.Millisecond):
			}
		}
	}
	return nil
}

func setEnvVar(env []string, key, val string) []string {
	prefix := key + "="
	for i, item := range env {
		if strings.HasPrefix(item, prefix) {
			env[i] = prefix + val
			return env
		}
	}
	return append(env, prefix+val)
}
