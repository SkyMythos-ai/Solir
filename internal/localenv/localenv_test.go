package localenv

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveCLIPathFindsUserBinAndRejectsUnknownID(t *testing.T) {
	home := t.TempDir()
	binDir := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fakeCodex := filepath.Join(binDir, "codex")
	if err := os.WriteFile(fakeCodex, []byte("#!/bin/sh\necho ok\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", "")
	if got := ResolveCLIPath(home, "codex"); got != fakeCodex {
		t.Fatalf("expected %q, got %q", fakeCodex, got)
	}
	if got := ResolveCLIPath(home, "unknown-cli"); got != "" {
		t.Fatalf("expected empty path for unknown CLI, got %q", got)
	}
}
