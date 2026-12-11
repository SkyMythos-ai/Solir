package clef

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"path/filepath"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/SkyMythos-ai/skybot/internal/bus"
	clefpb "github.com/SkyMythos-ai/skybot/internal/clef/pb"
	"github.com/SkyMythos-ai/skybot/internal/localbrowser"
	"github.com/SkyMythos-ai/skybot/internal/projects"
	"github.com/SkyMythos-ai/skybot/internal/sandbox"
)

func (g *Gateway) registerWorkspaceHandlers() {
	g.handlers[clefpb.ClefOp_CLEF_OP_PROJECT_CREATE] = g.opProjectCreate
	g.handlers[clefpb.ClefOp_CLEF_OP_PROJECT_DELETE] = g.opProjectDelete
	g.handlers[clefpb.ClefOp_CLEF_OP_PROJECT_SET_ARCHIVED] = g.opProjectSetArchived
	g.handlers[clefpb.ClefOp_CLEF_OP_PROJECT_LIST_THREADS] = g.opProjectListThreads
	g.handlers[clefpb.ClefOp_CLEF_OP_PROJECT_DIFF] = g.opProjectDiff
	g.handlers[clefpb.ClefOp_CLEF_OP_PROJECT_LIST_FILES] = g.opProjectListFiles
	g.handlers[clefpb.ClefOp_CLEF_OP_PROJECT_READ_FILE] = g.opProjectReadFile
	g.handlers[clefpb.ClefOp_CLEF_OP_PROJECT_WRITE_FILE] = g.opProjectWriteFile
	g.handlers[clefpb.ClefOp_CLEF_OP_PROFILES_LIST] = g.opProfilesList
	g.handlers[clefpb.ClefOp_CLEF_OP_PROFILES_UPSERT] = g.opProfilesUpsert
	g.handlers[clefpb.ClefOp_CLEF_OP_AUTOMATIONS_LIST] = g.opAutomationsList
	g.handlers[clefpb.ClefOp_CLEF_OP_AUTOMATIONS_RUN] = g.opAutomationsRun
	g.handlers[clefpb.ClefOp_CLEF_OP_BROWSER_STATUS] = g.opBrowserStatus
	g.handlers[clefpb.ClefOp_CLEF_OP_BROWSER_ACTION] = g.opBrowserAction
	g.handlers[clefpb.ClefOp_CLEF_OP_BLOB_FETCH] = g.opBlobFetch
	g.handlers[clefpb.ClefOp_CLEF_OP_SETTINGS_SET_LOCALE] = g.opSettingsSetLocale
	g.handlers[clefpb.ClefOp_CLEF_OP_SETTINGS_SET_PERMISSION_MODE] = g.opSettingsSetPermissionMode
}

// ProjectDir resolves a project's local directory for projects.Manager callbacks.
func (g *Gateway) ProjectDir(projectID string) string {
	g.stateMu.RLock()
	defer g.stateMu.RUnlock()
	if p := g.projectsMeta[projectID]; p != nil {
		return p.GetDir()
	}
	return ""
}

func (g *Gateway) listProjectsPB() []*clefpb.Project {
	g.stateMu.RLock()
	defer g.stateMu.RUnlock()
	out := make([]*clefpb.Project, 0, len(g.projectsMeta))
	for _, p := range g.projectsMeta {
		out = append(out, p)
	}
	return out
}

