package clef

import (
	"encoding/json"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"sort"

	clefpb "github.com/SkyMythos-ai/skybot/internal/clef/pb"
	"github.com/SkyMythos-ai/skybot/internal/maas"
)

type persistedProjectRecord struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Dir             string   `json:"dir"`
	Dirs            []string `json:"dirs,omitempty"`
	Branch          string   `json:"branch"`
	CoordinatorTool string   `json:"coordinatorTool"`
	IsGitRepo       bool     `json:"isGitRepo"`
	Archived        bool     `json:"archived"`
	MainSessionID   string   `json:"mainSessionId,omitempty"`
}

type persistedSessionRecord struct {
	ID               string `json:"id"`
	Title            string `json:"title"`
	ProjectID        string `json:"projectId,omitempty"`
	WorktreePath     string `json:"worktreePath,omitempty"`
	Branch           string `json:"branch,omitempty"`
	BaseCommit       string `json:"baseCommit,omitempty"`
	WorktreeMode     string `json:"worktreeMode,omitempty"`
	AgentProfileID   string `json:"agentProfileId,omitempty"`
	SandboxProfileID string `json:"sandboxProfileId,omitempty"`
	ParentSessionID  string `json:"parentSessionId,omitempty"`
	ToolID           string `json:"toolId"`
	PermissionMode   int32  `json:"permissionMode"`
	UpdatedAt        string `json:"updatedAt"`
	Archived         bool   `json:"archived,omitempty"`
}

type persistedGatewayState struct {
	Projects      []persistedProjectRecord         `json:"projects,omitempty"`
	Sessions      []persistedSessionRecord         `json:"sessions,omitempty"`
	MaasProviders []*maas.MaasProvider             `json:"maasProviders,omitempty"`
	MaasRouting   map[string]maas.CLIRoutingConfig `json:"maasRouting,omitempty"`
}

func defaultMaasRouting() map[string]maas.CLIRoutingConfig {
	out := make(map[string]maas.CLIRoutingConfig, len(maas.TargetCLIs))
	for _, cli := range maas.TargetCLIs {
		out[cli] = maas.CLIRoutingConfig{Mode: "native"}
	}
	return out
}

func (g *Gateway) stateMetaPath() string {
	if g.cfg.SolirHome == "" {
		return ""
	}
	return filepath.Join(g.cfg.SolirHome, "meta", "gateway_state.json")
}

func (g *Gateway) maasKeysPath() string {
	if g.cfg.SolirHome == "" {
		return ""
	}
	return filepath.Join(g.cfg.SolirHome, "meta", "maas_keys.json")
}

func (g *Gateway) loadPersistedState() {
	path := g.stateMetaPath()
	if path == "" {
		return
	}
	if raw, err := os.ReadFile(path); err == nil {
		var st persistedGatewayState
		if uErr := json.Unmarshal(raw, &st); uErr == nil {
			g.applyLoadedGatewayState(st)
		} else {
			slog.Debug("gateway state unmarshal skipped", "err", uErr)
		}
	}
	if keyRaw, err := os.ReadFile(g.maasKeysPath()); err == nil {
		var keys map[string]string
		if uErr := json.Unmarshal(keyRaw, &keys); uErr == nil {
			g.stateMu.Lock()
			g.maasAPIKeys = keys
			g.stateMu.Unlock()
		}
	}
	g.refreshScrubberSecrets()
}

func (g *Gateway) applyLoadedGatewayState(st persistedGatewayState) {
	g.stateMu.Lock()
	defer g.stateMu.Unlock()
	for _, p := range st.Projects {
		if p.ID == "" {
			continue
		}
		g.projectsMeta[p.ID] = &clefpb.Project{
			Id: p.ID, Name: p.Name, Dir: p.Dir, Dirs: p.Dirs,
			Branch: p.Branch, CoordinatorTool: p.CoordinatorTool,
			IsGitRepo: p.IsGitRepo, Archived: p.Archived,
			MainSessionId: p.MainSessionID,
		}
	}
	for _, s := range st.Sessions {
		if s.ID == "" {
			continue
		}
		g.sessionsMeta[s.ID] = &clefpb.Session{
			Id: s.ID, Title: s.Title, ProjectId: s.ProjectID,
			WorktreePath: s.WorktreePath, Branch: s.Branch,
			BaseCommit: s.BaseCommit, WorktreeMode: s.WorktreeMode,
			AgentProfileId: s.AgentProfileID, SandboxProfileId: s.SandboxProfileID,
			ParentSessionId: s.ParentSessionID, ToolId: s.ToolID,
			PermissionMode: clefpb.PermissionMode(s.PermissionMode),
			UpdatedAt:      s.UpdatedAt, Archived: s.Archived,
		}
	}
	for _, prov := range st.MaasProviders {
		if prov != nil && prov.ID != "" {
			g.maasProviders[prov.ID] = prov
		}
	}
	maps.Copy(g.maasRouting, st.MaasRouting)
}

