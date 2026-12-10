package computeruse

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
)

const fixedPermissionMode = "standard"

// Endpoint describes an active embedded cua-driver daemon owned by the native Desktop Host.
type Endpoint struct {
	Active         bool
	SocketPath     string
	BinaryPath     string
	HostBundleID   string
	PermissionMode string
	Generation     uint64
}

// ImageContent carries a base64-encoded screenshot returned by a cua-driver tool call.
type ImageContent struct {
	Data     string
	MIMEType string
}

// CallResult is the normalized result of invoking a cua-driver MCP tool.
type CallResult struct {
	Tool       string         `json:"tool"`
	IsError    bool           `json:"isError,omitempty"`
	Text       string         `json:"text,omitempty"`
	Structured any            `json:"structuredContent,omitempty"`
	Images     []ImageContent `json:"-"`
}

// Manager coordinates host-owned embedded cua-driver endpoints and lazy stdio MCP proxy sessions.
type Manager struct {
	mu        sync.Mutex
	enabled   bool
	endpoint  Endpoint
	client    *mcpClient
	clientGen uint64
}

// NewManager creates an initially disabled Computer Use manager.
func NewManager() *Manager {
	return &Manager{}
}

// SetEnabled updates whether Computer Use is enabled by Sandbox policy.
// Disabling immediately tears down any active stdio MCP proxy child.
func (m *Manager) SetEnabled(enabled bool) {
	m.mu.Lock()
	m.enabled = enabled
	var toClose *mcpClient
	if !enabled && m.client != nil {
		toClose = m.client
		m.client = nil
		m.clientGen = 0
	}
	m.mu.Unlock()
	if toClose != nil {
		_ = toClose.close()
	}
}

// ApplyHostEndpoint updates the active host-owned cua-driver socket and binary descriptor
// received over the private Desktop Host -> solird stdin channel.
func (m *Manager) ApplyHostEndpoint(ep Endpoint) {
	sock := strings.TrimSpace(ep.SocketPath)
	bin := strings.TrimSpace(ep.BinaryPath)
	bundle := strings.TrimSpace(ep.HostBundleID)

	m.mu.Lock()
	nextGen := m.endpoint.Generation + 1
	if ep.Active && sock != "" && bin != "" {
		m.endpoint = Endpoint{
			Active:         true,
			SocketPath:     sock,
			BinaryPath:     bin,
			HostBundleID:   bundle,
			PermissionMode: fixedPermissionMode,
			Generation:     nextGen,
		}
	} else {
		m.endpoint = Endpoint{
			Active:         false,
			HostBundleID:   bundle,
			PermissionMode: fixedPermissionMode,
			Generation:     nextGen,
		}
	}
	toClose := m.client
	m.client = nil
	m.clientGen = 0
	m.mu.Unlock()

	if toClose != nil {
		_ = toClose.close()
	}
}

// ActiveEndpoint returns the current endpoint only when policy is enabled and host daemon is active.
func (m *Manager) ActiveEndpoint() (Endpoint, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.enabled || !m.endpoint.Active {
		return Endpoint{}, false
	}
	if m.endpoint.SocketPath == "" || m.endpoint.BinaryPath == "" {
		return Endpoint{}, false
	}
	return m.endpoint, true
}

// MCPServerConfig returns an ephemeral MCP server descriptor for external CLI agents.
func (m *Manager) MCPServerConfig() (map[string]any, bool) {
	ep, ok := m.ActiveEndpoint()
	if !ok {
		return nil, false
	}
	env := map[string]string{
		"CUA_DRIVER_EMBEDDED":        "1",
		"CUA_DRIVER_PERMISSION_MODE": fixedPermissionMode,
	}
	if ep.HostBundleID != "" {
		env["CUA_DRIVER_HOST_BUNDLE_ID"] = ep.HostBundleID
	}
	return map[string]any{
		"command": ep.BinaryPath,
		"args":    mcpProxyArgs(ep),
		"env":     env,
	}, true
}

// ListTools queries the embedded cua-driver MCP server for available tools.
func (m *Manager) ListTools(ctx context.Context) (json.RawMessage, error) {
	client, err := m.ensureClient(ctx)
	if err != nil {
		return nil, err
	}
	res, err := client.listTools(ctx)
	if err != nil {
		m.resetBrokenClient(client)
		return nil, err
	}
	return res, nil
}

// CallTool invokes a named cua-driver MCP tool with JSON arguments.
func (m *Manager) CallTool(ctx context.Context, tool string, args map[string]any) (CallResult, error) {
	cleanTool := strings.TrimSpace(tool)
	if cleanTool == "" {
		return CallResult{}, errors.New("computer_use tool name is required")
	}
	client, err := m.ensureClient(ctx)
	if err != nil {
		return CallResult{}, err
	}
	res, err := client.callTool(ctx, cleanTool, args)
	if err != nil {
		m.resetBrokenClient(client)
		return CallResult{}, err
	}
	return res, nil
}

// Close terminates any active stdio MCP proxy child process.
func (m *Manager) Close() error {
	m.mu.Lock()
	c := m.client
	m.client = nil
	m.clientGen = 0
	m.mu.Unlock()
	if c != nil {
		return c.close()
	}
	return nil
}

func (m *Manager) ensureClient(ctx context.Context) (*mcpClient, error) {
	ep, ok := m.ActiveEndpoint()
	if !ok {
		return nil, errors.New("computer-use is disabled or host cua-driver daemon is not running; enable it in Settings -> Agent Isolation")
	}
	m.mu.Lock()
	existing := m.client
	existingGen := m.clientGen
	m.mu.Unlock()
	if existing != nil && existingGen == ep.Generation && existing.alive() {
		return existing, nil
	}
	fresh, err := startMCPClient(ctx, ep)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	if !m.enabled || !m.endpoint.Active || m.endpoint.Generation != ep.Generation {
		m.mu.Unlock()
		_ = fresh.close()
		return nil, errors.New("computer-use endpoint changed during initialization")
	}
	old := m.client
	m.client = fresh
	m.clientGen = ep.Generation
	m.mu.Unlock()
	if old != nil {
		_ = old.close()
	}
	return fresh, nil
}

func (m *Manager) resetBrokenClient(target *mcpClient) {
	m.mu.Lock()
	if m.client != target {
		m.mu.Unlock()
		return
	}
	m.client = nil
	m.clientGen = 0
	m.mu.Unlock()
	_ = target.close()
}

func mcpProxyArgs(ep Endpoint) []string {
	args := []string{"mcp", "--embedded"}
	if ep.HostBundleID != "" {
		args = append(args, "--host-bundle-id", ep.HostBundleID)
	}
	return append(args, "--socket", ep.SocketPath)
}
