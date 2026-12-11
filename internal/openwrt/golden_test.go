// SPDX-License-Identifier: GPL-2.0-or-later

package openwrt

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dangreco/uow/internal/golden"
	"github.com/dangreco/uow/internal/persona"
	"github.com/dangreco/uow/internal/translate"
)

func goldenClock() time.Time { return time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC) }

func goldenAPs() []string { return []string{"onhub", "u6plus"} }

// mediatekCfg rewrites a Qualcomm-named controller config into the names the
// controller uses for a MediaTek model: radios wifi0 -> ra0, wifi1 -> rai0;
// VAPs wifi0apN -> raN, wifi1apN -> raiN (see persona.RadioNames).
func mediatekCfg(qualcomm string) string {
	vapRe := regexp.MustCompile(`\bwifi([01])ap(\d+)\b`)
	radioRe := regexp.MustCompile(`\bwifi([01])\b`)
	pre := map[string]string{"0": "ra", "1": "rai"}
	s := vapRe.ReplaceAllStringFunc(qualcomm, func(m string) string {
		g := vapRe.FindStringSubmatch(m)
		return pre[g[1]] + g[2]
	})
	return radioRe.ReplaceAllStringFunc(s, func(m string) string {
		return pre[m[len(m)-1:]] + "0"
	})
}

