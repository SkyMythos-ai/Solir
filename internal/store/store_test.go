package store

import (
	"path/filepath"
	"testing"

	"github.com/SkyMythos-ai/skybot/internal/domain"
)

func TestOpenAndAtomicUpdate(t *testing.T) {
	home := filepath.Join(t.TempDir(), "skybot-home")
	st, err := Open(home)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	snap := st.Snapshot()
	if len(snap.Employees) != 3 {
		t.Fatalf("expected 3 default employees, got %d", len(snap.Employees))
	}
	if len(snap.IMAdapters) != 4 {
		t.Fatalf("expected 4 default IM adapters, got %d", len(snap.IMAdapters))
	}
	if len(snap.Models) < 3 {
		t.Fatalf("expected default models, got %d", len(snap.Models))
	}

	if err := st.Update(func(s *domain.State) error {
		s.Employees = append(s.Employees, domain.Employee{
			ID:   "custom-qa",
			Name: "QA 专员",
			Role: "QA Engineer",
		})
		return nil
	}); err != nil {
		t.Fatalf("Update failed: %v", err)
	}

	// Re-open from disk to ensure atomic persistence worked.
	st2, err := Open(home)
	if err != nil {
		t.Fatalf("re-Open failed: %v", err)
	}
	if got := len(st2.Snapshot().Employees); got != 4 {
		t.Fatalf("expected 4 employees after reload, got %d", got)
	}
}
