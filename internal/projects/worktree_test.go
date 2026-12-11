package projects

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func setupWorktreeTestRepo(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "app.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runWorktreeTestGit(t, dir, "init", "-b", "main")
	runWorktreeTestGit(t, dir, "config", "user.email", "test@solir.local")
	runWorktreeTestGit(t, dir, "config", "user.name", "Solir Test")
	runWorktreeTestGit(t, dir, "add", "app.txt")
	runWorktreeTestGit(t, dir, "commit", "-m", "initial")
}

func runWorktreeTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return string(out)
}

func TestPrepareCollectMergeAndCleanupWorktree(t *testing.T) {
	tmp := t.TempDir()
	repoDir := filepath.Join(tmp, "repo")
	wtBase := filepath.Join(tmp, "worktrees")
	setupWorktreeTestRepo(t, repoDir)

	ctx := context.Background()
	wtPath, mode, branch, baseCommit, err := PrepareSessionWorktree(ctx, repoDir, wtBase, "sess-12345678", "feat-auth")
	if err != nil {
		t.Fatalf("PrepareSessionWorktree failed: %v", err)
	}
	if mode != "worktree" || !strings.HasPrefix(branch, "solir/") || baseCommit == "" {
		t.Fatalf("unexpected worktree metadata: mode=%q branch=%q base=%q", mode, branch, baseCommit)
	}

	// 1. Committed change inside worktree
	if err := os.WriteFile(filepath.Join(wtPath, "committed.txt"), []byte("committed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runWorktreeTestGit(t, wtPath, "config", "user.email", "worker@solir.local")
	runWorktreeTestGit(t, wtPath, "config", "user.name", "Solir Worker")
	runWorktreeTestGit(t, wtPath, "add", "committed.txt")
	runWorktreeTestGit(t, wtPath, "commit", "-m", "worker commit")

	// 2. Modified tracked file (unstaged) + untracked file
	if err := os.WriteFile(filepath.Join(wtPath, "app.txt"), []byte("v1\nv2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wtPath, "untracked.txt"), []byte("fresh\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, diffFiles := CollectWorktreeDiff(ctx, wtPath, baseCommit)
	found := map[string]bool{}
	for _, f := range diffFiles {
		found[f.Path] = true
	}
	for _, want := range []string{"committed.txt", "app.txt", "untracked.txt"} {
		if !found[want] {
			t.Fatalf("expected %q in CollectWorktreeDiff output, got %+v", want, diffFiles)
		}
	}

	res, err := MergeWorktreeIntoProject(ctx, repoDir, wtPath, branch, baseCommit, "merge feat-auth")
	if err != nil {
		t.Fatalf("MergeWorktreeIntoProject failed: %v", err)
	}
	if !res.Merged || res.TargetBranch != "main" {
		t.Fatalf("expected clean merge into main, got %+v", res)
	}

	gotApp, err := os.ReadFile(filepath.Join(repoDir, "app.txt"))
	if err != nil || string(gotApp) != "v1\nv2\n" {
		t.Fatalf("expected merged app.txt in main repo, got %q (err=%v)", string(gotApp), err)
	}
	if _, err := os.Stat(filepath.Join(repoDir, "untracked.txt")); err != nil {
		t.Fatalf("expected untracked.txt merged into main repo: %v", err)
	}
	if status := strings.TrimSpace(runWorktreeTestGit(t, repoDir, "status", "--porcelain")); status != "" {
		t.Fatalf("expected clean main repo after squash merge, got %q", status)
	}

	if err := RemoveWorktreeAndBranch(ctx, repoDir, wtBase, wtPath, branch); err != nil {
		t.Fatalf("RemoveWorktreeAndBranch failed: %v", err)
	}
	if _, err := os.Stat(wtPath); !os.IsNotExist(err) {
		t.Fatalf("expected worktree dir removed, got err=%v", err)
	}
	branches := runWorktreeTestGit(t, repoDir, "branch", "--list", branch)
	if strings.TrimSpace(branches) != "" {
		t.Fatalf("expected branch %q deleted, got %q", branch, branches)
	}
}

func TestMergeWorktreeConflictRollsBackCleanly(t *testing.T) {
	tmp := t.TempDir()
	repoDir := filepath.Join(tmp, "repo")
	wtBase := filepath.Join(tmp, "worktrees")
	setupWorktreeTestRepo(t, repoDir)

	ctx := context.Background()
	wtPath, _, branch, baseCommit, err := PrepareSessionWorktree(ctx, repoDir, wtBase, "sess-conflict", "conflict")
	if err != nil {
		t.Fatalf("PrepareSessionWorktree failed: %v", err)
	}

	if err := os.WriteFile(filepath.Join(repoDir, "app.txt"), []byte("main-change\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runWorktreeTestGit(t, repoDir, "add", "app.txt")
	runWorktreeTestGit(t, repoDir, "commit", "-m", "main edit")

	if err := os.WriteFile(filepath.Join(wtPath, "app.txt"), []byte("thread-change\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := MergeWorktreeIntoProject(ctx, repoDir, wtPath, branch, baseCommit, "merge conflict")
	if err != nil {
		t.Fatalf("expected conflict result rather than error, got %v", err)
	}
	if res.Merged || len(res.ConflictFiles) == 0 || res.ConflictFiles[0] != "app.txt" {
		t.Fatalf("expected conflict on app.txt, got %+v", res)
	}
	if status := strings.TrimSpace(runWorktreeTestGit(t, repoDir, "status", "--porcelain")); status != "" {
		t.Fatalf("expected main repo rolled back cleanly after conflict, got %q", status)
	}
}
