// SPDX-License-Identifier: GPL-2.0-or-later

package platform

import "path"

// Behaviour is what quirks decide. The zero value of a field means no quirk
// said anything.
type Behaviour struct {
	LEDIdleDefault LEDIdle
}

// Match says which platforms a quirk is for. Each field is a path.Match glob
// and an empty one matches anything; at least one is set. Driver matches when
// any phy's driver does.
type Match struct{ Driver, BoardName, BoardModel, Release string }

// Quirk is one rule: on the platforms it matches, Behaviour applies.
type Quirk struct {
	File      string // as shown in messages: "data/quirks/onhub.yaml", "<dir>/mine.yaml"
	Line      int
	Override  bool // from the overrides directory, not built in
	Match     Match
	Why       string
	Behaviour Behaviour
}

// Applied is a quirk that matched, and the behaviour keys it overrode from
// an earlier quirk.
type Applied struct {
	Quirk    Quirk
	Overrode []string
}

// Platform is Facts with the quirks that apply to them.
type Platform struct {
	Facts     Facts
	Behaviour Behaviour
	Applied   []Applied
}

// matches reports whether the quirk is for f. The patterns were checked at
// load, so a malformed one counts as no match.
func (m Match) matches(f Facts) bool {
	glob := func(pattern, s string) bool {
		if pattern == "" {
			return true
		}
		ok, _ := path.Match(pattern, s)
		return ok
	}
	if !glob(m.BoardName, f.BoardName) || !glob(m.BoardModel, f.BoardModel) || !glob(m.Release, f.Release) {
		return false
	}
	if m.Driver == "" {
		return true
	}
	for _, p := range f.Phys {
		if glob(m.Driver, p.Driver) {
			return true
		}
	}
	return false
}

// Resolve applies the quirks that match f, in order; for each behaviour key
// the later quirk wins.
func Resolve(f Facts, qs []Quirk) Platform {
	p := Platform{Facts: f}
	for _, q := range qs {
		if !q.Match.matches(f) {
			continue
		}
		a := Applied{Quirk: q}
		if v := q.Behaviour.LEDIdleDefault; v != LEDIdleUnset {
			if p.Behaviour.LEDIdleDefault != LEDIdleUnset {
				a.Overrode = append(a.Overrode, "led_idle_default")
			}
			p.Behaviour.LEDIdleDefault = v
		}
		p.Applied = append(p.Applied, a)
	}
	return p
}
