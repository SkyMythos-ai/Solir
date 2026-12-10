package computeruse

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func TestManagerDisabledAndEndpointLifecycle(t *testing.T) {
	mgr := NewManager()
	defer func() { _ = mgr.Close() }()

	// Fail closed initially (disabled + no host endpoint)
	if _, ok := mgr.ActiveEndpoint(); ok {
		t.Fatal("expected inactive endpoint by default")
	}
	if _, ok := mgr.MCPServerConfig(); ok {
		t.Fatal("expected nil MCP config when disabled")
	}
	if _, err := mgr.ListTools(context.Background()); err == nil {
		t.Fatal("expected ListTools to fail closed when disabled")
	}

	// Applying endpoint while policy disabled still keeps ActiveEndpoint false
	mgr.ApplyHostEndpoint(Endpoint{
		Active:       true,
		SocketPath:   " /tmp/cua-demo.sock ",
		BinaryPath:   " /usr/local/bin/cua-driver ",
		HostBundleID: " ai.solir.macos ",
	})
	if _, ok := mgr.ActiveEndpoint(); ok {
		t.Fatal("expected inactive endpoint while policy enabled=false")
	}

	// Enabling policy activates the normalized endpoint
	mgr.SetEnabled(true)
	ep, ok := mgr.ActiveEndpoint()
	if !ok {
		t.Fatal("expected active endpoint after SetEnabled(true)")
	}
	if ep.SocketPath != "/tmp/cua-demo.sock" || ep.BinaryPath != "/usr/local/bin/cua-driver" || ep.HostBundleID != "ai.solir.macos" || ep.PermissionMode != "standard" {
		t.Fatalf("unexpected normalized endpoint: %+v", ep)
	}

	cfg, ok := mgr.MCPServerConfig()
	if !ok {
		t.Fatal("expected MCPServerConfig when enabled and active")
	}
	args, _ := cfg["args"].([]string)
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "mcp --embedded --host-bundle-id ai.solir.macos --socket /tmp/cua-demo.sock") {
		t.Fatalf("unexpected MCP proxy args: %v", args)
	}

	// Disabling policy clears ActiveEndpoint immediately
	mgr.SetEnabled(false)
	if _, ok := mgr.ActiveEndpoint(); ok {
		t.Fatal("expected inactive endpoint after SetEnabled(false)")
	}
}

func TestManagerStdioMCPListAndCallTool(t *testing.T) {
	dir := t.TempDir()
	mockBin := filepath.Join(dir, "mock-cua-driver.sh")
	script := `#!/bin/sh
while IFS= read -r line; do
  case "$line" in
    *'"method":"initialize"'*)
      printf '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2024-11-05","capabilities":{}}}\n'
      ;;
    *'"method":"tools/list"'*)
      printf '{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"list_apps"}]}}\n'
      ;;
    *'"method":"tools/call"'*)
      printf '{"jsonrpc":"2.0","id":3,"result":{"isError":false,"structuredContent":{"apps":["Finder"]},"content":[{"type":"text","text":"Finder open"},{"type":"image","data":"QUJD","mimeType":"image/png"}]}}\n'
      ;;
  esac
done
`
	if err := os.WriteFile(mockBin, []byte(script), 0o700); err != nil {
		t.Fatalf("write mock script: %v", err)
	}

	mgr := NewManager()
	defer func() { _ = mgr.Close() }()
	mgr.SetEnabled(true)
	mgr.ApplyHostEndpoint(Endpoint{
		Active:       true,
		SocketPath:   filepath.Join(dir, "cua.sock"),
		BinaryPath:   mockBin,
		HostBundleID: "ai.solir.macos",
	})

	ctx := context.Background()
	rawList, err := mgr.ListTools(ctx)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	var listed struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(rawList, &listed); err != nil {
		t.Fatalf("unmarshal ListTools: %v", err)
	}
	if len(listed.Tools) != 1 || listed.Tools[0].Name != "list_apps" {
		t.Fatalf("unexpected tools list: %s", string(rawList))
	}

	res, err := mgr.CallTool(ctx, "get_window_state", map[string]any{"pid": 10})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if res.IsError || res.Text != "Finder open" || len(res.Images) != 1 || res.Images[0].Data != "QUJD" {
		t.Fatalf("unexpected CallTool result: %+v", res)
	}

	// Switching endpoint generation tears down old child cleanly without leaking goroutines
	mgr.ApplyHostEndpoint(Endpoint{
		Active:       true,
		SocketPath:   filepath.Join(dir, "cua-v2.sock"),
		BinaryPath:   mockBin,
		HostBundleID: "ai.solir.macos",
	})
	if _, err := mgr.ListTools(ctx); err != nil {
		t.Fatalf("ListTools after generation bump: %v", err)
	}
}
