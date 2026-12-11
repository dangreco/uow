// SPDX-License-Identifier: GPL-2.0-or-later

package release

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// NightlyTag is the tag of the rolling nightly release.
const NightlyTag = "nightly"

// FeedKeep is how many versions each channel of the feed keeps, newest first.
// An AP rolls back to the exact version it had, so it must outlive newer ones.
const FeedKeep = 5

// Release is one GitHub release. Version is its SemVer without a leading v;
// for the nightly release the caller fills it from the release title
// (0.4.0-beta.2+nightly.202612110300.2a3f422).
type Release struct {
	Tag        string
	Version    string
	Prerelease bool
	Published  time.Time
}

var feedVerRE = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)(-beta(?:\.(\d+))?)?(?:\+([0-9A-Za-z.-]+))?$`)

type feedVer struct {
	core  [3]int
	beta  bool
	betaN int // -1 for a bare "beta"
	meta  string
}

func parseFeedVer(s string) (feedVer, error) {
	m := feedVerRE.FindStringSubmatch(s)
	if m == nil {
		return feedVer{}, fmt.Errorf("version %q is not X.Y.Z[-beta[.N]][+build]", s)
	}
	var v feedVer
	for i := range v.core {
		n, err := strconv.Atoi(m[i+1])
		if err != nil {
			return feedVer{}, fmt.Errorf("version %q: %w", s, err)
		}
		v.core[i] = n
	}
	if m[4] != "" {
		v.beta, v.betaN = true, -1
		if m[5] != "" {
			n, err := strconv.Atoi(m[5])
			if err != nil {
				return feedVer{}, fmt.Errorf("version %q: %w", s, err)
			}
			v.betaN = n
		}
	}
	v.meta = m[6]
	return v, nil
}

// compare orders by SemVer precedence (a release ranks above its betas, a
// higher beta above a lower one). SemVer ignores build metadata; here it
// breaks ties, so a nightly ranks above its base version and below the next
// beta or release. Nightly build metadata starts with a fixed-width UTC
// timestamp, so comparing it as a string orders nightlies by time.
func (a feedVer) compare(b feedVer) int {
	for i := range a.core {
		if c := cmp.Compare(a.core[i], b.core[i]); c != 0 {
			return c
		}
	}
	if a.beta != b.beta {
		if a.beta {
			return -1
		}
		return 1
	}
	if c := cmp.Compare(a.betaN, b.betaN); c != 0 {
		return c
	}
	return cmp.Compare(a.meta, b.meta)
}

// Channels returns, for "stable", "beta" and "nightly", the newest FeedKeep
// releases of the channel, newest first by version. stable holds stable
// releases; beta holds betas and stable releases; nightly holds the nightly
// release, betas and stable releases. Releases whose version does not parse
// are left out and reported in the returned error (the map is still usable).
func Channels(rs []Release) (map[string][]Release, error) {
	type item struct {
		r Release
		v feedVer
	}
	var stable, beta, nightly []item
	var errs []error
	for _, r := range rs {
		v, err := parseFeedVer(r.Version)
		if err != nil {
			errs = append(errs, fmt.Errorf("release %s skipped: %w", r.Tag, err))
			continue
		}
		it := item{r, v}
		switch {
		case r.Tag == NightlyTag:
			nightly = append(nightly, it)
		case r.Prerelease:
			beta = append(beta, it)
		default:
			stable = append(stable, it)
		}
	}
	top := func(parts ...[]item) []Release {
		var all []item
		for _, p := range parts {
			all = append(all, p...)
		}
		slices.SortStableFunc(all, func(a, b item) int { return b.v.compare(a.v) })
		if len(all) > FeedKeep {
			all = all[:FeedKeep]
		}
		out := make([]Release, len(all))
		for i, it := range all {
			out[i] = it.r
		}
		return out
	}
	return map[string][]Release{
		"stable":  top(stable),
		"beta":    top(beta, stable),
		"nightly": top(nightly, beta, stable),
	}, errors.Join(errs...)
}

type ghRelease struct {
	TagName      string    `json:"tagName"`
	Name         string    `json:"name"`
	IsPrerelease bool      `json:"isPrerelease"`
	PublishedAt  time.Time `json:"publishedAt"`
}

// ParseGHList reads the output of
// `gh release list --json tagName,name,isPrerelease,publishedAt`. The version
// of a release is its tag without the leading v; the nightly release's tag
// carries no version, so its title is used.
func ParseGHList(r io.Reader) ([]Release, error) {
	var in []ghRelease
	if err := json.NewDecoder(r).Decode(&in); err != nil {
		return nil, fmt.Errorf("release list: %w", err)
	}
	out := make([]Release, len(in))
	for i, g := range in {
		v := strings.TrimPrefix(g.TagName, "v")
		if g.TagName == NightlyTag {
			v = g.Name
		}
		out[i] = Release{Tag: g.TagName, Version: v, Prerelease: g.IsPrerelease, Published: g.PublishedAt}
	}
	return out, nil
}

// FeedPlan lists "channel tag" for every release each channel keeps, channels
// in the order stable, beta, nightly.
func FeedPlan(rs []Release) ([]string, error) {
	ch, err := Channels(rs)
	var lines []string
	for _, name := range []string{"stable", "beta", "nightly"} {
		for _, r := range ch[name] {
			lines = append(lines, name+" "+r.Tag)
		}
	}
	return lines, err
}