func (g *Gateway) savePersistedState() {
	path := g.stateMetaPath()
	if path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		slog.Debug("create meta dir failed", "err", err)
		return
	}
	snap, keysCopy := g.snapshotPersistPayload()
	if raw, err := json.MarshalIndent(snap, "", "  "); err == nil {
		if wErr := writeAtomicMetaFile(path, raw); wErr != nil {
			slog.Debug("save gateway state failed", "err", wErr)
		}
	}
	if keyRaw, err := json.Marshal(keysCopy); err == nil {
		if wErr := writeAtomicMetaFile(g.maasKeysPath(), keyRaw); wErr != nil {
			slog.Debug("save maas keys failed", "err", wErr)
		}
	}
}

func (g *Gateway) snapshotPersistPayload() (persistedGatewayState, map[string]string) {
	g.stateMu.RLock()
	defer g.stateMu.RUnlock()
	projs := make([]persistedProjectRecord, 0, len(g.projectsMeta))
	for _, p := range g.projectsMeta {
		projs = append(projs, persistedProjectRecord{
			ID: p.GetId(), Name: p.GetName(), Dir: p.GetDir(), Dirs: p.GetDirs(),
			Branch: p.GetBranch(), CoordinatorTool: p.GetCoordinatorTool(),
			IsGitRepo: p.GetIsGitRepo(), Archived: p.GetArchived(),
			MainSessionID: p.GetMainSessionId(),
		})
	}
	sort.Slice(projs, func(i, j int) bool { return projs[i].ID < projs[j].ID })
	sessions := make([]persistedSessionRecord, 0, len(g.sessionsMeta))
	for _, s := range g.sessionsMeta {
		sessions = append(sessions, persistedSessionRecord{
			ID: s.GetId(), Title: s.GetTitle(), ProjectID: s.GetProjectId(),
			WorktreePath: s.GetWorktreePath(), Branch: s.GetBranch(),
			BaseCommit: s.GetBaseCommit(), WorktreeMode: s.GetWorktreeMode(),
			AgentProfileID: s.GetAgentProfileId(), SandboxProfileID: s.GetSandboxProfileId(),
			ParentSessionID: s.GetParentSessionId(), ToolID: s.GetToolId(),
			PermissionMode: int32(s.GetPermissionMode()), UpdatedAt: s.GetUpdatedAt(),
			Archived: s.GetArchived(),
		})
	}
	sort.Slice(sessions, func(i, j int) bool { return sessions[i].ID < sessions[j].ID })
	provs := make([]*maas.MaasProvider, 0, len(g.maasProviders))
	for _, pr := range g.maasProviders {
		provs = append(provs, pr)
	}
	routing := make(map[string]maas.CLIRoutingConfig, len(g.maasRouting))
	maps.Copy(routing, g.maasRouting)
	keys := make(map[string]string, len(g.maasAPIKeys))
	maps.Copy(keys, g.maasAPIKeys)
	return persistedGatewayState{Projects: projs, Sessions: sessions, MaasProviders: provs, MaasRouting: routing}, keys
}

func writeAtomicMetaFile(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (g *Gateway) refreshScrubberSecrets() {
	vals := g.secrets.Values()
	g.stateMu.RLock()
	for _, k := range g.maasAPIKeys {
		if k != "" {
			vals = append(vals, k)
		}
	}
	g.stateMu.RUnlock()
	if tok := g.coordinatorToken(); tok != "" {
		vals = append(vals, tok)
	}
	g.scrubber.SetSecrets(vals)
}
