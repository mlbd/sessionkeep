package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sessionkeep/internal/s3lite"
	"sessionkeep/internal/team"
)

// runIn runs a command with something on its standard input.
func (sb *sandbox) runIn(stdin string, args ...string) (int, string, string) {
	var o, e bytes.Buffer
	code := Run(args, strings.NewReader(stdin), &o, &e, func(k string) string { return sb.env[k] })
	return code, o.String(), e.String()
}

// checkOf reads the connection check out of a --json answer.
func checkOf(t *testing.T, out string) team.CheckResult {
	t.Helper()
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		var env struct {
			Data struct{ Check team.CheckResult }
		}
		if json.Unmarshal([]byte(line), &env) == nil && len(env.Data.Check.Steps) > 0 {
			return env.Data.Check
		}
	}
	t.Fatalf("no connection check in: %s", out)
	return team.CheckResult{}
}

// The connection check lists the bucket, writes a test file, reads it back and removes it, and
// when something is wrong it says what most likely is. Saving runs the same check and saves
// nothing when it fails. The bucket is a stand-in, not R2.
func TestTheConnectionCheckSaysWhatIsWrong(t *testing.T) {
	fake := s3lite.NewFake("AK", "SYNTHETIC-SECRET-KEY")
	fake.Buckets = []string{"team-bucket"}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()

	sb := teamSandbox(t, "")
	check := func(endpoint, bucket string) (int, string, string) {
		return sb.run("--json", "team", "storage-check", "--endpoint", endpoint, "--bucket", bucket)
	}
	code, out, errOut := check(srv.URL, "team-bucket")
	if res := checkOf(t, out); code != ExitOK || !res.OK || len(res.Steps) != 5 {
		t.Fatalf("a good storage: exit %d %+v %s", code, res, errOut)
	}
	if len(fake.Objects) != 0 {
		t.Fatalf("the check left something in the bucket: %v", fake.Objects)
	}

	cases := []struct {
		name, endpoint, bucket, access, secret string
		readOnly                               bool
		cause, failedAt                        string
	}{
		{"wrong secret", srv.URL, "team-bucket", "AK", "WRONG", false, "secret_key", "list"},
		{"unknown access key", srv.URL, "team-bucket", "NOT-AK", "SYNTHETIC-SECRET-KEY", false, "access_key", "list"},
		{"no such bucket", srv.URL, "other-bucket", "AK", "SYNTHETIC-SECRET-KEY", false, "bucket", "list"},
		{"read-only token", srv.URL, "team-bucket", "AK", "SYNTHETIC-SECRET-KEY", true, "read_only", "write"},
		{"nothing answers", gone.URL, "team-bucket", "AK", "SYNTHETIC-SECRET-KEY", false, "network", "list"},
	}
	for _, c := range cases {
		sb.env[envTeamAccess], sb.env[envTeamSecret] = c.access, c.secret
		fake.ReadOnly = c.readOnly
		code, out, _ := check(c.endpoint, c.bucket)
		res := checkOf(t, out)
		last := res.Steps[len(res.Steps)-1]
		if code != ExitFailure || res.OK || res.Cause != c.cause || last.Step != c.failedAt || last.OK || len(res.Reasons) == 0 || res.Summary == "" {
			t.Errorf("%s: exit %d, cause %q at %+v, want %q at %s\n%s", c.name, code, res.Cause, last, c.cause, c.failedAt, out)
		}
		// Saving runs the same check and keeps nothing that failed it.
		code, out, _ = sb.run("--json", "team", "storage", "--endpoint", c.endpoint, "--bucket", c.bucket)
		if code != ExitFailure || checkOf(t, out).Cause != c.cause {
			t.Errorf("%s: saving was not refused with the check's cause: exit %d\n%s", c.name, code, out)
		}
		if list := sb.ok("team", "list"); !strings.Contains(list, "personal  storage: not set up") {
			t.Errorf("%s: a storage that failed the check was saved:\n%s", c.name, list)
		}
	}
	fake.ReadOnly = false
	sb.env[envTeamAccess], sb.env[envTeamSecret] = "AK", "SYNTHETIC-SECRET-KEY"
	if out := sb.ok("team", "storage", "--endpoint", srv.URL, "--bucket", "team-bucket", "--from", "Sam"); !strings.Contains(out, "CONNECTED.") || !strings.Contains(out, "wrote a test file, read it back and removed it") {
		t.Fatalf("saving a good storage: %s", out)
	}
	// The saved storage is checked with its saved keys, none from the environment.
	sb.env[envTeamAccess], sb.env[envTeamSecret] = "", ""
	if out := sb.ok("team", "storage-check"); !strings.Contains(out, "CONNECTED.") {
		t.Fatalf("checking the saved storage: %s", out)
	}
	if code, _, errOut := sb.run("team", "storage-check", "--storage", "shared"); code != ExitFailure || !strings.Contains(errOut, "not set up") {
		t.Errorf("checking a storage that is not set up: exit %d %s", code, errOut)
	}
}

