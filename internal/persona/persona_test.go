// SPDX-License-Identifier: GPL-2.0-or-later

package persona

import (
	"fmt"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/dangreco/uow/internal/domain/radio"
	"github.com/dangreco/uow/internal/golden"
	"github.com/dangreco/uow/internal/models"
)

const baseCaps = `measured_on: BASE
fw_caps: 1
fw2_caps: 2
wifi_caps: 3
wifi_caps2: 4
radios:
  2g: {ieee_modes: 10, radio_caps: 11, radio_caps2: 12, min_tx: 6, max_tx: 22, nss: 3}
  5g: {ieee_modes: 21, radio_caps: 22, radio_caps2: 23, is_11ac: true, has_dfs: true, has_fcc_dfs: true, min_tx: 6, max_tx: 22, nss: 3}
`

// personaYAML is a complete persona file; line numbers in the load-error
// tests count on this layout (code on line 1, radios on line 6, the radio
// on line 7).
func personaYAML(code, display string) string {
	return "code: " + code + "\ndisplay: " + display + "\nfirmware: 1.0\nnaming: qualcomm\ncaps: base\nradios:\n  - {band: 2g, nss: 2, min_tx: 1, max_tx: 2}\n"
}

func mapFS(files map[string]string) fstest.MapFS {
	m := fstest.MapFS{"data/caps/base.yaml": {Data: []byte(baseCaps)}}
	for name, data := range files {
		m["data/personas/"+name] = &fstest.MapFile{Data: []byte(data)}
	}
	return m
}

func overrideFS(files map[string]string) fstest.MapFS {
	m := fstest.MapFS{}
	for name, data := range files {
		m[name] = &fstest.MapFile{Data: []byte(data)}
	}
	return m
}

func TestParseNaming(t *testing.T) {
	for in, want := range map[string]string{"qualcomm": "qualcomm", "mediatek": "mediatek", "MediaTek": "mediatek"} {
		n, err := ParseNaming(in)
		if err != nil || NamingName(n) != want {
			t.Errorf("ParseNaming(%q) = %v, %v; want %s", in, n, err, want)
		}
	}
	if _, err := ParseNaming("broadcom"); err == nil {
		t.Error("ParseNaming(broadcom) succeeded")
	}
}

func builtinCatalog(t *testing.T) Catalog {
	t.Helper()
	c, applied, err := LoadCatalog(Builtin, nil)
	if err != nil || len(applied) != 0 {
		t.Fatalf("LoadCatalog(Builtin, nil): applied %v, err %v", applied, err)
	}
	return c
}

func TestBuiltinMatchesModels(t *testing.T) {
	c := builtinCatalog(t)
	if n := len(c.All()); n != 68 {
		t.Fatalf("%d personas, want 68", n)
	}
	for _, m := range models.All() {
		p, ok := c.Lookup(m.Code)
		if !ok {
			t.Errorf("%s: missing", m.Code)
			continue
		}
		if got, want := p.Profile(), models.Profile(m); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: profile\n got %+v\nwant %+v", m.Code, got, want)
		}
		if got := NamingName(p.Naming) == "mediatek"; got != m.MediaTek() {
			t.Errorf("%s: mediatek = %v, want %v", m.Code, got, m.MediaTek())
		}
		if p.RearUplinkPort != m.RearUplinkPort() {
			t.Errorf("%s: rear uplink %d, want %d", m.Code, p.RearUplinkPort, m.RearUplinkPort())
		}
	}
}

func suggestAPs() []AP {
	return []AP{
		{Bands: []radio.Band{radio.Band2G, radio.Band5G}, NSS: 2, Gen: 5},
		{Bands: []radio.Band{radio.Band2G, radio.Band5G}, NSS: 4, Gen: 6},
		{Bands: []radio.Band{radio.Band2G, radio.Band5G, radio.Band6G}, NSS: 2, Gen: 6},
		{Bands: []radio.Band{radio.Band2G}, NSS: 1, Gen: 4},
	}
}

func apLabel(ap AP) string {
	var b []string
	for _, x := range ap.Bands {
		b = append(b, x.String())
	}
	return fmt.Sprintf("%s nss=%d gen=%d", strings.Join(b, "+"), ap.NSS, ap.Gen)
}

