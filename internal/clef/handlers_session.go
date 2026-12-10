package clef

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"

	clefpb "github.com/SkyMythos-ai/skybot/internal/clef/pb"
	"github.com/SkyMythos-ai/skybot/internal/computeruse"
	"github.com/SkyMythos-ai/skybot/internal/isolation"
	"github.com/SkyMythos-ai/skybot/internal/sandbox"
	"github.com/SkyMythos-ai/skybot/internal/sessionlog"
	"github.com/SkyMythos-ai/skybot/internal/tools"
)

func (g *Gateway) registerAllHandlers() {
	g.handlers[clefpb.ClefOp_CLEF_OP_SESSION_BOOTSTRAP] = g.opBootstrap
	g.handlers[clefpb.ClefOp_CLEF_OP_SESSION_CREATE] = g.opSessionCreate
	g.handlers[clefpb.ClefOp_CLEF_OP_SESSION_DELETE] = g.opSessionDelete
	g.handlers[clefpb.ClefOp_CLEF_OP_SESSION_SEND] = g.opSessionSend
	g.handlers[clefpb.ClefOp_CLEF_OP_SESSION_STOP] = g.opSessionStop
	g.handlers[clefpb.ClefOp_CLEF_OP_SESSION_FORK] = g.opSessionFork
	g.handlers[clefpb.ClefOp_CLEF_OP_SESSION_SET_ARCHIVED] = g.opSessionSetArchived
	g.handlers[clefpb.ClefOp_CLEF_OP_SESSION_UPLOAD_ATTACHMENT] = g.opSessionUploadAttachment

	g.registerSandboxAndToolHandlers()
	g.registerWorkspaceHandlers()
	g.registerMaasHandlers()
}

func (g *Gateway) opBootstrap(_ context.Context, _ *peerConn, _ *clefpb.RpcRequest) (proto.Message, error) {
	return g.buildBootstrap()
}

func (g *Gateway) buildBootstrap() (*clefpb.BootstrapResponse, error) {
	g.stateMu.RLock()
	mode := g.permissionMode
	locale := g.locale
	prefSeq := g.localePrefSeq
	sessions := make([]*clefpb.Session, 0, len(g.sessionsMeta))
	for _, s := range g.sessionsMeta {
		sessions = append(sessions, s)
	}
	profiles := make([]*clefpb.AgentProfile, 0, len(g.profiles))
	for _, p := range g.profiles {
		profiles = append(profiles, p)
	}
	approvals := make([]*clefpb.ApprovalRecord, 0, len(g.approvals))
	for _, a := range g.approvals {
		approvals = append(approvals, a)
	}
	g.stateMu.RUnlock()

	var sbPB *clefpb.SandboxSettings
	if g.cfg.Policy != nil {
		sbPB = sandboxPolicyToPB(g.cfg.Policy.Snapshot(), g.cfg.UserHome)
	}
	var toolEntries []*clefpb.ToolEntry
	var rawTools []tools.ToolEntry
	if g.cfg.Tools != nil {
		rawTools = g.cfg.Tools.List().Tools
		toolEntries = toolListToPB(g.cfg.Tools.List()).GetTools()
	}
	projectsPB := g.listProjectsPB()
	daemonPub := ""
	if g.cfg.Trust != nil {
		daemonPub = g.cfg.Trust.DaemonPublicKeyHex()
	}
	var epoch int64
	if g.cfg.Bus != nil {
		epoch = g.cfg.Bus.PublicationEpoch()
	}

	return &clefpb.BootstrapResponse{
		DaemonEpoch:        epoch,
		DaemonPublicKeyHex: daemonPub,
		PermissionMode:     mode,
		Locale:             &clefpb.LocaleSettings{Locale: locale, PrefSeq: prefSeq},
		Sandbox:            sbPB,
		P2P: &clefpb.P2PStatus{
			Product: "Solir", Architecture: "Stave x Clef", Transport: "unix-socket / iroh-pqc",
			Mode: "local-first", PqcHandshake: "X25519+ML-KEM-1024", PqcUpdater: "TUF+Ed25519+ML-DSA-87",
		},
		Projects:   projectsPB,
		Sessions:   sessions,
		Profiles:   profiles,
		Tools:      toolEntries,
		Approvals:  approvals,
		Clis:       g.buildBootstrapCLIs(rawTools),
		Skills:     buildBootstrapSkills(g.cfg.UserHome),
		McpServers: buildBootstrapMCPs(g.cfg.UserHome),
		Maas:       g.maasStatePB(),
	}, nil
}

