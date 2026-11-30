# Contributing

Thanks for wanting to help. Issues and pull requests are welcome.

## Before you start

- For anything larger than a small fix, open an issue first and describe the problem, the
  behaviour you expect and how you would test it. Changes to the design go through a decision
  record (`DECISIONS.md`, `docs/adr/`).
- Read [STATUS.md](STATUS.md) for what is built and what is not verified yet, and
  [ARCHITECTURE.md](ARCHITECTURE.md) for how the program is put together.
- Coding agents follow [CLAUDE.md](CLAUDE.md) and [AGENTS.md](AGENTS.md); so do people.

## Building and testing

SessionKeep is one Go program without CGO. With Go installed:

    bash scripts/check.sh                 # formatting, vet, all tests; must print CHECK PASSED
    bash scripts/npm-pack.sh 1.2.3 all    # build the npm package for every platform
    bash scripts/plugin-pack.sh 1.2.3     # build the Claude Code plugin repository in dist/plugin

Every change needs tests: unit tests for the logic, and failure and security tests where it
touches capture, redaction, networking, encryption, permissions or process start-up. Say which
checks ran against real services and which against stand-ins.

## Rules that keep users safe

- Use made-up data in tests, fixtures and issues: never real conversations, source code,
  credentials or personal paths. The `_private/` folder is for local notes and is never committed.
- Capture must never block Claude Code, and nothing may be sent over the network unless the user
  turned that feature on. No telemetry.
- Do not weaken a test, a redaction rule or a consent step to make something pass.
- New dependencies need a reason, a pinned version and a compatible licence.
- Database migrations, once released, never change; add a new one instead.

## Releasing (maintainers)

SessionKeep is delivered as a Claude Code plugin from its own repository,
`mlbd/sessionkeep-plugin` (D144). A release is built on GitHub, not on a maintainer's computer.

One-time setup, by the owner:

1. Create the public repository `mlbd/sessionkeep-plugin`, empty.
2. Make an SSH key pair with no passphrase (`ssh-keygen -t ed25519 -N "" -f deploy_key`). Add
   `deploy_key.pub` to `mlbd/sessionkeep-plugin` as a deploy key **with write access**: it can
   push to that one repository and nothing else.
3. Save the private half in `mlbd/sessionkeep` as the Actions secret `PLUGIN_DEPLOY_KEY`
   (`gh secret set PLUGIN_DEPLOY_KEY -R mlbd/sessionkeep < deploy_key`), then delete both files.

Each release:

    git tag -a v1.2.3 -m "SessionKeep 1.2.3: what changed"
    git push origin v1.2.3

The `release` workflow then runs `scripts/check.sh`, the launcher tests on Linux, macOS and
Windows, and `scripts/plugin-pack.sh`. It publishes a GitHub Release with the five programs,
`SHA256SUMS` and build provenance (check one with
`gh attestation verify FILE -R mlbd/sessionkeep`), and replaces the plugin repository's single
commit with the new plugin. The tag's message becomes the release notes. Version numbers go up
by the last digit unless the release is a major one.

## Licence

By contributing you agree that your contribution is licensed under the [MIT licence](LICENSE).
