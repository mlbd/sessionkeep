//go:build windows

package cli

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// consoleReport says whether this process has a console and whether that console shows a window.
// It runs inside the detached probe (TestMain).
func consoleReport() string {
	cp, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleCP").Call()
	hwnd, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleWindow").Call()
	visible := uintptr(0)
	if hwnd != 0 {
		visible, _, _ = syscall.NewLazyDLL("user32.dll").NewProc("IsWindowVisible").Call(hwnd)
	}
	switch {
	case cp == 0:
		return "no console"
	case visible != 0:
		return "visible console"
	}
	return "hidden console"
}

// A detached process must own a console without a window. With no console at all, every console
// program it starts (git for each project, the claude .cmd shim) gets a new console window of its
// own, and the dashboard Claude starts flashed 20 to 30 windows.
func TestStartDetachedGivesAConsoleWithoutAWindow(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "console.txt")
	if err := startDetached(self, []string{"detached-probe"}, append(os.Environ(), "SESSIONKEEP_FAKE_DETACHED="+out, "SESSIONKEEP_FAKE_CONSOLE=1")); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if raw, err := os.ReadFile(out); err == nil && len(raw) > 0 {
			if got := string(raw); got != "hidden console" {
				t.Fatalf("the detached process has %q; want a hidden console", got)
			}
			return
		}
	}
	t.Fatal("the detached process never reported")
}