func TestSuggestMatchesModels(t *testing.T) {
	c := builtinCatalog(t)
	for _, ap := range suggestAPs() {
		var old []string
		for _, b := range ap.Bands {
			old = append(old, b.UniFi())
		}
		var want, got []string
		for _, m := range models.Suggest(models.AP{Bands: old, NSS: ap.NSS, Gen: ap.Gen}) {
			want = append(want, m.Code)
		}
		for _, p := range c.Suggest(ap) {
			got = append(got, p.Code)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s:\n got %v\nwant %v", apLabel(ap), got, want)
		}
	}
}

// Pins today's ranking once the models package is gone.
func TestGoldenSuggest(t *testing.T) {
	c := builtinCatalog(t)
	var b strings.Builder
	for _, ap := range suggestAPs() {
		b.WriteString("# " + apLabel(ap) + "\n")
		for _, p := range c.Suggest(ap) {
			b.WriteString(p.Code + "\n")
		}
	}
	golden.Assert(t, "suggest", []byte(b.String()))
}

func TestOverrideReplaces(t *testing.T) {
	c, applied, err := LoadCatalog(Builtin, overrideFS(map[string]string{
		"x.yaml": "code: ual6\ndisplay: Mine\nfirmware: 9.9\nnaming: qualcomm\ncaps: base-ac-pro\nradios:\n  - {band: 2g, nss: 1, min_tx: 1, max_tx: 2}\n",
	}))
	if err != nil {
		t.Fatal(err)
	}
	p, ok := c.Lookup("UAL6")
	if !ok || p.Display != "Mine" || len(p.Radios) != 1 || NamingName(p.Naming) != "qualcomm" {
		t.Fatalf("UAL6 = %+v, %v", p, ok)
	}
	if !slices.Equal(applied, []string{"x.yaml"}) {
		t.Errorf("applied %v", applied)
	}
	if n := len(c.All()); n != 68 {
		t.Errorf("%d personas after a replacement, want 68", n)
	}
}

func TestOverrideSameCodeLaterWins(t *testing.T) {
	c, applied, err := LoadCatalog(Builtin, overrideFS(map[string]string{
		"a.yaml": strings.Replace(personaYAML("UAL6", "A"), "caps: base", "caps: base-ac-pro", 1),
		"b.yaml": strings.Replace(personaYAML("UAL6", "B"), "caps: base", "caps: base-ac-pro", 1),
	}))
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := c.Lookup("UAL6"); p.Display != "B" {
		t.Errorf("display %q, want B", p.Display)
	}
	if !slices.Equal(applied, []string{"a.yaml", "b.yaml"}) {
		t.Errorf("applied %v", applied)
	}
}

