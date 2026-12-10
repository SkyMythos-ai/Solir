package projects

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestResolveCoordinatorAutoLocalFirstAndUnavailable(t *testing.T) {
	// Scrub API keys and override CLIs to ensure deterministic behavior regardless of host environment.
	for _, k := range []string{
		"ANTHROPIC_API_KEY", "OPENAI_API_KEY", "GEMINI_API_KEY", "GOOGLE_API_KEY",
		"OPENROUTER_API_KEY", "DEEPSEEK_API_KEY", "DASHSCOPE_API_KEY", "XAI_API_KEY",
		"GROQ_API_KEY", "MISTRAL_API_KEY", "PI_CODING_AGENT_DIR",
	} {
		t.Setenv(k, "")
	}

	tmp := t.TempDir()
	userHome := filepath.Join(tmp, "home")
	_ = os.MkdirAll(userHome, 0o755)

	mockClaude := filepath.Join(tmp, "mock-claude.sh")
	mockCodex := filepath.Join(tmp, "mock-codex.sh")
	_ = os.WriteFile(mockClaude, []byte("#!/bin/sh\necho ok\n"), 0o755)
	_ = os.WriteFile(mockCodex, []byte("#!/bin/sh\necho ok\n"), 0o755)
	t.Setenv("SKYBOT_CLI_OVERRIDE_CLAUDE", mockClaude)
	t.Setenv("SKYBOT_CLI_OVERRIDE_CODEX", mockCodex)

	// Auto must pick local CLI (claude first) even with zero Pi API keys.
	id, binPath, err := ResolveCoordinator(context.Background(), userHome, "auto", nil)
	if err != nil {
		t.Fatalf("expected local auto resolution, got %v", err)
	}
	if id != "claude" || binPath != mockClaude {
		t.Fatalf("expected claude -> %s, got %s -> %s", mockClaude, id, binPath)
	}

	// Explicit preference overrides auto order.
	id, binPath, err = ResolveCoordinator(context.Background(), userHome, "codex", nil)
	if err != nil || id != "codex" || binPath != mockCodex {
		t.Fatalf("expected codex -> %s, got %s -> %s err=%v", mockCodex, id, binPath, err)
	}

	// Missing explicit binary must fail clearly as ErrCoordinatorUnavailable.
	_, _, err = ResolveCoordinator(context.Background(), userHome, "nonexistent", nil)
	if !errors.Is(err, ErrCoordinatorUnavailable) {
		t.Fatalf("expected ErrCoordinatorUnavailable, got %v", err)
	}
}

