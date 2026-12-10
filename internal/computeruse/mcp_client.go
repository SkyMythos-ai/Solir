package computeruse

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
)

type mcpClient struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	reader *bufio.Reader
	callMu sync.Mutex
	nextID atomic.Int64
	done   chan struct{}
	closed atomic.Bool
}

type rpcEnvelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  any             `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcErrorObj    `json:"error,omitempty"`
}

type rpcErrorObj struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func startMCPClient(ctx context.Context, ep Endpoint) (*mcpClient, error) {
	cmd := exec.Command(ep.BinaryPath, mcpProxyArgs(ep)...)
	cmd.Env = buildMCPEnv(ep)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("cua-driver mcp stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("cua-driver mcp stdout pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start cua-driver mcp proxy: %w", err)
	}

	c := &mcpClient{
		cmd:    cmd,
		stdin:  stdin,
		reader: bufio.NewReaderSize(stdout, 64*1024),
		done:   make(chan struct{}),
	}
	go func() {
		_ = cmd.Wait()
		c.closed.Store(true)
		close(c.done)
	}()

	if err := c.initialize(ctx); err != nil {
		_ = c.close()
		return nil, err
	}
	return c, nil
}

func (c *mcpClient) alive() bool {
	return !c.closed.Load()
}

func (c *mcpClient) close() error {
	c.closed.Store(true)
	if c.stdin != nil {
		_ = c.stdin.Close()
	}
	if c.cmd != nil && c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
	}
	<-c.done
	return nil
}

func (c *mcpClient) initialize(ctx context.Context) error {
	params := map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "solird", "version": "1.0"},
	}
	if _, err := c.call(ctx, "initialize", params); err != nil {
		return fmt.Errorf("cua-driver mcp initialize: %w", err)
	}
	return c.notify("notifications/initialized")
}

func (c *mcpClient) listTools(ctx context.Context) (json.RawMessage, error) {
	return c.call(ctx, "tools/list", map[string]any{})
}

func (c *mcpClient) callTool(ctx context.Context, tool string, args map[string]any) (CallResult, error) {
	if args == nil {
		args = map[string]any{}
	}
	raw, err := c.call(ctx, "tools/call", map[string]any{
		"name":      tool,
		"arguments": args,
	})
	if err != nil {
		return CallResult{}, err
	}
	return decodeToolResult(tool, raw)
}

func (c *mcpClient) notify(method string) error {
	c.callMu.Lock()
	defer c.callMu.Unlock()
	return c.writeLine(rpcEnvelope{
		JSONRPC: "2.0",
		Method:  method,
	})
}

func (c *mcpClient) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	c.callMu.Lock()
	defer c.callMu.Unlock()

	if c.closed.Load() {
		return nil, errors.New("cua-driver mcp proxy is closed")
	}
	id := c.nextID.Add(1)
	idBytes, err := json.Marshal(id)
	if err != nil {
		return nil, err
	}
	if err := c.writeLine(rpcEnvelope{
		JSONRPC: "2.0",
		ID:      idBytes,
		Method:  method,
		Params:  params,
	}); err != nil {
		return nil, err
	}
	return c.readMatchingResponse(ctx, id)
}

func (c *mcpClient) writeLine(env rpcEnvelope) error {
	raw, err := json.Marshal(env)
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	_, err = c.stdin.Write(raw)
	return err
}

func (c *mcpClient) readMatchingResponse(ctx context.Context, wantID int64) (json.RawMessage, error) {
	type readOutcome struct {
		line []byte
		err  error
	}
	for {
		ch := make(chan readOutcome, 1)
		go func() {
			line, err := c.reader.ReadBytes('\n')
			ch <- readOutcome{line: line, err: err}
		}()

		var out readOutcome
		select {
		case <-ctx.Done():
			_ = c.close()
			return nil, ctx.Err()
		case out = <-ch:
		}

		if len(out.line) > 0 {
			res, matched, err := parseResponseLine(out.line, wantID)
			if matched {
				return res, err
			}
		}
		if out.err != nil {
			return nil, fmt.Errorf("cua-driver mcp read: %w", out.err)
		}
	}
}

func parseResponseLine(line []byte, wantID int64) (json.RawMessage, bool, error) {
	trimmed := strings.TrimSpace(string(line))
	if trimmed == "" {
		return nil, false, nil
	}
	var resp rpcEnvelope
	if err := json.Unmarshal([]byte(trimmed), &resp); err != nil || len(resp.ID) == 0 {
		return nil, false, nil
	}
	var gotID int64
	if err := json.Unmarshal(resp.ID, &gotID); err != nil || gotID != wantID {
		return nil, false, nil
	}
	if resp.Error != nil {
		return nil, true, fmt.Errorf("cua-driver rpc error (%d): %s", resp.Error.Code, resp.Error.Message)
	}
	return resp.Result, true, nil
}

type mcpContentBlock struct {
	Type     string `json:"type"`
	Text     string `json:"text"`
	Data     string `json:"data"`
	MIMEType string `json:"mimeType"`
}

func decodeToolResult(tool string, raw json.RawMessage) (CallResult, error) {
	var payload struct {
		IsError           bool              `json:"isError"`
		StructuredContent any               `json:"structuredContent"`
		Content           []mcpContentBlock `json:"content"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return CallResult{}, fmt.Errorf("decode cua-driver tool result: %w", err)
	}
	var texts []string
	var images []ImageContent
	for _, block := range payload.Content {
		appendMCPBlock(block, &texts, &images)
	}
	return CallResult{
		Tool:       tool,
		IsError:    payload.IsError,
		Text:       strings.Join(texts, "\n"),
		Structured: payload.StructuredContent,
		Images:     images,
	}, nil
}

func appendMCPBlock(block mcpContentBlock, texts *[]string, images *[]ImageContent) {
	if block.Type == "text" && block.Text != "" {
		*texts = append(*texts, block.Text)
		return
	}
	if block.Type == "image" && block.Data != "" {
		mime := block.MIMEType
		if mime == "" {
			mime = "image/png"
		}
		*images = append(*images, ImageContent{Data: block.Data, MIMEType: mime})
	}
}

func buildMCPEnv(ep Endpoint) []string {
	env := os.Environ()
	env = append(env,
		"CUA_DRIVER_EMBEDDED=1",
		"CUA_DRIVER_PERMISSION_MODE="+fixedPermissionMode,
	)
	if ep.HostBundleID != "" {
		env = append(env, "CUA_DRIVER_HOST_BUNDLE_ID="+ep.HostBundleID)
	}
	return env
}
