// SPDX-License-Identifier: GPL-2.0-or-later

package persona

import (
	"cmp"
	"slices"
	"strings"

	"github.com/dangreco/uow/internal/domain/radio"
)

// Catalog is a set of personas. It is immutable.
type Catalog struct {
	byCode map[string]Persona // by upper-case code
	all    []Persona          // sorted by code
}

func newCatalog(byCode map[string]Persona) Catalog {
	all := make([]Persona, 0, len(byCode))
	for _, p := range byCode {
		all = append(all, p)
	}
	slices.SortFunc(all, func(a, b Persona) int { return cmp.Compare(a.Code, b.Code) })
	return Catalog{byCode: byCode, all: all}
}

// Lookup finds a persona by code, in any case.
func (c Catalog) Lookup(code string) (Persona, bool) {
	p, ok := c.byCode[strings.ToUpper(code)]
	return p, ok
}

// All lists the personas, sorted by code. The personas share their slices
// and maps with the catalogue; do not modify them.
func (c Catalog) All() []Persona { return slices.Clone(c.all) }

// AP describes an OpenWrt AP for Suggest.
type AP struct {
	Bands []radio.Band
	NSS   int // most spatial streams of any radio
	Gen   int // best Wi-Fi generation (4 n, 5 ac, 6 ax, 7 be)
}

// Suggest ranks the catalogue for ap: same bands first, then the same Wi-Fi
// generation, then the same stream count. Personas of unknown generation are
// left out.
func (c Catalog) Suggest(ap AP) []Persona {
	want := slices.Sorted(slices.Values(ap.Bands))
	type scored struct {
		p Persona
		s int
	}
	ss := make([]scored, 0, len(c.all))
	for _, p := range c.all {
		if p.Gen == 0 {
			continue
		}
		bands := make([]radio.Band, len(p.Radios))
		nss := 0
		for i, r := range p.Radios {
			bands[i] = r.Band
			nss = max(nss, r.NSS)
		}
		slices.Sort(bands)
		s := -10*abs(p.Gen-ap.Gen) - 3*abs(nss-ap.NSS)
		if slices.Equal(bands, want) {
			s += 100
		}
		if p.Caps.MeasuredOn == p.Code {
			s++ // fully measured capability words
		}
		ss = append(ss, scored{p, s})
	}
	// c.all is sorted by code, so a stable sort breaks ties by code.
	slices.SortStableFunc(ss, func(a, b scored) int { return cmp.Compare(b.s, a.s) })
	out := make([]Persona, len(ss))
	for i, x := range ss {
		out[i] = x.p
	}
	return out
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
