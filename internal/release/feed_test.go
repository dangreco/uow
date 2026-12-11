// SPDX-License-Identifier: GPL-2.0-or-later

package release

import (
	"slices"
	"strings"
	"testing"
)

func rel(tag string) Release {
	r := Release{Tag: tag, Version: strings.TrimPrefix(tag, "v")}
	r.Prerelease = strings.Contains(tag, "-beta")
	return r
}

func nightlyRel(version string) Release {
	return Release{Tag: NightlyTag, Version: version, Prerelease: true}
}

func tags(rs []Release) []string {
	out := []string{}
	for _, r := range rs {
		out = append(out, r.Tag)
	}
	return out
}

func checkChannels(t *testing.T, rs []Release, stable, beta, nightly []string) {
	t.Helper()
	got, err := Channels(rs)
	if err != nil {
		t.Fatalf("Channels: %v", err)
	}
	for ch, want := range map[string][]string{"stable": stable, "beta": beta, "nightly": nightly} {
		if g := tags(got[ch]); !slices.Equal(g, want) {
			t.Errorf("%s = %v; want %v", ch, g, want)
		}
	}
}

const nightlyV = "0.4.0-beta.2+nightly.202612110300.2a3f422"

func TestChannels(t *testing.T) {
	rs := []Release{rel("v0.3.1"), rel("v0.4.0-beta.1"), rel("v0.4.0-beta.2"), nightlyRel(nightlyV)}
	checkChannels(t, rs,
		[]string{"v0.3.1"},
		[]string{"v0.4.0-beta.2", "v0.4.0-beta.1", "v0.3.1"},
		[]string{"nightly", "v0.4.0-beta.2", "v0.4.0-beta.1", "v0.3.1"})

	rs = append(rs, rel("v0.4.0"))
	checkChannels(t, rs,
		[]string{"v0.4.0", "v0.3.1"},
		[]string{"v0.4.0", "v0.4.0-beta.2", "v0.4.0-beta.1", "v0.3.1"},
		[]string{"v0.4.0", "nightly", "v0.4.0-beta.2", "v0.4.0-beta.1", "v0.3.1"})
}

func TestChannelsKeepFive(t *testing.T) {
	var rs []Release
	for _, tag := range []string{"v0.1.0", "v0.2.0", "v0.3.0", "v0.4.0", "v0.5.0", "v0.6.0", "v0.7.0"} {
		rs = append(rs, rel(tag))
	}
	rs = append(rs, rel("v0.8.0-beta.1"), rel("v0.8.0-beta.2"), nightlyRel("0.8.0-beta.2+nightly.202612110300.2a3f422"))
	checkChannels(t, rs,
		[]string{"v0.7.0", "v0.6.0", "v0.5.0", "v0.4.0", "v0.3.0"},
		[]string{"v0.8.0-beta.2", "v0.8.0-beta.1", "v0.7.0", "v0.6.0", "v0.5.0"},
		[]string{"nightly", "v0.8.0-beta.2", "v0.8.0-beta.1", "v0.7.0", "v0.6.0"})
}

func TestChannelsNightlyRank(t *testing.T) {
	// A nightly ranks above its base beta, below the next beta and release.
	for _, c := range []struct {
		other   string
		stable  []string
		nightly []string
	}{
		{"v0.4.0-beta.2", nil, []string{"nightly", "v0.4.0-beta.2"}},
		{"v0.4.0-beta.3", nil, []string{"v0.4.0-beta.3", "nightly"}},
		{"v0.4.0", []string{"v0.4.0"}, []string{"v0.4.0", "nightly"}},
		{"v0.10.0-beta.1", nil, []string{"v0.10.0-beta.1", "nightly"}},
	} {
		checkChannels(t, []Release{rel(c.other), nightlyRel(nightlyV)},
			c.stable, []string{c.other}, c.nightly)
	}
}

func TestChannelsNumericOrder(t *testing.T) {
	rs := []Release{rel("v0.9.0"), rel("v0.10.0"), rel("v0.4.0-beta.10"), rel("v0.4.0-beta.9")}
	got, err := Channels(rs)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"v0.10.0", "v0.9.0", "v0.4.0-beta.10", "v0.4.0-beta.9"}
	if g := tags(got["beta"]); !slices.Equal(g, want) {
		t.Errorf("beta = %v; want %v", g, want)
	}
}

func TestChannelsNewerNightly(t *testing.T) {
	// Of the same base, only the single nightly release exists; its build
	// metadata orders two nightly-versioned items by time.
	a, b := parseFeedVerMust(t, "0.4.0-beta.2+nightly.202612110300.aaaaaaa"), parseFeedVerMust(t, "0.4.0-beta.2+nightly.202612120300.bbbbbbb")
	if a.compare(b) >= 0 {
		t.Error("an older nightly ranks above a newer one")
	}
}

func parseFeedVerMust(t *testing.T, s string) feedVer {
	t.Helper()
	v, err := parseFeedVer(s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestChannelsSkipsBadVersions(t *testing.T) {
	rs := []Release{rel("v0.3.1"), {Tag: "v1.0.0-rc.1", Version: "1.0.0-rc.1", Prerelease: true}, {Tag: "junk", Version: ""}}
	got, err := Channels(rs)
	if err == nil || !strings.Contains(err.Error(), "v1.0.0-rc.1") || !strings.Contains(err.Error(), "junk") {
		t.Errorf("err = %v; want both bad releases named", err)
	}
	for ch, g := range got {
		if !slices.Equal(tags(g), []string{"v0.3.1"}) {
			t.Errorf("%s = %v; want [v0.3.1]", ch, tags(g))
		}
	}
}

func TestFeedPlanFromGHList(t *testing.T) {
	in := `[
	 {"tagName":"nightly","name":"0.4.0-beta.2+nightly.202612110300.2a3f422","isPrerelease":true,"publishedAt":"2026-12-11T03:00:00Z"},
	 {"tagName":"v0.4.0-beta.2","name":"v0.4.0-beta.2","isPrerelease":true,"publishedAt":"2026-12-10T03:00:00Z"},
	 {"tagName":"v0.3.1","name":"v0.3.1","isPrerelease":false,"publishedAt":"2026-12-01T03:00:00Z"}]`
	rs, err := ParseGHList(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	lines, err := FeedPlan(rs)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"stable v0.3.1",
		"beta v0.4.0-beta.2", "beta v0.3.1",
		"nightly nightly", "nightly v0.4.0-beta.2", "nightly v0.3.1",
	}
	if !slices.Equal(lines, want) {
		t.Errorf("plan = %v; want %v", lines, want)
	}
}