// An export carries the keys only when asked, and then only locked with a passphrase; a
// colleague imports it with that passphrase, and the connection check runs before it is saved.
// An AI agent can neither export the keys nor save a storage from an export.
func TestAStorageExportCarriesKeysOnlyLocked(t *testing.T) {
	const access, secret = "AK-EXPORTED-ID", "SECRET-EXPORTED-VALUE"
	fake := s3lite.NewFake(access, secret)
	srv := httptest.NewServer(fake)
	defer srv.Close()
	const pass = "correct horse battery staple"

	a := teamSandbox(t, "")
	a.env[envTeamAccess], a.env[envTeamSecret] = access, secret
	a.ok("team", "storage", "--storage", "shared", "--endpoint", srv.URL, "--bucket", "team-bucket", "--from", "Sam")
	a.env[envTeamAccess], a.env[envTeamSecret] = "", ""

	open := a.ok("team", "storage-export", "--storage", "shared")
	file := a.ok("team", "storage-export", "--storage", "shared", "--format", "json")
	for _, out := range []string{open, file} {
		if strings.Contains(out, access) || strings.Contains(out, secret) || strings.Contains(out, "Sam") {
			t.Fatalf("an export without keys holds a key or the sender's name:\n%s", out)
		}
	}
	if !strings.HasPrefix(open, team.CodePrefix) || !strings.Contains(file, `"bucket": "team-bucket"`) || strings.Contains(file, `"keys"`) {
		t.Fatalf("the export without keys: %s\n%s", open, file)
	}

	if code, _, _ := a.run("team", "storage-export", "--storage", "shared", "--with-keys"); code != ExitUsage {
		t.Errorf("keys were exported without a passphrase: exit %d", code)
	}
	a.env[envTeamPassphrase] = pass
	locked := a.ok("team", "storage-export", "--storage", "shared", "--with-keys")
	lockedFile := a.ok("team", "storage-export", "--storage", "shared", "--with-keys", "--format", "json")
	for _, out := range []string{locked, lockedFile} {
		if strings.Contains(out, access) || strings.Contains(out, secret) {
			t.Fatalf("the exported keys are readable without the passphrase:\n%s", out)
		}
	}

	// An agent may export the address and bucket, not the keys, and may not import keys.
	a.env["CLAUDECODE"] = "1"
	if code, _, errOut := a.run("team", "storage-export", "--storage", "shared", "--with-keys"); code != ExitNeedsConsent || !strings.Contains(errOut, "needs the user's own approval") {
		t.Errorf("an agent exported the keys: exit %d %s", code, errOut)
	}
	a.ok("team", "storage-export", "--storage", "shared")
	b := teamSandbox(t, pass)
	b.env[envTeamAccess], b.env[envTeamSecret] = "", ""
	b.env["CLAUDECODE"] = "1"
	if code, _, errOut := b.runIn(locked, "team", "storage-import"); code != ExitNeedsConsent || !strings.Contains(errOut, "needs the user's own approval") {
		t.Errorf("an agent saved a storage from an export: exit %d %s", code, errOut)
	}
	delete(b.env, "CLAUDECODE")

	// Without keys the export is only read back, for the person to add their own keys.
	code, out, _ := b.runIn(open, "--json", "team", "storage-import")
	if code != ExitOK || !strings.Contains(out, `"needs_keys":true`) || !strings.Contains(out, `"bucket":"team-bucket"`) {
		t.Errorf("importing without keys: exit %d %s", code, out)
	}
	b.env[envTeamPassphrase] = "not the passphrase"
	if code, _, errOut := b.runIn(locked, "team", "storage-import"); code != ExitFailure || !strings.Contains(errOut, "does not unlock") {
		t.Errorf("a wrong passphrase: exit %d %s", code, errOut)
	}
	for _, junk := range []string{"hello", team.CodePrefix + "!!!", `{"kind":"something-else","format":1}`, `{"kind":"sessionkeep-storage","format":2}`} {
		if code, _, errOut := b.runIn(junk, "team", "storage-import"); code != ExitFailure || !strings.Contains(errOut, "") {
			t.Errorf("%q was accepted: exit %d %s", junk, code, errOut)
		}
	}
	if list := b.ok("team", "list"); strings.Contains(list, "team-bucket") {
		t.Fatalf("a refused import saved something:\n%s", list)
	}

	b.env[envTeamPassphrase] = pass
	if out := b.okIn(locked, "team", "storage-import", "--from", "Kim"); !strings.Contains(out, "CONNECTED.") || !strings.Contains(out, "from the export") {
		t.Fatalf("importing the setup code: %s", out)
	}
	if out := b.ok("team", "storage-check", "--storage", "personal"); !strings.Contains(out, "CONNECTED.") {
		t.Fatalf("the imported storage does not work: %s", out)
	}
	if out := b.okIn(lockedFile, "team", "storage-import", "--storage", "shared"); !strings.Contains(out, "CONNECTED.") {
		t.Fatalf("importing the file: %s", out)
	}
	// A storage whose keys no longer work is refused on import, like any save.
	c := teamSandbox(t, pass)
	fake.SecretKey = "ROLLED-SECRET"
	if code, out, _ := c.runIn(locked, "--json", "team", "storage-import"); code != ExitFailure || checkOf(t, out).Cause != "secret_key" {
		t.Errorf("an export with keys that no longer work: exit %d %s", code, out)
	}
}

