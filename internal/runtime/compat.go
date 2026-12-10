package runtime

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// AgentCompatEntry declares dual-track CLI compatibility rules (Research Blueprint §7.2).
type AgentCompatEntry struct {
	AgentID            string            `json:"agentId"`
	MinProtocolVersion string            `json:"minProtocolVersion"`
	PackageManagerHint string            `json:"packageManagerHint"`
	SupportsACP        bool              `json:"supportsAcp"`
	SupportsStreamJSON bool              `json:"supportsStreamJson"`
	SupportsMCPConfig  bool              `json:"supportsMcpConfig"`
	ModelMinVersions   map[string]string `json:"modelMinVersions,omitempty"`
}

// AgentCompatConfig is the single-source `agent-compat.json` schema.
type AgentCompatConfig struct {
	SchemaVersion string                      `json:"schemaVersion"`
	Agents        map[string]AgentCompatEntry `json:"agents"`
}

// CapabilityProbeKey caches narrowed capabilities keyed by (realpath + mtimeMs).
type CapabilityProbeKey struct {
	RealPath string
	MtimeMs  int64
}

// NarrowedCapabilities tracks runtime-discovered flag restrictions.
// INVARIANT: capabilities may ONLY narrow on `unknown option` stderr, NEVER widen.
type NarrowedCapabilities struct {
	AllowACP        bool
	AllowStreamJSON bool
	AllowMCPConfig  bool
}

// CompatRegistry loads `agent-compat.json` and enforces monotonic capability narrowing.
type CompatRegistry struct {
	mu       sync.RWMutex
	config   AgentCompatConfig
	narrowed map[CapabilityProbeKey]NarrowedCapabilities
}

// DefaultCompatConfig returns the built-in Solir compatibility policy for Claude, Codex, Gemini, and Grok.
func DefaultCompatConfig() AgentCompatConfig {
	return AgentCompatConfig{
		SchemaVersion: "solir.agent-compat/v1",
		Agents: map[string]AgentCompatEntry{
			"claude": {
				AgentID:            "claude",
				MinProtocolVersion: "1.0.0",
				PackageManagerHint: "brew upgrade claude-code",
				SupportsACP:        true,
				SupportsStreamJSON: true,
				SupportsMCPConfig:  true,
			},
			"codex": {
				AgentID:            "codex",
				MinProtocolVersion: "0.20.0",
				PackageManagerHint: "npm i -g @openai/codex",
				SupportsACP:        true,
				SupportsStreamJSON: true,
				SupportsMCPConfig:  true,
			},
			"gemini": {
				AgentID:            "gemini",
				MinProtocolVersion: "0.5.0",
				PackageManagerHint: "npm i -g @google/gemini-cli",
				SupportsACP:        true,
				SupportsStreamJSON: true,
				SupportsMCPConfig:  true,
			},
			"grok": {
				AgentID:            "grok",
				MinProtocolVersion: "1.0.0",
				PackageManagerHint: "brew upgrade grok",
				SupportsACP:        true,
				SupportsStreamJSON: true,
				SupportsMCPConfig:  false,
			},
		},
	}
}

// LoadCompatRegistry reads `agent-compat.json` if present, otherwise uses DefaultCompatConfig.
func LoadCompatRegistry(path string) *CompatRegistry {
	cfg := DefaultCompatConfig()
	if strings.TrimSpace(path) != "" {
		if raw, err := os.ReadFile(path); err == nil {
			var parsed AgentCompatConfig
			if json.Unmarshal(raw, &parsed) == nil && len(parsed.Agents) > 0 {
				cfg = parsed
			}
		}
	}
	return &CompatRegistry{
		config:   cfg,
		narrowed: make(map[CapabilityProbeKey]NarrowedCapabilities),
	}
}

// ResolveCapabilities returns effective capabilities for a binary path, respecting prior narrowing.
func (r *CompatRegistry) ResolveCapabilities(agentID, binPath string) (NarrowedCapabilities, CapabilityProbeKey, error) {
	entry, ok := r.config.Agents[strings.ToLower(strings.TrimSpace(agentID))]
	if !ok {
		return NarrowedCapabilities{}, CapabilityProbeKey{}, errors.New("unknown agentId in agent-compat.json")
	}
	key := buildProbeKey(binPath)
	r.mu.RLock()
	cached, found := r.narrowed[key]
	r.mu.RUnlock()
	if found {
		return cached, key, nil
	}
	return NarrowedCapabilities{
		AllowACP:        entry.SupportsACP,
		AllowStreamJSON: entry.SupportsStreamJSON,
		AllowMCPConfig:  entry.SupportsMCPConfig,
	}, key, nil
}

// NarrowOnUnknownOption monotonically disables an unsupported flag after observing stderr errors.
func (r *CompatRegistry) NarrowOnUnknownOption(agentID, binPath, stderrLine string) NarrowedCapabilities {
	caps, key, err := r.ResolveCapabilities(agentID, binPath)
	if err != nil {
		return NarrowedCapabilities{}
	}
	lower := strings.ToLower(stderrLine)
	if strings.Contains(lower, "unknown option") || strings.Contains(lower, "unrecognized") {
		if strings.Contains(lower, "mcp") {
			caps.AllowMCPConfig = false
		}
		if strings.Contains(lower, "stream-json") || strings.Contains(lower, "output-format") {
			caps.AllowStreamJSON = false
		}
		if strings.Contains(lower, "acp") {
			caps.AllowACP = false
		}
	}
	r.mu.Lock()
	r.narrowed[key] = caps
	r.mu.Unlock()
	return caps
}

func buildProbeKey(binPath string) CapabilityProbeKey {
	resolved, err := filepath.EvalSymlinks(binPath)
	if err != nil {
		resolved = binPath
	}
	var mtimeMs int64
	if info, err := os.Stat(resolved); err == nil {
		mtimeMs = info.ModTime().UnixMilli()
	}
	return CapabilityProbeKey{RealPath: resolved, MtimeMs: mtimeMs}
}
