# SessionKeep 0.17.3: first plugin release (D144)

Date: 2026-12-01 to 2026-12-02. Owner's computer: Windows 10 (x64), Claude Code with a second
account (`CLAUDE_CONFIG_DIR` set), SessionKeep 0.17.2 from npm installed before.

## Released

- Tag `v0.17.3` on commit `2b521c1`. Release run 46514904162: `check`, `launcher` on Linux, macOS
  and Windows, and `build` all succeeded.
- GitHub Release "SessionKeep 0.17.3" on `mlbd/sessionkeep`: five programs (windows-amd64,
  darwin-amd64, darwin-arm64, linux-amd64, linux-arm64) and `SHA256SUMS`.
- `mlbd/sessionkeep-plugin`: one commit, `9c7b7c8 SessionKeep 0.17.3`; `plugin.json` version 0.17.3;
  `bin/` holds the launcher, `sessionkeep.exe` and the four other programs.
- Push access: a deploy key with write access on `mlbd/sessionkeep-plugin` only (secret
  `PLUGIN_DEPLOY_KEY`), chosen by the owner instead of a personal access token.

## Checked after release

- The Windows program downloaded from the release: `sha256sum -c` against `SHA256SUMS` OK;
  `gh attestation verify -R mlbd/sessionkeep` OK (SLSA provenance v1, signer
  `release.yml@refs/tags/v0.17.3`); `version` prints `sessionkeep 0.17.3 ... commit 2b521c1f3ae8`.
  The other four programs were not downloaded.
- The `test` workflow's first runs on GitHub: the macOS job of the first run was cancelled after
  15 minutes without being given a machine (no step ran); the next run's macOS job passed in 45 s.
  The full check failed on Linux once: the npm wrapper test used `C:\L` as an absolute path, which
  it is not on Linux; fixed in `2b521c1`, after which every job passed.

## Owner's acceptance on Windows

Before the release, with a local build (`claude --plugin-dir`):

- `/sessionkeep:dashboard` ran without a permission prompt and opened the dashboard in the browser.
- 20 to 30 console windows flashed: the background dashboard had no console, so every `git` it ran
  got a window. Fixed in `09a9e01` (`CREATE_NO_WINDOW`); the owner saw no windows after the fix.

After the release:

- `/plugin marketplace add mlbd/sessionkeep-plugin` and `/plugin install sessionkeep@sessionkeep`
  worked; with the old plugin still on, both were listed and the old one kept saving. The owner
  reported the dashboard, saving and the skills working.
- **Not working: the dashboard's "Finish moving to the plugin" item did not appear for the owner.**
  At the same time `sessionkeep --json move status`, run with the installed plugin's program,
  answered `show_card: true`, and the running background dashboard was that program. Cause not
  found; the browser was not looked at. The owner ran the same step in their own terminal instead,
  with `CLAUDE_CONFIG_DIR` set to their account: `sessionkeep move finish`, then
  `npm uninstall -g sessionkeep`.
- Afterwards: `claude plugin list` shows only `sessionkeep@sessionkeep` 0.17.3 (marketplace
  `sessionkeep`, GitHub); the `sessionkeep-local` marketplace and the old install folder are gone;
  `npm ls -g sessionkeep` is empty; the only `sessionkeep` on PATH is the plugin's launcher. After
  a restart the new plugin's hooks wrote 7 events to the spool, with the old plugin gone.

## Open

- The "Finish moving" item not showing on the dashboard (above).
- Run in a plain terminal, `move finish` acts on the default account (`~/.claude`) unless
  `CLAUDE_CONFIG_DIR` is set; someone with a second account has to know that.
- Nothing was run on macOS or Linux by a person; only the CI launcher tests ran there.
