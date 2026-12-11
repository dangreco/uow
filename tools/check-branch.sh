#!/bin/sh
# SPDX-License-Identifier: GPL-2.0-or-later
# Check a branch name against Conventional Branch 1.1.0 plus this project's
# extensions (trunks dev and main, release-please--* and dependabot/*).
#   tools/check-branch.sh <branch-name>      exit 0 if allowed, 1 if not
# This is the single source of the rule; CI and the pre-push hook call it.
re='^(dev|main|release-please--.+|dependabot/.+|(feature|feat|bugfix|fix|hotfix|release|chore|ai|claude|codex|copilot|cursor)/[a-z0-9]+(\.[a-z0-9]+)*(-[a-z0-9]+(\.[a-z0-9]+)*)*)$'
if printf '%s\n' "$1" | grep -Eq "$re"; then
	exit 0
fi
echo "check-branch: '$1' is not an allowed branch name." >&2
echo "Use <type>/<description> in lowercase with hyphens, for example feature/issue-42-ppsk-vlans." >&2
echo "Types: feature feat bugfix fix hotfix release chore ai claude codex copilot cursor. See CONTRIBUTING.md." >&2
exit 1