func TestLocalCLICoordinatorStreamResumeQueueAndClean(t *testing.T) {
	for _, k := range []string{"ANTHROPIC_API_KEY", "OPENAI_API_KEY", "GEMINI_API_KEY", "PI_CODING_AGENT_DIR"} {
		t.Setenv(k, "")
	}
	tmp := t.TempDir()
	repo := initTestGitRepo(t)
	argsLog := filepath.Join(tmp, "args.log")

	mockClaude := filepath.Join(tmp, "mock-claude.sh")
	script := `#!/bin/sh
echo "ARGS=$*" >> ` + argsLog + `
sleep 0.15
echo '{"type":"system","subtype":"init","session_id":"sess-cli-99","model":"claude-sonnet-4-5"}'
echo '{"type":"assistant","message":{"model":"claude-sonnet-4-5","content":[{"type":"tool_use","id":"tc-1","name":"project_list_threads","input":{}}]}}'
echo '{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"tc-1","content":"[]","is_error":false}]}}'
echo '{"type":"assistant","message":{"model":"claude-sonnet-4-5","content":[{"type":"text","text":"CLI 协调完成 "}]}}'
echo '{"type":"result","session_id":"sess-cli-99","result":"ignored duplicate"}'
`
	if err := os.WriteFile(mockClaude, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SKYBOT_CLI_OVERRIDE_CLAUDE", mockClaude)

	mgr := NewManager(filepath.Join(tmp, "skybot-home"), filepath.Join(tmp, "user-home"), nil)
	defer func() { _ = mgr.Close() }()

	events := mgr.Subscribe("p-cli")
	defer mgr.Unsubscribe("p-cli", events)

	// Turn 1: auto -> picks local claude without API key.
	res, err := mgr.SendMainInput(context.Background(), MainInputRequest{
		ProjectID:   "p-cli",
		ProjectName: "demo",
		ProjectDir:  repo,
		Message:     "First turn",
	})
	if err != nil {
		t.Fatalf("SendMainInput turn 1 failed: %v", err)
	}
	if res.Mode != "started" || res.CoordinatorCLI != "claude" {
		t.Fatalf("unexpected start result: %+v", res)
	}

	// Send follow-up immediately while busy -> must queue instead of failing.
	qRes, qErr := mgr.SendMainInput(context.Background(), MainInputRequest{
		ProjectID: "p-cli",
		Message:   "Queued follow-up",
	})
	if qErr != nil || qRes.Mode != "queued" {
		t.Fatalf("expected mode=queued while busy, got %+v err=%v", qRes, qErr)
	}

	// Wait until BOTH Turn 1 and queued Turn 2 finish (`turn_done` x 2).
	turnDones := 0
	var deltas strings.Builder
	deadline := time.After(6 * time.Second)
	for turnDones < 2 {
		select {
		case ev := <-events:
			switch ev.Type {
			case "text_delta":
				deltas.WriteString(ev.Delta)
			case "turn_done":
				turnDones++
			case "turn_error":
				t.Fatalf("unexpected turn_error: %s", ev.Error)
			}
		case <-deadline:
			t.Fatalf("timed out waiting for 2 turn_done events (got %d)", turnDones)
		}
	}

	if !strings.Contains(deltas.String(), "CLI 协调完成") {
		t.Fatalf("expected streamed CLI delta, got %q", deltas.String())
	}

	st := mgr.State("p-cli")
	if st.CoordinatorCLI != "claude" || st.CoordinatorSessionID != "sess-cli-99" || st.CoordinatorRunning {
		t.Fatalf("unexpected final ProjectState: %+v", st)
	}

	// Verify second invocation automatically passed --resume sess-cli-99.
	splitTurns := func(raw []byte) []string {
		parts := strings.Split(string(raw), "ARGS=")
		var out []string
		for _, p := range parts {
			if strings.TrimSpace(p) != "" {
				out = append(out, p)
			}
		}
		return out
	}

	rawArgs, _ := os.ReadFile(argsLog)
	turns := splitTurns(rawArgs)
	if len(turns) < 2 || !strings.Contains(turns[1], "--resume sess-cli-99") {
		t.Fatalf("expected second turn to resume sess-cli-99, got args:\n%s", string(rawArgs))
	}

	// /clean must clear resume session so subsequent turn does NOT pass --resume.
	if _, err := mgr.CleanContext("p-cli"); err != nil {
		t.Fatalf("CleanContext failed: %v", err)
	}
	if _, err := mgr.SendMainInput(context.Background(), MainInputRequest{
		ProjectID: "p-cli",
		Message:   "Fresh after clean",
	}); err != nil {
		t.Fatalf("SendMainInput after clean failed: %v", err)
	}
	deadline2 := time.After(4 * time.Second)
	for {
		select {
		case ev := <-events:
			if ev.Type == "turn_done" {
				goto afterCleanDone
			}
			if ev.Type == "turn_error" {
				t.Fatalf("unexpected turn_error after clean: %s", ev.Error)
			}
		case <-deadline2:
			t.Fatalf("timed out waiting for turn after clean")
		}
	}
afterCleanDone:
	rawArgs, _ = os.ReadFile(argsLog)
	turns = splitTurns(rawArgs)
	if len(turns) < 3 || strings.Contains(turns[2], "--resume") {
		t.Fatalf("expected /clean to clear --resume, got args:\n%s", string(rawArgs))
	}
}

func TestCoordinatorMCPServerEndToEnd(t *testing.T) {
	tmp := t.TempDir()
	repo := initTestGitRepo(t)
	mgr := NewManager(filepath.Join(tmp, "skybot-home"), filepath.Join(tmp, "user-home"), nil)
	defer func() { _ = mgr.Close() }()

	rt := mgr.getOrCreateProject("p-mcp", "mcp-demo", repo)
	bridge, err := mgr.ensureBridge(rt)
	if err != nil {
		t.Fatalf("ensureBridge failed: %v", err)
	}

	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	ctx := t.Context()

	errCh := make(chan error, 1)
	go func() {
		errCh <- RunCoordinatorMCPServer(ctx, bridge.URL, bridge.Token, inR, outW)
	}()

	scanner := bufio.NewScanner(outR)
	sendRPC := func(id int, method string, params any) map[string]any {
		t.Helper()
		payload := map[string]any{
			"jsonrpc": "2.0",
			"id":      id,
			"method":  method,
			"params":  params,
		}
		b, _ := json.Marshal(payload)
		_, _ = inW.Write(append(b, '\n'))
		if !scanner.Scan() {
			t.Fatalf("expected MCP response for %s (err=%v)", method, scanner.Err())
		}
		var resp map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal response for %s: %v", method, err)
		}
		return resp
	}

	initResp := sendRPC(1, "initialize", map[string]any{"protocolVersion": "2024-11-05"})
	if initResp["error"] != nil {
		t.Fatalf("initialize error: %+v", initResp)
	}

	listResp := sendRPC(2, "tools/list", map[string]any{})
	toolsArr := listResp["result"].(map[string]any)["tools"].([]any)
	if len(toolsArr) < 7 {
		t.Fatalf("expected >= 7 coordinator MCP tools (including project_artifact_write), got %d", len(toolsArr))
	}

	memResp := sendRPC(3, "tools/call", map[string]any{
		"name":      "project_memory_write",
		"arguments": map[string]any{"entry": "MCP durable fact 123"},
	})
	if memResp["result"].(map[string]any)["isError"] == true {
		t.Fatalf("project_memory_write failed: %+v", memResp)
	}

	artResp := sendRPC(4, "tools/call", map[string]any{
		"name":      "project_artifact_write",
		"arguments": map[string]any{"path": "summary.md", "content": "# Report via MCP\n"},
	})
	if artResp["result"].(map[string]any)["isError"] == true {
		t.Fatalf("project_artifact_write failed: %+v", artResp)
	}

	_ = inW.Close()
	if srvErr := <-errCh; srvErr != nil {
		t.Fatalf("RunCoordinatorMCPServer exited with error: %v", srvErr)
	}

	st := mgr.State("p-mcp")
	if !strings.Contains(st.Memory, "MCP durable fact 123") {
		t.Fatalf("expected MCP memory write persisted, got %q", st.Memory)
	}
	files, err := mgr.ListSessionFiles("p-mcp")
	if err != nil || len(files) != 1 || files[0].Path != "summary.md" {
		t.Fatalf("expected summary.md artifact persisted, got %+v err=%v", files, err)
	}
}

