package localenv

import (
	"os"
	"path/filepath"
)

var knownCLICommands = map[string]string{
	"claude": "claude",
	"codex":  "codex",
	"agy":    "agy",
	"qwen":   "qwen",
}

// ResolveCLIPath resolves the executable path for a known CLI ID without spawning subprocesses.
func ResolveCLIPath(homeDir, id string) string {
	cmdName, ok := knownCLICommands[id]
	if !ok {
		return ""
	}
	searchDirs := filepath.SplitList(os.Getenv("PATH"))
	searchDirs = append(searchDirs,
		"/opt/homebrew/bin",
		"/usr/local/bin",
		filepath.Join(homeDir, ".local", "bin"),
		filepath.Join(homeDir, ".claude", "local"),
		filepath.Join(homeDir, ".npm-global", "bin"),
	)
	for _, dir := range searchDirs {
		if dir == "" {
			continue
		}
		cand := filepath.Join(dir, cmdName)
		if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return cand
		}
	}
	return ""
}
