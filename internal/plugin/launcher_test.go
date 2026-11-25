package plugin

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// launcherPlugin writes the shipped plugin with a fake program for every system: each prints
// "ran <name>" and then every argument in brackets, so arguments with spaces can be checked.
func launcherPlugin(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh on PATH")
	}
	dir := writeShipped(t)
	fakes := map[string]string{"sessionkeep.exe": "sessionkeep.exe"}
	for _, s := range []string{"linux-amd64", "linux-arm64", "darwin-amd64", "darwin-arm64"} {
		fakes[filepath.Join(s, "sessionkeep")] = s
	}
	for path, name := range fakes {
		body := "#!/bin/sh\nprintf 'ran " + name + "'\nfor a in \"$@\"; do printf ' [%s]' \"$a\"; done\necho\n"
		if err := writeFile(filepath.Join(dir, "bin", path), body, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// fakeUname puts a uname first on PATH that answers -s and -m with the given system and machine.
func fakeUname(t *testing.T, system, machine string) []string {
	t.Helper()
	d := t.TempDir()
	body := "#!/bin/sh\ncase \"$1\" in\n-s) echo '" + system + "' ;;\n-m) echo '" + machine + "' ;;\n*) echo '" + system + "' ;;\nesac\n"
	if err := writeFile(filepath.Join(d, "uname"), body, 0o755); err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(), "PATH="+d+string(os.PathListSeparator)+os.Getenv("PATH"))
	// busybox sh (w64devkit on Windows) runs its own uname applet and never looks on PATH, so
	// the fake cannot be put in front of it there.
	probe := exec.Command("sh", "-c", "uname -s")
	probe.Env = env
	if out, err := probe.Output(); err != nil || strings.TrimSpace(string(out)) != system {
		t.Skipf("this sh does not look up uname on PATH (got %q), so a fake system cannot be given to it", out)
	}
	return env
}

func runLauncher(t *testing.T, dir string, env []string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	cmd := exec.Command("sh", append([]string{filepath.ToSlash(filepath.Join(dir, "bin", "sessionkeep"))}, args...)...)
	cmd.Env = env
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err := cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return o.String(), e.String(), code
}

func TestLauncherStartsTheProgramWithoutAShell(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("on Windows hooks start bin/sessionkeep.exe directly (SPIKE.md); the launcher is for Claude's Bash")
	}
	dir := launcherPlugin(t)
	out, err := exec.Command(filepath.Join(dir, "bin", "sessionkeep"), "hook", "Stop").Output()
	if err != nil {
		t.Fatal(err)
	}
	want := "ran " + runtime.GOOS + "-" + runtime.GOARCH + " [hook] [Stop]\n"
	if string(out) != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestLauncherPicksEachSystem(t *testing.T) {
	dir := launcherPlugin(t)
	for _, c := range []struct{ system, machine, want string }{
		{"Linux", "x86_64", "linux-amd64"},
		{"Linux", "aarch64", "linux-arm64"},
		{"Darwin", "arm64", "darwin-arm64"},
		{"Darwin", "x86_64", "darwin-amd64"},
		{"MINGW64_NT-10.0-19045", "x86_64", "sessionkeep.exe"},
		{"MSYS_NT-10.0-19045", "x86_64", "sessionkeep.exe"},
		{"CYGWIN_NT-10.0-19045", "x86_64", "sessionkeep.exe"},
		{"Windows_NT", "x86_64", "sessionkeep.exe"}, // busybox-w32 sh
	} {
		out, errOut, code := runLauncher(t, dir, fakeUname(t, c.system, c.machine), "remember", "two words", "--scope", "project")
		want := "ran " + c.want + " [remember] [two words] [--scope] [project]\n"
		if code != 0 || out != want {
			t.Errorf("%s %s: exit %d, stdout %q, stderr %q; want %q", c.system, c.machine, code, out, errOut, want)
		}
	}
}

func TestLauncherOnAnUnknownSystem(t *testing.T) {
	dir := launcherPlugin(t)
	for _, c := range []struct{ system, machine string }{{"FreeBSD", "amd64"}, {"Linux", "riscv64"}} {
		env := fakeUname(t, c.system, c.machine)
		if out, errOut, code := runLauncher(t, dir, env, "hook", "Stop"); code != 0 || out != "" || errOut != "" {
			t.Errorf("%s %s as a hook: exit %d, stdout %q, stderr %q; want a silent exit 0", c.system, c.machine, code, out, errOut)
		}
		out, errOut, code := runLauncher(t, dir, env, "version")
		want := "sessionkeep: this system (" + c.system + " " + c.machine + ") is not supported"
		if code != 69 || out != "" || strings.TrimSpace(errOut) != want {
			t.Errorf("%s %s as a command: exit %d, stdout %q, stderr %q; want 69 and %q", c.system, c.machine, code, out, errOut, want)
		}
	}
}

// On Windows, whichever sh runs the launcher (Git Bash's or busybox-w32's), the real uname must
// lead to sessionkeep.exe: this is what Claude's Bash tool runs.
func TestLauncherReachesTheWindowsProgramUnderThisSh(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows only")
	}
	dir := launcherPlugin(t)
	out, errOut, code := runLauncher(t, dir, os.Environ(), "version")
	if code != 0 || out != "ran sessionkeep.exe [version]\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}
