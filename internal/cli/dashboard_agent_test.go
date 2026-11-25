package cli

import (
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"sessionkeep/internal/web"
)

// agentDashboard runs `sessionkeep dashboard` as an agent would (CLAUDECODE=1). The detached
// background serve is started in-process with the environment the parent gives it, and opening
// the browser is recorded instead of done.
func agentDashboard(t *testing.T, sb *sandbox, browserErr error) (code int, output, opened string, srv *web.Server) {
	t.Helper()
	servers := make(chan *web.Server, 1)
	var mu sync.Mutex
	oldStart, oldServing, oldOpen := startDashboardChild, dashboardServing, openBrowser
	t.Cleanup(func() { startDashboardChild, dashboardServing, openBrowser = oldStart, oldServing, oldOpen })
	startDashboardChild = func(exe string, args, env []string) error {
		child := map[string]string{}
		for k, v := range sb.env {
			child[k] = v
		}
		for _, kv := range env {
			if k, v, ok := strings.Cut(kv, "="); ok && strings.HasPrefix(k, "SESSIONKEEP_") {
				child[k] = v
			}
		}
		go execute(args, strings.NewReader(""), io.Discard, io.Discard, func(k string) string { return child[k] }, false)
		return nil
	}
	dashboardServing = func(s *web.Server) { servers <- s }
	openBrowser = func(u string) error {
		mu.Lock()
		defer mu.Unlock()
		opened = u
		return browserErr
	}
	env := map[string]string{"CLAUDECODE": "1"}
	for k, v := range sb.env {
		env[k] = v
	}
	code, out, errOut := run(t, env, "dashboard")
	select {
	case srv = <-servers:
		t.Cleanup(func() { srv.Close() })
	case <-time.After(10 * time.Second):
		t.Fatalf("the background dashboard never started: exit %d, %s %s", code, out, errOut)
	}
	mu.Lock()
	defer mu.Unlock()
	return code, out + errOut, opened, srv
}

func TestAgentStartedDashboardNeverPrintsTheLink(t *testing.T) {
	sb := newSandbox(t)
	code, output, opened, srv := agentDashboard(t, sb, nil)
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, output)
	}
	tok := opened[strings.Index(opened, "t=")+2:]
	if !strings.Contains(opened, "/auth?t=") || len(tok) < 32 {
		t.Fatalf("the browser was not given the sign-in link: %q", opened)
	}
	if !strings.Contains(output, "127.0.0.1:") || !strings.Contains(output, "opening in your browser") {
		t.Fatalf("output: %q", output)
	}
	for _, secret := range []string{tok, "token=", "/auth", "t="} {
		if strings.Contains(output, secret) {
			t.Fatalf("the output an agent reads holds %q: %q", secret, output)
		}
	}
	// The link the browser got signs in exactly once.
	resp, err := noRedirect.Get(opened)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || len(resp.Cookies()) == 0 {
		t.Fatalf("first use of the link: %d", resp.StatusCode)
	}
	resp, err = noRedirect.Get(opened)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("second use of the link: %d, want 403", resp.StatusCode)
	}
	_ = srv
}

func TestPersonStartedDashboardStillPrintsTheLink(t *testing.T) {
	sb := newSandbox(t)
	oldServing := dashboardServing
	t.Cleanup(func() { dashboardServing = oldServing })
	dashboardServing = func(s *web.Server) { s.Close() }
	code, out, errOut := sb.run("dashboard")
	if code != ExitOK || !strings.Contains(out, "Open this link in your browser to sign in") || !strings.Contains(out, "/auth?t=") {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
}

func TestBrowserFailureTellsThePersonWhatToRun(t *testing.T) {
	sb := newSandbox(t)
	code, output, opened, srv := agentDashboard(t, sb, errors.New("no browser here"))
	self, err := selfPath()
	if err != nil {
		t.Fatal(err)
	}
	if code != ExitUnavailable || !strings.Contains(output, "Could not open your browser") || !strings.Contains(output, `"`+self+`" dashboard`) {
		t.Fatalf("exit %d: %q", code, output)
	}
	tok := opened[strings.Index(opened, "t=")+2:]
	if strings.Contains(output, tok) || strings.Contains(output, "/auth") {
		t.Fatalf("the output holds the link: %q", output)
	}
	if c, err := net.DialTimeout("tcp4", srv.Addr().String(), time.Second); err == nil {
		c.Close()
		t.Fatal("a server is still listening after the browser could not be opened")
	}
}

func TestBackgroundServeIsRefusedUnlessTheDashboardStartedIt(t *testing.T) {
	sb := newSandbox(t)
	if code, _, _ := sb.run("dashboard", "--background-serve"); code != ExitUsage {
		t.Fatalf("exit %d, want usage", code)
	}
}
