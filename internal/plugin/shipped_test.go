package plugin

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func writeShipped(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "sessionkeep")
	if err := WriteShipped(dir, "0.17.3"); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestShippedPluginNamesTheProgramByPluginRoot(t *testing.T) {
	dir := writeShipped(t)
	var file struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string
				Args    []string
				Async   bool
			}
		}
	}
	raw, err := os.ReadFile(filepath.Join(dir, "hooks", "hooks.json"))
	if err != nil || json.Unmarshal(raw, &file) != nil {
		t.Fatalf("hooks.json: %s %v", raw, err)
	}
	if len(file.Hooks) != len(CaptureEvents) {
		t.Fatalf("events: got %d, want %d", len(file.Hooks), len(CaptureEvents))
	}
	for _, e := range CaptureEvents {
		ms := file.Hooks[e]
		if len(ms) != 1 || len(ms[0].Hooks) == 0 {
			t.Fatalf("%s: no hook", e)
		}
		for _, h := range ms[0].Hooks {
			if h.Command != RootExe {
				t.Errorf("%s: command %q, want %q", e, h.Command, RootExe)
			}
		}
		if got := strings.Join(ms[0].Hooks[0].Args, " "); got != "hook "+e {
			t.Errorf("%s: args %q", e, got)
		}
		drain := false
		for _, d := range DrainEvents {
			drain = drain || d == e
		}
		if drain {
			if len(ms[0].Hooks) != 2 || !ms[0].Hooks[1].Async || strings.Join(ms[0].Hooks[1].Args, " ") != "ingest --quiet" {
				t.Errorf("%s: async drain missing: %+v", e, ms[0].Hooks)
			}
		} else if len(ms[0].Hooks) != 1 {
			t.Errorf("%s: unexpected extra hook", e)
		}
	}
	var mcp struct {
		MCPServers map[string]struct {
			Command string
			Args    []string
		} `json:"mcpServers"`
	}
	raw, err = os.ReadFile(filepath.Join(dir, ".mcp.json"))
	if err != nil || json.Unmarshal(raw, &mcp) != nil {
		t.Fatalf(".mcp.json: %s %v", raw, err)
	}
	s := mcp.MCPServers["sessionkeep"]
	if s.Command != RootExe || strings.Join(s.Args, " ") != "mcp" {
		t.Fatalf("mcp server: %+v", s)
	}
}

func TestShippedPluginManifestAndFiles(t *testing.T) {
	dir := writeShipped(t)
	var m struct {
		Name, Version, License, Homepage, Description string
		Author                                        struct{ Name string }
	}
	raw, err := os.ReadFile(filepath.Join(dir, ".claude-plugin", "plugin.json"))
	if err != nil || json.Unmarshal(raw, &m) != nil {
		t.Fatalf("plugin.json: %s %v", raw, err)
	}
	if m.Name != "sessionkeep" || m.Version != "0.17.3" || m.License != "MIT" || m.Author.Name == "" ||
		m.Homepage != "https://github.com/mlbd/sessionkeep" || m.Description == "" {
		t.Fatalf("manifest: %+v", m)
	}
	readme, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err != nil || len(strings.Fields(string(readme))) < 40 {
		t.Fatalf("README.md: %d words, %v", len(strings.Fields(string(readme))), err)
	}
	for _, f := range []string{"commands/dashboard.md", "skills/recall/SKILL.md", "skills/remember/SKILL.md", "skills/resume/SKILL.md", "skills/research/SKILL.md"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	launcher := filepath.Join(dir, "bin", "sessionkeep")
	got, err := os.ReadFile(launcher)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != Launcher || strings.Contains(string(got), "\r") {
		t.Fatal("bin/sessionkeep must be the launcher text, with LF line endings")
	}
	if runtime.GOOS != "windows" {
		fi, _ := os.Stat(launcher)
		if fi.Mode().Perm() != 0o755 {
			t.Fatalf("launcher mode %v, want 0755", fi.Mode().Perm())
		}
	}
	for _, f := range []string{"README.md", "commands/dashboard.md", "hooks/hooks.json", ".mcp.json", ".claude-plugin/plugin.json", "skills/remember/SKILL.md"} {
		b, _ := os.ReadFile(filepath.Join(dir, f))
		if strings.Contains(string(b), "\r") {
			t.Errorf("%s: CR in a shipped file", f)
		}
	}
}

func TestShippedDashboardCommandNeverOpensTheLinkItself(t *testing.T) {
	dir := writeShipped(t)
	raw, err := os.ReadFile(filepath.Join(dir, "commands", "dashboard.md"))
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	for _, must := range []string{"description: Open the SessionKeep dashboard in your browser", `"${CLAUDE_PLUGIN_ROOT}/bin/sessionkeep" dashboard`, "Do not try to open, fetch or sign in to"} {
		if !strings.Contains(body, must) {
			t.Errorf("dashboard.md lacks %q", must)
		}
	}
}

var bareCall = regexp.MustCompile(`(^|\s)sessionkeep (memory|resume|remember|research|ingest|checkpoint|session)`)

func TestShippedSkillsNameTheProgramByItsFullPath(t *testing.T) {
	dir := writeShipped(t)
	for _, name := range []string{"recall", "remember", "resume", "research"} {
		raw, err := os.ReadFile(filepath.Join(dir, "skills", name, "SKILL.md"))
		if err != nil {
			t.Fatal(err)
		}
		body := string(raw)
		if !strings.Contains(body, `"${CLAUDE_PLUGIN_ROOT}/bin/sessionkeep"`) {
			t.Errorf("%s: does not name the program by the plugin's folder", name)
		}
		for i, line := range strings.Split(body, "\n") {
			if bareCall.MatchString(line) {
				t.Errorf("%s line %d calls the bare name: %q", name, i+1, line)
			}
		}
		if name == "remember" && !strings.Contains(body, "/sessionkeep:dashboard") {
			t.Errorf("remember: does not point to /sessionkeep:dashboard")
		}
	}
}

func TestOtherBuildsKeepTheRememberSkillWording(t *testing.T) {
	body := Skills("/x/sessionkeep", "sessionkeep dashboard")["remember"]
	if !strings.Contains(body, "(they start it with: sessionkeep dashboard)") {
		t.Fatal("the generated plugin's remember skill must keep its wording")
	}
}

func TestWriteShippedRefusesAForeignDirectory(t *testing.T) {
	dir := t.TempDir()
	own := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(own, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteShipped(dir, "0.17.3"); !errors.Is(err, ErrNotOurs) {
		t.Fatalf("got %v, want ErrNotOurs", err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("the directory changed: %d entries", len(entries))
	}
}
