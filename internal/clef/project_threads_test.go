package clef

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/SkyMythos-ai/skybot/internal/auth"
	"github.com/SkyMythos-ai/skybot/internal/bus"
	clefpb "github.com/SkyMythos-ai/skybot/internal/clef/pb"
	"github.com/SkyMythos-ai/skybot/internal/projects"
	"github.com/SkyMythos-ai/skybot/internal/sandbox"
	"github.com/SkyMythos-ai/skybot/internal/sessionlog"
	"github.com/SkyMythos-ai/skybot/internal/tools"
)

func openTestProjectGateway(t *testing.T, solirHome, userHome string) *Gateway {
	t.Helper()
	authMgr, err := auth.Open(solirHome)
	if err != nil {
		t.Fatal(err)
	}
	trust, err := auth.OpenTrustAuthority(solirHome)
	if err != nil {
		t.Fatal(err)
	}
	sessStore, err := sessionlog.Open(solirHome)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := sandbox.OpenPolicyStore(solirHome, userHome)
	if err != nil {
		t.Fatal(err)
	}
	toolMgr, err := tools.OpenManager(solirHome, userHome, policy)
	if err != nil {
		t.Fatal(err)
	}
	projMgr := projects.NewManager(solirHome, userHome, nil)
	gw, err := NewGateway(GatewayConfig{
		SolirHome: solirHome,
		UserHome:  userHome,
		Auth:      authMgr,
		Trust:     trust,
		Bus:       bus.NewEventBus(32),
		Sessions:  sessStore,
		Policy:    policy,
		Tools:     toolMgr,
		Projects:  projMgr,
	})
	if err != nil {
		t.Fatal(err)
	}
	projMgr.SetProjectDirProvider(gw.ProjectDir)
	return gw
}

func callGatewayTestRPC(
	t *testing.T,
	clientPipe net.Conn,
	reqID string,
	op clefpb.ClefOp,
	reqMsg proto.Message,
	resMsg proto.Message,
) {
	t.Helper()
	payload, err := proto.Marshal(reqMsg)
	if err != nil {
		t.Fatal(err)
	}
	reqBytes, err := proto.Marshal(&clefpb.RpcRequest{
		ReqId:   reqID,
		Op:      op,
		Payload: payload,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := bus.EncodeFrame(clientPipe, bus.FrameKindRPCReq, reqBytes); err != nil {
		t.Fatalf("EncodeFrame %s: %v", reqID, err)
	}
	for {
		kind, body, err := bus.DecodeFrame(clientPipe)
		if err != nil {
			t.Fatalf("DecodeFrame %s: %v", reqID, err)
		}
		if kind != bus.FrameKindRPCRes {
			continue
		}
		var rpcRes clefpb.RpcResponse
		if err := proto.Unmarshal(body, &rpcRes); err != nil {
			t.Fatal(err)
		}
		if !rpcRes.GetOk() {
			t.Fatalf("RPC %s failed: %+v", reqID, rpcRes.GetError())
		}
		if resMsg != nil {
			if err := proto.Unmarshal(rpcRes.GetPayload(), resMsg); err != nil {
				t.Fatal(err)
			}
		}
		return
	}
}

func initGatewayGitRepo(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "-b", "main"},
		{"config", "user.email", "test@solir.local"},
		{"config", "user.name", "Solir Test"},
		{"add", "README.md"},
		{"commit", "-m", "init"},
	} {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}
}

