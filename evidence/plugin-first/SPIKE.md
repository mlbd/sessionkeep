# Plugin-first spike — can a shipped plugin carry the program?

Date: 2026-11-25/26 (session 22). Agent: Claude Code (claude-opus-5-5). Windows 10 (amd64), one
machine, Claude Code 2.1.332. Design: `docs/superpowers/specs/2026-11-25-plugin-first-and-sharing-design.md`,
section 7. Real tests against the installed Claude Code; nothing mocked.

## How it was run

- A plugin folder made by hand in the session's scratch folder (deleted afterwards): a
  `plugin.json`, a `hooks/hooks.json` naming `${CLAUDE_PLUGIN_ROOT}/bin/…` in exec form (`command`
  plus `args`, no shell), a `.mcp.json`, one skill, and in `bin/` the current program
  (`sessionkeep.exe`, built from 04f260e) and a probe program. The probe wrote to a log: its
  arguments, its parent process, and `CLAUDECODE`, `CLAUDE_PLUGIN_ROOT`, `CLAUDE_PLUGIN_DATA` and
  `CLAUDE_PROJECT_DIR`. In MCP mode it then started `sessionkeep mcp` and passed its input and
  output through.
- Loaded only for single sessions with `claude -p --model haiku --plugin-dir <folder>`. The old
  local plugin was turned off for those sessions only, with
  `--settings '{"enabledPlugins":{"sessionkeep@sessionkeep-local":false}}'`. Claude Code's
  settings files were not changed.
- `SESSIONKEEP_DATA_DIR` pointed at a scratch data folder holding one registered scratch project,
  so nothing reached the owner's real store.
- Hook times come from Claude Code's debug log (`--debug-file`).
- Baseline: the same prompt with today's generated plugin (absolute path to the installed
  0.17.2 program).
- Install measurements used a throwaway `CLAUDE_CONFIG_DIR`.

## Answers

### 1. Does `${CLAUDE_PLUGIN_ROOT}/bin/sessionkeep` start `sessionkeep.exe` without a shell? Yes.

- A hook naming `…/bin/probe`, with no `.exe`, ran `bin\probe.exe`. Its parent process was
  `claude.exe`, with no shell between them. Naming `…/bin/probe.exe` behaved the same.
- It still ran `probe.exe` when an extensionless `sh` script called `bin/probe` was in the same
  folder (log: `args=["hook" "SessionStart" "noext"] … parent=… claude.exe`).
- The MCP server named the same way (`…/bin/probe` with `mcp`) also started `probe.exe` directly
  from `claude.exe`, both with and without the script beside it.

Hook times in milliseconds, as Claude Code reported them:

