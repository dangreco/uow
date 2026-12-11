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

func nested(m string) string {
	return "BEGIN_NESTED_COMMIT\n" + m + "\nEND_NESTED_COMMIT\n"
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
		promoteTrailer + "\n" +
		nested("fix(device): oldest") +
		nested("fix(inform): newer") +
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
		"chore: sync main v0.5.0 into dev\n" +
		nested(strings.TrimRight(body, "\n")) +
		nested("fix(feed): next\n\nRelease-As: 1.2.3") +
		"END_COMMIT_OVERRIDE\n"
	if got != want {
		t.Errorf("Override =\n%q\nwant\n%q", got, want)
	}
}

// A breaking header and a body line that looks like a commit header stay
// inside their own nested block, whole.
func TestOverrideBreakingAndConventionalLookingBody(t *testing.T) {
	breaking := "feat(openwrt)!: drop the old option\n\nBREAKING CHANGE: option x is gone"
	tricky := "fix(inform): first\n\nfix: looks like a second commit\n\nRefs: #4"
	got, err := Override(OverrideInput{
		Cutoff:  at(12),
		Commits: []OverrideCommit{{Message: tricky, Date: at(2)}, {Message: breaking, Date: at(1)}},
		Trailer: "chore: sync main v0.5.0 into dev",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "BEGIN_COMMIT_OVERRIDE\nchore: sync main v0.5.0 into dev\n" + nested(breaking) + nested(tricky) + "END_COMMIT_OVERRIDE\n"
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
	got, err := Override(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, nested("fix(a): first")+nested("fix(b): second")) {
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

func TestOverrideNestedOnly(t *testing.T) {
	in := OverrideInput{
		Cutoff: at(12),
		Commits: []OverrideCommit{
			{Message: "fix(b): newer", Date: at(2)},
			{Message: "feat(a)!: older", Date: at(1)},
			{Message: "fix(c): after", Date: at(13)},
		},
		Trailer:    "chore: ignored in nested-only output",
		NestedOnly: true,
	}
	got, err := Override(in)
	if err != nil {
		t.Fatal(err)
	}
	if want := nested("feat(a)!: older") + nested("fix(b): newer"); got != want {
		t.Errorf("Override = %q; want %q", got, want)
	}
	in.Commits = in.Commits[2:]
	if got, err := Override(in); err != nil || got != "" {
		t.Errorf("Override with nothing older = %q, %v; want nothing", got, err)
	}
}

// A carrier commit's own nested blocks are dropped; its header is nested.
func TestOverrideStripsNestedBlocks(t *testing.T) {
	carrier := "chore: sync main v0.5.0 into dev\n\n" + nested("fix(a): inner") + nested("feat(b): inner two")
	for _, only := range []bool{false, true} {
		got, err := Override(OverrideInput{
			Cutoff:     at(12),
			Commits:    []OverrideCommit{{Message: carrier, Date: at(1)}},
			NestedOnly: only,
		})
		if err != nil {
			t.Fatal(err)
		}
		want := nested("chore: sync main v0.5.0 into dev")
		if !only {
			want = "BEGIN_COMMIT_OVERRIDE\n" + want + "END_COMMIT_OVERRIDE\n"
		}
		if got != want {
			t.Errorf("nestedOnly=%v: Override =\n%q\nwant\n%q", only, got, want)
		}
	}
}
