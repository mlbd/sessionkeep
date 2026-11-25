package cli

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"sessionkeep/internal/buildinfo"
	"sessionkeep/internal/config"
)

// asChannel sets the build channel for one test.
func asChannel(t *testing.T, channel string) {
	t.Helper()
	old := buildinfo.Channel
	buildinfo.Channel = channel
	t.Cleanup(func() { buildinfo.Channel = old })
}

// texts gathers the texts that tell the person how to open the dashboard or register a folder.
func texts(t *testing.T) map[string]string {
	t.Helper()
	sb := newSandbox(t)
	app := sb.dir("app")
	sb.ok("project", "add", app, "--capture", "conversation")
	env := sb.asAgent()
	code, out, errOut := run(t, env, "remember", "always use tabs", "--scope", "global", "--yes")
	if code != ExitOK {
		t.Fatalf("remember: exit %d %s %s", code, out, errOut)
	}
	return map[string]string{
		"remember reply":  out,
		"personRequired":  personRequired("Approving an instruction").Error(),
		"setup (ask)":     describeMode(config.AutoAdd{Mode: config.ModeAsk}),
		"setup (manual)":  describeMode(config.AutoAdd{Mode: config.ModeManual}),
		"no such project": noSuchProject("/x").Error(),
	}
}

func TestPluginBuildPointsToTheDashboardCommand(t *testing.T) {
	asChannel(t, "plugin")
	for name, text := range texts(t) {
		if !strings.Contains(text, "/sessionkeep:dashboard") {
			t.Errorf("%s does not point to /sessionkeep:dashboard: %q", name, text)
		}
		for _, old := range []string{"sessionkeep dashboard", "sessionkeep project add"} {
			if strings.Contains(text, old) {
				t.Errorf("%s still names %q: %q", name, old, text)
			}
		}
	}
}

func TestOtherBuildsKeepTheirWording(t *testing.T) {
	asChannel(t, "")
	got := texts(t)
	for name, want := range map[string]string{
		"remember reply":  "(start it with: sessionkeep dashboard)",
		"personRequired":  "The user can do it on the dashboard (sessionkeep dashboard), or by running the same command in their own terminal.",
		"setup (ask)":     "ask - nothing is saved; you get a reminder to run `sessionkeep project add`",
		"setup (manual)":  "manual - nothing is saved until you run `sessionkeep project add`",
		"no such project": "register it with `sessionkeep project add`, pass --project, or use --scope global",
	} {
		if !strings.Contains(got[name], want) {
			t.Errorf("%s changed: %q, want it to contain %q", name, got[name], want)
		}
	}
}

// spec 4.5: there is no install script, so the first session on a computer finds no data folder.
func TestFirstSessionOnAComputerWithoutAnyData(t *testing.T) {
	asChannel(t, "plugin")
	sb := newSandbox(t)
	app := sb.dir("app")
	in := func(event string) string {
		raw, _ := json.Marshal(map[string]string{"session_id": "s-1", "cwd": app, "hook_event_name": event, "prompt": "hello", "source": "startup"})
		return string(raw)
	}
	if _, err := os.Stat(sb.env[config.EnvDataDir]); !os.IsNotExist(err) {
		t.Fatalf("the data folder should not exist yet: %v", err)
	}
	code, out, errOut := sb.hook("SessionStart", in("SessionStart"))
	var resp map[string]string
	if code != ExitOK || errOut != "" || json.Unmarshal([]byte(out), &resp) != nil {
		t.Fatalf("first SessionStart: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	want := "SessionKeep: this folder is not registered, so nothing is being saved. To start remembering it, open /sessionkeep:dashboard in Claude Code and add it under Projects."
	if resp["systemMessage"] != want {
		t.Fatalf("reminder: %q", resp["systemMessage"])
	}
	sb.ok("project", "add", app, "--capture", "conversation")
	if code, out, _ := sb.hook("UserPromptSubmit", in("UserPromptSubmit")); code != ExitOK || out != "" || sb.spoolCount() != 1 {
		t.Fatalf("after registering: exit %d, stdout %q, spool %d", code, out, sb.spoolCount())
	}
}