func TestMediatekCfg(t *testing.T) {
	in := "radio.1.phyname=wifi0\nradio.2.phyname=wifi1\nwireless.1.devname=wifi0ap0\nwireless.2.devname=wifi1ap12\nwireless.2.parent=wifi1\n"
	want := "radio.1.phyname=ra0\nradio.2.phyname=rai0\nwireless.1.devname=ra0\nwireless.2.devname=rai12\nwireless.2.parent=rai0\n"
	if got := mediatekCfg(in); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// goldenPersona is a built-in persona with the radio caps cmd/uow builds from
// its profile.
type goldenPersona struct {
	persona.Persona
	caps map[string]RadioCaps
}

func newPersona(t *testing.T, code string) goldenPersona {
	t.Helper()
	catalog, _, err := persona.LoadCatalog(persona.Builtin, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	m, ok := catalog.Lookup(code)
	if !ok {
		t.Fatalf("persona %s not in the catalogue", code)
	}
	// as cmd/uow/main.go builds radioCaps from the profile
	caps := map[string]RadioCaps{}
	for b, r := range m.Profile().Radios {
		caps[b] = RadioCaps{IEEEModes: r.IEEEModes, RadioCaps: r.RadioCaps, RadioCaps2: r.RadioCaps2, HasDFS: r.HasDFS, HasFCCDFS: r.HasFCCDFS}
	}
	return goldenPersona{m, caps}
}

func (p goldenPersona) cfg(qualcomm string) string {
	switch p.Naming.(type) {
	case persona.MediaTekNaming:
		return mediatekCfg(qualcomm)
	case persona.QualcommNaming:
	}
	return qualcomm
}

func goldenSnapshot(t *testing.T, ap string) *Snapshot {
	t.Helper()
	b, err := os.ReadFile("testdata/" + ap + "-collect.txt")
	if err != nil {
		t.Fatal(err)
	}
	s, err := Parse(b, goldenClock())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func readTestdata(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestGoldenParse(t *testing.T) {
	for _, ap := range goldenAPs() {
		s := goldenSnapshot(t, ap)
		golden.Assert(t, "parse-"+ap, golden.JSON(t, s))
	}
}

func TestGoldenPlan(t *testing.T) {
	cfgs, err := filepath.Glob("testdata/cfg/*.cfg")
	if err != nil || len(cfgs) == 0 {
		t.Fatalf("no cfg fixtures: %v", err)
	}
	for _, ap := range goldenAPs() {
		uci := readTestdata(t, ap+"-uci.txt")
		for _, code := range []string{"U7PG2", "UAL6"} {
			p := newPersona(t, code)
			s := goldenSnapshot(t, ap)
			f := translate.Features{APAddr: "192.0.2.10", K: true, V: true, R: true, FTRelay: true,
				Phys: s.RadioNames(p.Naming), Sections: s.RadioSections(p.Naming), TxPower: s.RadioTxPower(p.Naming)}
			for _, path := range cfgs {
				name := strings.TrimSuffix(filepath.Base(path), ".cfg")
				cfg := p.cfg(readTestdata(t, "cfg/"+name+".cfg"))
				c := translate.ParseCfg(cfg)
				r := translate.Plan(c, translate.ParseUCI(uci), f)
				batch, err := UCIBatch(r.Ops)
				if err != nil {
					t.Fatalf("%s %s %s: %v", ap, code, name, err)
				}
				var b strings.Builder
				b.WriteString(batch)
				b.WriteString("\n# notes\n")
				// Notes come out in map order for some inputs; sort so the
				// golden is stable (production order is not pinned here).
				for _, n := range slices.Sorted(slices.Values(r.Notes)) {
					fmt.Fprintf(&b, "%v\n", n)
				}
				b.WriteString("# skipped\n")
				for _, n := range slices.Sorted(slices.Values(r.Skipped)) {
					fmt.Fprintf(&b, "%v\n", n)
				}
				b.WriteString("# schedules\n")
				for _, x := range r.Schedules {
					b.Write(golden.JSON(t, x))
				}
				b.WriteString("# acls\n")
				for _, x := range r.ACLs {
					b.Write(golden.JSON(t, x))
				}
				b.WriteString("# steering\n")
				b.Write(golden.JSON(t, translate.BandSteering(c)))
				b.WriteString("# roam\n")
				b.Write(golden.JSON(t, translate.RoamAssist(c)))
				b.WriteString("# qos\n")
				b.Write(golden.JSON(t, translate.QoSLimits(c)))
				golden.Assert(t, fmt.Sprintf("plan-%s-%s-%s", ap, code, name), []byte(b.String()))
			}
		}
	}
}

func TestGoldenFields(t *testing.T) {
	for _, ap := range goldenAPs() {
		for _, code := range []string{"U7PG2", "UAL6", "U6IW", "U6ENT"} {
			p := newPersona(t, code)
			s := goldenSnapshot(t, ap)
			info := InfoFromCfg(p.cfg(readTestdata(t, "cfg/two-ssids.cfg")))
			golden.Assert(t, fmt.Sprintf("fields-%s-%s", ap, code), golden.JSON(t, s.Fields(nil, info, p.caps, p.Persona)))
		}
	}
}

func TestGoldenSuggest(t *testing.T) {
	catalog, _, err := persona.LoadCatalog(persona.Builtin, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, ap := range goldenAPs() {
		s := goldenSnapshot(t, ap)
		var b strings.Builder
		for _, m := range catalog.Suggest(s.Describe()) {
			b.WriteString(m.Code + "\n")
		}
		golden.Assert(t, "suggest-"+ap, []byte(b.String()))
	}
}

// TestGoldenFields6G adds a 6 GHz radio to the U6+ snapshot (no fixture has
// one) so the U6ENT persona differs from the dual-band U7PG2 in the fields.
func TestGoldenFields6G(t *testing.T) {
	got := map[string][]byte{}
	for _, code := range []string{"U7PG2", "U6ENT"} {
		p := newPersona(t, code)
		s := goldenSnapshot(t, "u6plus")
		var five Radio
		for _, r := range s.Radios {
			if r.Band == "na" {
				five = r
				break
			}
		}
		if five.Iface == "" {
			t.Fatal("no 5 GHz radio in the u6plus fixture")
		}
		six := five
		six.Band, six.Channel, six.Width = "6e", 37, 80
		six.Iface, six.Phy, six.Section = "phy2-ap0", "phy2", "radio2"
		six.SSID, six.BSSID = "ssid-6g", "02:00:00:00:00:66"
		s.Radios = append(s.Radios, six)
		info := InfoFromCfg(p.cfg(readTestdata(t, "cfg/two-ssids.cfg")))
		got[code] = golden.JSON(t, s.Fields(nil, info, p.caps, p.Persona))
		golden.Assert(t, "fields-u6plus6g-"+code, got[code])
	}
	if string(got["U7PG2"]) == string(got["U6ENT"]) {
		t.Error("U6ENT and U7PG2 fields are identical with a 6 GHz radio")
	}
}
