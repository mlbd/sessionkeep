package web

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// The server cannot tell how SessionKeep was delivered, so its sign-in messages name both ways.
func TestSignInMessagesNameBothWaysToOpenTheDashboard(t *testing.T) {
	s, err := Listen(func([]string, []byte) ([]byte, []byte, int) { return nil, nil, 0 }, "test")
	if err != nil {
		t.Fatal(err)
	}
	go s.Serve()
	t.Cleanup(func() { s.Close() })
	base := "http://" + s.Addr().String()
	both := "(/sessionkeep:dashboard in Claude Code, or sessionkeep dashboard in a terminal)"
	for path, want := range map[string]string{
		"/api/status":  "open SessionKeep's dashboard again " + both,
		"/auth?t=nope": "this sign-in link is wrong, already used or expired; open SessionKeep's dashboard again " + both,
	} {
		resp, err := http.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if !strings.Contains(string(body), want) {
			t.Errorf("%s: %s", path, body)
		}
	}
}