func TestBuildCoordinatorCLIArgsIncludesModelAndEffort(t *testing.T) {
	containsPair := func(args []string, k, v string) bool {
		for i := 0; i+1 < len(args); i++ {
			if args[i] == k && args[i+1] == v {
				return true
			}
		}
		return false
	}

	mustParse := func(req CoordinatorTurnRequest) validatedCoordinatorTurnRequest {
		t.Helper()
		req.BinPath = "/usr/local/bin/mock-cli"
		parsed, err := parseCoordinatorTurnRequest(req)
		if err != nil {
			t.Fatalf("parseCoordinatorTurnRequest error: %v", err)
		}
		return parsed
	}

	agyArgs := buildCoordinatorCLIArgs("agy", mustParse(CoordinatorTurnRequest{
		Model:  "  gemini-pro-orchestrator  ",
		Effort: " XHIGH ",
		Prompt: "plan architecture",
	}), "sys")
	if !containsPair(agyArgs, "--model", "gemini-pro-orchestrator") || !containsPair(agyArgs, "--effort", "xhigh") {
		t.Fatalf("expected agy model and effort flags, got %v", agyArgs)
	}

	agyVariantArgs := buildCoordinatorCLIArgs("agy", mustParse(CoordinatorTurnRequest{
		Model:  "gemini-4-neon",
		Effort: "xhigh",
		Prompt: "optimize kernel",
	}), "sys")
	if !containsPair(agyVariantArgs, "--model", "gemini-4-neon-xhigh") {
		t.Fatalf("expected agy variant model gemini-4-neon-xhigh, got %v", agyVariantArgs)
	}
	if slices.Contains(agyVariantArgs, "--effort") {
		t.Fatalf("did not expect duplicate --effort flag for suffixed agy variant, got %v", agyVariantArgs)
	}

	claudeArgs := buildCoordinatorCLIArgs("claude", mustParse(CoordinatorTurnRequest{
		Model:  "gpt-6.2-sol",
		Effort: "high",
		Prompt: "implement fix",
	}), "sys")
	if !containsPair(claudeArgs, "--model", "gpt-6.2-sol") || !containsPair(claudeArgs, "--effort", "high") {
		t.Fatalf("expected claude model and effort flags, got %v", claudeArgs)
	}

	codexArgs := buildCoordinatorCLIArgs("codex", mustParse(CoordinatorTurnRequest{
		Model:  "gpt-6.2-sol",
		Effort: "high",
		Prompt: "review patch",
	}), "sys")
	if !containsPair(codexArgs, "-m", "gpt-6.2-sol") || !containsPair(codexArgs, "-c", `model_reasoning_effort="high"`) {
		t.Fatalf("expected codex model and effort config flags, got %v", codexArgs)
	}
	if len(codexArgs) < 3 || !strings.Contains(codexArgs[len(codexArgs)-1], "review patch") {
		t.Fatalf("expected prompt as last positional argument for codex, got %v", codexArgs)
	}

	// Negative L0 proof: blank BinPath rejected at L0.
	if _, err := parseCoordinatorTurnRequest(CoordinatorTurnRequest{BinPath: "   "}); err == nil {
		t.Fatalf("expected blank BinPath to fail at L0")
	}
}