func TestBuiltinDuplicateIsError(t *testing.T) {
	_, _, err := LoadCatalog(mapFS(map[string]string{"a.yaml": personaYAML("X1", "A"), "b.yaml": personaYAML("x1", "B")}), nil)
	if err == nil || !strings.Contains(err.Error(), "a.yaml") || !strings.Contains(err.Error(), "b.yaml") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadErrors(t *testing.T) {
	const head = "code: X1\ndisplay: X\nfirmware: 1.0\n"
	for name, tc := range map[string]struct{ yaml, want string }{
		"unknown key":    {"code: X1\ndisplay: X\ncolour: red\nfirmware: 1.0\nnaming: qualcomm\ncaps: base\nradios:\n  - {band: 2g}\n", "x.yaml:3"},
		"unknown naming": {head + "naming: foo\ncaps: base\nradios:\n  - {band: 2g}\n", `x.yaml:4: unknown naming "foo"`},
		"unknown caps":   {head + "naming: qualcomm\ncaps: nope\nradios:\n  - {band: 2g}\n", `x.yaml:5: unknown caps set "nope"`},
		"missing code":   {"display: X\nfirmware: 1.0\nnaming: qualcomm\ncaps: base\nradios:\n  - {band: 2g}\n", "x.yaml:1: missing code"},
		"empty radios":   {head + "naming: qualcomm\ncaps: base\nradios: []\n", "x.yaml:6"},
		"bad band":       {head + "naming: qualcomm\ncaps: base\nradios:\n  - {band: 11a}\n", `x.yaml:7`},
		"invalid yaml":   {head + "naming: [qualcomm\n", "x.yaml:3:"},
		"inline caps":    {head + "naming: qualcomm\ncaps:\n  fw_caps: 1\n  colour: red\nradios:\n  - {band: 2g}\n", "x.yaml:7"},
		"radio key":      {head + "naming: qualcomm\ncaps: base\nradios:\n  - {band: 2g, colour: 1}\n", "x.yaml:7"},
	} {
		t.Run(name, func(t *testing.T) {
			_, _, err := LoadCatalog(mapFS(map[string]string{"x.yaml": tc.yaml}), nil)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestBadCapsFile(t *testing.T) {
	fsys := mapFS(nil)
	fsys["data/caps/bad.yaml"] = &fstest.MapFile{Data: []byte("fw_caps: 1\nradios:\n  7g: {nss: 1}\n")}
	_, _, err := LoadCatalog(fsys, nil)
	if err == nil || !strings.Contains(err.Error(), "bad.yaml:3") {
		t.Fatalf("err = %v", err)
	}
}

func TestInlineCaps(t *testing.T) {
	c, _, err := LoadCatalog(mapFS(map[string]string{"x.yaml": "code: X1\ndisplay: X\nfirmware: 1.0\ngen: 6\nnaming: mediatek\n" +
		"caps:\n  fw_caps: 7\n  radios:\n    5g: {ieee_modes: 21, nss: 2}\nradios:\n  - {band: 6g, nss: 2, min_tx: 1, max_tx: 9}\n"}), nil)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := c.Lookup("x1")
	prof := p.Profile()
	// 6 GHz borrows the 5 GHz words; the persona radio's own numbers apply.
	if r := prof.Radios["6e"]; p.Caps.Name != "" || prof.FWCaps != 7 || r.IEEEModes != 21 || r.NSS != 2 || r.MaxTx != 9 || !r.Is11ac {
		t.Errorf("caps %+v profile %+v", p.Caps, prof)
	}
}

func TestOverridesIgnoreOtherFiles(t *testing.T) {
	want := builtinCatalog(t).All()
	for name, overrides := range map[string]fstest.MapFS{
		"other files": overrideFS(map[string]string{"README": "x", "ual6.yaml.apk-new": "junk: [", ".#ual6.yaml": "junk: [", "sub/x.yaml": "junk: ["}),
		"empty":       {},
	} {
		c, applied, err := LoadCatalog(Builtin, overrides)
		if err != nil || len(applied) != 0 || !reflect.DeepEqual(c.All(), want) {
			t.Errorf("%s: applied %v, err %v", name, applied, err)
		}
	}
}

func TestLookupCaseInsensitive(t *testing.T) {
	if p, ok := builtinCatalog(t).Lookup("u7pg2"); !ok || p.Code != "U7PG2" {
		t.Fatalf("Lookup(u7pg2) = %+v, %v", p, ok)
	}
}

func TestMultipleDocuments(t *testing.T) {
	two := personaYAML("X1", "A") + "---\n" + personaYAML("X2", "B")
	_, _, err := LoadCatalog(Builtin, overrideFS(map[string]string{"x.yaml": strings.ReplaceAll(two, "caps: base", "caps: base-ac-pro")}))
	if err == nil || !strings.Contains(err.Error(), "x.yaml:8: one persona per file") {
		t.Fatalf("err = %v", err)
	}
	// a trailing empty document is fine
	if _, _, err := LoadCatalog(mapFS(map[string]string{"x.yaml": personaYAML("X1", "A") + "---\n"}), nil); err != nil {
		t.Fatal(err)
	}
}

func TestBuiltinNeedsData(t *testing.T) {
	noCaps := mapFS(map[string]string{"x.yaml": personaYAML("X1", "A")})
	delete(noCaps, "data/caps/base.yaml")
	for name, fsys := range map[string]fstest.MapFS{"no caps dir": noCaps, "no personas dir": mapFS(nil), "empty": {}} {
		if _, _, err := LoadCatalog(fsys, nil); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
}

func TestMissingOverridesDirIsFine(t *testing.T) {
	if _, applied, err := LoadCatalog(Builtin, missingFS{}); err != nil || len(applied) != 0 {
		t.Fatalf("applied %v, err %v", applied, err)
	}
}

type missingFS struct{}

func (missingFS) Open(string) (fs.File, error) { return nil, fs.ErrNotExist }
