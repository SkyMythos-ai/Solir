package mcp

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSharedTaskBoardCRUDAndSymlinkGuard(t *testing.T) {
	root := t.TempDir()
	board, err := OpenTaskBoard(root)
	if err != nil {
		t.Fatalf("OpenTaskBoard: %v", err)
	}

	task, err := board.Create("Wire UniFFI bindings", "claude", "Phase 2")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	updated, err := board.UpdateStatus(task.ID, "done", "verified")
	if err != nil || updated.Status != "done" {
		t.Fatalf("UpdateStatus: err=%v task=%+v", err, updated)
	}
	items, err := board.List()
	if err != nil || len(items) != 1 || items[0].Status != "done" {
		t.Fatalf("List mismatch: err=%v items=%+v", err, items)
	}

	// Symlink escape guard
	badRoot := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(badRoot, ".solir")); err != nil {
		t.Fatalf("symlink setup: %v", err)
	}
	if _, err := OpenTaskBoard(badRoot); err == nil {
		t.Fatal("expected symlink .solir directory to be rejected")
	}
}