func TestProjectsL0BoundaryParsingRejectsInvalidInputs(t *testing.T) {
	if _, err := parseMainInput(MainInputRequest{ProjectID: "   ", Message: "hi"}, "/tmp"); err == nil {
		t.Fatalf("expected blank ProjectID to fail parseMainInput")
	}
	if _, err := parseDirectExecInput(DirectExecRequest{ProjectID: "p1", Prompt: "  \t  "}, "/tmp"); err == nil {
		t.Fatalf("expected blank Prompt to fail parseDirectExecInput")
	}
	if _, err := parseBridgeDispatchInput("p1", json.RawMessage(`{"prompt":"  "}`)); err == nil {
		t.Fatalf("expected blank bridge prompt to fail parseBridgeDispatchInput")
	}
	if _, err := parseWorkspaceScope("unknown"); err == nil {
		t.Fatalf("expected invalid workspace scope to fail")
	}
	if _, err := parseSessionScope("project"); err == nil {
		t.Fatalf("expected non-session scope to fail parseSessionScope")
	}

	// Verify L0 normalization of attachments and mountedSkills strips traversal and prefixes.
	in, err := parseMainInput(MainInputRequest{
		ProjectID:     " p-1 ",
		Message:       " hello ",
		Model:         " auto ",
		Effort:        " DEFAULT ",
		Attachments:   []string{"  inputs/spec.md ", "  ", "notes.txt"},
		MountedSkills: []string{" valid-skill ", "../escape", "a/b", ""},
	}, "/tmp")
	if err != nil {
		t.Fatalf("unexpected parseMainInput error: %v", err)
	}
	if in.model != "" || in.effort != "" || len(in.attachments) != 2 || in.attachments[0] != "spec.md" {
		t.Fatalf("unexpected normalized main input: %+v", in)
	}
	if len(in.mountedSkills) != 1 || in.mountedSkills[0] != "valid-skill" {
		t.Fatalf("unexpected normalized mountedSkills: %+v", in.mountedSkills)
	}

	// Verify typed stream-line L0 decoding for Codex item events & Claude content blocks.
	var emitted bool
	var deltas, toolName, toolOut string
	cb := CoordinatorTurnCallbacks{
		OnTextDelta: func(d string) { deltas += d },
		OnToolStart: func(_, name, _ string) { toolName = name },
		OnToolEnd:   func(_, out string, _ bool) { toolOut = out },
	}
	parseCoordinatorStreamLine("codex", `{"type":"item.started","item":{"type":"command_execution","id":"c1","command":"ls"}}`, &emitted, cb)
	parseCoordinatorStreamLine("codex", `{"type":"item.completed","item":{"type":"command_execution","id":"c1","aggregated_output":"ok","status":"completed"}}`, &emitted, cb)
	parseCoordinatorStreamLine("codex", `{"type":"item.completed","item":{"type":"agent_message","id":"m1","text":"done"}}`, &emitted, cb)
	if toolName != "ls" || toolOut != "ok" || deltas != "done" || !emitted {
		t.Fatalf("unexpected typed stream decode: toolName=%q toolOut=%q deltas=%q emitted=%v", toolName, toolOut, deltas, emitted)
	}
}