func (g *Gateway) opSessionCreate(_ context.Context, _ *peerConn, req *clefpb.RpcRequest) (proto.Message, error) {
	var in clefpb.CreateSessionRequest
	if err := proto.Unmarshal(req.GetPayload(), &in); err != nil {
		return nil, err
	}
	id := fmt.Sprintf("sess-%d", time.Now().UTC().UnixNano())
	title := strings.TrimSpace(in.GetTitle())
	if title == "" {
		title = "New Session"
	}
	toolID := strings.TrimSpace(in.GetToolId())
	if toolID == "" {
		toolID = "claude"
	}
	sess := &clefpb.Session{
		Id:               id,
		Title:            title,
		ProjectId:        in.GetProjectId(),
		AgentProfileId:   in.GetAgentProfileId(),
		SandboxProfileId: fallbackStr(in.GetSandboxProfileId(), "default"),
		ParentSessionId:  in.GetParentSessionId(),
		ToolId:           toolID,
		PermissionMode:   g.currentPermissionMode(),
		UpdatedAt:        time.Now().UTC().Format(time.RFC3339),
	}
	g.stateMu.Lock()
	g.sessionsMeta[id] = sess
	g.stateMu.Unlock()
	g.publishSync(clefpb.SyncTopic_SYNC_TOPIC_SESSIONS, clefpb.SyncDeltaOp_SYNC_DELTA_OP_SESSION_UPDATED, id, sess)
	return sess, nil
}

func (g *Gateway) opSessionDelete(_ context.Context, _ *peerConn, req *clefpb.RpcRequest) (proto.Message, error) {
	var in clefpb.DeleteSessionRequest
	if err := proto.Unmarshal(req.GetPayload(), &in); err != nil {
		return nil, err
	}
	sid := strings.TrimSpace(in.GetSessionId())
	g.cfg.Loop.StopSession(sid)
	g.stateMu.Lock()
	delete(g.sessionsMeta, sid)
	g.stateMu.Unlock()
	if g.cfg.Policy != nil {
		if layout, err := g.cfg.Policy.Layout(); err == nil {
			if rmErr := layout.RemoveSession(sid); rmErr != nil {
				slog.Debug("remove session dirs failed", "sessionId", sid, "err", rmErr)
			}
		}
	}
	if g.cfg.Sessions != nil {
		if rmErr := g.cfg.Sessions.DeleteSession(sid); rmErr != nil {
			slog.Debug("delete sessionlog skipped", "sessionId", sid, "err", rmErr)
		}
	}
	return &clefpb.Session{Id: sid}, nil
}

