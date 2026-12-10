package tools

// RuntimeModelCatalog describes built-in model and effort metadata for an agent CLI.
type RuntimeModelCatalog struct {
	DefaultModel      string
	Models            []string
	DefaultEffort     string
	EffortLevels      []string
	ModelEffortLevels map[string][]string
}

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