func (g *Gateway) opProjectCreate(ctx context.Context, _ *peerConn, req *clefpb.RpcRequest) (proto.Message, error) {
	var in clefpb.CreateProjectRequest
	if err := proto.Unmarshal(req.GetPayload(), &in); err != nil {
		return nil, err
	}
	dirs, err := g.cleanValidatedProjectDirs(in.GetDir(), in.GetDirs())
	if err != nil {
		return nil, err
	}
	cleanDir := dirs[0]
	isGit, branch := projects.InspectRepo(ctx, cleanDir)
	id := fmt.Sprintf("proj-%d", time.Now().UTC().UnixNano())
	name := strings.TrimSpace(in.GetName())
	if name == "" {
		name = filepath.Base(cleanDir)
	}
	coordTool := fallbackStr(in.GetCoordinatorTool(), "claude")
	nowStr := time.Now().UTC().Format(time.RFC3339)
	mainSess := &clefpb.Session{
		Id:               fmt.Sprintf("sess-%d", time.Now().UTC().UnixNano()+1),
		Title:            name,
		ProjectId:        id,
		WorktreeMode:     "direct",
		SandboxProfileId: "default",
		ToolId:           coordTool,
		PermissionMode:   g.currentPermissionMode(),
		UpdatedAt:        nowStr,
	}
	pbProj := &clefpb.Project{
		Id: id, Name: name, Dir: cleanDir, Dirs: dirs,
		Branch: fallbackStr(branch, "main"), CoordinatorTool: coordTool,
		IsGitRepo: isGit, MainSessionId: mainSess.GetId(),
	}
	g.stateMu.Lock()
	g.projectsMeta[id] = pbProj
	g.sessionsMeta[mainSess.GetId()] = mainSess
	g.stateMu.Unlock()
	g.grantProjectDirPaths(id, dirs)
	g.savePersistedState()
	g.publishSync(clefpb.SyncTopic_SYNC_TOPIC_SESSIONS, clefpb.SyncDeltaOp_SYNC_DELTA_OP_SESSION_UPDATED, mainSess.GetId(), mainSess)
	g.publishSync(clefpb.SyncTopic_SYNC_TOPIC_WORKSPACE, clefpb.SyncDeltaOp_SYNC_DELTA_OP_PROJECT_UPDATED, "", pbProj)
	return pbProj, nil
}