| Hook | Plugin root form (2 runs) | Today's absolute path (baseline) |
|---|---|---|
| PostToolUse | 44, 48, 51, 52 / 94, 108, 124 | 98, 152, 160 |
| UserPromptSubmit | 105 / 55 | 57 |
| Stop | 52 / 75 | 72 |
| SessionStart (runs alongside other plugins' hooks) | 671 / 550 | 552 |

**Result:** no cost compared with today's plugin. ADR-0002 holds for a shipped plugin on Windows.

### 2. Install and update with every system's program in the plugin

- Five programs, stripped as in `npm-pack.sh`: windows-amd64, darwin-amd64, darwin-arm64,
  linux-amd64 and linux-arm64.
  - Size: 74 MB in the plugin folder (15–16 MB each), or 21 MB as a Git pack of one commit.
  - Not built: a single macOS program holding both architectures (`lipo` is not available on
    Windows).
- Timings:
  - adding a folder marketplace: 1.0 s;
  - `claude plugin install`: 1.1 s, which copied the 74 MB into the plugin cache;
  - a shallow local `git clone`: 2.3 s for 21 MB.
- A download from GitHub was not measured. `file://` marketplace sources are refused ("Invalid
  marketplace source format"), so a real `owner/repo` is needed. That happens in step 2.
- **Consequences:**
  - Every computer stores all five programs: 74 MB per installed version.
  - Every release adds about 21 MB to the plugin repository's history unless that repository
    is kept to a single commit. The design already proposes regenerating it as a single commit.

### 3. Is a command Claude runs seen as Claude's? Does the MCP server see `CLAUDECODE`? Yes to both.

- Hooks, the MCP server and Claude's Bash commands all had `CLAUDECODE="1"`.
- Claude ran `sessionkeep remember "…" --scope project --yes` from its Bash tool. The result was
  `SAVED FOR THE USER'S APPROVAL as instruction c60d10e7; it is not in use yet.` (D133 holds).
  That run used the npm copy of 0.17.2 (see 4). The consent check is the same code.
- `CLAUDE_PLUGIN_ROOT` and `CLAUDE_PROJECT_DIR` are set for hooks and the MCP server, but **not**
  inside Claude's Bash commands.
- `CLAUDE_PLUGIN_DATA` is set for hooks and the MCP server: a per-plugin folder under Claude
  Code's config. Claude Code created it empty; it was removed after the spike.

### 4. Is `bin/` on Claude's command path on Windows, and does `${CLAUDE_PLUGIN_ROOT}` work in a skill? Yes, with two catches.

- Claude's Bash `PATH` holds the plugin's `bin` folder, and `probe` ran from it. The skill's text
  had `${CLAUDE_PLUGIN_ROOT}` replaced with the plugin's path (written with forward slashes).
- **Catch 1: the plugin's `bin` comes after the existing `PATH`.**
  - `command -v sessionkeep` returned the npm shim (`/c/Program Files/nodejs/sessionkeep`), not
    the plugin's program.
  - While the npm package is installed, a bare `sessionkeep` in Claude's Bash runs the npm copy.
  - Skills must therefore name the program by `${CLAUDE_PLUGIN_ROOT}/bin/sessionkeep`, or use the
    MCP tools, not the bare name.
- **Catch 2: Git Bash prefers the extensionless file.** With both `bin/probe` (a script) and
  `bin/probe.exe` present, Claude's Bash ran the script. So a Linux and macOS launcher named
  `bin/sessionkeep` is also what Claude's Bash runs on Windows. It must hand over to
  `sessionkeep.exe` there.

### 5. Does the layout pass the claude.ai directory's rules? Yes, apart from a README and an icon.

`claude plugin validate` (2.1.332) listed `bin: probe.exe, sessionkeep.exe` under what the
plugin provides and raised no complaint about `bin/`. Its directory checks raised two things:

- `README_MISSING`: refused;
- `ICON_MISSING`: a warning.

The rule seen earlier (a top-level `bin/` refused) was not reproduced. The directory's own safety
scan and policy review were not run; check again when submitting.

## Other things seen

- **Git Bash writes into the `.exe`.** `cat > bin/probe` wrote into the existing `probe.exe`,
  because Git Bash (MSYS) maps a missing `NAME` to `NAME.exe`. The release pipeline must not
  write the launcher with Git Bash on Windows. It runs on Linux in CI, where this does not apply.
- **A failed MCP server is remembered.** Claude Code caches the failure for about 15 minutes, or
  until the plugin's config changes.
- **Not verified here:**
  - macOS and Linux (exec-form starting a `#!/bin/sh` launcher);
  - Windows on Arm running the amd64 program;
  - an `owner/repo` download.

## What this changes in the design

- **4.2 (hooks).** The layout that works:
  - `bin/sessionkeep.exe`: Windows; hooks and the MCP server reach it directly.
  - `bin/sessionkeep`: a `sh` launcher for macOS and Linux that starts `bin/<os>-<arch>/sessionkeep`.
    On MINGW, MSYS or Cygwin it starts `sessionkeep.exe` next to it, for Claude's Bash on Windows.
  - Hooks and `.mcp.json` name `${CLAUDE_PLUGIN_ROOT}/bin/sessionkeep`. The fallback (copying
    the program to the data folder) is not needed.
- **4.3 (skills).** Skills name `${CLAUDE_PLUGIN_ROOT}/bin/sessionkeep`, never the bare name, and
  prefer the MCP tools for reading.
- **4.7 (directory).** Keep `bin/`. Add a README and an icon.
- **4.8 (moving off npm).** The npm shim can shadow the plugin in Claude's Bash. Another reason
  to name the full path, and to offer removing the npm package as part of moving.
