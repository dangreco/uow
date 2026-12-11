// SPDX-License-Identifier: GPL-2.0-or-later

package release

import (
	"strings"
	"testing"
	"time"
)

func at(h int) string {
	return time.Date(2026, 12, 10, h, 0, 0, 0, time.UTC).Format(time.RFC3339)
}

const promoteTrailer = "chore(release): promote v0.5.0-beta.3 to stable\n\nRelease-As: 0.5.0"

func TestOverrideOrderAndCutoff(t *testing.T) {
	in := OverrideInput{
		Cutoff: at(12),
		Commits: []OverrideCommit{
			{Message: "fix(inform): newer", Date: at(11)},
			{Message: "feat(translate): at the cutoff", Date: at(12)},
			{Message: "feat(openwrt): after the cutoff", Date: at(13)},
			{Message: "fix(device): oldest", Date: at(9)},
		},
		Trailer: promoteTrailer,
	}
	got, err := Override(in)
	if err != nil {
		t.Fatal(err)
	}
	want := "BEGIN_COMMIT_OVERRIDE\n" +
		"fix(device): oldest\n\n" +
		"fix(inform): newer\n\n" +
		promoteTrailer + "\n" +
		"END_COMMIT_OVERRIDE\n"
	if got != want {
		t.Errorf("Override =\n%q\nwant\n%q", got, want)
	}
}

func TestOverrideNothing(t *testing.T) {
	in := OverrideInput{
		Cutoff: at(12),
		Commits: []OverrideCommit{
			{Message: "feat(openwrt): after", Date: at(13)},
			{Message: "fix(device): at", Date: at(12)},
		},
	}
	got, err := Override(in)
	if err != nil || got != "" {
		t.Errorf("Override = %q, %v; want nothing", got, err)
	}
	// Older commits that are not conventional do not count either.
	in.Commits = []OverrideCommit{{Message: "Merge branch 'x'", Date: at(1)}}
	if got, err := Override(in); err != nil || got != "" {
		t.Errorf("Override with only non-conventional commits = %q, %v; want nothing", got, err)
	}
}

func TestOverrideTrailerOnly(t *testing.T) {
	got, err := Override(OverrideInput{Cutoff: at(12), Trailer: promoteTrailer})
	if err != nil {
		t.Fatal(err)
	}
	want := "BEGIN_COMMIT_OVERRIDE\n" + promoteTrailer + "\nEND_COMMIT_OVERRIDE\n"
	if got != want {
		t.Errorf("Override = %q; want %q", got, want)
	}
}

func TestOverrideKeepsFullMessages(t *testing.T) {
	body := "feat(translate): private keys\n\nFirst paragraph\nsecond line.\n\nSecond paragraph.\n\nRefs: #12\nBREAKING CHANGE: x\n"
	in := OverrideInput{
		Cutoff: at(12),
		Commits: []OverrideCommit{
			{Message: body, Date: at(1)},
			{Message: "Merge pull request #3 from a/b", Date: at(2)},
			{Message: "fix(feed): next\n\nRelease-As: 1.2.3", Date: at(3)},
		},
		Trailer: "chore: sync main v0.5.0 into dev",
	}
	got, err := Override(in)
	if err != nil {
		t.Fatal(err)
	}
	want := "BEGIN_COMMIT_OVERRIDE\n" +
		strings.TrimRight(body, "\n") + "\n\n" +
		"fix(feed): next\n\nRelease-As: 1.2.3\n\n" +
		"chore: sync main v0.5.0 into dev\n" +
		"END_COMMIT_OVERRIDE\n"
	if got != want {
		t.Errorf("Override =\n%q\nwant\n%q", got, want)
	}
}

func TestOverrideStableOrderOnEqualDates(t *testing.T) {
	in := OverrideInput{
		Cutoff: at(12),
		Commits: []OverrideCommit{
			{Message: "fix(a): first", Date: at(1)},
			{Message: "fix(b): second", Date: at(1)},
		},
	}
	got, _ := Override(in)
	if !strings.Contains(got, "fix(a): first\n\nfix(b): second\n") {
		t.Errorf("equal dates changed the input order: %q", got)
	}
}

func TestOverrideErrors(t *testing.T) {
	for _, in := range []OverrideInput{
		{Cutoff: "yesterday"},
		{Cutoff: at(12), Commits: []OverrideCommit{{Message: "fix: x", Date: "bad"}}},
	} {
		if got, err := Override(in); err == nil {
			t.Errorf("Override(%+v) = %q; want error", in, got)
		}
	}
}
