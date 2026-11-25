# Plugin-first SessionKeep and sharing between colleagues — design

**Status:** draft for the owner's review, 2026-11-25. Nothing here is approved or built yet.
**Owner's words that started it:** "make sure we are not focusing on npm package rather new
claude code plugin", and, for sharing, "I'm really looking for like to connect … a colleague or
another person with working with same project", choosing connections A, B, C and F below.

## 1. Intent

Two changes, planned together because the second depends on the first:

1. **SessionKeep becomes a Claude Code plugin first.** It is installed, updated and used from
   inside Claude Code. npm stops being the way in.
2. **Sharing a project with a colleague becomes easy.** Today it needs a Cloudflare account, a
   card for R2, a bucket, keys and a passphrase sent by hand, and nothing moves until someone
   presses Sync now. The owner wants colleagues connected without that, and a paid plan
   (SessionKeep Team) that does it for them.

### Goals

- Install with `/plugin marketplace add mlbd/sessionkeep` and `/plugin install sessionkeep`; no
  Node, npm or other runtime on the computer.
- Four ways to share a project, chosen per project on the Sharing page:
  - **A. SessionKeep Team**: a hosted service run by the owner. Sign in, open an invite link,
    done. Paid.
  - **B. Shared folder**: a folder Dropbox, OneDrive, Google Drive or Syncthing already syncs.
    Free.
  - **C. The project's Git repository**: a separate branch of the repository the team already
    uses. Free.
  - **F. Own bucket**: R2 or S3, as today. Free.
- Free users can share without a card or a cloud account (B and C).
- Team users never see a key, a bucket or a passphrase.

### Non-goals

- A live, both-online connection between two computers (a "tunnel"). Colleagues are rarely
  online at the same moment, and most networks block incoming connections, so a relay would be
  needed anyway. A store-and-forward mailbox does the job; live features can ride on the Team
  service later (section 5.6).
- A web dashboard on the Team service that shows project content. The service only ever holds
  encrypted data; the dashboard stays local.
- Codex or other agents. Claude Code only, as now.

### Anti-goals (would be a failure even if it works)

- The Team service, or anyone who breaks into it, can read a project's sessions.
- Claude can turn on sharing, approve a teammate's instruction, or invite someone on its own
  (D133 must hold through the plugin, the MCP tools and every new command).
- A free user is pushed into paying to keep what they have: B, C and F stay free and complete.
- Installing the plugin silently changes Claude Code settings outside the plugin.
- Every session is captured twice during the move from npm.

## 2. What exists today (what this builds on)

- **One Go program** does everything: hooks, the dashboard, the MCP server (`sessionkeep mcp`,
  read-only tools `memory_search`, `memory_get`, `resume_pack`, `project_status`), commands.
- **The npm package** carries the programs for six systems; its install script runs
  `sessionkeep install --enable-plugin`, which writes a plugin folder in the per-user programs
  folder with **absolute paths** in `hooks/hooks.json` and `.mcp.json`
  (`internal/plugin/plugin.go`), and turns it on as `sessionkeep@sessionkeep-local`.
- **ADR-0002:** every hook is an exec-form command holding the absolute path of the program;
  on Windows a shell-form hook costs 70–190 ms before it does anything.
- **Sharing (D124, D125, D129–D131, D138):** a shared project is a name plus a passphrase on top
  of a bucket (`internal/team`, `internal/s3lite`). Each computer sends append-only bundles,
  `age`-encrypted with the passphrase (scrypt, work factor capped), under
  `sessionkeep/v1/<hash>/b/<time>-<device>-<random>.age`, and remembers what it sent and
  received (`State`). Instruction edits and removals do not travel. Received instructions wait
  for approval (D133); bundles that do not open are skipped and remembered (D138).
- **Consent (D133):** a command counts as Claude's when `CLAUDECODE` is set or no terminal is
  attached; the dashboard acts for the person.
- **Git reads are hardened (D134):** no fsmonitor, hooks, filters or signature checks run.

## 3. Approaches considered

### 3.1 How the program reaches the computer

