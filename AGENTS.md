# Instructions for coding agents

You are helping someone contribute to unifi-openwrt, a daemon that lets a
UniFi controller manage an OpenWrt access point. The rules for people are in
[CONTRIBUTING.md](CONTRIBUTING.md). Read it first. This file adds what an
agent tends to get wrong.

## Before you propose a commit

- Work in `nix develop` (Go, golangci-lint, apk-tools 3, commitizen, shellcheck and
  the git hooks; `nix flake check` runs the CI checks). Without Nix, run the checks by hand.
  The git hooks are shared by all worktrees; run `nix develop` (or `direnv allow`)
  once in each worktree to activate them there.
- Run `gofmt -l .`, `go vet ./...`, `golangci-lint run ./...` and `go test ./...`.
  All four must be clean. Shell scripts you touch must pass `shellcheck`.
- Keep the change to the one topic you were asked for. No drive-by refactors,
  no reformatting of lines you did not change, no new dependencies (except
  `go.yaml.in/yaml/v3` for data files).
- Branch from `dev` (from `main` only for a `hotfix/*`) and rebase on it. Do not
  merge `dev` or `main` into the branch.
- Name the branch `<type>/<description>`, lowercase with hyphens, for example
  `claude/ppsk-vlans` or `fix/header-bug` (Conventional Branch; types `feature`,
  `feat`, `bugfix`, `fix`, `hotfix`, `chore`, and the agent prefixes `ai`, `claude`,
  `codex`, `copilot`, `cursor`). `tools/check-branch.sh <name>` checks it. Never
  create `release/*` branches; the Promote workflow does.
- Do not change the version number, and do not edit `CHANGELOG.md` or the release-please
  files. Versions come from release-please; the maintainer cuts releases (beta by
  merging its pull request, stable through the Promote workflow).

## Text you write

- Commit message: a Conventional Commit, `type(scope): summary`. Types: `feat`,
  `fix`, `perf`, `refactor`, `docs`, `test`, `build`, `ci`, `chore`, `revert`.
  Scopes: `openwrt`, `translate`, `inform`, `device`, `persona`, `platform`, `domain`, `uow`,
  `packaging`, `feed`, `ci`, `docs`, `readme`. A breaking change gets `!` or a
  `BREAKING CHANGE:` footer. Then a short body that says what was wrong and what
  the change does.
- Pull request: it goes into `dev`. Every pull request into `dev` is squash-merged
  (merge commits there are only for the automated sync pull request from `main`),
  so the PR title is the commit message and must be a Conventional Commit. Follow
  "How to write it up" in CONTRIBUTING.md and fill in the template. No summary of
  the diff file by file.
- State only what was run. If your user tested it on a device, ask which
  device, OpenWrt version and controller version, and write that down. If
  nothing ran on real hardware, say so in those words.
- A new row in the README's "Tested devices" table needs all six cells. Ask
  your user for the ones you do not know. Do not guess a version.

## Never

- Never put real MAC or IP addresses, SSIDs, passphrases, keys or host names
  into code, tests, logs or dumps. Use `02:00:00:00:00:xx` and `192.0.2.x`.
- Never weaken a safety check to make a test pass: The rollback timer, the
  health check after an apply, and the refusal of firmware upgrades are there
  to keep an AP reachable.
- Never write to a UniFi controller from a test or a tool. The daemon talks
  to it as a device only.