func TestCodexCommandExecutionBenignSearchAndName(t *testing.T) {
	var started []string
	var ends []struct {
		out   string
		isErr bool
	}
	cb := CoordinatorTurnCallbacks{
		OnToolStart: func(_, name, _ string) {
			started = append(started, name)
		},
		OnToolEnd: func(_, output string, isError bool) {
			ends = append(ends, struct {
				out   string
				isErr bool
			}{out: output, isErr: isError})
		},
	}
	emitted := false
	rgStart := `{"type":"item.started","item":{"id":"it-rg","type":"command_execution","command":"/bin/zsh -lc 'rg -n foo bar.md'"}}`
	rgEnd := `{"type":"item.completed","item":{"id":"it-rg","type":"command_execution","command":"/bin/zsh -lc 'rg -n foo bar.md'","aggregated_output":"","exit_code":1,"status":"failed"}}`
	parseCoordinatorStreamLine("codex", rgStart, &emitted, cb)
	parseCoordinatorStreamLine("codex", rgEnd, &emitted, cb)

	if len(started) != 1 || !strings.HasPrefix(started[0], "rg -n foo") {
		t.Fatalf("expected readable unwrapped command tool name, got %v", started)
	}
	if len(ends) != 1 || ends[0].isErr || ends[0].out != "(no matches)" {
		t.Fatalf("expected benign rg exit=1 not to be marked as error, got %+v", ends)
	}

	failEnd := `{"type":"item.completed","item":{"id":"it-test","type":"command_execution","command":"/bin/zsh -lc 'go test ./...'","aggregated_output":"FAIL","exit_code":2,"status":"failed"}}`
	parseCoordinatorStreamLine("codex", failEnd, &emitted, cb)
	if len(ends) != 2 || !ends[1].isErr || ends[1].out != "FAIL" {
		t.Fatalf("expected genuine command failure to remain error, got %+v", ends)
	}
}