func (sb *sandbox) okIn(stdin string, args ...string) string {
	sb.t.Helper()
	code, out, errOut := sb.runIn(stdin, args...)
	if code != ExitOK {
		sb.t.Fatalf("%v: exit %d\n%s%s", args, code, out, errOut)
	}
	return out
}

// The dashboard checks typed values without saving them, gives the check's result even when it
// fails, exports with locked keys and imports on another computer.
func TestTheDashboardChecksExportsAndImportsAStorage(t *testing.T) {
	fake := s3lite.NewFake("AK", "SYNTHETIC-SECRET-KEY")
	srv := httptest.NewServer(fake)
	defer srv.Close()
	type reply struct {
		Data struct {
			Check     team.CheckResult
			Code      string
			NeedsKeys bool `json:"needs_keys"`
			Saved     bool
		}
		Error struct{ Code, Message string }
	}
	typed := func(secret string) map[string]string {
		return map[string]string{"endpoint": srv.URL, "bucket": "team-bucket", "access_key": "AK", "secret_key": secret}
	}

	a := newSandbox(t)
	ba := signIn(t, a)
	var r reply
	if code := ba.do("POST", "/api/team/storage/check", typed("WRONG"), nil, &r); code != http.StatusUnprocessableEntity || r.Data.Check.Cause != "secret_key" || len(r.Data.Check.Reasons) == 0 {
		t.Fatalf("checking a wrong secret: %d %+v", code, r)
	}
	r = reply{}
	if code := ba.do("POST", "/api/team/storage/check", typed("SYNTHETIC-SECRET-KEY"), nil, &r); code != http.StatusOK || !r.Data.Check.OK {
		t.Fatalf("checking good values: %d %+v", code, r)
	}
	if out := a.ok("team", "list"); !strings.Contains(out, "personal  storage: not set up") {
		t.Fatalf("checking saved the storage:\n%s", out)
	}
	save := typed("SYNTHETIC-SECRET-KEY")
	save["from"] = "Sam"
	if code := ba.do("POST", "/api/team/storage", save, nil, &r); code != http.StatusOK || !r.Data.Check.OK {
		t.Fatalf("saving: %d %+v", code, r)
	}
	r = reply{}
	if code := ba.do("POST", "/api/team/storage/check", map[string]string{}, nil, &r); code != http.StatusOK || !r.Data.Check.OK {
		t.Fatalf("checking the saved storage: %d %+v", code, r)
	}
	r = reply{}
	if code := ba.do("POST", "/api/team/storage/export", map[string]any{"with_keys": true, "passphrase": "short"}, nil, &r); code != http.StatusBadRequest {
		t.Errorf("a short passphrase: %d %+v", code, r)
	}
	r = reply{}
	if code := ba.do("POST", "/api/team/storage/export", map[string]any{"with_keys": true, "passphrase": "correct horse battery staple"}, nil, &r); code != http.StatusOK || !strings.HasPrefix(r.Data.Code, team.CodePrefix) {
		t.Fatalf("exporting: %d %+v", code, r)
	}
	code := r.Data.Code

	b := newSandbox(t)
	bb := signIn(t, b)
	r = reply{}
	if status := bb.do("POST", "/api/team/storage/import", map[string]string{"text": code, "from": "Kim"}, nil, &r); status != http.StatusConflict || r.Error.Code != "passphrase_required" {
		t.Errorf("importing locked keys without the passphrase: %d %+v", status, r)
	}
	r = reply{}
	if status := bb.do("POST", "/api/team/storage/import", map[string]string{"text": code, "passphrase": "correct horse battery staple", "from": "Kim", "storage": "shared"}, nil, &r); status != http.StatusOK || !r.Data.Saved || !r.Data.Check.OK {
		t.Fatalf("importing: %d %+v", status, r)
	}
	if out := b.ok("team", "list"); !strings.Contains(out, "shared    storage: bucket team-bucket") {
		t.Fatalf("the import was not saved as the shared storage:\n%s", out)
	}
}