func (g *Gateway) cleanValidatedProjectDirs(primary string, extra []string) ([]string, error) {
	candidates := append([]string{primary}, extra...)
	seen := make(map[string]struct{}, len(candidates))
	var out []string
	for _, raw := range candidates {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		clean := filepath.Clean(trimmed)
		if _, dup := seen[clean]; dup {
			continue
		}
		if err := sandbox.ValidateGrantPath(clean, g.cfg.UserHome); err != nil {
			return nil, err
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("at least one directory is required")
	}
	return out, nil
}

func (g *Gateway) grantProjectDirPaths(projectID string, dirs []string) {
	if g.cfg.Policy == nil {
		return
	}
	for _, d := range dirs {
		if _, grantErr := g.cfg.Policy.GrantPath(sandbox.PathGrant{
			Path: d, Access: sandbox.AccessReadWrite, Scope: sandbox.ScopeProject, ProjectID: projectID,
		}); grantErr != nil {
			slog.Debug("project path grant skipped", "projectId", projectID, "dir", d, "err", grantErr)
		}
	}
}

func (g *Gateway) opProjectDelete(ctx context.Context, _ *peerConn, req *clefpb.RpcRequest) (proto.Message, error) {
	var in clefpb.DeleteProjectRequest
	if err := proto.Unmarshal(req.GetPayload(), &in); err != nil {
		return nil, err
	}
	pid := strings.TrimSpace(in.GetProjectId())
	repoDir := g.ProjectDir(pid)
	var removedSessions []*clefpb.Session
	g.stateMu.Lock()
	delete(g.projectsMeta, pid)
	for sid, sess := range g.sessionsMeta {
		if sess.GetProjectId() == pid {
			removedSessions = append(removedSessions, sess)
			delete(g.sessionsMeta, sid)
		}
	}
	g.stateMu.Unlock()
	for _, sess := range removedSessions {
		g.cleanupDeletedProjectSession(ctx, sess, repoDir)
	}
	if g.cfg.Projects != nil {
		if closeErr := g.cfg.Projects.CloseProject(pid); closeErr != nil {
			slog.Debug("close deleted project skipped", "projectId", pid, "err", closeErr)
		}
	}
	g.savePersistedState()
	return &clefpb.Project{Id: pid, Archived: true}, nil
}

func (g *Gateway) cleanupDeletedProjectSession(ctx context.Context, sess *clefpb.Session, repoDir string) {
	if g.cfg.Loop != nil {
		g.cfg.Loop.StopSession(sess.GetId())
	}
	g.cleanupSessionWorktree(ctx, sess, repoDir)
}

func (g *Gateway) opProjectSetArchived(_ context.Context, _ *peerConn, req *clefpb.RpcRequest) (proto.Message, error) {
	var in clefpb.SetProjectArchivedRequest
	if err := proto.Unmarshal(req.GetPayload(), &in); err != nil {
		return nil, err
	}
	pid := strings.TrimSpace(in.GetProjectId())
	if pid == "" {
		return nil, fmt.Errorf("project_id is required")
	}
	g.stateMu.Lock()
	orig, ok := g.projectsMeta[pid]
	var proj *clefpb.Project
	if ok {
		proj = proto.Clone(orig).(*clefpb.Project)
		proj.Archived = in.GetArchived()
		g.projectsMeta[pid] = proj
	}
	g.stateMu.Unlock()
	if !ok {
		return nil, fmt.Errorf("project %q not found", pid)
	}
	g.savePersistedState()
	g.publishSync(clefpb.SyncTopic_SYNC_TOPIC_WORKSPACE, clefpb.SyncDeltaOp_SYNC_DELTA_OP_PROJECT_UPDATED, "", proj)
	return proj, nil
}

func (g *Gateway) opProjectListThreads(ctx context.Context, _ *peerConn, req *clefpb.RpcRequest) (proto.Message, error) {
	var in clefpb.ListThreadsRequest
	if err := proto.Unmarshal(req.GetPayload(), &in); err != nil {
		return nil, err
	}
	pid := strings.TrimSpace(in.GetProjectId())
	if pid == "" {
		return &clefpb.ListThreadsResponse{ProjectId: pid}, nil
	}
	threads := g.collectSessionThreads(ctx, pid)
	seen := make(map[string]struct{}, len(threads))
	for _, th := range threads {
		seen[th.GetId()] = struct{}{}
	}
	if g.cfg.Projects != nil {
		threads = appendLegacyProjectThreads(threads, seen, g.cfg.Projects.State(pid).Threads, g.scrubber)
	}
	return &clefpb.ListThreadsResponse{ProjectId: pid, Threads: threads}, nil
}

func (g *Gateway) collectSessionThreads(ctx context.Context, projectID string) []*clefpb.SessionThread {
	g.stateMu.RLock()
	var candidates []*clefpb.Session
	for _, s := range g.sessionsMeta {
		if s.GetProjectId() != projectID || s.GetArchived() {
			continue
		}
		if s.GetParentSessionId() != "" || s.GetWorktreeMode() == "worktree" {
			candidates = append(candidates, s)
		}
	}
	g.stateMu.RUnlock()

	threads := make([]*clefpb.SessionThread, 0, len(candidates))
	for _, s := range candidates {
		threads = append(threads, g.buildSessionThreadSummary(ctx, s))
	}
	return threads
}

func (g *Gateway) buildSessionThreadSummary(ctx context.Context, s *clefpb.Session) *clefpb.SessionThread {
	var diffSummary string
	var diffFiles []projects.DiffFile
	if wt := strings.TrimSpace(s.GetWorktreePath()); wt != "" {
		diffSummary, diffFiles = projects.CollectWorktreeDiff(ctx, wt, s.GetBaseCommit())
	}
	added, deleted := sumDiffCounts(diffFiles)
	mode := s.GetWorktreeMode()
	if mode == "" {
		mode = "direct"
	}
	return &clefpb.SessionThread{
		Id:            s.GetId(),
		Title:         s.GetTitle(),
		Cli:           s.GetToolId(),
		WorktreePath:  s.GetWorktreePath(),
		WorktreeMode:  mode,
		Branch:        s.GetBranch(),
		Status:        g.sessionStatus(s.GetId()),
		DiffSummary:   diffSummary,
		DiffFileCount: clampInt32(len(diffFiles)),
		Added:         clampInt32(added),
		Deleted:       clampInt32(deleted),
		UpdatedAt:     s.GetUpdatedAt(),
	}
}

func sumDiffCounts(files []projects.DiffFile) (added, deleted int) {
	for _, f := range files {
		added += f.Added
		deleted += f.Deleted
	}
	return added, deleted
}

func appendLegacyProjectThreads(
	threads []*clefpb.SessionThread,
	seen map[string]struct{},
	legacy []projects.ExecThread,
	scrubber *SecretScrubber,
) []*clefpb.SessionThread {
	for _, th := range legacy {
		if _, dup := seen[th.ID]; dup {
			continue
		}
		added, deleted := sumDiffCounts(th.DiffFiles)
		threads = append(threads, &clefpb.SessionThread{
			Id: th.ID, Title: th.Title, Cli: th.CLI, EmployeeName: th.EmployeeName,
			WorktreePath: th.WorktreePath, WorktreeMode: th.WorktreeMode, Branch: th.Branch,
			Status: th.Status, ReviewState: th.ReviewState, DiffSummary: th.DiffSummary,
			DiffFileCount: clampInt32(len(th.DiffFiles)), Added: clampInt32(added), Deleted: clampInt32(deleted),
			Prompt: th.Prompt, Output: scrubber.ScrubString(th.Output), Error: th.Error,
			ExitCode: clampInt32(th.ExitCode), UpdatedAt: th.UpdatedAt.UTC().Format(time.RFC3339),
		})
	}
	return threads
}

func (g *Gateway) opProjectDiff(ctx context.Context, _ *peerConn, req *clefpb.RpcRequest) (proto.Message, error) {
	var in clefpb.ProjectDiffRequest
	if err := proto.Unmarshal(req.GetPayload(), &in); err != nil {
		return nil, err
	}
	pid := strings.TrimSpace(in.GetProjectId())
	targetDir, baseCommit := g.resolveDiffTarget(pid, strings.TrimSpace(in.GetSessionId()))
	if targetDir == "" {
		return &clefpb.ProjectDiffResponse{ProjectId: pid}, nil
	}
	_, rawFiles := projects.CollectWorktreeDiff(ctx, targetDir, baseCommit)
	files := make([]*clefpb.DiffFile, 0, len(rawFiles))
	for _, f := range rawFiles {
		files = append(files, &clefpb.DiffFile{
			Path: f.Path, Added: clampInt32(f.Added), Deleted: clampInt32(f.Deleted), Patch: g.scrubber.ScrubString(f.Patch),
		})
	}
	return &clefpb.ProjectDiffResponse{ProjectId: pid, Files: files}, nil
}

func (g *Gateway) resolveDiffTarget(projectID, sessionID string) (dir, baseCommit string) {
	if sessionID != "" {
		if sess := g.sessionSnapshot(sessionID); sess != nil && strings.TrimSpace(sess.GetWorktreePath()) != "" {
			return sess.GetWorktreePath(), sess.GetBaseCommit()
		}
	}
	return g.ProjectDir(projectID), ""
}

func clampInt32(v int) int32 {
	if v > math.MaxInt32 {
		return math.MaxInt32
	}
	if v < math.MinInt32 {
		return math.MinInt32
	}
	return int32(v)
}

func (g *Gateway) opProjectListFiles(_ context.Context, _ *peerConn, req *clefpb.RpcRequest) (proto.Message, error) {
	var in clefpb.ListFilesRequest
	if err := proto.Unmarshal(req.GetPayload(), &in); err != nil {
		return nil, err
	}
	if g.cfg.Projects == nil {
		return &clefpb.ListFilesResponse{}, nil
	}
	entries, _, _, err := g.cfg.Projects.ListWorkspaceFiles(in.GetProjectId(), "project", "")
	if err != nil {
		return nil, err
	}
	nodes := make([]*clefpb.FileNode, 0, len(entries))
	for _, entry := range entries {
		nodes = append(nodes, &clefpb.FileNode{
			Path: entry.Path, Name: entry.Name, IsDir: entry.Kind == "directory", Size: entry.Size, Language: filepath.Ext(entry.Name),
		})
	}
	return &clefpb.ListFilesResponse{Files: nodes}, nil
}

func (g *Gateway) opProjectReadFile(_ context.Context, _ *peerConn, req *clefpb.RpcRequest) (proto.Message, error) {
	var in clefpb.ReadFileRequest
	if err := proto.Unmarshal(req.GetPayload(), &in); err != nil {
		return nil, err
	}
	if g.cfg.Projects == nil {
		return nil, fmt.Errorf("projects manager unavailable")
	}
	data, meta, err := g.cfg.Projects.ReadWorkspaceFile(in.GetProjectId(), "project", "", in.GetRelPath(), 1<<20)
	if err != nil {
		return nil, err
	}
	return &clefpb.ReadFileResponse{RelPath: meta.Path, Content: g.scrubber.ScrubString(string(data)), Revision: meta.Revision}, nil
}

func (g *Gateway) opProjectWriteFile(_ context.Context, _ *peerConn, req *clefpb.RpcRequest) (proto.Message, error) {
	var in clefpb.WriteFileRequest
	if err := proto.Unmarshal(req.GetPayload(), &in); err != nil {
		return nil, err
	}
	if g.cfg.Projects == nil {
		return nil, fmt.Errorf("projects manager unavailable")
	}
	meta, err := g.cfg.Projects.WriteWorkspaceFile(in.GetProjectId(), "project", "", in.GetRelPath(), []byte(in.GetContent()), in.GetExpectedRevision())
	if err != nil {
		return nil, err
	}
	return &clefpb.WriteFileResponse{Revision: meta.Revision}, nil
}

func (g *Gateway) opProfilesList(_ context.Context, _ *peerConn, _ *clefpb.RpcRequest) (proto.Message, error) {
	g.stateMu.RLock()
	defer g.stateMu.RUnlock()
	out := make([]*clefpb.AgentProfile, 0, len(g.profiles))
	for _, p := range g.profiles {
		out = append(out, p)
	}
	return &clefpb.ListProfilesResponse{Profiles: out}, nil
}

func (g *Gateway) opProfilesUpsert(_ context.Context, _ *peerConn, req *clefpb.RpcRequest) (proto.Message, error) {
	var in clefpb.AgentProfile
	if err := proto.Unmarshal(req.GetPayload(), &in); err != nil {
		return nil, err
	}
	if in.GetId() == "" {
		return nil, fmt.Errorf("agent profile id is required")
	}
	g.stateMu.Lock()
	g.profiles[in.GetId()] = &in
	g.stateMu.Unlock()
	return &in, nil
}

func (g *Gateway) opAutomationsList(_ context.Context, _ *peerConn, _ *clefpb.RpcRequest) (proto.Message, error) {
	g.stateMu.RLock()
	defer g.stateMu.RUnlock()
	out := make([]*clefpb.Automation, 0, len(g.automations))
	for _, a := range g.automations {
		out = append(out, a)
	}
	return &clefpb.ListAutomationsResponse{Automations: out}, nil
}

func (g *Gateway) opAutomationsRun(_ context.Context, _ *peerConn, req *clefpb.RpcRequest) (proto.Message, error) {
	var in clefpb.RunAutomationRequest
	if err := proto.Unmarshal(req.GetPayload(), &in); err != nil {
		return nil, err
	}
	return &clefpb.TurnEvent{SessionId: "auto-" + in.GetAutomationId()}, nil
}

func (g *Gateway) opBrowserStatus(ctx context.Context, _ *peerConn, _ *clefpb.RpcRequest) (proto.Message, error) {
	if g.cfg.Browser == nil {
		return &clefpb.BrowserStatus{Connected: false}, nil
	}
	st := g.cfg.Browser.Status(ctx)
	activeURL, pageTitle := "", ""
	if len(st.Tabs) > 0 {
		activeURL = st.Tabs[0].URL
		pageTitle = st.Tabs[0].Title
	}
	return &clefpb.BrowserStatus{
		Connected:   st.EmbeddedConnected || st.AttachAvailable || st.IsolatedRunning,
		BrowserName: st.Mode,
		ActiveUrl:   activeURL,
		PageTitle:   pageTitle,
	}, nil
}

func (g *Gateway) opBrowserAction(ctx context.Context, _ *peerConn, req *clefpb.RpcRequest) (proto.Message, error) {
	var in clefpb.BrowserActionRequest
	if err := proto.Unmarshal(req.GetPayload(), &in); err != nil {
		return nil, err
	}
	if g.cfg.Browser == nil {
		return nil, fmt.Errorf("browser manager unavailable")
	}
	res, err := g.cfg.Browser.ExecuteManual(ctx, "", localbrowser.ActionInput{
		Action: in.GetAction(), URL: in.GetTarget(), Text: in.GetValue(),
	})
	if err != nil {
		return nil, err
	}
	return &clefpb.BrowserActionResponse{Ok: res.Error == "", Detail: res.Title}, nil
}

func (g *Gateway) opBlobFetch(_ context.Context, conn *peerConn, req *clefpb.RpcRequest) (proto.Message, error) {
	var in clefpb.BlobFetchRequest
	if err := proto.Unmarshal(req.GetPayload(), &in); err != nil {
		return nil, err
	}
	if g.cfg.Sessions == nil {
		return nil, fmt.Errorf("sessionlog unavailable")
	}
	data, err := g.cfg.Sessions.ReadAttachment(in.GetSessionId(), in.GetSha256())
	if err != nil {
		return nil, err
	}
	chunk, err := bus.EncodeBinaryChunk(in.GetSha256(), g.scrubber.ScrubBytes(data))
	if err != nil {
		return nil, err
	}
	if err := conn.sendFrame(bus.FrameKindBlobChunk, chunk); err != nil {
		return nil, err
	}
	return &clefpb.BlobFetchResponse{
		Sha256:     in.GetSha256(),
		TotalBytes: uint64(len(data)),
		MimeType:   "application/octet-stream",
	}, nil
}

func (g *Gateway) opSettingsSetLocale(_ context.Context, _ *peerConn, req *clefpb.RpcRequest) (proto.Message, error) {
	var in clefpb.LocaleSettings
	if err := proto.Unmarshal(req.GetPayload(), &in); err != nil {
		return nil, err
	}
	g.stateMu.Lock()
	if in.GetPrefSeq() >= g.localePrefSeq && in.GetLocale() != "" {
		g.locale = in.GetLocale()
		g.localePrefSeq = in.GetPrefSeq()
	}
	out := &clefpb.LocaleSettings{Locale: g.locale, PrefSeq: g.localePrefSeq}
	g.stateMu.Unlock()
	g.publishSync(clefpb.SyncTopic_SYNC_TOPIC_SETTINGS, clefpb.SyncDeltaOp_SYNC_DELTA_OP_LOCALE_UPDATED, "", out)
	return out, nil
}

func (g *Gateway) opSettingsSetPermissionMode(_ context.Context, _ *peerConn, req *clefpb.RpcRequest) (proto.Message, error) {
	var in clefpb.SetPermissionModeRequest
	if err := proto.Unmarshal(req.GetPayload(), &in); err != nil {
		return nil, err
	}
	if in.GetMode() != clefpb.PermissionMode_PERMISSION_MODE_UNSPECIFIED {
		g.stateMu.Lock()
		g.permissionMode = in.GetMode()
		g.stateMu.Unlock()
	}
	return &clefpb.SetPermissionModeRequest{Mode: g.currentPermissionMode()}, nil
}
