// SPDX-License-Identifier: GPL-2.0-or-later

package platform

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func builtinQuirks(t *testing.T) []Quirk {
	t.Helper()
	qs, err := LoadQuirks(Builtin, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	return qs
}

func overrideFS(files map[string]string) fstest.MapFS {
	m := fstest.MapFS{}
	for name, data := range files {
		m[name] = &fstest.MapFile{Data: []byte(data)}
	}
	return m
}

func TestResolveOnHub(t *testing.T) {
	qs := builtinQuirks(t)
	p := Resolve(Facts{BoardName: "tplink,onhub"}, qs)
	if p.Behaviour.LEDIdleDefault != LEDIdleRainbow || len(p.Applied) != 1 {
		t.Fatalf("onhub: %+v", p)
	}
	if q := p.Applied[0].Quirk; q.File != "data/quirks/onhub.yaml" || q.Line != 1 || q.Override {
		t.Errorf("applied quirk %+v", q)
	}
	p = Resolve(Facts{BoardName: "ubnt,unifi-6-plus"}, qs)
	if p.Behaviour.LEDIdleDefault != LEDIdleUnset || len(p.Applied) != 0 {
		t.Fatalf("u6plus: %+v", p)
	}
}

func TestResolveLaterWins(t *testing.T) {
	m := Match{Driver: "ath10k"}
	qs := []Quirk{
		{Match: m, Behaviour: Behaviour{LEDIdleDefault: LEDIdleOff}},
		{Match: m, Behaviour: Behaviour{LEDIdleDefault: LEDIdleSteady}},
	}
	p := Resolve(Facts{Phys: []Phy{{"phy0", "ath10k"}}}, qs)
	if p.Behaviour.LEDIdleDefault != LEDIdleSteady || len(p.Applied) != 2 {
		t.Fatalf("%+v", p)
	}
	if p.Applied[0].Overrode != nil || !slices.Equal(p.Applied[1].Overrode, []string{"led_idle_default"}) {
		t.Errorf("Overrode: %v, %v", p.Applied[0].Overrode, p.Applied[1].Overrode)
	}
}

func TestMatchDriverAnyPhy(t *testing.T) {
	f := Facts{Phys: []Phy{{"phy0", "ath9k"}, {"phy1", "ath10k_pci"}}}
	if p := Resolve(f, []Quirk{{Match: Match{Driver: "ath10k*"}}}); len(p.Applied) != 1 {
		t.Errorf("driver glob did not match the second phy: %+v", p)
	}
	if p := Resolve(f, []Quirk{{Match: Match{Driver: "ath10k*", BoardName: "x"}}}); len(p.Applied) != 0 {
		t.Errorf("all fields must match: %+v", p)
	}
}

func TestLoadQuirkErrors(t *testing.T) {
	for name, tc := range map[string]struct{ yaml, want string }{
		"empty match":       {"match: {}\nwhy: x\n", "x.yaml:1: match needs at least one"},
		"missing why":       {"match: {driver: a}\n", "x.yaml:1: missing why"},
		"missing match":     {"\n\nwhy: x\n", "x.yaml:3: missing match"},
		"bad led":           {"match: {driver: a}\nwhy: x\nled_idle_default: blink\n", `x.yaml:3: unknown led_idle_default "blink"`},
		"unknown key":       {"match: {driver: a}\nwhy: x\ncolour: red\n", "x.yaml:3"},
		"unknown match key": {"match:\n  driver: a\n  chip: b\nwhy: x\n", "x.yaml:3"},
		"bad glob":          {"match:\n  board_name: \"[x\"\nwhy: x\n", `x.yaml:2: board_name: bad pattern "[x"`},
		"invalid yaml":      {"match: [a\n", "x.yaml:"},
		"empty file":        {"", "x.yaml:1: empty file"},
		"second doc":        {"match: {driver: a}\nwhy: x\n---\nmatch: {}\nwhy: y\n", "x.yaml:4"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := LoadQuirks(Builtin, overrideFS(map[string]string{"x.yaml": tc.yaml}), "")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestLoadMultiDocument(t *testing.T) {
	src := "match: {driver: a}\nwhy: first\n---\n\nmatch:\n  release: \"*25*\"\nwhy: second\nled_idle_default: off\n---\n"
	qs, err := LoadQuirks(Builtin, overrideFS(map[string]string{"x.yaml": src}), "/etc/q")
	if err != nil {
		t.Fatal(err)
	}
	qs = qs[len(builtinQuirks(t)):]
	if len(qs) != 2 {
		t.Fatalf("%d override quirks", len(qs))
	}
	if a, b := qs[0], qs[1]; a.Line != 1 || a.Why != "first" || b.Line != 5 || b.Why != "second" ||
		b.Match.Release != "*25*" || b.Behaviour.LEDIdleDefault != LEDIdleOff ||
		a.File != "/etc/q/x.yaml" || !a.Override {
		t.Errorf("quirks %+v", qs)
	}
}

func TestLoadOrder(t *testing.T) {
	qs, err := LoadQuirks(Builtin, overrideFS(map[string]string{
		"b.yaml": "match: {driver: b}\nwhy: b\n", "a.yaml": "match: {driver: a}\nwhy: a\n"}), "")
	if err != nil {
		t.Fatal(err)
	}
	var whys []string
	for _, q := range qs {
		whys = append(whys, q.Why)
	}
	if want := []string{"RGB LED ring under the top cover", "a", "b"}; !slices.Equal(whys, want) {
		t.Errorf("order %v, want %v", whys, want)
	}
}

func TestQuirkOverridesIgnoreOtherFiles(t *testing.T) {
	want := builtinQuirks(t)
	for name, overrides := range map[string]fstest.MapFS{
		"other files": overrideFS(map[string]string{"README": "x", "a.yaml.apk-new": "junk: [", ".#a.yaml": "junk: [", "sub/x.yaml": "junk: ["}),
		"empty":       {},
	} {
		qs, err := LoadQuirks(Builtin, overrides, "")
		if err != nil || !reflect.DeepEqual(qs, want) {
			t.Errorf("%s: err %v, quirks %v", name, err, qs)
		}
	}
}

func TestMissingOverridesDirIsFine(t *testing.T) {
	if _, err := LoadQuirks(Builtin, missingFS{}, ""); err != nil {
		t.Fatal(err)
	}
}

func TestBuiltinNeedsData(t *testing.T) {
	if _, err := LoadQuirks(fstest.MapFS{}, nil, ""); err == nil {
		t.Error("loaded without data/quirks")
	}
}

func TestParseLEDIdle(t *testing.T) {
	for in, want := range map[string]LEDIdle{"off": LEDIdleOff, "Steady": LEDIdleSteady, "RAINBOW": LEDIdleRainbow} {
		if got, err := ParseLEDIdle(in); err != nil || got != want {
			t.Errorf("ParseLEDIdle(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	if _, err := ParseLEDIdle("blink"); err == nil {
		t.Error("ParseLEDIdle(blink) succeeded")
	}
}
