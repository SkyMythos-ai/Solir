package runtime

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCompatRegistryMonotonicCapabilityNarrowing(t *testing.T) {
	dir := t.TempDir()
	fakeBin := filepath.Join(dir, "claude")
	if err := os.WriteFile(fakeBin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write fake bin: %v", err)
	}

	reg := LoadCompatRegistry("")
	caps, _, err := reg.ResolveCapabilities("claude", fakeBin)
	if err != nil || !caps.AllowMCPConfig || !caps.AllowStreamJSON {
		t.Fatalf("expected initial full caps, got err=%v caps=%+v", err, caps)
	}

	narrowed := reg.NarrowOnUnknownOption("claude", fakeBin, "error: unknown option '--mcp-config'")
	if narrowed.AllowMCPConfig {
		t.Fatal("expected AllowMCPConfig narrowed to false")
	}
	if !narrowed.AllowStreamJSON {
		t.Fatal("expected unrelated capability AllowStreamJSON preserved")
	}

	// Subsequent resolve must return cached narrowed capabilities (never widen)
	again, _, err := reg.ResolveCapabilities("claude", fakeBin)
	if err != nil || again.AllowMCPConfig {
		t.Fatalf("expected cached narrowed AllowMCPConfig=false, got err=%v caps=%+v", err, again)
	}
}
