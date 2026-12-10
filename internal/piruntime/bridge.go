package piruntime

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
)

// ToolDef describes a custom coordinator tool registered into Pi via the loopback bridge.
type ToolDef struct {
	Name        string         `json:"name"`
	Label       string         `json:"label"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

// ContentBlock represents a Pi tool output content block.
type ContentBlock struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	Data     string `json:"data,omitempty"`
	MimeType string `json:"mimeType,omitempty"`
}

// ToolResult matches the return contract expected by Pi custom extension tools.
type ToolResult struct {
	Content []ContentBlock `json:"content"`
	Details map[string]any `json:"details,omitempty"`
}

// TextToolResult constructs a plain text ToolResult.
func TextToolResult(text string, details map[string]any) ToolResult {
	return ToolResult{
		Content: []ContentBlock{{Type: "text", Text: text}},
		Details: details,
	}
}

// ImageContentBlock constructs an image ContentBlock from base64-encoded image bytes.
func ImageContentBlock(base64Data, mimeType string) ContentBlock {
	if mimeType == "" {
		mimeType = "image/png"
	}
	return ContentBlock{
		Type:     "image",
		Data:     base64Data,
		MimeType: mimeType,
	}
}

// ToolExecutor executes a named bridge tool call on behalf of the Pi coordinator.
type ToolExecutor func(ctx context.Context, id string, name string, input json.RawMessage) (ToolResult, error)

// Bridge serves GET /tools and POST /tool on 127.0.0.1 for the Pi coordinator extension.
type Bridge struct {
	URL      string
	Token    string
	tools    []ToolDef
	executor ToolExecutor
	ln       net.Listener
	srv      *http.Server
}

// StartBridge starts a loopback HTTP bridge secured by a random Bearer token.
func StartBridge(tools []ToolDef, executor ToolExecutor) (*Bridge, error) {
	if executor == nil {
		return nil, errors.New("bridge executor is required")
	}
	tokBytes := make([]byte, 32)
	if _, err := rand.Read(tokBytes); err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	b := &Bridge{
		URL:      "http://" + ln.Addr().String(),
		Token:    hex.EncodeToString(tokBytes),
		tools:    append([]ToolDef(nil), tools...),
		executor: executor,
		ln:       ln,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /tools", b.withAuth(b.handleListTools))
	mux.HandleFunc("POST /tool", b.withAuth(b.handleExecTool))
	b.srv = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		_ = b.srv.Serve(ln)
	}()
	return b, nil
}

// Close shuts down the loopback bridge listener.
func (b *Bridge) Close() error {
	if b == nil || b.srv == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return b.srv.Shutdown(ctx)
}

func (b *Bridge) withAuth(next http.HandlerFunc) http.HandlerFunc {
	expected := "Bearer " + b.Token
	return func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("Authorization")
		if len(got) != len(expected) || subtle.ConstantTimeCompare([]byte(got), []byte(expected)) != 1 {
			writeBridgeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		next(w, r)
	}
}

func (b *Bridge) handleListTools(w http.ResponseWriter, _ *http.Request) {
	writeBridgeJSON(w, http.StatusOK, b.tools)
}

func (b *Bridge) handleExecTool(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID    string          `json:"id"`
		Name  string          `json:"name"`
		Input json.RawMessage `json:"input"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&req); err != nil {
		writeBridgeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid bridge request: %v", err)})
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeBridgeJSON(w, http.StatusBadRequest, map[string]string{"error": "tool name is required"})
		return
	}
	res, err := b.executor(r.Context(), req.ID, name, req.Input)
	if err != nil {
		writeBridgeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if len(res.Content) == 0 {
		res.Content = []ContentBlock{{Type: "text", Text: "ok"}}
	}
	writeBridgeJSON(w, http.StatusOK, res)
}

func writeBridgeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
