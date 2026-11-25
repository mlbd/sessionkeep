package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"sessionkeep/internal/buildinfo"
	"sessionkeep/internal/install"
)

// runningProgram is this program's own path; tests replace it.
var runningProgram = selfPath

// moveState is what is left of the npm package's way of running SessionKeep.
type moveState struct {
	OldPlugin string `json:"old_plugin"` // "on", "off" or "unknown" (Claude Code's settings could not be read)
	OldCopy   string `json:"old_copy"`   // the old install folder, or "" when there is no install record
	NPM       bool   `json:"npm"`        // a sessionkeep command other than this program is on PATH
	Shipped   bool   `json:"shipped"`
	ShowCard  bool   `json:"show_card"` // the dashboard shows "Finish moving to the plugin"
}

func readMoveState(inv invocation) moveState {
	m := moveState{OldPlugin: oldPluginState(inv.getenv), Shipped: buildinfo.Shipped()}
	if dir, err := install.Dir(runtime.GOOS, inv.getenv); err == nil {
		if rec, err := install.Load(dir); err == nil && rec != nil {
			m.OldCopy = dir
		}
	}
	self, _ := runningProgram()
	m.NPM = otherOnPath(inv.getenv, "sessionkeep", self)
	m.ShowCard = m.Shipped && (m.OldPlugin == "on" || m.OldCopy != "")
	return m
}

// moveCmd is `sessionkeep move status|finish`: finishing the move from the npm package to the
// plugin (spec 4.8). status only reads; finish is the person's step (agentGate) and changes no
// Claude Code setting itself: it runs Claude Code's own `claude plugin disable`.
func moveCmd(inv invocation, rest []string) error {
	if len(rest) != 1 || (rest[0] != "status" && rest[0] != "finish") {
		return usageErr("usage: sessionkeep move status|finish")
	}
	if err := inv.only(); err != nil {
		return err
	}
	m := readMoveState(inv)
	if rest[0] == "status" {
		text := fmt.Sprintf("old plugin (%s): %s\nold copy: %s\nnpm package on PATH: %v\n", pluginID, m.OldPlugin, orNone(m.OldCopy), m.NPM)
		return inv.emit(m, text)
	}
	var done []string
	if m.OldPlugin == "on" {
		if _, err := claudeFor(inv, hookAccount(inv.getenv), "plugin", "disable", pluginID); err != nil {
			return &cmdError{ExitUnavailable, "claude_failed", "The old plugin could not be turned off: " + err.Error()}
		}
		done = append(done, "The old plugin ("+pluginID+") is turned off.")
	}
	if m.OldCopy != "" {
		self, err := runningProgram()
		if err != nil {
			return err
		}
		if inside(m.OldCopy, self) {
			done = append(done, "The old copy in "+m.OldCopy+" was left in place, because this program is running from it.")
		} else {
			// The old plugin and its local marketplace live in that folder: Claude Code forgets
			// them first, so nothing in Claude Code points at a folder that is gone. Either may
			// already be gone from Claude Code; that is not an error.
			acct := hookAccount(inv.getenv)
			_, errPlugin := claudeFor(inv, acct, "plugin", "uninstall", pluginID)
			_, errMarket := claudeFor(inv, acct, "plugin", "marketplace", "remove", install.MarketplaceName)
			removed, _, err := install.Uninstall(m.OldCopy, self)
			if err != nil && !errors.Is(err, install.ErrNotInstalled) {
				return &cmdError{ExitFailure, "remove_failed", "The old copy could not be removed: " + err.Error()}
			}
			done = append(done, fmt.Sprintf("The old copy in %s is removed (%d files).", m.OldCopy, len(removed)))
			if errPlugin != nil || errMarket != nil {
				done = append(done, fmt.Sprintf("If Claude Code still lists the old plugin, run in your own terminal: claude plugin uninstall %s, then claude plugin marketplace remove %s", pluginID, install.MarketplaceName))
			}
		}
	}
	if len(done) == 0 {
		done = append(done, "Nothing old was left to turn off or remove.")
	}
	npm := ""
	if m.NPM {
		npm = "npm uninstall -g sessionkeep"
		done = append(done, "To remove the npm package too, run this in your own terminal: "+npm)
	}
	return inv.emit(map[string]any{"done": done, "npm_command": npm}, strings.Join(done, "\n")+"\n")
}

// hookAccount is the Claude Code account this program runs under: the one named by
// CLAUDE_CONFIG_DIR, or the default ~/.claude. It is the account whose settings oldPluginOn reads.
func hookAccount(getenv func(string) string) account {
	if dir := getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return account{Name: accountName(dir), ConfigDir: dir}
	}
	return account{Name: "claude", ConfigDir: filepath.Join(homeDir(getenv), ".claude"), Default: true}
}

func inside(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

// otherOnPath reports whether PATH (from getenv, so tests control it) holds a command called
// name that is not the program at self, as npm's shims are.
func otherOnPath(getenv func(string) string, name, self string) bool {
	exts := []string{""}
	if runtime.GOOS == "windows" {
		exts = []string{".exe", ".cmd", ".bat", ".ps1", ""}
	}
	for _, d := range filepath.SplitList(getenv("PATH")) {
		if d == "" {
			continue
		}
		for _, e := range exts {
			p := filepath.Join(d, name+e)
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() && !sameDir(filepath.Dir(p), filepath.Dir(self)) {
				return true
			}
		}
	}
	return false
}
