package tools

import (
	"context"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// RuntimeModelCatalog describes built-in model and effort metadata for an agent CLI.
type RuntimeModelCatalog struct {
	DefaultModel      string
	Models            []string
	DefaultEffort     string
	EffortLevels      []string
	ModelEffortLevels map[string][]string
}

const (
	agyModelsTTL     = 10 * time.Minute
	agyModelsTimeout = 6 * time.Second
)

var agyEffortOrder = []string{"low", "medium", "high", "xhigh", "max"}

type cachedCLIModels struct {
	catalog   RuntimeModelCatalog
	fetchedAt time.Time
}

var (
	agyModelsMu    sync.RWMutex
	agyModelsCache = make(map[string]cachedCLIModels)
)

var builtinModelCatalog = map[string]RuntimeModelCatalog{
	"claude": {
		DefaultModel:  "claude-sonnet-4-6",
		Models:        []string{"claude-opus-4-6", "claude-sonnet-4-6", "claude-haiku-4-5"},
		DefaultEffort: "high",
		EffortLevels:  []string{"low", "medium", "high", "max"},
		ModelEffortLevels: map[string][]string{
			"claude-opus-4-6":   {"low", "medium", "high", "max"},
			"claude-sonnet-4-6": {"low", "medium", "high"},
			"claude-haiku-4-5":  {"low", "medium"},
		},
	},
	"codex": {
		DefaultModel:  "gpt-5.3-codex",
		Models:        []string{"gpt-5.3-codex", "gpt-5.2-codex", "o4-mini"},
		DefaultEffort: "high",
		EffortLevels:  []string{"low", "medium", "high", "xhigh"},
		ModelEffortLevels: map[string][]string{
			"gpt-5.3-codex": {"low", "medium", "high", "xhigh"},
			"gpt-5.2-codex": {"low", "medium", "high", "xhigh"},
			"o4-mini":       {"low", "medium", "high"},
		},
	},
	"agy": {
		DefaultModel: "gemini-4-neon",
		Models: []string{
			"gemini-4-neon",
			"gemini-4-carbon",
			"gemini-4-hydrogen",
			"gemini-pro-orchestrator-neon",
			"gemini-pro-orchestrator",
			"gemini-pro-orchestrator-argon",
			"claude-opus-5-5",
			"claude-sonnet-5-5",
		},
		DefaultEffort: "high",
		EffortLevels:  []string{"low", "medium", "high", "xhigh"},
		ModelEffortLevels: map[string][]string{
			"gemini-4-neon":                 {"low", "medium", "high", "xhigh"},
			"gemini-4-carbon":               {"low", "medium", "high"},
			"gemini-4-hydrogen":             {"low", "medium", "high", "xhigh"},
			"gemini-pro-orchestrator-neon":  {},
			"gemini-pro-orchestrator":       {},
			"gemini-pro-orchestrator-argon": {},
			"claude-opus-5-5":               {"low", "medium", "high"},
			"claude-sonnet-5-5":             {"low", "medium", "high"},
		},
	},
	"gemini": {
		DefaultModel:  "gemini-2.5-pro",
		Models:        []string{"gemini-2.5-pro", "gemini-2.5-flash"},
		DefaultEffort: "high",
		EffortLevels:  []string{"low", "medium", "high"},
		ModelEffortLevels: map[string][]string{
			"gemini-2.5-pro":   {"low", "medium", "high"},
			"gemini-2.5-flash": {"low", "medium"},
		},
	},
	"qwen": {
		DefaultModel:  "qwen3-coder-plus",
		Models:        []string{"qwen3-coder-plus", "qwen3-coder-flash"},
		DefaultEffort: "medium",
		EffortLevels:  []string{"low", "medium", "high"},
	},
	"pi": {
		DefaultModel:  "claude-sonnet-4-6",
		Models:        []string{"claude-sonnet-4-6", "gpt-5.3-codex"},
		DefaultEffort: "medium",
		EffortLevels:  []string{"low", "medium", "high"},
		ModelEffortLevels: map[string][]string{
			"claude-sonnet-4-6": {"low", "medium", "high"},
			"gpt-5.3-codex":     {"low", "medium", "high"},
		},
	},
	"dsh": {
		DefaultModel:  "deepseek-reasoner",
		Models:        []string{"deepseek-reasoner", "deepseek-chat"},
		DefaultEffort: "high",
		EffortLevels:  []string{"low", "medium", "high"},
		ModelEffortLevels: map[string][]string{
			"deepseek-reasoner": {"medium", "high"},
			"deepseek-chat":     {"low", "medium"},
		},
	},
	"opencode": {
		DefaultModel:  "claude-sonnet-4-6",
		Models:        []string{"claude-sonnet-4-6", "gpt-5.3-codex", "gemini-2.5-pro"},
		DefaultEffort: "medium",
		EffortLevels:  []string{"low", "medium", "high"},
	},
	"grok": {
		DefaultModel:  "grok-3",
		Models:        []string{"grok-3", "grok-3-mini"},
		DefaultEffort: "medium",
		EffortLevels:  []string{"low", "medium", "high"},
		ModelEffortLevels: map[string][]string{
			"grok-3":      {"low", "medium", "high"},
			"grok-3-mini": {"low", "medium"},
		},
	},
}

// CatalogForCLI returns built-in model/effort metadata for cliID.
func CatalogForCLI(cliID string) RuntimeModelCatalog {
	if cat, ok := builtinModelCatalog[cliID]; ok {
		return cat
	}
	return RuntimeModelCatalog{}
}

// CatalogForCLIWithBinary returns built-in model/effort metadata enriched with
// cached dynamic `agy models` output normalized into base models + per-model efforts.
func CatalogForCLIWithBinary(ctx context.Context, cliID, binaryPath string) RuntimeModelCatalog {
	cat := CatalogForCLI(cliID)
	cleanBin := strings.TrimSpace(binaryPath)
	if cliID != "agy" || cleanBin == "" {
		return cat
	}
	cleanBin = filepath.Clean(cleanBin)
	if cached, ok := readCachedAgyCatalog(cleanBin); ok {
		return cached
	}
	rawModels := probeAgyModels(ctx, cleanBin)
	if len(rawModels) == 0 {
		return cat
	}
	normalized := NormalizeAgyCatalog(rawModels)
	if len(normalized.Models) == 0 {
		return cat
	}
	writeCachedAgyCatalog(cleanBin, normalized)
	return normalized
}

// NormalizeAgyCatalog groups raw `agy models` IDs (e.g. `gemini-4-neon-high`)
// into base model families with sorted per-model effort levels.
func NormalizeAgyCatalog(rawModelIDs []string) RuntimeModelCatalog {
	var models []string
	seenModels := make(map[string]bool)
	effortsByModel := make(map[string]map[string]bool)

	for _, raw := range rawModelIDs {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		base, effort, hasSuffix := splitAgyEffortSuffix(id)
		if !seenModels[base] {
			seenModels[base] = true
			models = append(models, base)
		}
		if effortsByModel[base] == nil {
			effortsByModel[base] = make(map[string]bool)
		}
		if hasSuffix {
			effortsByModel[base][effort] = true
		}
	}
	if len(models) == 0 {
		return RuntimeModelCatalog{}
	}

	modelEffortLevels, globalEfforts := buildOrderedEffortMaps(models, effortsByModel)
	defaultModel := models[0]
	return RuntimeModelCatalog{
		DefaultModel:      defaultModel,
		Models:            models,
		DefaultEffort:     pickPreferredEffort(modelEffortLevels[defaultModel]),
		EffortLevels:      globalEfforts,
		ModelEffortLevels: modelEffortLevels,
	}
}

// ResolveAgyModelVariant maps a normalized base model and effort (e.g. `gemini-4-neon`, `xhigh`)
// back into the wire model ID expected by `agy` (e.g. `gemini-4-neon-xhigh`).
func ResolveAgyModelVariant(model, effort string) (string, string) {
	cleanModel := strings.TrimSpace(model)
	cleanEffort := strings.TrimSpace(strings.ToLower(effort))
	if cleanModel == "" {
		return "", cleanEffort
	}
	allowed, ok := lookupAgyAllowedEfforts(cleanModel)
	if !ok || len(allowed) == 0 {
		return cleanModel, cleanEffort
	}
	chosen := cleanEffort
	if chosen == "" || !slices.Contains(allowed, chosen) {
		chosen = pickPreferredEffort(allowed)
	}
	if chosen == "" {
		return cleanModel, ""
	}
	return cleanModel + "-" + chosen, ""
}

func lookupAgyAllowedEfforts(model string) ([]string, bool) {
	agyModelsMu.RLock()
	for _, entry := range agyModelsCache {
		if levels, ok := entry.catalog.ModelEffortLevels[model]; ok {
			agyModelsMu.RUnlock()
			return levels, true
		}
	}
	agyModelsMu.RUnlock()
	levels, ok := builtinModelCatalog["agy"].ModelEffortLevels[model]
	return levels, ok
}

func splitAgyEffortSuffix(id string) (string, string, bool) {
	for _, effort := range agyEffortOrder {
		suffix := "-" + effort
		if strings.HasSuffix(id, suffix) && len(id) > len(suffix) {
			return strings.TrimSuffix(id, suffix), effort, true
		}
	}
	return id, "", false
}

func buildOrderedEffortMaps(
	models []string,
	effortsByModel map[string]map[string]bool,
) (map[string][]string, []string) {
	perModel := make(map[string][]string, len(models))
	globalSet := make(map[string]bool)
	for _, m := range models {
		set := effortsByModel[m]
		ordered := make([]string, 0, len(set))
		for _, lvl := range agyEffortOrder {
			if set[lvl] {
				ordered = append(ordered, lvl)
				globalSet[lvl] = true
			}
		}
		perModel[m] = ordered
	}
	globalOrdered := make([]string, 0, len(globalSet))
	for _, lvl := range agyEffortOrder {
		if globalSet[lvl] {
			globalOrdered = append(globalOrdered, lvl)
		}
	}
	return perModel, globalOrdered
}

func pickPreferredEffort(levels []string) string {
	if len(levels) == 0 {
		return ""
	}
	if slices.Contains(levels, "high") {
		return "high"
	}
	return levels[0]
}

func readCachedAgyCatalog(binPath string) (RuntimeModelCatalog, bool) {
	agyModelsMu.RLock()
	entry, ok := agyModelsCache[binPath]
	agyModelsMu.RUnlock()
	if !ok || len(entry.catalog.Models) == 0 {
		return RuntimeModelCatalog{}, false
	}
	if time.Since(entry.fetchedAt) >= agyModelsTTL {
		return RuntimeModelCatalog{}, false
	}
	return entry.catalog, true
}

func writeCachedAgyCatalog(binPath string, cat RuntimeModelCatalog) {
	agyModelsMu.Lock()
	agyModelsCache[binPath] = cachedCLIModels{
		catalog:   cat,
		fetchedAt: time.Now(),
	}
	agyModelsMu.Unlock()
}

func probeAgyModels(ctx context.Context, binPath string) []string {
	runCtx, cancel := context.WithTimeout(ctx, agyModelsTimeout)
	defer cancel()
	cmd := exec.CommandContext(runCtx, binPath, "models")
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	return ParseAgyModelsOutput(string(out))
}

// ParseAgyModelsOutput extracts ordered, deduplicated model IDs from `agy models` stdout.
func ParseAgyModelsOutput(raw string) []string {
	seen := make(map[string]struct{})
	var out []string
	for rawLine := range strings.SplitSeq(raw, "\n") {
		id := extractAgyModelID(rawLine)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func extractAgyModelID(rawLine string) string {
	line := rawLine
	if idx := strings.LastIndex(line, "\r"); idx >= 0 {
		line = line[idx+1:]
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return ""
	}
	if id, _, hasTab := strings.Cut(line, "\t"); hasTab {
		cand := strings.TrimSpace(id)
		if isValidCLIModelID(cand) {
			return cand
		}
		return ""
	}
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return ""
	}
	cand := fields[0]
	if isValidCLIModelID(cand) {
		return cand
	}
	return ""
}

func isValidCLIModelID(id string) bool {
	if id == "" || !strings.Contains(id, "-") {
		return false
	}
	if !isASCIIAlphaNum(id[0]) {
		return false
	}
	for i := 0; i < len(id); i++ {
		if !isModelIDChar(id[i]) {
			return false
		}
	}
	return true
}

func isASCIIAlphaNum(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9')
}

func isModelIDChar(ch byte) bool {
	if isASCIIAlphaNum(ch) {
		return true
	}
	return ch == '-' || ch == '.' || ch == '_' || ch == ':'
}