func (g *Gateway) opSessionSetArchived(_ context.Context, _ *peerConn, req *clefpb.RpcRequest) (proto.Message, error) {
	var in clefpb.SetSessionArchivedRequest
	if err := proto.Unmarshal(req.GetPayload(), &in); err != nil {
		return nil, err
	}
	sid := strings.TrimSpace(in.GetSessionId())
	if sid == "" {
		return nil, fmt.Errorf("session_id is required")
	}
	g.stateMu.Lock()
	sess, ok := g.sessionsMeta[sid]
	if ok {
		sess.Archived = in.GetArchived()
		sess.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	g.stateMu.Unlock()
	if !ok {
		return nil, fmt.Errorf("session %q not found", sid)
	}
	if g.cfg.Sessions != nil {
		if archErr := persistSessionArchivedIfExists(g.cfg.Sessions, sid, in.GetArchived()); archErr != nil {
			slog.Debug("persist session archived skipped", "sessionId", sid, "err", archErr)
		}
	}
	g.publishSync(clefpb.SyncTopic_SYNC_TOPIC_SESSIONS, clefpb.SyncDeltaOp_SYNC_DELTA_OP_SESSION_UPDATED, sid, sess)
	return sess, nil
}

func persistSessionArchivedIfExists(store *sessionlog.Store, sid string, archived bool) error {
	_, err := store.SetSessionArchived(sid, archived)
	return err
}

func (g *Gateway) opSessionStop(_ context.Context, _ *peerConn, req *clefpb.RpcRequest) (proto.Message, error) {
	var in clefpb.StopSessionRequest
	if err := proto.Unmarshal(req.GetPayload(), &in); err != nil {
		return nil, err
	}
	g.cfg.Loop.StopSession(in.GetSessionId())
	return &clefpb.TurnEvent{SessionId: in.GetSessionId()}, nil
}

func (g *Gateway) opSessionFork(_ context.Context, _ *peerConn, req *clefpb.RpcRequest) (proto.Message, error) {
	var in clefpb.ForkSessionRequest
	if err := proto.Unmarshal(req.GetPayload(), &in); err != nil {
		return nil, err
	}
	g.stateMu.RLock()
	orig := g.sessionsMeta[in.GetSessionId()]
	g.stateMu.RUnlock()
	if orig == nil {
		return nil, fmt.Errorf("session %q not found", in.GetSessionId())
	}
	forkID := fmt.Sprintf("sess-%d", time.Now().UTC().UnixNano())
	fork := &clefpb.Session{
		Id:               forkID,
		Title:            orig.GetTitle() + " (Fork)",
		ProjectId:        orig.GetProjectId(),
		AgentProfileId:   orig.GetAgentProfileId(),
		SandboxProfileId: orig.GetSandboxProfileId(),
		ParentSessionId:  orig.GetId(),
		ToolId:           orig.GetToolId(),
		PermissionMode:   orig.GetPermissionMode(),
		UpdatedAt:        time.Now().UTC().Format(time.RFC3339),
	}
	g.stateMu.Lock()
	g.sessionsMeta[forkID] = fork
	g.stateMu.Unlock()
	g.publishSync(clefpb.SyncTopic_SYNC_TOPIC_SESSIONS, clefpb.SyncDeltaOp_SYNC_DELTA_OP_SESSION_UPDATED, forkID, fork)
	return fork, nil
}

func (g *Gateway) opSessionSend(ctx context.Context, conn *peerConn, req *clefpb.RpcRequest) (proto.Message, error) {
	var in clefpb.SendPromptRequest
	if err := proto.Unmarshal(req.GetPayload(), &in); err != nil {
		return nil, err
	}
	sid := fallbackStr(in.GetSessionId(), "sess-default")
	prompt := strings.TrimSpace(in.GetPrompt())
	if prompt == "" {
		return nil, fmt.Errorf("prompt is required")
	}
	toolID := fallbackStr(in.GetToolId(), "claude")
	runID := fmt.Sprintf("run-%d", time.Now().UTC().UnixNano())

	var userSeq int64
	if g.cfg.Sessions != nil {
		env, _, err := g.cfg.Sessions.Append(sessionlog.AppendInput{
			SessionID:      sid,
			CLI:            toolID,
			Type:           "chat.prompt",
			BlockID:        "blk-u-" + runID,
			BlockKind:      sessionlog.BlockText,
			IdempotencyKey: in.GetIdempotencyKey(),
			Payload:        map[string]string{"role": "user", "content": g.scrubber.ScrubString(prompt)},
		})
		if err == nil {
			userSeq = env.Seq
		}
	}

	// Queue real execution asynchronously onto the session's dedicated SessionLoop goroutine.
	reqSnap := proto.Clone(&in).(*clefpb.SendPromptRequest)
	runParentCtx := context.WithoutCancel(ctx)
	go func() {
		if submitErr := g.cfg.Loop.Submit(runParentCtx, sid, func(runCtx context.Context) error {
			return g.executeAgentTurn(runCtx, conn, sid, runID, toolID, prompt, reqSnap)
		}); submitErr != nil {
			slog.Debug("session loop submit ended", "sessionId", sid, "runId", runID, "err", submitErr)
		}
	}()

	return &clefpb.SendPromptResponse{RunId: runID, UserEventSeq: userSeq}, nil
}

func (g *Gateway) opSessionUploadAttachment(_ context.Context, _ *peerConn, req *clefpb.RpcRequest) (proto.Message, error) {
	var in clefpb.UploadAttachmentRequest
	if err := proto.Unmarshal(req.GetPayload(), &in); err != nil {
		return nil, err
	}
	base := filepath.Base(strings.TrimSpace(in.GetFilename()))
	if base == "" || base == "." || base == ".." {
		base = "attachment.bin"
	}
	sid := filepath.Base(fallbackStr(in.GetSessionId(), "default"))
	uploadDir := filepath.Join(g.cfg.SolirHome, "uploads", sid)
	if err := os.MkdirAll(uploadDir, 0o700); err != nil {
		return nil, err
	}
	target := filepath.Join(uploadDir, fmt.Sprintf("%d-%s", time.Now().UTC().UnixNano(), base))
	if err := os.WriteFile(target, in.GetContent(), 0o600); err != nil {
		return nil, err
	}
	return &clefpb.UploadAttachmentResponse{Path: target}, nil
}

func (g *Gateway) executeAgentTurn(ctx context.Context, conn *peerConn, sessionID, runID, toolID, prompt string, sendReq *clefpb.SendPromptRequest) error {
	g.publishSync(clefpb.SyncTopic_SYNC_TOPIC_SESSIONS, clefpb.SyncDeltaOp_SYNC_DELTA_OP_TURN_STARTED, sessionID, &clefpb.TurnEvent{
		SessionId: sessionID, RunId: runID,
	})

	if g.needsTurnApproval(prompt) {
		reply, _, err := g.RequestApproval(ctx, conn, &clefpb.ApprovalRequest{
			ApprovalId:              "ap-" + runID,
			RunId:                   runID,
			SessionId:               sessionID,
			Kind:                    clefpb.ApprovalKind_APPROVAL_KIND_RUN_ACTION,
			RiskLevel:               riskLevelForPrompt(prompt),
			TargetResource:          prompt,
			ImpactScope:             "Execute high-impact agent action in workspace",
			AllowRememberForProject: false,
		})
		if err != nil || reply.GetGrantScope() == clefpb.GrantScope_GRANT_SCOPE_DENY {
			g.publishSync(clefpb.SyncTopic_SYNC_TOPIC_SESSIONS, clefpb.SyncDeltaOp_SYNC_DELTA_OP_TURN_COMPLETED, sessionID, &clefpb.TurnEvent{
				SessionId: sessionID, RunId: runID, Error: "approval rejected",
			})
			return nil
		}
	}

	blockID := "blk-a-" + runID
	g.publishSync(clefpb.SyncTopic_SYNC_TOPIC_SESSIONS, clefpb.SyncDeltaOp_SYNC_DELTA_OP_ITEM_STARTED, sessionID, &clefpb.StreamBlock{
		Id: blockID, SessionId: sessionID, Role: clefpb.StreamBlockRole_STREAM_BLOCK_ROLE_ASSISTANT,
		Kind: clefpb.StreamBlockKind_STREAM_BLOCK_KIND_TEXT, ToolId: toolID, Streaming: true,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	})

	output, execErr := g.runSandboxedTool(ctx, sessionID, runID, toolID, prompt, sendReq)
	scrubbed := g.scrubber.ScrubString(output)
	g.publishSync(clefpb.SyncTopic_SYNC_TOPIC_SESSIONS, clefpb.SyncDeltaOp_SYNC_DELTA_OP_ITEM_DELTA, sessionID, &clefpb.ItemDelta{
		SessionId: sessionID, BlockId: blockID, Delta: scrubbed,
	})
	g.publishSync(clefpb.SyncTopic_SYNC_TOPIC_SESSIONS, clefpb.SyncDeltaOp_SYNC_DELTA_OP_ITEM_COMPLETED, sessionID, &clefpb.StreamBlock{
		Id: blockID, SessionId: sessionID, Role: clefpb.StreamBlockRole_STREAM_BLOCK_ROLE_ASSISTANT,
		Kind: clefpb.StreamBlockKind_STREAM_BLOCK_KIND_TEXT, ToolId: toolID, Content: scrubbed, Streaming: false,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	})
	if g.cfg.Sessions != nil {
		if _, _, appendErr := g.cfg.Sessions.Append(sessionlog.AppendInput{
			SessionID: sessionID, CLI: toolID, Type: "item.completed", BlockID: blockID,
			BlockKind: sessionlog.BlockText, Payload: map[string]string{"content": scrubbed},
		}); appendErr != nil {
			slog.Debug("append item.completed failed", "sessionId", sessionID, "err", appendErr)
		}
	}
	errMsg := ""
	if execErr != nil {
		errMsg = execErr.Error()
	}
	g.publishSync(clefpb.SyncTopic_SYNC_TOPIC_SESSIONS, clefpb.SyncDeltaOp_SYNC_DELTA_OP_TURN_COMPLETED, sessionID, &clefpb.TurnEvent{
		SessionId: sessionID, RunId: runID, Error: errMsg,
	})
	return execErr
}

func (g *Gateway) runSandboxedTool(ctx context.Context, sessionID, runID, toolID, prompt string, sendReq *clefpb.SendPromptRequest) (string, error) {
	ep, mcpServers := g.prepareComputerUseForRun()
	prep, err := isolation.PrepareEphemeralRun(isolation.AgentRunSpec{
		RunID:      runID,
		SolirHome:  g.cfg.SolirHome,
		CLI:        toolID,
		MCPServers: mcpServers,
	})
	if err != nil {
		return "", err
	}
	binPath := g.resolveToolBinary(toolID)
	if binPath == "" {
		return fmt.Sprintf("Tool %q is not installed yet. Open Settings -> Agent Isolation to scan or install via standard presets.", toolID), nil
	}
	layout, err := g.cfg.Policy.Layout()
	if err != nil {
		return "", err
	}
	snap := g.cfg.Policy.Snapshot()
	fullPrompt := appendAttachmentsToPrompt(prompt, sendReq.GetAttachments())
	args := append(append([]string(nil), prep.CLIArgs...), buildToolPromptArgs(toolID, fullPrompt, sendReq.GetModel(), sendReq.GetEffort())...)
	envOverlay := buildToolEnvOverlay(prep.EnvOverlay, ep, g.RuntimeSecrets())
	g.applyMaasRunBinding(toolID, sendReq.GetModel(), envOverlay, &args)

	workDir := ""
	if pid := strings.TrimSpace(sendReq.GetProjectId()); pid != "" {
		workDir = g.ProjectDir(pid)
	}
	prepared, err := g.cfg.Driver.Prepare(ctx, sandbox.ExecSpec{
		SessionID:         sessionID,
		ProfileID:         snap.ActiveProfileID,
		WorkDir:           workDir,
		Binary:            binPath,
		Args:              args,
		Env:               envOverlay,
		Layout:            layout,
		UserHome:          g.cfg.UserHome,
		Grants:            snap.PathGrants,
		ProxyURL:          g.ProxyURL(),
		ComputerUseSocket: ep.SocketPath,
		ComputerUseBinary: ep.BinaryPath,
	})
	if err != nil {
		return "", err
	}
	defer prepared.Cleanup()
	out, runErr := prepared.Cmd.CombinedOutput()
	if runErr != nil && len(out) == 0 {
		return runErr.Error(), runErr
	}
	return strings.TrimSpace(string(out)), runErr
}

func (g *Gateway) prepareComputerUseForRun() (computeruse.Endpoint, map[string]any) {
	ep, ok := g.activeComputerUseEndpoint()
	if !ok || g.cfg.ComputerUse == nil {
		return computeruse.Endpoint{}, nil
	}
	cuaCfg, ok := g.cfg.ComputerUse.MCPServerConfig()
	if !ok {
		return computeruse.Endpoint{}, nil
	}
	return ep, map[string]any{"cua-driver": cuaCfg}
}

func buildToolEnvOverlay(prepEnv map[string]string, ep computeruse.Endpoint, secrets map[string]string) map[string]string {
	envOverlay := make(map[string]string, len(prepEnv)+len(secrets)+4)
	maps.Copy(envOverlay, prepEnv)
	if ep.Active {
		envOverlay["CUA_DRIVER_EMBEDDED"] = "1"
		if ep.HostBundleID != "" {
			envOverlay["CUA_DRIVER_HOST_BUNDLE_ID"] = ep.HostBundleID
		}
	}
	maps.Copy(envOverlay, secrets)
	return envOverlay
}

func appendAttachmentsToPrompt(prompt string, attachments []string) string {
	if len(attachments) == 0 {
		return prompt
	}
	return prompt + "\n\nAttached files:\n- " + strings.Join(attachments, "\n- ")
}

func (g *Gateway) applyMaasRunBinding(toolID, selectedModel string, env map[string]string, args *[]string) {
	spec, ok := g.buildMaasBindingSpec(strings.ToLower(toolID), selectedModel)
	if !ok {
		return
	}
	binding, err := isolation.PrepareCLIMaaSBinding(spec)
	if err != nil || binding == nil {
		return
	}
	maps.Copy(env, binding.EnvOverlay)
	*args = append(append([]string(nil), binding.CLIArgs...), *args...)
}

func (g *Gateway) buildMaasBindingSpec(cliID, selectedModel string) (isolation.MaaSBindingSpec, bool) {
	g.stateMu.RLock()
	defer g.stateMu.RUnlock()
	cfg, ok := g.maasRouting[cliID]
	if !ok || cfg.Mode != "maas" {
		return isolation.MaaSBindingSpec{}, false
	}
	prov := g.maasProviders[cfg.ProviderID]
	if prov == nil || !prov.Enabled {
		return isolation.MaaSBindingSpec{}, false
	}
	modelID := fallbackStr(selectedModel, cfg.DefaultModel)
	models := make([]isolation.MaaSModelSpec, 0, len(prov.Models))
	for _, m := range prov.Models {
		models = append(models, isolation.MaaSModelSpec{
			ID: m.ID, ContextWindow: m.ContextWindow, MaxOutputTokens: m.MaxOutputTokens,
			Reasoning: m.Reasoning, Vision: m.Vision,
		})
	}
	return isolation.MaaSBindingSpec{
		SolirHome: g.cfg.SolirHome, CLI: cliID, Mode: "maas",
		ProviderID: prov.ID, ProviderName: prov.Name,
		RootURL: prov.RootURL, V1URL: prov.V1URL, APIKey: g.maasAPIKeys[prov.ID],
		SelectedModel: modelID, Models: models,
	}, true
}

func (g *Gateway) resolveToolBinary(toolID string) string {
	if g.cfg.Tools == nil {
		return ""
	}
	for _, entry := range g.cfg.Tools.List().Tools {
		if entry.ID == toolID && entry.Installed {
			return entry.BinaryPath
		}
	}
	return ""
}

func buildToolPromptArgs(toolID, prompt, model, effort string) []string {
	cli := strings.ToLower(strings.TrimSpace(toolID))
	var args []string
	switch cli {
	case "codex":
		args = []string{"exec", "--skip-git-repo-check"}
		if model != "" {
			args = append(args, "--model", model)
		}
		return append(args, prompt)
	default:
		if model != "" {
			args = append(args, "--model", model)
		}
		if effort != "" && cli == "claude" {
			args = append(args, "--effort", effort)
		}
		return append(args, "-p", prompt)
	}
}

func (g *Gateway) needsTurnApproval(prompt string) bool {
	mode := g.currentPermissionMode()
	if mode == clefpb.PermissionMode_PERMISSION_MODE_STRICT {
		return true
	}
	lower := strings.ToLower(prompt)
	for _, kw := range []string{"deploy", "push", "merge", "delete", "rm -rf", "migrate", "release", "publish", "drop"} {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

func riskLevelForPrompt(prompt string) clefpb.RiskLevel {
	lower := strings.ToLower(prompt)
	for _, kw := range []string{"rm -rf", "drop", "delete", "publish", "deploy", "secret", "key"} {
		if strings.Contains(lower, kw) {
			return clefpb.RiskLevel_RISK_LEVEL_CRITICAL
		}
	}
	return clefpb.RiskLevel_RISK_LEVEL_HIGH
}

func (g *Gateway) currentPermissionMode() clefpb.PermissionMode {
	g.stateMu.RLock()
	defer g.stateMu.RUnlock()
	return g.permissionMode
}

func fallbackStr(v, def string) string {
	if strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}