| | Approach | Trade-off | Verdict |
|---|---|---|---|
| 1 | **Programs inside the plugin.** A plugin repository holds the plugin and the programs for all six systems; each release replaces its single commit, so the repository never grows. | Simplest; works offline once installed; nothing to download at first use. Every user downloads all six programs (the npm package with the same six is 38 MB). | **Chosen** (owner to confirm) |
| 2 | Small plugin; the program is downloaded on first use from GitHub Releases and checked against the release's checksums. | Small download. Needs a download script before the program exists (PowerShell on Windows, `sh` elsewhere) and the network at first use; one more thing to break. | Later, if size becomes a problem |
| 3 | A marketplace entry whose source is the npm package. | Reuses the package, but probably needs npm on the computer (not confirmed either way), which defeats the purpose. | Rejected |

### 3.2 How a colleague is connected

| | Approach | Trade-off | Verdict |
|---|---|---|---|
| A | Hosted relay run by the owner (Cloudflare Workers, a Durable Object per team, R2). | No setup for users; the owner pays one bill (Workers Paid is $5 a month minimum, R2 storage $0.015 per GB-month with 10 GB free, checked 2026-11-25). Medium to build; the owner runs a service. | **Chosen, paid** |
| B | Shared folder synced by a tool the team already has. | Free, no account. Depends on that tool's own syncing; conflict copies must be ignored. | **Chosen, free** |
| C | Separate branch of the project's Git repository. | Free, everyone already has access. History grows for ever; needs push rights and a working Git sign-in. | **Chosen, free** |
| D | Direct computer-to-computer connection. | Needs both online and a relay for most networks. | Not now; live features come through A |
| E | Owner's own server on a rented machine. | Same as A with more upkeep. | Only if Cloudflare is ruled out |
| F | Own bucket (today). | Card and cloud account. | **Kept, free** |

## 4. Part 1: plugin-first

### 4.1 The plugin repository

A separate public repository (proposed name `mlbd/sessionkeep-plugin`, or a branch of
`mlbd/sessionkeep` if the owner prefers one repository) holding:

```
.claude-plugin/marketplace.json     one plugin, "sessionkeep"
plugins/sessionkeep/
  .claude-plugin/plugin.json        name, version, licence MIT, homepage
  hooks/hooks.json                  static; see 4.2
  .mcp.json                         static; the program's `mcp` command
  skills/{recall,remember,resume,research}/SKILL.md
  commands/dashboard.md             /sessionkeep:dashboard
  bin/…                             the programs; see 4.2 (or scripts/…, see 4.7)
  LICENSE, THIRD_PARTY_NOTICES.txt
```

It is generated by the release pipeline from `mlbd/sessionkeep` (4.6), never edited by hand.

### 4.2 Hooks without a shell, on every system (settled by the spike on Windows)

ADR-0002 needs each hook to start the program directly. The generated plugin did that with an
absolute path; a shipped plugin cannot know the path, and one `hooks.json` serves all systems.
Seen working on Windows (`evidence/plugin-first/SPIKE.md`): a hook or MCP server naming
`${CLAUDE_PLUGIN_ROOT}/bin/sessionkeep` starts `bin\sessionkeep.exe` straight from `claude.exe`,
no shell, at today's hook times, even with an extensionless script of the same name beside it.

- Hooks and `.mcp.json` name `${CLAUDE_PLUGIN_ROOT}/bin/sessionkeep` in exec form.
- **Windows:** `bin/sessionkeep.exe` (amd64; Windows on Arm runs it under emulation, not yet
  seen).
