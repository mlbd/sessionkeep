package plugin

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// RootExe is how the shipped plugin names the program. Claude Code replaces ${CLAUDE_PLUGIN_ROOT}
// with the plugin's installed folder in hooks, the MCP server and skill text. On Windows the
// extensionless name starts bin/sessionkeep.exe directly, with no shell (D144,
// evidence/plugin-first/SPIKE.md); elsewhere it is the launcher, which picks the system's program.
const RootExe = "${CLAUDE_PLUGIN_ROOT}/bin/sessionkeep"

// ShippedMarketplace is the marketplace the shipped plugin is published in (mlbd/sessionkeep-plugin).
// It is not install.MarketplaceName, the old generated plugin's local marketplace.
const ShippedMarketplace = "sessionkeep"

// Launcher is the POSIX sh script at bin/sessionkeep. It starts the program for this system with
// exec, so the program replaces it. On Windows, hooks and the MCP server start sessionkeep.exe
// directly; the launcher is what Claude's Bash (Git Bash prefers the extensionless file) runs, so
// it hands over to sessionkeep.exe there (MINGW, MSYS and Cygwin, or Windows_NT under busybox-w32). On a system without a program, a hook exits 0 so the
// session goes on, and anything else says so and exits 69 (EX_UNAVAILABLE).
const Launcher = `#!/bin/sh
# SessionKeep launcher: starts the program built for this system.
d=$(dirname "$0")
s=$(uname -s 2>/dev/null)
m=$(uname -m 2>/dev/null)
case "$s" in
MINGW*|MSYS*|CYGWIN*|Windows_NT) exec "$d/sessionkeep.exe" "$@" ;;
Darwin) os=darwin ;;
Linux) os=linux ;;
*) os= ;;
esac
case "$m" in
x86_64|amd64) arch=amd64 ;;
arm64|aarch64) arch=arm64 ;;
*) arch= ;;
esac
if [ -n "$os" ] && [ -n "$arch" ]; then
	exec "$d/$os-$arch/sessionkeep" "$@"
fi
if [ "$1" = hook ]; then
	exit 0
fi
echo "sessionkeep: this system ($s $m) is not supported" >&2
exit 69
`

// ShippedManifest returns plugin.json for the plugin as shipped.
func ShippedManifest(version string) map[string]any {
	m := Manifest(version)
	m["homepage"] = "https://github.com/mlbd/sessionkeep"
	m["description"] = "Keeps what you and Claude said in your registered projects on your own computer, so later sessions can search it, resume from it and follow your standing instructions."
	return m
}

// WriteShipped writes the plugin as it is shipped in the plugin repository: hooks, MCP server and
// skills name RootExe, plus the dashboard command, the README and the launcher. The programs
// themselves are added to bin/ by scripts/plugin-pack.sh. Like Write, it refuses a non-empty
// directory that is not a SessionKeep plugin.
func WriteShipped(dir, version string) error {
	manifestPath := filepath.Join(dir, ".claude-plugin", "plugin.json")
	if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 {
		var m struct{ Name string }
		raw, err := os.ReadFile(manifestPath)
		if err != nil || json.Unmarshal(raw, &m) != nil || m.Name != Name {
			return fmt.Errorf("%w: %s", ErrNotOurs, dir)
		}
	}
	files := map[string]string{
		filepath.Join("commands", "dashboard.md"): dashboardCommand,
		"README.md": shippedReadme,
	}
	for name, content := range map[string]any{
		filepath.Join(".claude-plugin", "plugin.json"): ShippedManifest(version),
		filepath.Join("hooks", "hooks.json"):           Hooks(RootExe),
		".mcp.json":                                    map[string]any{"mcpServers": map[string]any{Name: map[string]any{"command": RootExe, "args": []string{"mcp"}}}},
	} {
		raw, err := json.MarshalIndent(content, "", "  ")
		if err != nil {
			return err
		}
		files[name] = string(raw) + "\n"
	}
	for name, body := range Skills(RootExe, "/sessionkeep:dashboard") {
		files[filepath.Join("skills", name, "SKILL.md")] = body
	}
	for name, body := range files {
		if err := writeFile(filepath.Join(dir, name), body, 0o644); err != nil {
			return err
		}
	}
	return writeFile(filepath.Join(dir, "bin", "sessionkeep"), Launcher, 0o755)
}

// writeFile writes body with LF line endings and sets mode, also when the file already existed.
func writeFile(path, body string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		return err
	}
	return os.Chmod(path, mode)
}

const dashboardCommand = `---
description: Open the SessionKeep dashboard in your browser
allowed-tools: Bash("${CLAUDE_PLUGIN_ROOT}/bin/sessionkeep" dashboard)
---
Run this command with the Bash tool and show the user its output, nothing else:

    "${CLAUDE_PLUGIN_ROOT}/bin/sessionkeep" dashboard

The dashboard opens in the user's browser by itself. Do not try to open, fetch or sign in to
it yourself.
`

const shippedReadme = `# SessionKeep for Claude Code

SessionKeep keeps what you and Claude said in your projects on your own computer. Later sessions
can search it, pick up where work stopped, and receive the standing instructions you approved,
word for word. Nothing leaves your computer unless you set up sharing yourself.

## Install

In Claude Code, run:

    /plugin marketplace add mlbd/sessionkeep-plugin
    /plugin install sessionkeep@sessionkeep

Then start a new session.

## Start remembering a project

Nothing is saved until you register a project. Open the dashboard with:

    /sessionkeep:dashboard

It opens in your browser, on this computer only. Add the project's folder under Projects. From
then on its sessions are kept, and Claude can use them through the recall, resume, remember and
research skills.

## Moving from the npm package

If you used ` + "`npm install -g sessionkeep`" + ` before, the old plugin keeps working and this
one saves nothing while the old one is on, so no session is saved twice. The dashboard's Home page
shows a card, "Finish moving to the plugin": press its button to turn the old plugin off and remove
its copy, then remove the npm package with the command the card shows.

## More

Source, licence and documentation: https://github.com/mlbd/sessionkeep
`
