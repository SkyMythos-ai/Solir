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
	"github.com/SkyMythos-ai/skybot/internal/projects"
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
	g.handlers[clefpb.ClefOp_CLEF_OP_SESSION_MERGE] = g.opSessionMerge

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

func (g *Gateway) sessionSnapshot(sessionID string) *clefpb.Session {
	if sessionID == "" {
		return nil
	}
	g.stateMu.RLock()
	sess := g.sessionsMeta[sessionID]
	g.stateMu.RUnlock()
	if sess == nil {
		return nil
	}
	return proto.Clone(sess).(*clefpb.Session)
}

func (g *Gateway) projectMainSessionID(projectID string) string {
	if projectID == "" {
		return ""
	}
	g.stateMu.RLock()
	defer g.stateMu.RUnlock()
	if proj := g.projectsMeta[projectID]; proj != nil {
		return proj.GetMainSessionId()
	}
	return ""
}

func (g *Gateway) sessionWorktreeBase(projectID string) string {
	safe := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, projectID)
	if safe == "" {
		safe = "default"
	}
	return filepath.Join(g.cfg.SolirHome, "projects", safe, "worktrees")
}

func (g *Gateway) cleanupSessionWorktree(ctx context.Context, sess *clefpb.Session, repoDir string) {
	if sess == nil || sess.GetWorktreeMode() != "worktree" || sess.GetWorktreePath() == "" {
		return
	}
	wtBase := g.sessionWorktreeBase(sess.GetProjectId())
	if err := projects.RemoveWorktreeAndBranch(ctx, repoDir, wtBase, sess.GetWorktreePath(), sess.GetBranch()); err != nil {
		slog.Debug("remove session worktree failed", "sessionId", sess.GetId(), "err", err)
	}
}

func (g *Gateway) opSessionCreate(ctx context.Context, _ *peerConn, req *clefpb.RpcRequest) (proto.Message, error) {
	var in clefpb.CreateSessionRequest
	if err := proto.Unmarshal(req.GetPayload(), &in); err != nil {
		return nil, err
	}
	return g.createSessionInternal(ctx, &in)
}

func (g *Gateway) createSessionInternal(ctx context.Context, in *clefpb.CreateSessionRequest) (*clefpb.Session, error) {
	id := fmt.Sprintf("sess-%d", time.Now().UTC().UnixNano())
	title := fallbackStr(in.GetTitle(), "New Session")
	toolID := fallbackStr(in.GetToolId(), "claude")
	projectID := strings.TrimSpace(in.GetProjectId())
	parentID := strings.TrimSpace(in.GetParentSessionId())
	if projectID != "" && parentID == "" && in.GetUseWorktree() {
		parentID = g.projectMainSessionID(projectID)
	}

	var worktreePath, worktreeMode, branch, baseCommit string
	if projectID != "" && !in.GetUseWorktree() {
		worktreeMode = "direct"
	}
	if in.GetUseWorktree() && projectID != "" {
		repoDir := g.ProjectDir(projectID)
		if repoDir == "" {
			return nil, fmt.Errorf("project directory is not configured for %q", projectID)
		}
		var wtErr error
		worktreePath, worktreeMode, branch, baseCommit, wtErr = projects.PrepareSessionWorktree(
			ctx, repoDir, g.sessionWorktreeBase(projectID), id, title,
		)
		if wtErr != nil {
			return nil, wtErr
		}
	}

	sess := &clefpb.Session{
		Id:               id,
		Title:            title,
		ProjectId:        projectID,
		WorktreePath:     worktreePath,
		Branch:           branch,
		BaseCommit:       baseCommit,
		WorktreeMode:     worktreeMode,
		AgentProfileId:   in.GetAgentProfileId(),
		SandboxProfileId: fallbackStr(in.GetSandboxProfileId(), "default"),
		ParentSessionId:  parentID,
		ToolId:           toolID,
		PermissionMode:   g.currentPermissionMode(),
		UpdatedAt:        time.Now().UTC().Format(time.RFC3339),
	}
	g.stateMu.Lock()
	g.sessionsMeta[id] = sess
	g.stateMu.Unlock()
	g.savePersistedState()
	g.publishSync(clefpb.SyncTopic_SYNC_TOPIC_SESSIONS, clefpb.SyncDeltaOp_SYNC_DELTA_OP_SESSION_UPDATED, id, sess)
	return sess, nil
}