func TestProjectMainSessionWorktreeThreadLifecycleAndPersistence(t *testing.T) {
	tmp := t.TempDir()
	solirHome := filepath.Join(tmp, "solir-home")
	userHome := filepath.Join(tmp, "user-home")
	repoDir := filepath.Join(userHome, "workspace-repo")
	initGatewayGitRepo(t, repoDir)

	gw := openTestProjectGateway(t, solirHome, userHome)
	serverPipe, clientPipe := net.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	serveDone := make(chan struct{})
	go func() {
		defer close(serveDone)
		_ = gw.ServeStream(ctx, serverPipe, PeerContext{
			Principal: auth.Principal{Kind: "local", Name: "Desktop Host"},
			Transport: "unix-socket",
		})
	}()

	var proj clefpb.Project
	callGatewayTestRPC(t, clientPipe, "p1", clefpb.ClefOp_CLEF_OP_PROJECT_CREATE, &clefpb.CreateProjectRequest{
		Name:            "Repo",
		Dir:             repoDir,
		CoordinatorTool: "claude",
	}, &proj)
	if proj.GetMainSessionId() == "" || !proj.GetIsGitRepo() {
		t.Fatalf("expected persisted MainSessionId and IsGitRepo, got %+v", &proj)
	}

	var thread clefpb.Session
	callGatewayTestRPC(t, clientPipe, "s1", clefpb.ClefOp_CLEF_OP_SESSION_CREATE, &clefpb.CreateSessionRequest{
		Title:       "Auth Thread",
		ProjectId:   proj.GetId(),
		ToolId:      "codex",
		UseWorktree: true,
	}, &thread)
	if thread.GetWorktreeMode() != "worktree" || thread.GetWorktreePath() == "" || thread.GetBaseCommit() == "" || thread.GetParentSessionId() != proj.GetMainSessionId() {
		t.Fatalf("expected worktree thread linked to main session, got %+v", &thread)
	}

	if err := os.WriteFile(filepath.Join(thread.GetWorktreePath(), "feature.txt"), []byte("new feature\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var diffRes clefpb.ProjectDiffResponse
	callGatewayTestRPC(t, clientPipe, "d1", clefpb.ClefOp_CLEF_OP_PROJECT_DIFF, &clefpb.ProjectDiffRequest{
		ProjectId: proj.GetId(),
		SessionId: thread.GetId(),
	}, &diffRes)
	if len(diffRes.GetFiles()) != 1 || diffRes.GetFiles()[0].GetPath() != "feature.txt" {
		t.Fatalf("expected feature.txt in thread diff, got %+v", diffRes.GetFiles())
	}

	var listThreads clefpb.ListThreadsResponse
	callGatewayTestRPC(t, clientPipe, "t1", clefpb.ClefOp_CLEF_OP_PROJECT_LIST_THREADS, &clefpb.ListThreadsRequest{
		ProjectId: proj.GetId(),
	}, &listThreads)
	if len(listThreads.GetThreads()) != 1 || listThreads.GetThreads()[0].GetId() != thread.GetId() || listThreads.GetThreads()[0].GetDiffFileCount() != 1 {
		t.Fatalf("expected 1 worktree thread with diff count 1, got %+v", listThreads.GetThreads())
	}

	cancel()
	_ = clientPipe.Close()
	_ = serverPipe.Close()
	<-serveDone
	_ = gw.Close()

	// Re-open Gateway from disk and confirm Projects + MainSessionId + Worktree Thread persisted.
	gw2 := openTestProjectGateway(t, solirHome, userHome)
	defer func() { _ = gw2.Close() }()
	boot, err := gw2.buildBootstrap()
	if err != nil {
		t.Fatalf("buildBootstrap after restart: %v", err)
	}
	if len(boot.GetProjects()) != 1 || boot.GetProjects()[0].GetMainSessionId() != proj.GetMainSessionId() {
		t.Fatalf("expected restored project with MainSessionId, got %+v", boot.GetProjects())
	}
	if len(boot.GetSessions()) != 2 {
		t.Fatalf("expected 2 restored sessions (main + thread), got %d", len(boot.GetSessions()))
	}

	sPipe2, cPipe2 := net.Pipe()
	ctx2, cancel2 := context.WithCancel(context.Background())
	serveDone2 := make(chan struct{})
	go func() {
		defer close(serveDone2)
		_ = gw2.ServeStream(ctx2, sPipe2, PeerContext{
			Principal: auth.Principal{Kind: "local", Name: "Desktop Host"},
			Transport: "unix-socket",
		})
	}()
	defer func() {
		cancel2()
		_ = cPipe2.Close()
		_ = sPipe2.Close()
		<-serveDone2
	}()

	var mergeRes clefpb.MergeSessionResponse
	callGatewayTestRPC(t, cPipe2, "m1", clefpb.ClefOp_CLEF_OP_SESSION_MERGE, &clefpb.MergeSessionRequest{
		SessionId:       thread.GetId(),
		CommitMessage:   "merge auth thread",
		CleanupWorktree: true,
	}, &mergeRes)
	if !mergeRes.GetMerged() || mergeRes.GetTargetBranch() != "main" {
		t.Fatalf("expected clean merge on restarted gateway, got %+v", &mergeRes)
	}
	gotFeature, err := os.ReadFile(filepath.Join(repoDir, "feature.txt"))
	if err != nil || strings.TrimSpace(string(gotFeature)) != "new feature" {
		t.Fatalf("expected merged feature.txt in main repo, got %q (err=%v)", string(gotFeature), err)
	}
	if _, err := os.Stat(thread.GetWorktreePath()); !os.IsNotExist(err) {
		t.Fatalf("expected worktree dir removed on cleanup merge, got err=%v", err)
	}
}