- **macOS and Linux:** `bin/sessionkeep` is a few lines of `sh` that start
  `bin/<os>-<arch>/sessionkeep` (a shell costs about a millisecond there; the 70–190 ms cost is
  Windows'). The same script, when Claude's Bash on Windows (Git Bash) runs it, starts
  `sessionkeep.exe` beside it: Git Bash prefers the extensionless file.
- Not yet seen: macOS and Linux starting the launcher from a hook. Checked in step 2 on those
  systems before release. The fallback (copying the program to the data folder) is kept only in
  case that fails.

### 4.3 How Claude uses SessionKeep

- **Hooks** capture, as now.
- **MCP tools** are how Claude reads memory. The MCP server is always Claude's: any tool that
  changes something (none today) goes through the same path as `remember` from Claude, so it
  can only propose. The spike saw `CLAUDECODE=1` in hooks, the MCP server and Claude's Bash
  commands, and `remember --yes` from Claude's Bash was saved for approval.
- **Skills** tell Claude when to use the tools. When a skill needs the program it names
  `${CLAUDE_PLUGIN_ROOT}/bin/sessionkeep` (Claude Code fills the path in), never the bare
  `sessionkeep`: the plugin's `bin` comes after the existing command path, so an npm copy would
  run instead.

### 4.4 The person's own place: the dashboard

- `/sessionkeep:dashboard` starts the dashboard and prints the one-time sign-in link.
- The `sessionkeep` command in the person's own terminal is no longer installed: Claude Code
  puts plugin programs on the command path only inside Claude's shell. Approvals, sharing and
  settings are all on the dashboard (D133 already made it the person's channel). Settings gets
  an optional **Add `sessionkeep` to my terminal** button for those who want it; it changes the
  user's PATH only when pressed and says so.

### 4.5 First run

No install script runs any more. The first hook or command creates the data folder (as
`EnsureLayout` does now). Nothing in Claude Code's settings is touched: the plugin's hooks and
MCP server come with the plugin, and are removed with it.

### 4.6 Releases (security review H3)

A GitHub Action, on a `vX.Y.Z` tag:

1. runs `scripts/check.sh`;
2. builds the programs (version from the tag; numbering per the owner's rule: last digit first);
3. writes `SHA256SUMS` and a provenance attestation;
4. publishes a GitHub Release with the programs and checksums;
5. regenerates the plugin repository's single commit with the new version and programs.

Claude Code users update with `/plugin update` (or the marketplace's automatic updates).

### 4.7 The claude.ai plugin directory

An earlier source said the directory refuses a top-level `bin/`. `claude plugin validate`
(2.1.332) with its directory checks does not: it lists `bin/` and asks only for a README
(required) and an icon (warned). Keep `bin/`, ship a README and an icon, and re-check when
submitting (the directory's safety scan and policy review were not run).

### 4.8 Moving users off npm

- The data folder does not move; everything saved stays.
- The new plugin, at first run, looks for the old local plugin (`sessionkeep@sessionkeep-local`)
  and, if it is on, the dashboard says so and offers to turn it off; until then the new plugin's
  capture hooks do nothing, so no session is captured twice. (Turning it off is the person's
  action: it changes Claude Code settings.)
- The npm package's `sessionkeep` comes first on Claude's command path (spike item 4), so
  moving also offers to remove it (the person runs the command; it is their global install).
- One last npm release prints how to move to the plugin; after that npm gets security fixes
  only, then is retired. The owner decides when.

## 5. Part 2: sharing

### 5.1 One engine, four ways to carry a bundle

The bundle stays what it is today (an encrypted handoff file, append-only, named by time,
device and a random part). What changes is the carrier. A small interface replaces the direct
use of `s3lite` in the sync code:

```go
// A Carrier moves sealed bundles; it never sees them open.
type Carrier interface {
    List(ctx context.Context, prefix string) ([]Object, error) // names and sizes
    Get(ctx context.Context, name string, max int64) ([]byte, error)
    Put(ctx context.Context, name string, data []byte) error    // never overwrites
}
```

Implementations: `bucket` (today's code), `folder` (B), `gitbranch` (C), `team` (A). Sync,
skipping bad bundles (D138), approval of received instructions (D133) and the sync record are
shared by all four. A project uses exactly one carrier; switching carriers keeps its sync record.

### 5.2 B: shared folder

- The person picks a folder with the dashboard's folder chooser; SessionKeep writes into
  `<folder>/SessionKeep/<shared name>/`.
- A bundle is written as a temporary file and renamed into place, so a syncing tool never copies
  half a file. Files are never changed or deleted by SessionKeep.
- Names that syncing tools invent for conflicts (`… (1).age`, `… conflicted copy …`) are
  ignored. Files that are still downloading (placeholders, zero length) are tried again next
  time.
- Secrets: the passphrase, as today (5.5).
- Limits to state on the page: the folder's own tool decides how fast bundles arrive; anyone
  who can read the folder can copy the encrypted bundles.

### 5.3 C: the project's Git repository

- Bundles go to a branch of their own (proposed `sessionkeep/bundles`) in the project's
  `origin`, never the person's working branch. They are written with Git's plumbing commands
  (`hash-object`, `mktree`, `commit-tree`, `push`), so the working tree, the index and the
  checked-out branch are never touched.
- Receiving is `git fetch origin sessionkeep/bundles` and reading the tree. Two people pushing
  at once: the second push is refused, SessionKeep fetches, makes a new commit holding both sets
  of files (they never collide: names are unique) and pushes again, up to a few times.
- Every Git command uses the D134 guard; pushing uses the person's own Git sign-in (credential
  manager), never asks in a terminal (`GIT_TERMINAL_PROMPT=0`), and a failure says what to fix.
- Limits to state on the page: the branch keeps every bundle in the repository's history for
  ever (encrypted, but anyone with read access to the repository can copy them); it needs push
  rights; some companies forbid extra branches.

### 5.4 F: own bucket

Unchanged, behind the `bucket` carrier.

### 5.5 Secrets for B, C and F

Unchanged for now: a passphrase per shared project, at least 8 characters (D130), shown again
after confirmation (D131). The security review's open items stay open for these three:
passphrase strength (M4) and signed bundles (M6). Team (5.6) fixes both for its users; bringing
per-person keys to B, C and F is a later step (section 8).

### 5.6 A: SessionKeep Team

**What the user does**

1. Dashboard → Sharing → **SessionKeep Team** → **Sign in** (opens the browser; GitHub sign-in,
   proposed; the program receives a token, kept sealed like today's keys).
2. **Create a team** or **Join with an invite link**.
3. Share a project with the team. Nothing else to type.

**Keys (no passphrase)**

- Each computer makes its own key pair (an `age` X25519 key for encryption, an Ed25519 key for
  signing). The secret halves never leave the computer.
- Each team has a team key. It is given to each member's computer encrypted for that computer's
  key, so the service holds it only in a form it cannot open.
- **Joining:** the invite link carries a one-time code. The new computer sends its public keys;
  **a current member approves the join on their dashboard** after comparing a short code shown
  on both screens (so a stolen link is not enough, and Claude cannot approve: D133). That
  member's computer then sends the team key encrypted for the newcomer.
- **Every bundle is signed** by the computer that made it; a bundle whose signature does not
  match a current member is skipped (fixes M6 for Team).
- **Removing a member** makes a new team key, given to the remaining members; bundles made after
  that cannot be opened by the removed person. (What they already received, they keep.)
- **Recovery:** at sign-up, a recovery code is shown once. Losing every computer without it
  means losing access to the team's earlier bundles; the team can still add the person again.

**The service**

- Cloudflare Workers for the API; a Durable Object per team holding members, public keys, the
  list of bundles and who is online; R2 for the encrypted bundles; a small database for
  accounts and subscriptions.
- It stores only encrypted bundles and metadata: who sent what, when, and its size.
- Limits per team (bundle size, storage, requests) tied to the plan.

**Automatic sync, still without a daemon**

- When a session starts, the background drain hook (already asynchronous) also collects new
  bundles for that project, within a time limit; when a session ends, it sends what is new.
- Automatic sync is a setting the person turns on per project, on the dashboard (it is a lasting
  change; D133). For Team it is offered on by default at the moment of sharing; for B, C and F
  it can be turned on the same way.

**Working together (Team, after the first version)**

- **Who is working on what:** each computer reports, encrypted for the team, the project,
  branch and the last checkpoint's title when a session starts and ends; the dashboard and the
  session-start note show it.
- **Overlap warning:** at session start, Claude is told which files a teammate changed recently
  and in what session (from received bundles).
- **Team recall:** search covers received sessions (already stored locally).
- **Hand-off:** a button that sends a checkpoint to a named teammate.
- Later: a read-only live view of a teammate's session while both are online, through the
  team's Durable Object.

### 5.7 The Sharing page

One choice per project, with plain words about each:

| Choice | Shown as |
|---|---|
| A | **SessionKeep Team** — invite colleagues, everything automatic. Paid. |
| B | **A shared folder** — Dropbox, OneDrive, Google Drive or Syncthing. Free. |
| C | **This project's Git repository** — a separate branch. Free. |
| F | **Your own storage** — Cloudflare R2 or S3. Free; needs a cloud account. |

## 6. Part 3: the paid plan (summary; decisions pending)

- Sell **SessionKeep Team** from the owner's own site through a merchant of record (Paddle,
  Lemon Squeezy or Polar), which handles tax and subscriptions and tells the Team service who
  paid. Fees about 5% plus a small fixed amount (Lemon Squeezy's published figure).
- List the free plugin on Anthropic's plugin directory, Agensi and GitHub, each linking to the
  Team plan. Agensi keeps 30% of sales it makes and sells mostly one-time skills; questions were
  sent to them on 2026-11-25.
- The program stays MIT and open; the Team service's code stays private at first (owner to
  confirm).
- Price to test: $6–10 per person per month, 14-day trial (a guess, not market-checked).
- **First decision: the country the owner sells from**, because each provider pays out to a
  limited list of countries.

## 7. Spike (first step, small, throwaway)

Build a plugin folder by hand from the current program and install it into Claude Code on this
Windows computer, through a local marketplace, with the old local plugin turned off. Answer:

1. Does a hook naming `${CLAUDE_PLUGIN_ROOT}/bin/sessionkeep` start `sessionkeep.exe` without a
   shell, and how long does a capture hook take (compare with today's)?
2. How long do install and update take with six programs, and how large is the clone?
3. Is a command Claude runs through `bin/` seen as Claude's by the consent check (D133)? Does
   the MCP server see `CLAUDECODE`?
4. Is `bin/` on Claude's command path on Windows, and does `${CLAUDE_PLUGIN_ROOT}` work inside
   a skill's text?
5. Does the layout pass the claude.ai directory's rules, or does it need `scripts/`?

Acceptance: a written note in `evidence/` with each answer and how it was seen; the spike's
files are deleted afterwards.

## 8. Order of work

| Step | What | Done when |
|---|---|---|
| 0 | Owner's decisions (section 9) | Answers recorded in DECISIONS.md |
| 1 | Spike (section 7) | Five answers in `evidence/` — **done 2026-11-26**, `evidence/plugin-first/SPIKE.md` |
| 2 | Plugin-first release: release pipeline (H3), plugin repository, first run, moving off npm, `/sessionkeep:dashboard` | A computer without SessionKeep installs it with two `/plugin` commands; the old local plugin is detected; `check.sh` passes; a session is captured once |
| 3 | Carrier interface; B (shared folder); C (Git branch) | Two computers (or two data folders on one) share a project through each; tests with a fake folder tool and a local bare Git repository; conflict copies ignored; the working tree is untouched |
| 4 | Automatic sync at session start and end | A received bundle shows up in the next session without pressing anything; turning it on from Claude is refused |
| 5 | Team service, first version: accounts, teams, invites with approval, per-computer keys, signed bundles, member removal, billing with a trial | A colleague joins with a link and an approval, receives a project, and a removed member cannot open a new bundle |
| 6 | Working together: who is working on what, overlap warning, team recall, hand-off | Each shown working between two computers |
| 7 | Per-person keys for B, C and F; live view; roles and a sharing log | Later |

Version numbers follow the owner's rule (0.17.3, 0.17.4 …) unless the owner calls a step a
major update.

## 9. Decisions needed from the owner

1. Program delivery: **approach 1** (programs inside the plugin)?
2. One repository or a separate plugin repository (`mlbd/sessionkeep-plugin`)?
3. Listed in the claude.ai plugin directory too (changes the layout, 4.7)?
4. When npm stops getting new features, and when it is retired.
5. The country the owner sells from (decides the payment provider).
6. Team sign-in: GitHub, email, or both.
7. Team service code private (proposed) or public.
8. Whether automatic sync is on by default for Team when a project is shared (proposed: offered
   on, confirmed by the person).

## 10. Left to the builder

File and package names, the exact retry counts and time limits, the dashboard's wording within
the plain-language rules, test structure, and how the Team API's endpoints are shaped, as long
as the anti-goals in section 1 hold.

## Sources (checked 2026-11-25)

- Claude Code plugins, components and `bin/`: https://code.claude.com/docs/en/plugins,
  https://code.claude.com/docs/en/plugins-reference, docs issue on `bin/` (Claude Code 2.1.91):
  https://claudeissues.com/issue/42872-docs-plugin-docs-missing-bin-executables-and-bash-bare-command-usage
- Marketplaces, sources (npm, git) and the claude.ai `bin/` rule:
  https://code.claude.com/docs/en/plugins/marketplace-reference,
  https://code.claude.com/docs/en/plugin-marketplaces
- Cloudflare pricing: https://developers.cloudflare.com/workers/platform/pricing/,
  https://developers.cloudflare.com/durable-objects/platform/pricing,
  https://www.cloudflare.com/rates/
- Merchant of record country lists:
  https://developer.paddle.com/concepts/sell/supported-countries-locales,
  https://polar.sh/docs/documentation/polar-as-merchant-of-record/supported-countries
- Agensi terms as published: https://www.agensi.io/about, https://www.agensi.io/sell
- Competing team memory tools: https://docs.claude-mem.ai/cloud-sync.md,
  https://github.com/lopadova/claude-mem-sync
