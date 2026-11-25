package cli

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
)

// maxClaudeSettings is the most of Claude Code's settings file that is read.
const maxClaudeSettings = 1 << 20

// oldPluginOn reports whether the generated plugin from the npm package (sessionkeep@sessionkeep-local)
// is turned on in the Claude Code account this hook runs for: settings.json in CLAUDE_CONFIG_DIR,
// or in ~/.claude when that is not set. While it is on, the shipped plugin's hooks do nothing, so
// no session is saved twice (spec 4.8). Any problem reading the file means "not on", so capture
// fails open. It is read on every hook, with no cache, so turning the old plugin off takes effect
// at the next hook.
func oldPluginOn(getenv func(string) string) bool { return oldPluginState(getenv) == "on" }

// oldPluginState is "on", "off", or "unknown" when Claude Code's settings file is missing,
// too large or not the expected JSON.
func oldPluginState(getenv func(string) string) string {
	dir := getenv("CLAUDE_CONFIG_DIR")
	if dir == "" {
		home := homeDir(getenv)
		if home == "" {
			return "unknown"
		}
		dir = filepath.Join(home, ".claude")
	}
	f, err := os.Open(filepath.Join(dir, "settings.json"))
	if err != nil {
		return "unknown"
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxClaudeSettings+1))
	if err != nil || len(raw) > maxClaudeSettings {
		return "unknown"
	}
	var s struct {
		EnabledPlugins map[string]any `json:"enabledPlugins"`
	}
	if json.Unmarshal(raw, &s) != nil {
		return "unknown"
	}
	if on, _ := s.EnabledPlugins[pluginID].(bool); on {
		return "on"
	}
	return "off"
}
