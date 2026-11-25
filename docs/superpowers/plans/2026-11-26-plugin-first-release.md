# Plugin-first release — implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development
> (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use
> checkbox (`- [ ]`) syntax for tracking.

**Goal:** SessionKeep installs from inside Claude Code with two `/plugin` commands, with no npm and
no install script. A computer that still has the old npm plugin on gets no session saved twice
and is shown how to move.

**Architecture:** The Go program stays one program.
- **The plugin.** `internal/plugin` gains a writer for the plugin as shipped. Its hooks, MCP
  server and skills name `${CLAUDE_PLUGIN_ROOT}/bin/sessionkeep`. A launcher script picks each
  system's program, and a build marker (`buildinfo.Channel`) tells the program it was shipped in
  the plugin.
- **Release.** A script builds the marketplace tree into `dist/plugin/`. A GitHub Action on a
  `vX.Y.Z` tag runs the checks, publishes a GitHub Release with checksums and provenance, and
  replaces the single commit of `mlbd/sessionkeep-plugin` with that tree.

**Tech stack:** Go (no CGO), POSIX `sh` for the launcher, GitHub Actions, Claude Code plugin
format as seen with Claude Code 2.1.332.

**Spec:** `docs/superpowers/specs/2026-11-25-plugin-first-and-sharing-design.md` (step 2 of
section 8; sections 4.1–4.8). Evidence it relies on: `evidence/plugin-first/SPIKE.md`.

## Global Constraints

- Hooks stay exec form (command plus args, no shell): ADR-0002. Each hook names
  `${CLAUDE_PLUGIN_ROOT}/bin/sessionkeep`.
- Plugin layout:
  - `bin/sessionkeep.exe` is the Windows amd64 program;
  - `bin/<os>-<arch>/sessionkeep` holds darwin-amd64, darwin-arm64, linux-amd64 and linux-arm64;
  - `bin/sessionkeep` is the `sh` launcher, with LF line endings and mode 0755.
- Skills name the program as `"${CLAUDE_PLUGIN_ROOT}/bin/sessionkeep"` (quoted), never the bare
  `sessionkeep`. The npm copy comes first on Claude's command path.
- Names:
  - plugin `sessionkeep`;
  - marketplace `sessionkeep`;
  - plugin id `sessionkeep@sessionkeep`;
  - plugin repository `mlbd/sessionkeep-plugin`, always one commit;
  - old plugin id `sessionkeep@sessionkeep-local`.
- The one-time dashboard sign-in link must never be printed where an agent reads it. That covers
  a command Claude runs and the output of `/sessionkeep:dashboard` (D133: the dashboard is the
  person's channel).
- Nothing writes a Claude Code settings file. Turning the old plugin off runs Claude Code's own
  `claude plugin disable`, only when the person presses the button.
- Capture fails open. A damaged or missing Claude Code settings file never stops capture.
- No personal paths, `_private/` or credentials in any committed file. `scripts/check.sh` checks
  this.
- Version: the owner's rule, so the first plugin release is **0.17.3** unless the owner calls it
  a major update.
- Plain wording in every user-facing text, as in the rest of the program.

## Review Focus

1. **An agent gets the sign-in link anyway.** Claude runs `sessionkeep dashboard` or
   `/sessionkeep:dashboard`. Expected: the browser opens on the person's screen and the output
   holds no token. Pinned in Task 3: `TestAgentStartedDashboardNeverPrintsTheLink`.
2. **Both plugins on, then the old one turned off mid-session.** Expected: the new plugin's next
   hook captures, with no restart needed, because the settings file is read on each hook. Pinned
   in Task 5: `TestShippedHooksResumeOnceTheOldPluginIsOff`.
3. **Claude Code's settings file damaged, missing, or holding `enabledPlugins` as the wrong type.**
   Expected: the new plugin captures (fail open), and nothing is printed into the session. Pinned
   in Task 5: `TestUnreadableClaudeSettingsMeanCapture`.
4. **Launcher on an unknown system or architecture.** Run as a hook it exits 0 silently, so the
   session goes on. Run as a command it says the system is not supported and exits 69. Pinned in
   Task 2: `TestLauncherOnAnUnknownSystem`.
5. **Background dashboard left running.** Each `/sessionkeep:dashboard` starts one. Expected: it
   stops by itself after 60 minutes without a request, so dashboards do not pile up. Pinned in
   Task 3: `TestBackgroundDashboardStopsWhenIdle`.

---

### Task 1: Build channel and the shipped plugin's files

**Files:**
- Modify: `internal/buildinfo/buildinfo.go` (add `Channel`)
- Create: `internal/plugin/shipped.go`
- Modify: `internal/plugin/skills.go` (dashboard wording becomes a parameter)
- Modify: `internal/plugin/plugin.go` (callers of `Skills`)
- Modify: `internal/cli/cli.go` (`plugin release DIR`; help text)
- Test: `internal/plugin/shipped_test.go`, `internal/plugin/skills_test.go`
- Modify: `DECISIONS.md` (new D144)

**Interfaces:**
- Produces, in `buildinfo`:
  - `var Channel = ""`, set with `-ldflags "-X sessionkeep/internal/buildinfo.Channel=plugin"`;
  - `func Shipped() bool` (true when `Channel == "plugin"`);
  - `Info` gains `Channel string` with JSON tag `channel,omitempty`.
- Produces, in `plugin`:
  - `const RootExe = "${CLAUDE_PLUGIN_ROOT}/bin/sessionkeep"`;
  - `const ShippedMarketplace = "sessionkeep"` (not to be confused with
    `install.MarketplaceName`, the old `sessionkeep-local`);
  - `func WriteShipped(dir, version string) error`;
  - `func Skills(exe, openDashboard string) map[string]string`;
  - `const Launcher` (the launcher script text, used by Task 2's test).
- Produces, in `cli`: the command `sessionkeep plugin release DIR`, which calls
  `plugin.WriteShipped(DIR, buildinfo.Get().Version)`.

- [ ] **Step 1: Write the failing tests** in `internal/plugin/shipped_test.go`:
  - `TestShippedPluginNamesTheProgramByPluginRoot`:
    1. Call `WriteShipped(t.TempDir(), "0.17.3")`.
    2. Read `hooks/hooks.json`: every hook's `command` equals `RootExe`. The events are exactly
       `CaptureEvents`; `SessionStart` and `Stop` also have the async `ingest --quiet` entry.
    3. Read `.mcp.json`: `mcpServers.sessionkeep.command == RootExe` and `args == ["mcp"]`.
  - `TestShippedPluginManifestAndFiles`:
    - `plugin.json` has `name "sessionkeep"`, `version "0.17.3"` and `license "MIT"`, plus
      non-empty `author.name`, `homepage "https://github.com/mlbd/sessionkeep"` and
      `description`.
    - These files exist: `README.md` (at least 40 words), `commands/dashboard.md` and
      `skills/{recall,remember,resume,research}/SKILL.md`.
    - `bin/sessionkeep` equals `Launcher` and contains no `\r`.
    - On non-Windows, `bin/sessionkeep` has mode `0o755`.
  - `TestShippedSkillsNameTheProgramByItsFullPath`:
    - Every SKILL.md contains `"${CLAUDE_PLUGIN_ROOT}/bin/sessionkeep"`.
    - No SKILL.md has a line matching `(^|\s)sessionkeep (memory|resume|remember|research|ingest|checkpoint|session)`,
      which would be a bare call.
    - The remember skill says `/sessionkeep:dashboard`.
  - `TestWriteShippedRefusesAForeignDirectory`: a non-empty directory without our `plugin.json`
    gives `ErrNotOurs`, and nothing in it changes.
  - In `skills_test.go`, update the existing calls to `Skills(exe, "sessionkeep dashboard")`. The
    remember skill must keep its current wording for that value.

- [ ] **Step 2: Run** `go test ./internal/plugin/`. Expected: FAIL (`WriteShipped` undefined).

- [ ] **Step 3: Implement.**
  - `Skills` replaces the text `sessionkeep dashboard` inside `rememberSkill` with
    `openDashboard`.
  - `WriteShipped` reuses `Hooks(RootExe)` and `Skills(RootExe, "/sessionkeep:dashboard")`.
  - It writes `.mcp.json` always (the MCP server is how Claude reads memory, spec 4.3).
  - It writes the files with LF line endings. The launcher is written with `os.WriteFile(…, 0o755)`.
  - `commands/dashboard.md` is exact copy:

    ```markdown
    ---
    description: Open the SessionKeep dashboard in your browser
    allowed-tools: Bash("${CLAUDE_PLUGIN_ROOT}/bin/sessionkeep" dashboard)
    ---
    Run this command with the Bash tool and show the user its output, nothing else:

        "${CLAUDE_PLUGIN_ROOT}/bin/sessionkeep" dashboard

    The dashboard opens in the user's browser by itself. Do not try to open, fetch or sign in to
    it yourself.
    ```

  - `README.md` covers what SessionKeep is, the two install commands
    (`/plugin marketplace add mlbd/sessionkeep-plugin`, `/plugin install sessionkeep@sessionkeep`),
    `/sessionkeep:dashboard`, that nothing is saved until a project is registered on the
    dashboard, and moving from npm (point to Task 6's dashboard card).
  - `Launcher` text comes from Task 2. Define the constant here as an empty string, and Task 2
    fills it in.
  - Add `plugin release DIR` to `dispatch` and to the help text.
  - Add D144 to DECISIONS.md:
    - plugin-first delivery: programs inside the plugin;
    - a separate `mlbd/sessionkeep-plugin` repository with one commit;
    - `bin/` layout and launcher;
    - skills name the full path;
    - evidence: `evidence/plugin-first/SPIKE.md`.

- [ ] **Step 4: Run** `go test ./internal/plugin/ ./internal/buildinfo/ ./internal/cli/`. Expected:
  PASS, except the launcher assertions, which wait for Task 2. Mark those `t.Skip("Task 2")` for
  now and remove the skip in Task 2.

- [ ] **Step 5: Commit**: "The plugin as shipped: hooks, MCP server and skills name the
  program by the plugin's folder".

---

### Task 2: The launcher

**Files:**
- Modify: `internal/plugin/shipped.go` (`Launcher` text)
- Test: `internal/plugin/launcher_test.go`

**Interfaces:**
- Consumes: `plugin.Launcher` and `WriteShipped` from Task 1.

- [ ] **Step 1: Write the failing tests.** All are skipped when `sh` is not on PATH. Each one:
  1. Writes the shipped plugin into a temp dir.
  2. Puts in fake programs: small `sh` scripts that print `ran <name> <args>`, at
     `bin/linux-amd64/sessionkeep`, `bin/darwin-arm64/sessionkeep` and so on, and at
     `bin/sessionkeep.exe`.
  3. Puts a fake `uname` first on PATH, printing the system and machine the test chooses.

  The tests:
  - `TestLauncherStartsTheProgramWithoutAShell`: on Linux and macOS, `exec.Command(<dir>/bin/sessionkeep, "hook", "Stop")`
    with no shell, using the real `uname`. Output is `ran <goos>-<goarch> hook Stop`. This test
    runs in CI on `ubuntu-latest` and `macos-latest` (Task 8), so the kernel's `#!` handling is
    what is being checked.
  - `TestLauncherPicksEachSystem`: run through `sh <launcher>` with the fake `uname`, in a table:

    | Fake `uname` (system, machine) | Program it starts |
    |---|---|
    | `Linux x86_64` | `linux-amd64` |
    | `Linux aarch64` | `linux-arm64` |
    | `Darwin arm64` | `darwin-arm64` |
    | `Darwin x86_64` | `darwin-amd64` |
    | `MINGW64_NT-10.0 x86_64` | `sessionkeep.exe` |
    | `MSYS_NT-10.0 x86_64` | `sessionkeep.exe` |
    | `CYGWIN_NT-10.0 x86_64` | `sessionkeep.exe` |

    Arguments with spaces arrive unchanged.
  - `TestLauncherOnAnUnknownSystem` (Review Focus 4). With `FreeBSD amd64`:
    - args `hook Stop` exit 0 and print nothing on stdout;
    - args `version` exit 69, with stderr `sessionkeep: this system (FreeBSD amd64) is not supported`.
    - The same holds for `Linux riscv64`.

- [ ] **Step 2: Run** `go test ./internal/plugin/ -run Launcher`. Expected: FAIL, because the
  launcher is empty.

- [ ] **Step 3: Write `Launcher`.** POSIX `sh` only, no bashisms.
  - `d=$(dirname "$0")`.
  - On `MINGW*|MSYS*|CYGWIN*`, `exec "$d/sessionkeep.exe" "$@"`.
  - Map `Darwin` to `darwin` and `Linux` to `linux`.
  - Map `x86_64|amd64` to `amd64` and `arm64|aarch64` to `arm64`.
  - Then `exec "$d/$os-$arch/sessionkeep" "$@"`.
  - Unknown system or machine: if `$1 = hook`, `exit 0`; otherwise print the message to stderr
    and `exit 69`.
  - Remove Task 1's `t.Skip`.

- [ ] **Step 4: Run** `go test ./internal/plugin/`. Expected: PASS (on Windows the `sh` tests run
  under Git Bash's `sh` when it is on PATH).

- [ ] **Step 5: Commit**: "A launcher picks the program for each system without a shell on
  Windows".

---

### Task 3: The dashboard opens in the browser; the link never reaches an agent

**Files:**
- Modify: `internal/cli/dashboard.go`
- Create: `internal/cli/browser.go` (opening the default browser)
- Modify: `internal/web/server.go` (idle stop; texts that name `sessionkeep dashboard`, see Task 4)
- Test: `internal/cli/dashboard_test.go`, `internal/web/ui_test.go`

**Interfaces:**
- Consumes: `inv.byAgent()` (`internal/cli/consent.go`) and `startDetached(exe, args, env)`
  (`internal/cli/detach_*.go`).
- Produces:
  - `var openBrowser = func(url string) error`. Tests replace it. On Windows it runs
    `rundll32 url.dll,FileProtocolHandler <url>`, on macOS `open <url>`, elsewhere `xdg-open <url>`.
  - `func (s *Server) StopWhenIdle(after time.Duration)`: the server closes itself when no
    request has arrived for `after`.
  - A hidden command `sessionkeep dashboard --background-serve`, not in the help text.

**Behaviour:**

| Who runs `sessionkeep dashboard` | What happens | Output |
|---|---|---|
| The person in a terminal | Unchanged: serves in the foreground | The link, as today |
| An agent (`byAgent()`) | Starts `--background-serve` detached and returns within 5 s | `SessionKeep dashboard is opening in your browser (this computer only, address 127.0.0.1:PORT). It stops by itself after an hour without use.`, with no token |

- **What `--background-serve` does:**
  1. Listens.
  2. Writes `PORT` to a file in the data folder: `dashboard-<pid>.port`, mode 0600, deleted on exit.
     The parent waits for that file, and reads only the port.
  3. Calls `openBrowser(BootstrapURL())`.
  4. Serves with `StopWhenIdle(60*time.Minute)`.
- **If the browser cannot be opened,** the background server exits. The parent prints:
  `Could not open your browser. Run this in your own terminal to open the dashboard: "<path of this program>" dashboard`.
  The path is not secret.

- [ ] **Step 1: Write the failing tests:**
  - `TestAgentStartedDashboardNeverPrintsTheLink` (Review Focus 1):
    - Run `execute([]string{"dashboard"}, …)` with `CLAUDECODE=1`, with `startDetached`
      replaced by an in-process start of the background serve, and with `openBrowser` replaced
      by a function that records the URL.
    - Stdout and stderr contain `127.0.0.1:` and do not contain the recorded token, `token=` or
      `/auth`.
    - The recorded URL signs a client in exactly once (reuse the bootstrap check in `ui_test.go`).
  - `TestPersonStartedDashboardStillPrintsTheLink`: with a terminal (`person` path), the old
    output is unchanged.
  - `TestBrowserFailureTellsThePersonWhatToRun`: `openBrowser` returns an error. The output names
    the program's path plus ` dashboard`, and holds no token. No server is left listening.
  - `TestBackgroundDashboardStopsWhenIdle` (Review Focus 5), in `internal/web`: give the server
    a fake clock, call `StopWhenIdle(time.Minute)`, make no requests for 61 s, and `Serve`
    returns. A request at 30 s moves the stop to 90 s.

- [ ] **Step 2: Run** `go test ./internal/cli/ ./internal/web/ -run "Dashboard|Browser|Idle"`.
  Expected: FAIL.

- [ ] **Step 3: Implement**, following the table and interfaces above. `--background-serve` is
  accepted only when the parent started it: the parent sets `SESSIONKEEP_DASHBOARD_CHILD=1` in
  the child's environment, and without it the flag is refused as unknown.

- [ ] **Step 4: Run** the same tests, then `go test ./internal/...`. Expected: PASS.

- [ ] **Step 5: Commit**: "The dashboard opens in the person's browser when Claude starts it,
  and stops when unused".

---

### Task 4: Wording for a plugin build

**Files:**
- Create: `internal/cli/wording.go`
- Modify:
  - `internal/capture/capture.go:174` (the unregistered-folder reminder)
  - `internal/cli/cli.go:1476` (remember's reply), `cli.go:650`, `cli.go:654`, `cli.go:1525`
  - `internal/cli/consent.go:37` (`personRequired`)
  - `internal/web/server.go:159`, `server.go:207`
- Test: `internal/cli/wording_test.go`, `internal/capture/capture_test.go`

**Interfaces:**
- Consumes: `buildinfo.Shipped()` from Task 1.
- Produces:
  - `func openDashboard() string`: `/sessionkeep:dashboard in Claude Code` when shipped,
    otherwise `sessionkeep dashboard`.
  - `capture.Request` gains `Shipped bool`, which the hook sets from `buildinfo.Shipped()`.
    `internal/capture` must not import `cli`.

- [ ] **Step 1: Write the failing tests:**
  - `TestPluginBuildPointsToTheDashboardCommand`: with `buildinfo.Channel = "plugin"` (restore
    it after), remember's agent reply, `personRequired` and the `setup` description contain
    `/sessionkeep:dashboard` and do not contain `sessionkeep dashboard` or `sessionkeep project add`.
  - `TestOtherBuildsKeepTheirWording`: with `Channel = ""`, those texts are unchanged.
  - In `capture_test.go`, `TestUnregisteredReminderInAPluginBuild`: with `Shipped: true` and
    auto-add `ask`, the SessionStart reminder reads
    `SessionKeep: this folder is not registered, so nothing is being saved. To start remembering it, open /sessionkeep:dashboard in Claude Code and add it under Projects.`
    With `Shipped: false`, the reminder is unchanged.
  - `TestFirstSessionOnAComputerWithoutAnyData` (spec 4.5, no install script):
    1. Point the data folder at a path that does not exist, and run a `SessionStart` hook.
    2. The reminder above comes back.
    3. The hook exits 0 with a valid response.
    4. Then `project add` (person path) creates the data folder and registers the project. The
       next `UserPromptSubmit` spools one event.
  - Web: the not-signed-in message says `open SessionKeep's dashboard again (/sessionkeep:dashboard in Claude Code, or sessionkeep dashboard in a terminal)`.
    It cannot know the channel without an extra parameter, so use this one neutral wording for
    both.

- [ ] **Step 2: Run** `go test ./internal/cli/ ./internal/capture/ ./internal/web/`. Expected:
  FAIL.

- [ ] **Step 3: Implement** by replacing each listed literal with `openDashboard()` or the
  `Shipped` branch.

- [ ] **Step 4: Run** the same tests. Expected: PASS. Then `node .tools/smoke_ui.js internal/web/ui/app.js`.
  Expected: its usual pass line.

- [ ] **Step 5: Commit**: "A plugin build points people to /sessionkeep:dashboard".

---

### Task 5: The new plugin stands aside while the old one is on

**Files:**
- Create: `internal/cli/oldplugin.go`
- Modify: `internal/cli/cli.go` (`hook`)
- Test: `internal/cli/oldplugin_test.go`

**Interfaces:**
- Consumes: `pluginID` (`internal/cli/account.go:23`, `sessionkeep@sessionkeep-local`) and
  `buildinfo.Shipped()`.
- Produces: `func oldPluginOn(getenv func(string) string) bool`.
  - It reads `<dir>/settings.json`, where `<dir>` is `CLAUDE_CONFIG_DIR`, or `<home>/.claude`
    when that is unset.
  - It returns true only when the JSON parses and `enabledPlugins["sessionkeep@sessionkeep-local"]`
    is the boolean `true`.
  - Every error gives false. The file is read at most 1 MiB.

**Rule:** in `hook()`, before `capture.Handle`, a shipped build where `oldPluginOn` is true returns
`ExitOK` with empty stdout. The old plugin is then doing the capturing and the recall, so nothing
is captured twice (spec 4.8). It checks this on every hook, with no cache. The read costs well
under a millisecond.

- [ ] **Step 1: Write the failing tests:**
  - `TestShippedHooksStandAsideWhileTheOldPluginIsOn`:
    1. Set up a temp `CLAUDE_CONFIG_DIR` whose `settings.json` holds
       `{"enabledPlugins":{"sessionkeep@sessionkeep-local":true}}`, with `Channel = "plugin"`.
    2. Point the data folder at a temp dir with a registered project, and run a
       `UserPromptSubmit` hook.
    3. Nothing is spooled and stdout is empty.
    4. With `Channel = ""` (the old plugin's own build), the same hook spools one event.
  - `TestShippedHooksResumeOnceTheOldPluginIsOff` (Review Focus 2): same as the first test, then
    rewrite settings to `false`. The next hook spools.
  - `TestUnreadableClaudeSettingsMeanCapture` (Review Focus 3). Each of these spools the event
    and prints nothing:
    - a missing file;
    - `{not json`;
    - `{"enabledPlugins":[]}`;
    - `{"enabledPlugins":{"sessionkeep@sessionkeep-local":"yes"}}`;
    - a 2 MiB file.

- [ ] **Step 2: Run** `go test ./internal/cli/ -run "OldPlugin|StandAside|Resume|Unreadable"`.
  Expected: FAIL.

- [ ] **Step 3: Implement** `oldPluginOn` and the check in `hook()`.

- [ ] **Step 4: Run** the same tests. Expected: PASS.

- [ ] **Step 5: Commit**: "While the old plugin is on, the new one saves nothing, so no
  session is saved twice".

---

### Task 6: Moving from npm, on the dashboard

**Files:**
- Create: `internal/cli/movecmd.go`
- Modify: `internal/cli/cli.go` (dispatch and help), `internal/cli/consent.go` (gate it)
- Modify: `internal/web/routes.go`, `internal/web/ui/app.js`
- Test: `internal/cli/movecmd_test.go`, `internal/web/ui_test.go`

**Interfaces:**
- Consumes:
  - `oldPluginOn` (Task 5);
  - `install.Dir`, `install.Load` and `install.Uninstall` (`internal/install/install.go`);
  - `claudeFor(inv, acct, args...)` and `effectiveAccount(inv, st)` (`internal/cli/account.go`);
  - `selfPath()`.
- Produces:
  - **`sessionkeep move status`** (reads only). JSON fields:
    - `old_plugin`: `"on"`, `"off"` or `"unknown"`;
    - `old_copy`: the install directory, or `""` when there is no install record;
    - `npm`: true when `exec.LookPath("sessionkeep")` finds a path outside this program's
      folder;
    - `shipped`: from `buildinfo.Shipped()`.
  - **`sessionkeep move finish`** (person only; an agent is refused through `personRequired`):
    1. Runs `claude plugin disable sessionkeep@sessionkeep-local` for the effective account,
       only when the old plugin is on.
    2. Then `install.Uninstall(install.Dir(...), self)`, only when there is a record and `self`
       is not inside that directory.
    3. Prints what it did, and the npm command for the person to run themselves:
       `npm uninstall -g sessionkeep`.
  - Routes: `GET /api/move` runs `move status`; `POST /api/move` runs `move finish`.
  - The card on the dashboard's Home page is shown only when `shipped` is true and something old
    is left:
    - title: `Finish moving to the plugin`;
    - text: `The old SessionKeep plugin is still on. Until it is off, this plugin saves nothing, so no session is saved twice.`;
    - button: `Turn off the old plugin and remove its copy`.

    After it is done, the card shows the npm line, if `npm` is true.

- [ ] **Step 1: Write the failing tests:**
  - `TestMoveFinishTurnsOffTheOldPluginAndRemovesItsCopy`:
    1. Use the existing fake `claude` test double (`SESSIONKEEP_FAKE_CLAUDE`, see
       `summarize_test.go`), a temp install dir with a record (made with `install.Install`), and
       a settings file showing the old plugin on.
    2. The fake log shows exactly `plugin disable sessionkeep@sessionkeep-local`.
    3. The install dir's listed files are gone. A file the user put there stays.
  - `TestMoveFinishIsRefusedForAnAgent`: with `CLAUDECODE=1`, the exit is `ExitNeedsConsent`, no
    `claude` command runs and no file is removed.
  - `TestMoveFinishNeverRemovesTheRunningProgramsFolder`: when `self` is inside the install dir,
    the copy is left in place and the output says so.
  - `TestMoveStatusReadsOnly`: no `claude` command runs and no file changes.
  - `ui_test.go`, `TestMoveCardOnlyForAPluginBuildWithSomethingOld`:
    - `GET /api/move` with fixture outputs;
    - the card appears only when `shipped` is true and the old plugin is `on`, or `old_copy` is
      not `""`;
    - the button posts to `/api/move`.

- [ ] **Step 2: Run** `go test ./internal/cli/ ./internal/web/ -run Move`. Expected: FAIL.

- [ ] **Step 3: Implement**, following the interfaces above. Add `move finish` to `agentGate`'s
  list.

- [ ] **Step 4: Run** the same tests, then `node .tools/smoke_ui.js internal/web/ui/app.js`.
  Expected: PASS.

- [ ] **Step 5: Commit**: "The dashboard finishes moving from the npm package".

---

### Task 7: Packing the plugin repository

**Files:**
- Create: `scripts/plugin-pack.sh`
- Modify: `scripts/check.sh` (syntax check only; see Step 3). `dist/` is already ignored
  (`.gitignore:15`).

**Interfaces:**
- Consumes: `sessionkeep plugin release DIR` (Task 1).
- Produces:
  - `bash scripts/plugin-pack.sh VERSION` writes to `dist/plugin/`:
    - `.claude-plugin/marketplace.json`: `name "sessionkeep"`, `owner {"name":"SessionKeep"}`,
      a description, and one plugin `{"name":"sessionkeep","source":"./plugins/sessionkeep","description":…}`;
    - `README.md` at the root: the two install commands;
    - `LICENSE`;
    - `plugins/sessionkeep/…` from `plugin release`;
    - the five programs (`bin/sessionkeep.exe`, `bin/darwin-amd64/sessionkeep`,
      `bin/darwin-arm64/sessionkeep`, `bin/linux-amd64/sessionkeep`,
      `bin/linux-arm64/sessionkeep`);
    - `plugins/sessionkeep/THIRD_PARTY_NOTICES.txt` (`scripts/notices.sh`).
  - It also writes `dist/SHA256SUMS`, covering the five programs under the names they get on the
    GitHub Release: `sessionkeep-VERSION-<os>-<arch>[.exe]`. Copies under those names go in
    `dist/release/`.

- [ ] **Step 1: Write the script.**
  - It starts like `npm-pack.sh`: same version check, same `.tools` Go setup,
    `GOTOOLCHAIN=local` and `CGO_ENABLED=0`.
  - Builds use `-trimpath -ldflags "-s -w -X sessionkeep/internal/buildinfo.Version=$version -X sessionkeep/internal/buildinfo.Channel=plugin"`.
  - It writes the plugin files by running the host-built program with `plugin release`.
  - It ends with `claude plugin validate dist/plugin/plugins/sessionkeep` and
    `claude plugin validate dist/plugin`, when `claude` is on PATH. A failure ends the script
    with an error.
  - The launcher is written by the Go program, never by a shell redirect. Git Bash maps a
    missing `NAME` to `NAME.exe` (SPIKE.md).

- [ ] **Step 2: Run** `bash scripts/plugin-pack.sh 0.0.0-test`. Expected:
  - the tree above;
  - `claude plugin validate` reports `✔ Validation passed`, with only the icon warning;
  - `sha256sum -c` run from `dist/release/` against `dist/SHA256SUMS` reports every file `OK`;
  - `dist/plugin/plugins/sessionkeep/bin/sessionkeep.exe version` prints
    `sessionkeep 0.0.0-test (windows/amd64 …)`;
  - `paths --json` (or `version --json`) shows `"channel":"plugin"`.

- [ ] **Step 3: In `check.sh`,** add a step that runs `go test ./internal/plugin/` (already
  covered by `go test ./...`). Do not run the full pack there (too slow). Instead check that
  `scripts/plugin-pack.sh` passes `bash -n`.

- [ ] **Step 4: Commit**: "scripts/plugin-pack.sh builds the plugin repository and the release
  checksums".

---

### Task 8: Release workflow (GitHub Actions)

**Files:**
- Create: `.github/workflows/release.yml`
- Create: `.github/workflows/test.yml` (launcher and unit tests on three systems for each push to
  `main`)
- Modify: `CONTRIBUTING.md` (the release steps, and the owner's one-time setup)

**Interfaces:**
- Consumes: `scripts/check.sh` and `scripts/plugin-pack.sh` (Task 7).
- Produces: on a pushed tag `v[0-9]+.[0-9]+.[0-9]+`, these jobs run in order:
  1. **`check`** (ubuntu-latest): `actions/setup-go` with the version from `go.mod`, then
     `bash scripts/check.sh`. It must print `CHECK PASSED`.
  2. **`launcher`** (matrix: ubuntu-latest, macos-latest, windows-latest):
     `go test ./internal/plugin/`.
  3. **`build`** (ubuntu-latest, needs both):
     - `bash scripts/plugin-pack.sh ${GITHUB_REF_NAME#v}`, without `claude validate` since
       there is no `claude` in CI;
     - `actions/attest-build-provenance` on `dist/release/*`;
     - `gh release create "$GITHUB_REF_NAME" dist/release/* dist/SHA256SUMS --title "SessionKeep ${GITHUB_REF_NAME#v}" --notes-from-tag`;
     - then publishing `dist/plugin` to `mlbd/sessionkeep-plugin`.
- **Publishing step:** in `dist/plugin`, run
  `git init -b main; git add -A; git commit -m "SessionKeep $VERSION"; git push --force "https://x-access-token:${PLUGIN_REPO_TOKEN}@github.com/mlbd/sessionkeep-plugin.git" main`.
  The single commit is intentional (spec 4.6).
- **Permissions:** `contents: write`, `id-token: write` and `attestations: write` on the `build`
  job only. The others get `contents: read`.

- [ ] **Step 1: Write both workflows,** following the interfaces above. Pin each action to a
  full commit SHA, with the version in a comment.
- [ ] **Step 2: Check them locally:** `actionlint` if present, or otherwise
  `python -I -c "import yaml,sys; yaml.safe_load(open(sys.argv[1]))" .github/workflows/release.yml`.
  Expected: no errors.
- [ ] **Step 3: Write the owner's one-time setup in `CONTRIBUTING.md`:**
  1. Create the public repository `mlbd/sessionkeep-plugin`, empty.
  2. Create a fine-grained token with Contents read and write on that one repository.
  3. Save it as the secret `PLUGIN_REPO_TOKEN` in `mlbd/sessionkeep`.

  Releasing is then: tag `vX.Y.Z` and push the tag.
- [ ] **Step 4: Commit**: "Releases are built, checksummed and attested on GitHub, and update
  the plugin repository".

---

### Task 9: First release and acceptance (with the owner)

These steps have outside effects. Each one is done only after the owner says yes, in order.

- [ ] **Step 1:** Run `bash scripts/check.sh` in the background. Expected: `CHECK PASSED`.
- [ ] **Step 2:** The owner does Task 8's one-time setup. I push `main` once they say so.
- [ ] **Step 3:** Push tag `v0.17.3` (owner's go-ahead). Watch the run with `gh run watch`.
  Expected:
  - the release has five programs and `SHA256SUMS`;
  - `gh attestation verify dist/release/<file> -R mlbd/sessionkeep` passes for one program;
  - `mlbd/sessionkeep-plugin` has one commit.
- [ ] **Step 4: Acceptance on this computer.**
  1. In a throwaway `CLAUDE_CONFIG_DIR` with no plugins, run
     `claude plugin marketplace add mlbd/sessionkeep-plugin` and
     `claude plugin install sessionkeep@sessionkeep`. Expected: both succeed. Record the time
     and the size of the download (spike item 2's open part).
  2. The owner then runs `/plugin marketplace add mlbd/sessionkeep-plugin` and
     `/plugin install sessionkeep@sessionkeep` in their real Claude Code, with the old plugin
     still on.
  3. In a new session in a registered project, expected:
     - one event per prompt in `sessionkeep session show` (not two);
     - `/sessionkeep:dashboard` opens the browser;
     - the move card shows.
  4. The owner presses the card's button. Expected:
     - `claude plugin list` shows the old plugin off;
     - the next session is captured once, by the new plugin.
- [ ] **Step 5:** Ask someone with a Mac or Linux computer (or use the CI result of Task 8's
  `launcher` job) for the real-hook check. Write all results to
  `evidence/plugin-first/RELEASE-0.17.3.md`, and update STATUS.md and the spec's section 8,
  marking step 2 done.

Not in this plan, and kept for later steps or the owner:
- the dashboard's **Add `sessionkeep` to my terminal** button (spec 4.4, optional);
- the last npm release and the date npm is retired (decision 4);
- listing in the claude.ai directory (decision 3; needs an icon);
- sharing (steps 3 to 7).
