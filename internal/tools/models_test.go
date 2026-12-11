package tools

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestCatalogForCLIAgyAndQwen(t *testing.T) {
	agyCat := CatalogForCLI("agy")
	if agyCat.DefaultModel != "gemini-4-neon" {
		t.Fatalf("expected agy default model gemini-4-neon, got %q", agyCat.DefaultModel)
	}
	if !slices.Contains(agyCat.Models, "gemini-4-neon") ||
		!slices.Contains(agyCat.Models, "claude-opus-5-5") ||
		!slices.Contains(agyCat.Models, "gemini-pro-orchestrator-neon") {
		t.Fatalf("expected agy catalog to include grouped base models, got %v", agyCat.Models)
	}
	if slices.Contains(agyCat.EffortLevels, "max") {
		t.Fatalf("expected agy effort levels not to include unsupported max, got %v", agyCat.EffortLevels)
	}
	if !slices.Equal(agyCat.ModelEffortLevels["gemini-4-neon"], []string{"low", "medium", "high", "xhigh"}) {
		t.Fatalf("unexpected gemini-4-neon efforts: %v", agyCat.ModelEffortLevels["gemini-4-neon"])
	}
	if !slices.Equal(agyCat.ModelEffortLevels["gemini-4-carbon"], []string{"low", "medium", "high"}) {
		t.Fatalf("unexpected gemini-4-carbon efforts: %v", agyCat.ModelEffortLevels["gemini-4-carbon"])
	}
	if len(agyCat.ModelEffortLevels["gemini-pro-orchestrator-neon"]) != 0 {
		t.Fatalf("expected orchestrator model to have zero effort levels, got %v", agyCat.ModelEffortLevels["gemini-pro-orchestrator-neon"])
	}
	if ContextWindowForModel("claude", "claude-sonnet-4-6") != 200_000 {
		t.Fatalf("expected claude context window 200000")
	}
	if ContextWindowForModel("codex", "gpt-5.3-codex") != 400_000 {
		t.Fatalf("expected codex gpt-5.3-codex context window 400000")
	}
	if ContextWindowForModel("agy", "gemini-4-neon") != 1_048_576 {
		t.Fatalf("expected agy gemini-4-neon context window 1048576")
	}
	if ContextWindowForModel("agy", "claude-opus-5-5") != 200_000 {
		t.Fatalf("expected agy claude-opus-5-5 context window 200000")
	}

	if qwenCat := CatalogForCLI("qwen"); qwenCat.DefaultModel == "" || len(qwenCat.Models) == 0 {
		t.Fatalf("expected non-empty qwen catalog, got %+v", qwenCat)
	}
	if ocCat := CatalogForCLI("opencode"); ocCat.DefaultModel == "" || len(ocCat.Models) == 0 {
		t.Fatalf("expected non-empty opencode catalog, got %+v", ocCat)
	}
}

func TestNormalizeAgyCatalogAndResolveVariant(t *testing.T) {
	raw := []string{
		"gemini-4-neon-xhigh",
		"gemini-4-neon-low",
		"gemini-4-neon-high",
		"gemini-4-carbon-medium",
		"gemini-pro-orchestrator",
	}
	norm := NormalizeAgyCatalog(raw)
	wantModels := []string{"gemini-4-neon", "gemini-4-carbon", "gemini-pro-orchestrator"}
	if !slices.Equal(norm.Models, wantModels) {
		t.Fatalf("expected normalized models %v, got %v", wantModels, norm.Models)
	}
	if !slices.Equal(norm.ModelEffortLevels["gemini-4-neon"], []string{"low", "high", "xhigh"}) {
		t.Fatalf("expected ordered efforts [low high xhigh], got %v", norm.ModelEffortLevels["gemini-4-neon"])
	}
	if len(norm.ModelEffortLevels["gemini-pro-orchestrator"]) != 0 {
		t.Fatalf("expected empty effort slice for orchestrator, got %v", norm.ModelEffortLevels["gemini-pro-orchestrator"])
	}

	wireM, wireE := ResolveAgyModelVariant("gemini-4-neon", "xhigh")
	if wireM != "gemini-4-neon-xhigh" || wireE != "" {
		t.Fatalf("expected (gemini-4-neon-xhigh, \"\"), got (%q, %q)", wireM, wireE)
	}
	wireM2, wireE2 := ResolveAgyModelVariant("gemini-4-carbon", "")
	if wireM2 != "gemini-4-carbon-high" || wireE2 != "" {
		t.Fatalf("expected (gemini-4-carbon-high, \"\"), got (%q, %q)", wireM2, wireE2)
	}
	wireM3, wireE3 := ResolveAgyModelVariant("gemini-pro-orchestrator", "xhigh")
	if wireM3 != "gemini-pro-orchestrator" || wireE3 != "xhigh" {
		t.Fatalf("expected passthrough for orchestrator, got (%q, %q)", wireM3, wireE3)
	}
}

func TestParseAgyModelsOutput(t *testing.T) {
	raw := "\r⠋ Fetching available models...\r⠦ Fetching available models...\rgemini-4-neon-high\tGemini 4 Neon (High)\n" +
		"gemini-4-neon-high\tGemini 4 Neon (High)\n" +
		"claude-opus-5-5-high\tClaude Opus 5.5 (High)\n" +
		"Fetching available models...\n" +
		"bad line without dash\n"
	got := ParseAgyModelsOutput(raw)
	want := []string{"gemini-4-neon-high", "claude-opus-5-5-high"}
	if !slices.Equal(got, want) {
		t.Fatalf("ParseAgyModelsOutput mismatch: got %v want %v", got, want)
	}
}

func TestCatalogForCLIWithBinaryAgyDynamicAndFallback(t *testing.T) {
	tmpDir := t.TempDir()
	goodBin := filepath.Join(tmpDir, "agy-good")
	goodScript := "#!/bin/sh\nif [ \"$1\" = \"models\" ]; then\n  printf 'gemini-4-test-high\\tTest High\\ngemini-4-test-low\\tTest Low\\nclaude-5-test-medium\\tClaude Test\\n'\n  exit 0\nfi\nexit 1\n"
	if err := os.WriteFile(goodBin, []byte(goodScript), 0o755); err != nil {
		t.Fatal(err)
	}

	cat := CatalogForCLIWithBinary(context.Background(), "agy", goodBin)
	if cat.DefaultModel != "gemini-4-test" {
		t.Fatalf("expected dynamic default model gemini-4-test, got %q", cat.DefaultModel)
	}
	wantModels := []string{"gemini-4-test", "claude-5-test"}
	if !slices.Equal(cat.Models, wantModels) {
		t.Fatalf("expected dynamic models %v, got %v", wantModels, cat.Models)
	}
	if !slices.Equal(cat.ModelEffortLevels["gemini-4-test"], []string{"low", "high"}) {
		t.Fatalf("expected per-model efforts [low high], got %v", cat.ModelEffortLevels["gemini-4-test"])
	}

	failBin := filepath.Join(tmpDir, "agy-fail")
	if err := os.WriteFile(failBin, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	fallbackCat := CatalogForCLIWithBinary(context.Background(), "agy", failBin)
	builtin := CatalogForCLI("agy")
	if fallbackCat.DefaultModel != builtin.DefaultModel || !slices.Equal(fallbackCat.Models, builtin.Models) {
		t.Fatalf("expected fallback to builtin agy catalog, got %+v", fallbackCat)
	}
}
