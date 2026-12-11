#!/bin/sh
# SPDX-License-Identifier: GPL-2.0-or-later
# Test tools/check-branch.sh: which branch names it accepts and rejects.
cd "$(dirname "$0")/.." || exit 1
fail=0
for n in dev main feature/issue-42-ppsk-vlans fix/header-bug release/v0.5.0 \
	claude/release-pipeline release-please--branches--dev dependabot/go_modules/x; do
	sh tools/check-branch.sh "$n" 2>/dev/null || { echo "FAIL: should accept: $n"; fail=1; }
done
for n in Feature/X fix/a--b fix/-a random/x feature/ master ""; do
	sh tools/check-branch.sh "$n" 2>/dev/null && { echo "FAIL: should reject: $n"; fail=1; }
done
[ "$fail" = 0 ] && echo "check-branch: ok"
exit "$fail"
