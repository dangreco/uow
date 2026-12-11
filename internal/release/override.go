// SPDX-License-Identifier: GPL-2.0-or-later

package release

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// OverrideCommit is a commit message and its commit date (RFC 3339).
type OverrideCommit struct {
	Message string `json:"message"`
	Date    string `json:"date"`
}

// OverrideInput is the input of Override (JSON on stdin of `relver override`).
type OverrideInput struct {
	// Cutoff is the date of a release commit; commits dated before it are
	// skipped by release-please even when they arrive after it through a merge.
	Cutoff  string           `json:"cutoff"`
	Commits []OverrideCommit `json:"commits"`
	// Trailer is the last entry of the block (may be empty).
	Trailer string `json:"trailer"`
	// NestedOnly prints just the nested commit blocks, without the
	// BEGIN_COMMIT_OVERRIDE wrapper and the trailer: for a commit message,
	// where release-please reads nested blocks too.
	NestedOnly bool `json:"nested_only"`
}

var nestedBlock = regexp.MustCompile(`(?s)BEGIN_NESTED_COMMIT.*?END_NESTED_COMMIT\n?`)

// conventionalHeader matches the first line of a conventional commit.
var conventionalHeader = regexp.MustCompile(`^(feat|fix|docs|style|refactor|perf|test|build|ci|chore|revert)(\([^)\n]*\))?!?: `)

// Override returns the BEGIN_COMMIT_OVERRIDE block for a pull request body, or
// "" when there is nothing to say. release-please walks history in commit-date
// order and stops at the last release commit, so commits that reach a branch
// through a merge but are dated before that release are never counted. The
// block makes release-please count them: the trailer is the main message and
// each older commit (full message, oldest first) is its own
// BEGIN_NESTED_COMMIT/END_NESTED_COMMIT block, which release-please extracts
// whatever the message looks like. Messages that are not conventional commits
// would not count anyway and are left out.
func Override(in OverrideInput) (string, error) {
	cutoff, err := time.Parse(time.RFC3339, in.Cutoff)
	if err != nil {
		return "", fmt.Errorf("cutoff: %w", err)
	}
	type dated struct {
		msg string
		t   time.Time
	}
	var older []dated
	for i, c := range in.Commits {
		t, err := time.Parse(time.RFC3339, c.Date)
		if err != nil {
			return "", fmt.Errorf("commit %d date: %w", i, err)
		}
		// A carrier commit (a sync commit) holds nested blocks of its own;
		// nesting them again would break the outer block.
		msg := strings.TrimRight(nestedBlock.ReplaceAllString(c.Message, ""), "\r\n\t ")
		if t.Before(cutoff) && conventionalHeader.MatchString(msg) {
			older = append(older, dated{msg, t})
		}
	}
	trailer := strings.TrimRight(in.Trailer, "\r\n\t ")
	if in.NestedOnly {
		trailer = ""
	}
	if len(older) == 0 && trailer == "" {
		return "", nil
	}
	slices.SortStableFunc(older, func(a, b dated) int { return a.t.Compare(b.t) })
	var sb strings.Builder
	if !in.NestedOnly {
		sb.WriteString("BEGIN_COMMIT_OVERRIDE\n")
	}
	if trailer != "" {
		sb.WriteString(trailer + "\n")
	}
	for _, d := range older {
		sb.WriteString("BEGIN_NESTED_COMMIT\n" + d.msg + "\nEND_NESTED_COMMIT\n")
	}
	if !in.NestedOnly {
		sb.WriteString("END_COMMIT_OVERRIDE\n")
	}
	return sb.String(), nil
}

// Compare orders two release versions (X.Y.Z[-beta[.N]][+build]) by
// precedence: -1, 0 or 1. A beta is below its release, as in the apk feed.
func Compare(a, b string) (int, error) {
	va, err := parseFeedVer(a)
	if err != nil {
		return 0, err
	}
	vb, err := parseFeedVer(b)
	if err != nil {
		return 0, err
	}
	return va.compare(vb), nil
}
