package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// claudeSettings points CLAUDE_CONFIG_DIR at a sandbox folder and writes its settings.json; an
// empty body removes the file.
func (sb *sandbox) claudeSettings(body string) {
	sb.t.Helper()
	dir := filepath.Join(sb.work, "..", "claude config")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		sb.t.Fatal(err)
	}
	sb.env["CLAUDE_CONFIG_DIR"] = dir
	path := filepath.Join(dir, "settings.json")
	if body == "" {
		os.Remove(path)
		return
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		sb.t.Fatal(err)
	}
}

// prompt sends one UserPromptSubmit hook from the registered app folder and returns what it printed
// and how many spool files there are afterwards.
func (sb *sandbox) prompt(app string) (string, int) {
	sb.t.Helper()
	raw, _ := json.Marshal(map[string]string{"session_id": "s-1", "cwd": app, "hook_event_name": "UserPromptSubmit", "prompt": "hello"})
	code, out, errOut := sb.hook("UserPromptSubmit", string(raw))
	if code != ExitOK || errOut != "" {
		sb.t.Fatalf("hook: exit %d, stderr %q", code, errOut)
	}
	return out, sb.spoolCount()
}

const oldOn = `{"enabledPlugins":{"sessionkeep@sessionkeep-local":true}}`

func TestShippedHooksStandAsideWhileTheOldPluginIsOn(t *testing.T) {
	sb := newSandbox(t)
	app := sb.dir("app")
	sb.ok("project", "add", app, "--capture", "conversation")
	sb.claudeSettings(oldOn)
	asChannel(t, "plugin")
	if out, n := sb.prompt(app); out != "" || n != 0 {
		t.Fatalf("shipped build with the old plugin on: stdout %q, %d spooled; want nothing", out, n)
	}
	asChannel(t, "")
	if _, n := sb.prompt(app); n != 1 {
		t.Fatalf("the old plugin's own build must keep capturing: %d spooled", n)
	}
}

func TestShippedHooksResumeOnceTheOldPluginIsOff(t *testing.T) {
	sb := newSandbox(t)
	app := sb.dir("app")
	sb.ok("project", "add", app, "--capture", "conversation")
	asChannel(t, "plugin")
	sb.claudeSettings(oldOn)
	if _, n := sb.prompt(app); n != 0 {
		t.Fatalf("%d spooled while the old plugin is on", n)
	}
	sb.claudeSettings(strings.Replace(oldOn, "true", "false", 1))
	if _, n := sb.prompt(app); n != 1 {
		t.Fatalf("%d spooled after the old plugin was turned off; want 1, with no restart", n)
	}
}

func TestUnreadableClaudeSettingsMeanCapture(t *testing.T) {
	big := `{"enabledPlugins":{"sessionkeep@sessionkeep-local":true},"pad":"` + strings.Repeat("x", 2<<20) + `"}`
	for name, body := range map[string]string{
		"missing file":     "",
		"not JSON":         "{not json",
		"wrong type":       `{"enabledPlugins":[]}`,
		"string not bool":  `{"enabledPlugins":{"sessionkeep@sessionkeep-local":"yes"}}`,
		"larger than 1MiB": big,
	} {
		t.Run(name, func(t *testing.T) {
			sb := newSandbox(t)
			app := sb.dir("app")
			sb.ok("project", "add", app, "--capture", "conversation")
			asChannel(t, "plugin")
			sb.claudeSettings(body)
			if out, n := sb.prompt(app); out != "" || n != 1 {
				t.Fatalf("stdout %q, %d spooled; want silent capture", out, n)
			}
		})
	}
}

func TestOldPluginOnReadsTheDefaultConfigFolder(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".claude", "settings.json"), []byte(oldOn), 0o600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"HOME": home, "USERPROFILE": home}
	if !oldPluginOn(func(k string) string { return env[k] }) {
		t.Fatal("the old plugin is on in ~/.claude/settings.json")
	}
	env["CLAUDE_CONFIG_DIR"] = t.TempDir()
	if oldPluginOn(func(k string) string { return env[k] }) {
		t.Fatal("CLAUDE_CONFIG_DIR names another account, where the old plugin is not on")
	}
}

// Standing aside still reads the host's whole payload, so Claude Code never writes into a closed pipe.
func TestStandingAsideStillReadsTheHookInput(t *testing.T) {
	sb := newSandbox(t)
	app := sb.dir("app")
	sb.ok("project", "add", app, "--capture", "conversation")
	sb.claudeSettings(oldOn)
	asChannel(t, "plugin")
	raw, _ := json.Marshal(map[string]string{"session_id": "s-1", "cwd": app, "hook_event_name": "PostToolUse", "tool_response": strings.Repeat("x", 256<<10)})
	in := strings.NewReader(string(raw))
	var o, e strings.Builder
	if code := Run([]string{"hook", "PostToolUse"}, in, &o, &e, func(k string) string { return sb.env[k] }); code != ExitOK || o.Len() != 0 {
		t.Fatalf("exit %d, stdout %q", code, o.String())
	}
	if in.Len() != 0 {
		t.Fatalf("%d bytes of the hook input were left unread", in.Len())
	}
}