func (g *Gateway) opSessionDelete(ctx context.Context, _ *peerConn, req *clefpb.RpcRequest) (proto.Message, error) {
	var in clefpb.DeleteSessionRequest
	if err := proto.Unmarshal(req.GetPayload(), &in); err != nil {
		return nil, err
	}
	sid := strings.TrimSpace(in.GetSessionId())
	g.cfg.Loop.StopSession(sid)
	g.stateMu.Lock()
	removed := g.sessionsMeta[sid]
	delete(g.sessionsMeta, sid)
	g.stateMu.Unlock()
	if removed != nil {
		g.cleanupSessionWorktree(ctx, removed, g.ProjectDir(removed.GetProjectId()))
	}
	g.removeSessionStorage(sid)
	g.savePersistedState()
	return &clefpb.Session{Id: sid}, nil
}

func (g *Gateway) removeSessionStorage(sid string) {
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
	orig, ok := g.sessionsMeta[sid]
	var sess *clefpb.Session
	if ok {
		sess = proto.Clone(orig).(*clefpb.Session)
		sess.Archived = in.GetArchived()
		sess.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		g.sessionsMeta[sid] = sess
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
	g.savePersistedState()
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

func (g *Gateway) opSessionFork(ctx context.Context, _ *peerConn, req *clefpb.RpcRequest) (proto.Message, error) {
	var in clefpb.ForkSessionRequest
	if err := proto.Unmarshal(req.GetPayload(), &in); err != nil {
		return nil, err
	}
	orig := g.sessionSnapshot(in.GetSessionId())
	if orig == nil {
		return nil, fmt.Errorf("session %q not found", in.GetSessionId())
	}
	forkID := fmt.Sprintf("sess-%d", time.Now().UTC().UnixNano())
	forkTitle := orig.GetTitle() + " (Fork)"
	var wtPath, wtMode, branch, baseCommit string
	if in.GetNewWorktree() && orig.GetProjectId() != "" {
		repoDir := g.ProjectDir(orig.GetProjectId())
		var wtErr error
		wtPath, wtMode, branch, baseCommit, wtErr = projects.PrepareSessionWorktree(
			ctx, repoDir, g.sessionWorktreeBase(orig.GetProjectId()), forkID, forkTitle,
		)
		if wtErr != nil {
			return nil, wtErr
		}
	}
	fork := &clefpb.Session{
		Id:               forkID,
		Title:            forkTitle,
		ProjectId:        orig.GetProjectId(),
		WorktreePath:     wtPath,
		Branch:           branch,
		BaseCommit:       baseCommit,
		WorktreeMode:     wtMode,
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
	g.savePersistedState()
	g.publishSync(clefpb.SyncTopic_SYNC_TOPIC_SESSIONS, clefpb.SyncDeltaOp_SYNC_DELTA_OP_SESSION_UPDATED, forkID, fork)
	return fork, nil
}

func (g *Gateway) opSessionMerge(ctx context.Context, _ *peerConn, req *clefpb.RpcRequest) (proto.Message, error) {
	var in clefpb.MergeSessionRequest
	if err := proto.Unmarshal(req.GetPayload(), &in); err != nil {
		return nil, err
	}
	return g.mergeSessionInternal(ctx, &in)
}

func (g *Gateway) mergeSessionInternal(ctx context.Context, in *clefpb.MergeSessionRequest) (*clefpb.MergeSessionResponse, error) {
	sid := strings.TrimSpace(in.GetSessionId())
	sess := g.sessionSnapshot(sid)
	if sess == nil {
		return nil, fmt.Errorf("session %q not found", sid)
	}
	if sess.GetProjectId() == "" || sess.GetWorktreeMode() != "worktree" || sess.GetWorktreePath() == "" {
		return nil, fmt.Errorf("session %q is not an isolated worktree thread", sid)
	}
	repoDir := g.ProjectDir(sess.GetProjectId())
	commitMsg := fallbackStr(in.GetCommitMessage(), fmt.Sprintf("solir: merge %s", sess.GetTitle()))
	res, err := projects.MergeWorktreeIntoProject(ctx, repoDir, sess.GetWorktreePath(), sess.GetBranch(), sess.GetBaseCommit(), commitMsg)
	if err != nil {
		return nil, err
	}
	if res.Merged {
		g.applyMergedSessionState(ctx, sess, repoDir, in.GetCleanupWorktree())
	}
	return &clefpb.MergeSessionResponse{
		SessionId:     sid,
		Merged:        res.Merged,
		TargetBranch:  res.TargetBranch,
		Detail:        res.Detail,
		ConflictFiles: res.ConflictFiles,
	}, nil
}

func (g *Gateway) applyMergedSessionState(ctx context.Context, sess *clefpb.Session, repoDir string, cleanup bool) {
	if cleanup {
		g.cleanupSessionWorktree(ctx, sess, repoDir)
	}
	nowStr := time.Now().UTC().Format(time.RFC3339)
	g.stateMu.Lock()
	orig, ok := g.sessionsMeta[sess.GetId()]
	var updated *clefpb.Session
	if ok {
		updated = proto.Clone(orig).(*clefpb.Session)
		updated.UpdatedAt = nowStr
		if cleanup {
			updated.Archived = true
			updated.WorktreePath = ""
		} else {
			updated.BaseCommit = projects.ResolveGitHead(ctx, repoDir)
		}
		g.sessionsMeta[sess.GetId()] = updated
	}
	g.stateMu.Unlock()
	if updated == nil {
		return
	}
	g.savePersistedState()
	g.publishSync(clefpb.SyncTopic_SYNC_TOPIC_SESSIONS, clefpb.SyncDeltaOp_SYNC_DELTA_OP_SESSION_UPDATED, updated.GetId(), updated)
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
	uploadDir := g.resolveAttachmentUploadDir(sid)
	if err := os.MkdirAll(uploadDir, 0o700); err != nil {
		return nil, err
	}
	target := filepath.Join(uploadDir, fmt.Sprintf("%d-%s", time.Now().UTC().UnixNano(), base))
	if err := os.WriteFile(target, in.GetContent(), 0o600); err != nil {
		return nil, err
	}
	return &clefpb.UploadAttachmentResponse{Path: target}, nil
}

func (g *Gateway) resolveAttachmentUploadDir(sid string) string {
	if g.cfg.Policy != nil {
		if layout, err := g.cfg.Policy.Layout(); err == nil && layout != nil {
			if _, _, artifactsDir, dirErr := layout.EnsureSessionDirs(sid); dirErr == nil {
				return filepath.Join(artifactsDir, "uploads")
			}
		}
	}
	return filepath.Join(g.cfg.SolirHome, "uploads", sid)
}

func (g *Gateway) executeAgentTurn(ctx context.Context, conn *peerConn, sessionID, runID, toolID, prompt string, sendReq *clefpb.SendPromptRequest) error {
	return g.executeAgentTurnInternal(ctx, conn, sessionID, runID, toolID, prompt, sendReq, false)
}

func (g *Gateway) executeAgentTurnInternal(ctx context.Context, conn *peerConn, sessionID, runID, toolID, prompt string, sendReq *clefpb.SendPromptRequest, skipApproval bool) error {
	g.setSessionRunStatus(sessionID, "running")
	g.publishSync(clefpb.SyncTopic_SYNC_TOPIC_SESSIONS, clefpb.SyncDeltaOp_SYNC_DELTA_OP_TURN_STARTED, sessionID, &clefpb.TurnEvent{
		SessionId: sessionID, RunId: runID,
	})

	if !skipApproval && g.needsTurnApproval(prompt) {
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
			g.setSessionRunStatus(sessionID, "failed")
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

	var parsedOut parsedCLIOutput
	var execErr error
	if g.toolExecHook != nil {
		parsedOut, execErr = g.toolExecHook(ctx, sessionID, runID, toolID, prompt, sendReq)
	} else {
		parsedOut, execErr = g.runSandboxedTool(ctx, sessionID, runID, toolID, prompt, sendReq)
	}
	scrubbed := g.scrubber.ScrubString(parsedOut.Text)
	g.setSessionLastOutput(sessionID, scrubbed)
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
	finalStatus := "done"
	if execErr != nil {
		errMsg = execErr.Error()
		finalStatus = "failed"
	}
	g.setSessionRunStatus(sessionID, finalStatus)
	g.publishSync(clefpb.SyncTopic_SYNC_TOPIC_SESSIONS, clefpb.SyncDeltaOp_SYNC_DELTA_OP_TURN_COMPLETED, sessionID, &clefpb.TurnEvent{
		SessionId: sessionID, RunId: runID, Error: errMsg, Usage: parsedOut.Usage,
	})
	return execErr
}

func (g *Gateway) runSandboxedTool(ctx context.Context, sessionID, runID, toolID, prompt string, sendReq *clefpb.SendPromptRequest) (parsedCLIOutput, error) {
	ep, mcpServers := g.prepareComputerUseForRun()
	coordCfg, coordMCP, coordErr := g.prepareCoordinatorForRun(sessionID)
	if coordErr != nil {
		slog.Debug("prepare coordinator mcp skipped", "sessionId", sessionID, "err", coordErr)
	}
	if len(coordMCP) > 0 {
		if mcpServers == nil {
			mcpServers = make(map[string]any, len(coordMCP))
		}
		maps.Copy(mcpServers, coordMCP)
	}
	prep, err := isolation.PrepareEphemeralRun(isolation.AgentRunSpec{
		RunID:        runID,
		SolirHome:    g.cfg.SolirHome,
		CLI:          toolID,
		MCPServers:   mcpServers,
		SystemPrompt: coordCfg.SystemPrompt,
	})
	if err != nil {
		return parsedCLIOutput{}, err
	}
	binPath := g.resolveToolBinary(toolID)
	if binPath == "" {
		return parsedCLIOutput{
			Text: fmt.Sprintf("Tool %q is not installed yet. Open Settings -> Agent Isolation to scan or install via standard presets.", toolID),
		}, nil
	}
	layout, err := g.cfg.Policy.Layout()
	if err != nil {
		return parsedCLIOutput{}, err
	}
	snap := g.cfg.Policy.Snapshot()
	fullPrompt := appendAttachmentsToPrompt(prompt, sendReq.GetAttachments())
	if coordCfg.SystemPrompt != "" && !strings.EqualFold(toolID, "claude") {
		fullPrompt = coordCfg.SystemPrompt + "\n\n" + fullPrompt
	}
	args := append(append([]string(nil), prep.CLIArgs...), buildToolPromptArgs(toolID, fullPrompt, sendReq.GetModel(), sendReq.GetEffort(), sendReq.GetAttachments())...)
	envOverlay := buildToolEnvOverlay(prep.EnvOverlay, ep, coordCfg.Token, g.RuntimeSecrets())
	g.applyMaasRunBinding(toolID, sendReq.GetModel(), envOverlay, &args)

	workDir := g.resolveRunWorkDir(sessionID, sendReq.GetProjectId())
	if authMsg, ok := g.ensureToolSandboxReady(ctx, sessionID, toolID, binPath, workDir, envOverlay, layout, snap); !ok {
		return parsedCLIOutput{Text: authMsg}, fmt.Errorf("%s sandbox authentication required", toolID)
	}
	grants := appendAttachmentReadGrants(snap.PathGrants, sendReq.GetAttachments(), layout.Root, g.cfg.UserHome)
	prepared, err := g.cfg.Driver.Prepare(ctx, sandbox.ExecSpec{
		SessionID:         sessionID,
		ProfileID:         snap.ActiveProfileID,
		WorkDir:           workDir,
		Binary:            binPath,
		Args:              args,
		Env:               envOverlay,
		Layout:            layout,
		UserHome:          g.cfg.UserHome,
		Grants:            grants,
		ProxyURL:          g.ProxyURL(),
		ComputerUseSocket: ep.SocketPath,
		ComputerUseBinary: ep.BinaryPath,
		CoordinatorSocket: coordCfg.SocketPath,
		CoordinatorBinary: coordCfg.BinaryPath,
	})
	if err != nil {
		return parsedCLIOutput{}, err
	}
	defer prepared.Cleanup()
	out, runErr := prepared.Cmd.CombinedOutput()
	if runErr != nil {
		return formatSandboxedToolError(toolID, layout.ProfileHome(snap.ActiveProfileID), out, runErr), runErr
	}
	return parseCLIOutputAndUsage(toolID, sendReq.GetModel(), string(out)), nil
}

func (g *Gateway) ensureToolSandboxReady(
	ctx context.Context,
	sessionID, toolID, binPath, workDir string,
	envOverlay map[string]string,
	layout *sandbox.SandboxLayout,
	snap sandbox.PersistedPolicy,
) (string, bool) {
	if !strings.EqualFold(toolID, "agy") {
		return "", true
	}
	return g.checkAgySandboxAuth(ctx, sessionID, binPath, workDir, envOverlay, layout, snap)
}

func formatSandboxedToolError(toolID, profileHome string, out []byte, runErr error) parsedCLIOutput {
	if len(out) == 0 {
		return parsedCLIOutput{Text: runErr.Error()}
	}
	outStr := strings.TrimSpace(string(out))
	if strings.EqualFold(toolID, "agy") && (strings.Contains(outStr, "Authentication required") || strings.Contains(outStr, "not logged into Antigravity")) {
		invalidateAgyAuthMarker(profileHome)
	}
	return parsedCLIOutput{Text: outStr}
}

func appendAttachmentReadGrants(base []sandbox.PathGrant, attachments []string, layoutRoot, userHome string) []sandbox.PathGrant {
	grants := append([]sandbox.PathGrant(nil), base...)
	if len(attachments) == 0 {
		return grants
	}
	cleanRoot := filepath.Clean(layoutRoot)
	seen := make(map[string]bool, len(attachments))
	for _, raw := range attachments {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		dir := filepath.Clean(filepath.Dir(p))
		if dir == "" || dir == "." || seen[dir] {
			continue
		}
		seen[dir] = true
		if cleanRoot != "" && cleanRoot != "." && (dir == cleanRoot || strings.HasPrefix(dir, cleanRoot+string(filepath.Separator))) {
			continue
		}
		if err := sandbox.ValidateGrantPath(dir, userHome); err != nil {
			continue
		}
		grants = append(grants, sandbox.PathGrant{
			Path:   dir,
			Access: sandbox.AccessReadOnly,
			Scope:  sandbox.ScopeOnce,
		})
	}
	return grants
}

func (g *Gateway) checkAgySandboxAuth(
	ctx context.Context,
	sessionID, binPath, workDir string,
	envOverlay map[string]string,
	layout *sandbox.SandboxLayout,
	snap sandbox.PersistedPolicy,
) (string, bool) {
	if strings.TrimSpace(envOverlay["GEMINI_API_KEY"]) != "" {
		return "", true
	}
	profileHome := layout.ProfileHome(snap.ActiveProfileID)
	markerPath := agyAuthMarkerPath(profileHome)
	if _, err := os.Stat(markerPath); err == nil {
		return "", true
	}
	checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	prepared, err := g.cfg.Driver.Prepare(checkCtx, sandbox.ExecSpec{
		SessionID: sessionID,
		ProfileID: snap.ActiveProfileID,
		WorkDir:   workDir,
		Binary:    binPath,
		Args:      []string{"login", "--status"},
		Env:       envOverlay,
		Layout:    layout,
		UserHome:  g.cfg.UserHome,
		Grants:    snap.PathGrants,
		ProxyURL:  g.ProxyURL(),
	})
	if err != nil {
		return "", true
	}
	defer prepared.Cleanup()
	out, err := prepared.Cmd.CombinedOutput()
	if err == nil {
		writeAgyAuthMarker(markerPath)
		return "", true
	}
	if strings.Contains(strings.ToLower(string(out)), "not signed in") {
		msg := fmt.Sprintf("Antigravity CLI (agy) 尚未在 Solir 隔离沙箱内登录。\n请在终端执行一次授权登录，完成后重试：\nHOME=%q agy login", profileHome)
		return msg, false
	}
	return "", true
}

func agyAuthMarkerPath(profileHome string) string {
	return filepath.Join(profileHome, ".gemini", "antigravity-cli", ".solir-auth-ok")
}

func writeAgyAuthMarker(markerPath string) {
	if err := os.MkdirAll(filepath.Dir(markerPath), 0o700); err != nil {
		slog.Debug("create agy auth marker dir failed", "err", err)
		return
	}
	if err := os.WriteFile(markerPath, []byte("ok\n"), 0o600); err != nil {
		slog.Debug("write agy auth marker failed", "err", err)
	}
}

func invalidateAgyAuthMarker(profileHome string) {
	markerPath := agyAuthMarkerPath(profileHome)
	if err := os.Remove(markerPath); err != nil && !os.IsNotExist(err) {
		slog.Debug("remove agy auth marker failed", "err", err)
	}
}

func (g *Gateway) resolveRunWorkDir(sessionID, reqProjectID string) string {
	sess := g.sessionSnapshot(sessionID)
	if sess != nil && strings.TrimSpace(sess.GetWorktreePath()) != "" {
		return sess.GetWorktreePath()
	}
	pid := strings.TrimSpace(reqProjectID)
	if pid == "" && sess != nil {
		pid = strings.TrimSpace(sess.GetProjectId())
	}
	if pid != "" {
		return g.ProjectDir(pid)
	}
	return ""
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

func buildToolEnvOverlay(prepEnv map[string]string, ep computeruse.Endpoint, coordToken string, secrets map[string]string) map[string]string {
	envOverlay := make(map[string]string, len(prepEnv)+len(secrets)+6)
	maps.Copy(envOverlay, prepEnv)
	if ep.Active {
		envOverlay["CUA_DRIVER_EMBEDDED"] = "1"
		if ep.HostBundleID != "" {
			envOverlay["CUA_DRIVER_HOST_BUNDLE_ID"] = ep.HostBundleID
		}
	}
	if coordToken != "" {
		envOverlay["SOLIR_COORDINATOR_TOKEN"] = coordToken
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

func buildToolPromptArgs(toolID, prompt, model, effort string, attachments []string) []string {
	cli := strings.ToLower(strings.TrimSpace(toolID))
	var args []string
	switch cli {
	case "codex":
		args = []string{"exec", "--skip-git-repo-check", "--json"}
		if model != "" {
			args = append(args, "--model", model)
		}
		return append(args, prompt)
	case "claude":
		args = []string{"--output-format", "json"}
		if model != "" {
			args = append(args, "--model", model)
		}
		if effort != "" {
			args = append(args, "--effort", effort)
		}
		return append(args, "-p", prompt)
	case "agy":
		args = []string{"--output-format", "json"}
		wireModel, wireEffort := tools.ResolveAgyModelVariant(model, effort)
		if wireModel != "" {
			args = append(args, "--model", wireModel)
		}
		if wireEffort != "" {
			args = append(args, "--effort", wireEffort)
		}
		args = appendAgyAttachmentDirs(args, attachments)
		return append(args, "-p", prompt)
	case "gemini":
		args = []string{"--output-format", "json"}
		if model != "" {
			args = append(args, "--model", model)
		}
		return append(args, "-p", prompt)
	default:
		if model != "" {
			args = append(args, "--model", model)
		}
		return append(args, "-p", prompt)
	}
}

func appendAgyAttachmentDirs(args, attachments []string) []string {
	if len(attachments) == 0 {
		return args
	}
	seen := make(map[string]bool, len(attachments))
	for _, raw := range attachments {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		dir := filepath.Clean(filepath.Dir(p))
		if dir == "" || dir == "." || seen[dir] {
			continue
		}
		seen[dir] = true
		args = append(args, "--add-dir", dir)
	}
	return args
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
