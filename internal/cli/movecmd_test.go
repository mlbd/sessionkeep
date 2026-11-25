package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type moveStatus struct {
	OldPlugin string `json:"old_plugin"`
	OldCopy   string `json:"old_copy"`
	NPM       bool   `json:"npm"`
	Shipped   bool   `json:"shipped"`
	ShowCard  bool   `json:"show_card"`
}

func (sb *sandbox) moveStatus() moveStatus {
	sb.t.Helper()
	var r struct{ Data moveStatus }
	if err := json.Unmarshal([]byte(sb.ok("move", "status", "--json")), &r); err != nil {
		sb.t.Fatal(err)
	}
	return r.Data
}

// moveSandbox has the npm package's install (a copy of this program and the generated plugin),
// the old plugin turned on in Claude Code's settings, and the fake claude program.
func moveSandbox(t *testing.T) (*sandbox, string, func() []fakeCall) {
	sb, dir := installSandbox(t)
	sb.ok("install")
	sb.claudeSettings(oldOn)
	calls := sb.fakeProgram("ok")
	return sb, dir, calls
}

func TestMoveFinishTurnsOffTheOldPluginAndRemovesItsCopy(t *testing.T) {
	sb, dir, calls := moveSandbox(t)
	asChannel(t, "plugin")
	mine := filepath.Join(dir, "my notes.txt")
	if err := os.WriteFile(mine, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := sb.ok("move", "finish")
	var disables []string
	for _, c := range calls() {
		disables = append(disables, strings.Join(c.Args, " "))
	}
	// Turned off first; then, because its folder is removed, Claude Code forgets the old plugin and
	// its local marketplace, so nothing in Claude Code points at a folder that is gone.
	want := []string{"plugin disable sessionkeep@sessionkeep-local", "plugin uninstall sessionkeep@sessionkeep-local", "plugin marketplace remove sessionkeep-local"}
	if strings.Join(disables, "|") != strings.Join(want, "|") {
		t.Fatalf("claude was run with %q; want %q", disables, want)
	}
	if left := files(t, dir); len(left) != 1 || left[0] != "my notes.txt" {
		t.Fatalf("left in the install folder: %v; want only the user's file", left)
	}
	if !strings.Contains(out, "turned off") || !strings.Contains(out, "removed") {
		t.Fatalf("output: %q", out)
	}
}

func TestMoveFinishShowsTheNpmCommandWhenTheNpmCopyIsOnPath(t *testing.T) {
	sb, _, _ := moveSandbox(t)
	asChannel(t, "plugin")
	npmDir := filepath.Join(sb.work, "..", "nodejs")
	os.MkdirAll(npmDir, 0o700)
	os.WriteFile(filepath.Join(npmDir, "sessionkeep.cmd"), []byte("@echo off\r\n"), 0o700)
	os.WriteFile(filepath.Join(npmDir, "sessionkeep"), []byte("#!/bin/sh\n"), 0o700)
	sb.env["PATH"] = npmDir
	if st := sb.moveStatus(); !st.NPM {
		t.Fatalf("status: %+v; the npm copy is on PATH", st)
	}
	if out := sb.ok("move", "finish"); !strings.Contains(out, "npm uninstall -g sessionkeep") {
		t.Fatalf("output: %q", out)
	}
}

func TestMoveFinishIsRefusedForAnAgent(t *testing.T) {
	sb, dir, calls := moveSandbox(t)
	asChannel(t, "plugin")
	before := files(t, dir)
	code, _, errOut := run(t, sb.asAgent(), "move", "finish")
	if code != ExitNeedsConsent || !strings.Contains(errOut, "needs the user's own approval") {
		t.Fatalf("exit %d, %q", code, errOut)
	}
	if len(calls()) != 0 {
		t.Fatal("claude was run for an agent")
	}
	if after := files(t, dir); strings.Join(after, ",") != strings.Join(before, ",") {
		t.Fatalf("files changed: %v -> %v", before, after)
	}
}

func TestMoveFinishNeverRemovesTheRunningProgramsFolder(t *testing.T) {
	sb, dir, _ := moveSandbox(t)
	asChannel(t, "plugin")
	old := runningProgram
	t.Cleanup(func() { runningProgram = old })
	runningProgram = func() (string, error) { return filepath.Join(dir, "sessionkeep.exe"), nil }
	before := files(t, dir)
	out := sb.ok("move", "finish")
	if after := files(t, dir); strings.Join(after, ",") != strings.Join(before, ",") {
		t.Fatalf("the running program's folder changed: %v -> %v", before, after)
	}
	if !strings.Contains(out, "left in place") {
		t.Fatalf("output: %q", out)
	}
}

func TestMoveStatusReadsOnly(t *testing.T) {
	sb, dir, calls := moveSandbox(t)
	before := files(t, dir)
	for _, c := range []struct {
		channel string
		want    moveStatus
	}{
		{"plugin", moveStatus{OldPlugin: "on", OldCopy: dir, Shipped: true, ShowCard: true}},
		{"", moveStatus{OldPlugin: "on", OldCopy: dir}},
	} {
		asChannel(t, c.channel)
		if got := sb.moveStatus(); got != c.want {
			t.Errorf("channel %q: %+v, want %+v", c.channel, got, c.want)
		}
	}
	if len(calls()) != 0 {
		t.Fatal("move status ran claude")
	}
	if after := files(t, dir); strings.Join(after, ",") != strings.Join(before, ",") {
		t.Fatal("move status changed files")
	}
}

func TestMoveCardOnlyForAPluginBuildWithSomethingOld(t *testing.T) {
	asChannel(t, "plugin")
	sb := newSandbox(t)
	sb.claudeSettings(`{"enabledPlugins":{"sessionkeep@sessionkeep-local":false}}`)
	if st := sb.moveStatus(); st.ShowCard || st.OldPlugin != "off" || st.OldCopy != "" {
		t.Fatalf("nothing old left: %+v", st)
	}
	sb.claudeSettings(oldOn)
	if st := sb.moveStatus(); !st.ShowCard {
		t.Fatalf("old plugin on: %+v", st)
	}
	sb.claudeSettings("{broken")
	if st := sb.moveStatus(); st.ShowCard || st.OldPlugin != "unknown" {
		t.Fatalf("settings unreadable, no old copy: %+v", st)
	}
	b := signIn(t, sb)
	var r struct{ Data moveStatus }
	if code := b.do("GET", "/api/move", nil, nil, &r); code != 200 || r.Data.OldPlugin != "unknown" {
		t.Fatalf("GET /api/move: %d %+v", code, r.Data)
	}
	var f struct {
		Data struct {
			Done []string `json:"done"`
		}
	}
	if code := b.do("POST", "/api/move", map[string]any{}, nil, &f); code != 200 {
		t.Fatalf("POST /api/move: %d", code)
	}
}
