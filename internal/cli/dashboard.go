package cli

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"sessionkeep/internal/buildinfo"
	"sessionkeep/internal/config"
	"sessionkeep/internal/web"
)

// runner lets the dashboard execute sessionkeep commands in-process with this invocation's environment.
func runner(getenv func(string) string) web.Runner {
	return func(args []string, stdin []byte) ([]byte, []byte, int) {
		var out, errOut bytes.Buffer
		code := execute(args, bytes.NewReader(stdin), &out, &errOut, getenv, true)
		return out.Bytes(), errOut.Bytes(), code
	}
}

const (
	// envDashboardChild marks the background dashboard the parent started; without it
	// --background-serve is refused.
	envDashboardChild = "SESSIONKEEP_DASHBOARD_CHILD"
	// envDashboardReport names the file, in the data folder, where the background dashboard
	// reports its port (or that the browser could not be opened). It never holds the link.
	envDashboardReport = "SESSIONKEEP_DASHBOARD_REPORT"
	// backgroundIdle is how long a background dashboard runs without a request.
	backgroundIdle = 60 * time.Minute
	// childWait is how long the parent waits for the background dashboard's report.
	childWait = 5 * time.Second
)

// Seams for tests: how the background dashboard is started, and a look at each server once it listens.
var (
	startDashboardChild = startDetached
	dashboardServing    = func(*web.Server) {}
)

// dashboard serves the local web pages. Run by the person in a terminal, it prints the one-time
// sign-in link and serves until interrupted. Run by an AI agent (D133: the dashboard is the
// person's channel, and the link would sign the agent in), it starts the dashboard in the
// background, which opens the person's browser itself; the link is never printed.
func dashboard(inv invocation) error {
	if inv.flags["background-serve"] != "" {
		if inv.getenv(envDashboardChild) != "1" || len(inv.flags) != 1 {
			return usageErr("usage: sessionkeep dashboard")
		}
		return backgroundServe(inv)
	}
	if len(inv.flags) != 0 {
		return usageErr("usage: sessionkeep dashboard")
	}
	if inv.byAgent() {
		return dashboardForAgent(inv)
	}
	srv, err := web.Listen(runner(inv.getenv), buildinfo.Get().Version)
	if err != nil {
		return fmt.Errorf("start the local server: %w", err)
	}
	dashboardServing(srv)
	fmt.Fprintf(inv.stdout, "SessionKeep dashboard is running on %s (this computer only).\nOpen this link in your browser to sign in. It works once, for two minutes:\n\n  %s\n\nPress Ctrl+C here to stop it.\n", srv.Addr(), srv.BootstrapURL())
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	defer signal.Stop(stop)
	done := make(chan error, 1)
	go func() { done <- srv.Serve() }()
	select {
	case <-stop:
		srv.Close()
		<-done
		return nil
	case err := <-done:
		return err
	}
}

// dashboardForAgent starts the background dashboard and waits for its report.
func dashboardForAgent(inv invocation) error {
	p, err := config.Resolve(runtime.GOOS, inv.getenv)
	if err != nil {
		return &cmdError{ExitUnavailable, "no_data_dir", err.Error()}
	}
	if err := config.Ensure(p); err != nil {
		return &cmdError{ExitUnavailable, "no_data_dir", err.Error()}
	}
	self, err := selfPath()
	if err != nil {
		return err
	}
	nonce := make([]byte, 8)
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	name := fmt.Sprintf("dashboard-%d-%s.port", os.Getpid(), hex.EncodeToString(nonce))
	report := filepath.Join(p.DataDir, name)
	defer os.Remove(report)
	env := append(os.Environ(), envDashboardChild+"=1", envDashboardReport+"="+name, config.EnvDataDir+"="+p.DataDir)
	if err := startDashboardChild(self, []string{"dashboard", "--background-serve"}, env); err != nil {
		return fmt.Errorf("start the dashboard in the background: %w", err)
	}
	runYourself := fmt.Sprintf("Run this in your own terminal to open the dashboard: \"%s\" dashboard", self)
	deadline := time.Now().Add(childWait)
	for time.Now().Before(deadline) {
		raw, err := os.ReadFile(report)
		if err == nil && strings.HasSuffix(string(raw), "\n") {
			status, port, _ := strings.Cut(strings.TrimSpace(string(raw)), " ")
			if n, err := strconv.Atoi(port); status == "ok" && err == nil && n > 0 && n < 65536 {
				_, err := fmt.Fprintf(inv.stdout, "SessionKeep dashboard is opening in your browser (this computer only, address 127.0.0.1:%d). It stops by itself after an hour without use.\n", n)
				return err
			}
			return &cmdError{ExitUnavailable, "no_browser", "Could not open your browser. " + runYourself}
		}
		time.Sleep(20 * time.Millisecond)
	}
	return &cmdError{ExitUnavailable, "dashboard_not_started", "The dashboard did not start in time. " + runYourself}
}

// backgroundServe is the dashboard the parent started for an agent: it listens, opens the
// person's browser on the sign-in link, reports only its port, and serves until idle.
func backgroundServe(inv invocation) error {
	name := inv.getenv(envDashboardReport)
	if name == "" || filepath.Base(name) != name || !strings.HasPrefix(name, "dashboard-") {
		return usageErr("usage: sessionkeep dashboard")
	}
	p, err := config.Resolve(runtime.GOOS, inv.getenv)
	if err != nil {
		return &cmdError{ExitUnavailable, "no_data_dir", err.Error()}
	}
	report := filepath.Join(p.DataDir, name)
	srv, err := web.Listen(runner(inv.getenv), buildinfo.Get().Version)
	if err != nil {
		return fmt.Errorf("start the local server: %w", err)
	}
	dashboardServing(srv)
	if err := openBrowser(srv.BootstrapURL()); err != nil {
		srv.Close()
		return errors.Join(writeReport(report, "nobrowser\n"), err)
	}
	if err := writeReport(report, fmt.Sprintf("ok %d\n", srv.Addr().(*net.TCPAddr).Port)); err != nil {
		srv.Close()
		return err
	}
	srv.StopWhenIdle(backgroundIdle)
	return srv.Serve()
}

// writeReport writes the report whole: to a temporary file first, then renamed into place.
func writeReport(path, body string) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(body), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
