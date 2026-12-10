package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// SharedTask is a git-tracked, zero-SQLite task entry stored in `<project>/.solir/tasks.json`
// (Research Blueprint §7.1: absorbed from Mira Terminal tasks.ts with atomic lock + noLinks guard).
type SharedTask struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Status    string    `json:"status"` // "open" | "in_progress" | "blocked" | "done"
	Assignee  string    `json:"assignee,omitempty"`
	Notes     string    `json:"notes,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type taskBoardFile struct {
	SchemaVersion string       `json:"schemaVersion"`
	Tasks         []SharedTask `json:"tasks"`
}

// TaskBoard manages `<projectRoot>/.solir/tasks.json` with atomic lock & symlink escape prevention.
type TaskBoard struct {
	projectRoot string
	solirDir    string
	tasksPath   string
	lockDir     string
}

// OpenTaskBoard validates project paths (rejecting symlink escape via noLinks) and opens the board.
func OpenTaskBoard(projectRoot string) (*TaskBoard, error) {
	absRoot, err := filepath.Abs(projectRoot)
	if err != nil {
		return nil, err
	}
	solirDir := filepath.Join(absRoot, ".solir")
	if err := ensureNoSymlinkPath(absRoot, solirDir); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(solirDir, 0o755); err != nil {
		return nil, err
	}
	return &TaskBoard{
		projectRoot: absRoot,
		solirDir:    solirDir,
		tasksPath:   filepath.Join(solirDir, "tasks.json"),
		lockDir:     filepath.Join(solirDir, "tasks.lock"),
	}, nil
}

// List returns all tasks from `.solir/tasks.json`.
func (b *TaskBoard) List() ([]SharedTask, error) {
	if err := ensureNoSymlinkPath(b.projectRoot, b.tasksPath); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(b.tasksPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []SharedTask{}, nil
		}
		return nil, err
	}
	var doc taskBoardFile
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	return doc.Tasks, nil
}

// Create adds a new shared task atomically under directory lock.
func (b *TaskBoard) Create(title, assignee, notes string) (SharedTask, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return SharedTask{}, errors.New("task title is required")
	}
	assignee = strings.TrimSpace(assignee)
	notes = strings.TrimSpace(notes)
	var created SharedTask
	err := b.withLock(func() error {
		tasks, err := b.List()
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		created = SharedTask{
			ID:        fmt.Sprintf("st-%d", now.UnixNano()),
			Title:     title,
			Status:    "open",
			Assignee:  assignee,
			Notes:     notes,
			CreatedAt: now,
			UpdatedAt: now,
		}
		tasks = append(tasks, created)
		return b.writeLocked(tasks)
	})
	return created, err
}

// UpdateStatus transitions an existing shared task's status and notes atomically.
func (b *TaskBoard) UpdateStatus(id, status, notes string) (SharedTask, error) {
	id = strings.TrimSpace(id)
	status = strings.TrimSpace(status)
	notes = strings.TrimSpace(notes)
	var updated SharedTask
	err := b.withLock(func() error {
		tasks, err := b.List()
		if err != nil {
			return err
		}
		for i := range tasks {
			if tasks[i].ID == id {
				if status != "" {
					tasks[i].Status = status
				}
				if notes != "" {
					tasks[i].Notes = notes
				}
				tasks[i].UpdatedAt = time.Now().UTC()
				updated = tasks[i]
				return b.writeLocked(tasks)
			}
		}
		return fmt.Errorf("shared task %s not found", id)
	})
	return updated, err
}

func (b *TaskBoard) withLock(fn func() error) error {
	deadline := time.Now().Add(3 * time.Second)
	for {
		err := os.Mkdir(b.lockDir, 0o700)
		if err == nil {
			defer func() { _ = os.Remove(b.lockDir) }()
			return fn()
		}
		if !errors.Is(err, os.ErrExist) {
			return err
		}
		if time.Now().After(deadline) {
			return errors.New("timed out waiting for .solir/tasks.lock")
		}
		time.Sleep(15 * time.Millisecond)
	}
}

func (b *TaskBoard) writeLocked(tasks []SharedTask) error {
	if err := ensureNoSymlinkPath(b.projectRoot, b.tasksPath); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(taskBoardFile{
		SchemaVersion: "solir.tasks/v1",
		Tasks:         tasks,
	}, "", "  ")
	if err != nil {
		return err
	}
	tmp := b.tasksPath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, b.tasksPath)
}

// ensureNoSymlinkPath rejects symlink escape along target components inside projectRoot.
func ensureNoSymlinkPath(root, target string) error {
	rel, err := filepath.Rel(root, target)
	if err != nil || strings.HasPrefix(rel, "..") {
		return errors.New("path escapes project root")
	}
	cur := root
	for seg := range strings.SplitSeq(rel, string(filepath.Separator)) {
		if seg == "" || seg == "." {
			continue
		}
		cur = filepath.Join(cur, seg)
		info, err := os.Lstat(cur)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink escape blocked at %s", cur)
		}
	}
	return nil
}
