# Contributing

Issues and pull requests are welcome. The project has been tested on a few
devices only, so a report from another device helps as much as code.

## Set up

`nix develop` gives you everything: Go, gopls, golangci-lint, apk-tools 3,
commitizen, gh, shellcheck, jq, actionlint and Node (for `npx release-please` dry
runs). It also installs the git hooks: gofmt, `go vet` and shellcheck before a
commit, a Conventional Commits check on the commit message (commitizen), and a
branch-name check before a push. With direnv, `.envrc` does it for you.
`nix flake check` runs the same checks as CI. Without Nix, install Go, golangci-lint
and shellcheck yourself and follow the same rules by hand.

The hooks are shared by all worktrees of the repository; run `nix develop` (or
`direnv allow`) once in each worktree to activate them there. A worktree that has not
done so skips the hooks.

## Branches

```
feature/*, fix/*, chore/* ──PR, squash──▶ dev (default) ──nightly (Actions)
                                          │
                                          ├─ release-please beta PR ─merge─▶ tag vX.Y.Z-beta.N
                                          │
         release/vX.Y.Z (from a beta tag) ─PR, merge commit─▶ main
                         hotfix/* (from main) ─PR, squash──▶ main
                                          main ─ release-please stable PR ─merge─▶ tag vX.Y.Z
                                          main ─ sync PR (merge commit, automatic) ─▶ dev
```

`dev` is the default branch: Start your branch from it and open your pull request
against it. `main` holds the source of the latest stable release. It changes only
through the Promote workflow (a `release/vX.Y.Z` branch cut from a beta tag, merged
with a merge commit), release-please's stable release pull request, and `hotfix/*`
pull requests. A hotfix branch starts from `main` and goes into `main`; it reaches
`dev` through the next sync pull request.

Merge commits into `dev` are only for the automated sync pull request from `main`.
Every other pull request into `dev` is squash-merged, so keep one topic per pull
request and rebase on `dev` instead of merging `dev` into your branch.

Branch names follow [Conventional Branch](https://conventionalbranch.org) 1.1.0:
`<type>/<description>`, lowercase, words joined by hyphens, optionally with the
issue number, for example `feature/issue-42-ppsk-vlans`. Types: `feature` (or
`feat`), `bugfix` (or `fix`), `hotfix`, `release`, `chore`, and the agent prefixes
`ai`, `claude`, `codex`, `copilot`, `cursor`. `dev` and `main` are the trunks, and
release-please's `release-please--*` and Dependabot's `dependabot/*` branches are
allowed too. `tools/check-branch.sh <name>` tells you if a name is accepted. Only
the Promote workflow creates `release/*` branches.

## Commits and pull request titles

Use [Conventional Commits](https://www.conventionalcommits.org) 1.0:

```
type(scope): summary in the imperative, no full stop
```

- Types: `feat`, `fix`, `perf`, `refactor`, `docs`, `test`, `build`, `ci`,
  `chore`, `revert`.
- Scopes: `openwrt`, `translate`, `inform`, `device`, `persona`, `platform`,
  `domain`, `uow` (the command), `packaging`, `feed`, `ci`, `docs`, `readme`.
- A breaking change gets `!` after the scope (`feat(translate)!: ...`) or a
  `BREAKING CHANGE:` footer.

Because `dev` is squash-merged, **the pull request title is the commit message**,
and release-please builds the release notes from it. It must be a Conventional
Commit; CI checks it. The commit-msg hook checks the commits on your branch.

## Releases

You do not change version numbers; they are not in the source. release-please
decides them from the commit types.

- **Nightly**: automatic, from `dev`, when it changed.
- **Beta**: release-please keeps a beta pull request open on `dev`. The maintainer
  merges it when a batch of changes should go out; that creates the tag
  `vX.Y.Z-beta.N` and a GitHub pre-release.
- **Stable**: the maintainer runs the Promote workflow with a beta tag. It opens a
  pull request from `release/vX.Y.Z` into `main`; once merged, release-please opens
  the stable release pull request, and merging that creates the tag `vX.Y.Z` and the
  release. A sync pull request then brings `main` back into `dev`.

Stable releases come only through Promote, so stable never holds code that was not
in a beta (hotfixes excepted).

## Before you send code

- Run `gofmt -l .` (no output), `go vet ./...`, `golangci-lint run ./...` and
  `go test ./...` (in `nix develop` the hooks and `nix flake check` do this too).
- One topic per pull request, rebased on `dev`, no merge commits.
- Add a test for what you fix. Most of the code is tested with text captured
  from a real AP, so a new case is usually a few lines.
- No secrets and no personal data in code, tests, logs or dumps: No real MAC
  or IP addresses, SSIDs, passphrases or keys.
- Change `docs/internals.md` when the behaviour it describes changes.

## How to write it up

Short and factual, in the commit message body and in the pull request:

1. What was wrong and why it matters, in one or two sentences.
2. What changed, one fact per bullet, with the exact option, key or function.
3. How it was tested: Which device, OpenWrt version and controller version,
   and what you did. Say what you did not test.

If a change restarts the Wi-Fi or changes what an AP does after an upgrade,
say so. It goes into the release notes.

## Reporting a device

Tested on a device that is not in the README's table? Add a row, or open an
issue with the same facts. All six cells are needed:

```md
| [Device name](link to its OpenWrt page) | SoC (`driver`), Wi-Fi generation | OpenWrt version | UniFi model (`CODE`) | Network version on which console | By [@you](https://github.com/you): What you tested |
```

- **Adopted as**: The model you set with `-model` (UCI `model`), for example
  UAP-AC-Pro (`U7PG2`).
- **UniFi**: The Network application's version and the console it runs on,
  for example "Network 10.6.109 on a UCG Ultra".
- **Tested**: Only what you ran yourself, and what did not work.

## Reporting a problem

Say which device, OpenWrt version, model (`-model`) and controller version,
and attach `logread -e uow`. The daemon never logs keys or passphrases.

A dump of what the daemon reads from your AP helps even more, because it
becomes a test case for your device:

```sh
uow -dump /tmp/uow-dump.txt
```

MAC and IP addresses, SSIDs and the hostname are replaced by made-up ones,
and Wi-Fi passwords and every text field the daemon does not know are left
out. Read the file before you attach it.
