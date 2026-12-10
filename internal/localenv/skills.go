package localenv

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// LocalSkill represents a SKILL.md discovered under ~/.agents/skills or ~/.claude/skills.
type LocalSkill struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Short          string   `json:"short"`
	Dirs           []string `json:"dirs"`
	Source         string   `json:"source"`
	Installed      bool     `json:"installed"`
	Enabled        bool     `json:"enabled"`
	CLISync        []string `json:"cliSync"`
	Trigger        string   `json:"trigger"`
	Rules          []string `json:"rules"`
	BoundEmployees []string `json:"boundEmployees"`
	Desc           string   `json:"desc"`
}

// ScanSkills scans ~/.agents/skills/*/SKILL.md and ~/.claude/skills/*/SKILL.md,
// merging duplicate names while preserving both directories so claude loads its own override.
func ScanSkills(homeDir string) []LocalSkill {
	roots := []struct {
		rel string
		abs string
	}{
		{rel: ".agents/skills", abs: filepath.Join(homeDir, ".agents", "skills")},
		{rel: ".claude/skills", abs: filepath.Join(homeDir, ".claude", "skills")},
	}

	byName := map[string]*LocalSkill{}
	for _, root := range roots {
		entries, err := os.ReadDir(root.abs)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			skillFile := filepath.Join(root.abs, entry.Name(), "SKILL.md")
			raw, err := os.ReadFile(skillFile)
			if err != nil {
				continue
			}
			name, desc := parseSkillFrontmatter(entry.Name(), string(raw))
			item, exists := byName[name]
			if !exists {
				item = &LocalSkill{
					ID:             "sk-" + sanitizeID(name),
					Name:           name,
					Short:          shortCode(name),
					Dirs:           []string{},
					Installed:      true,
					Enabled:        true,
					CLISync:        []string{},
					Trigger:        "命中任务描述时由本机 CLI 按 SKILL.md 规则自动加载",
					Rules:          extractSkillRules(string(raw), root.rel),
					BoundEmployees: []string{},
					Desc:           desc,
				}
				byName[name] = item
			}
			if !containsStr(item.Dirs, root.rel) {
				item.Dirs = append(item.Dirs, root.rel)
			}
		}
	}

	out := make([]LocalSkill, 0, len(byName))
	for _, item := range byName {
		if containsStr(item.Dirs, ".claude/skills") && containsStr(item.Dirs, ".agents/skills") {
			item.Source = "~/.agents/skills + ~/.claude/skills"
			item.CLISync = []string{"claude", "codex", "agy", "qwen"}
		} else if containsStr(item.Dirs, ".claude/skills") {
			item.Source = "~/.claude/skills/" + item.Name
			item.CLISync = []string{"claude"}
		} else {
			item.Source = "~/.agents/skills/" + item.Name
			item.CLISync = []string{"claude", "codex", "agy", "qwen"}
		}
		out = append(out, *item)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// InstallSkill writes a real SKILL.md into ~/.agents/skills/<name>/SKILL.md.
func InstallSkill(homeDir, name, desc, trigger string, rules []string) (LocalSkill, error) {
	cleanName := strings.TrimSpace(strings.ReplaceAll(name, "/", "-"))
	if cleanName == "" || strings.Contains(cleanName, "..") {
		return LocalSkill{}, fmt.Errorf("invalid skill name %q", name)
	}
	targetDir := filepath.Join(homeDir, ".agents", "skills", cleanName)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return LocalSkill{}, err
	}
	if desc == "" {
		desc = "SkyBot 本地共享技能"
	}
	if len(rules) == 0 {
		rules = []string{"按当前工程与安全规范执行任务并核查结果"}
	}
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("name: " + cleanName + "\n")
	b.WriteString("description: " + desc + "\n")
	b.WriteString("---\n\n")
	b.WriteString("# " + cleanName + "\n\n")
	if trigger != "" {
		b.WriteString("触发条件：" + trigger + "\n\n")
	}
	b.WriteString("## 核心执行规则\n")
	for _, r := range rules {
		b.WriteString("- " + r + "\n")
	}
	if err := os.WriteFile(filepath.Join(targetDir, "SKILL.md"), []byte(b.String()), 0o644); err != nil {
		return LocalSkill{}, err
	}
	return LocalSkill{
		ID:             "sk-" + sanitizeID(cleanName),
		Name:           cleanName,
		Short:          shortCode(cleanName),
		Dirs:           []string{".agents/skills"},
		Source:         "~/.agents/skills/" + cleanName,
		Installed:      true,
		Enabled:        true,
		CLISync:        []string{"claude", "codex", "agy", "qwen"},
		Trigger:        trigger,
		Rules:          rules,
		BoundEmployees: []string{},
		Desc:           desc,
	}, nil
}

func parseSkillFrontmatter(fallbackName, raw string) (string, string) {
	name := fallbackName
	desc := "本地技能目录发现，遵循 SKILL.md 执行规范。"
	lines := strings.Split(raw, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return name, desc
	}
	for _, line := range lines[1:] {
		trimmed := strings.TrimSpace(line)
		if trimmed == "---" {
			break
		}
		if v, ok := trimFrontmatterValue(trimmed, "name:"); ok {
			name = v
		} else if v, ok := trimFrontmatterValue(trimmed, "description:"); ok {
			desc = v
		}
	}
	return name, desc
}

func trimFrontmatterValue(line, prefix string) (string, bool) {
	if !strings.HasPrefix(line, prefix) {
		return "", false
	}
	v := strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, prefix)), `"'`)
	return v, v != ""
}

func extractSkillRules(raw, dir string) []string {
	var rules []string
	for _, line := range strings.Split(raw, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") {
			item := strings.TrimSpace(t[2:])
			if item != "" {
				rules = append(rules, item)
			}
			if len(rules) >= 3 {
				break
			}
		}
	}
	if len(rules) == 0 {
		rules = append(rules, fmt.Sprintf("加载自 ~/%s 下的 SKILL.md", dir))
	}
	return rules
}

func sanitizeID(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

func shortCode(name string) string {
	upper := strings.ToUpper(strings.ReplaceAll(name, "-", ""))
	runes := []rune(upper)
	if len(runes) >= 2 {
		return string(runes[:2])
	}
	if len(runes) == 1 {
		return string(runes)
	}
	return "SK"
}

func containsStr(slice []string, target string) bool {
	for _, s := range slice {
		if s == target {
			return true
		}
	}
	return false
}
