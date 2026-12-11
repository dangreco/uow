// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dangreco/uow/internal/openwrt"
	"github.com/dangreco/uow/internal/platform"
)

func TestPlatformReportU6Plus(t *testing.T) {
	raw, err := os.ReadFile("../../internal/openwrt/testdata/u6plus-collect.txt")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := openwrt.Parse(raw, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	qs, err := loadQuirks(filepath.Join(t.TempDir(), "absent"))
	if err != nil {
		t.Fatal(err)
	}
	want := `board:   ubnt,unifi-6-plus (Ubiquiti UniFi 6 Plus)
release: OpenWrt 25.12.6 r33311-981c978eff
phy:     phy0 mt798x-wmac
phy:     phy1 mt798x-wmac
quirks:  none applied
led_idle_default: unset
`
	if got := platformReport(platform.Resolve(snap.Facts(), qs)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestPlatformReportShowsAppliedAndOverridden(t *testing.T) {
	m := platform.Match{BoardName: "x"}
	p := platform.Resolve(platform.Facts{BoardName: "x"}, []platform.Quirk{
		{File: "a.yaml", Line: 1, Match: m, Why: "one", Behaviour: platform.Behaviour{LEDIdleDefault: platform.LEDIdleOff}},
		{File: "b.yaml", Line: 4, Match: m, Why: "two", Behaviour: platform.Behaviour{LEDIdleDefault: platform.LEDIdleRainbow}},
	})
	got := platformReport(p)
	for _, want := range []string{"quirk:   a.yaml:1 one\n", "quirk:   b.yaml:4 two (overrides led_idle_default)\n", "led_idle_default: rainbow\n", "phys:    none\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("report lacks %q:\n%s", want, got)
		}
	}
}

func TestQuirksLine(t *testing.T) {
	builtin := platform.Quirk{File: "data/quirks/onhub.yaml"}
	if got, want := quirksLine([]platform.Quirk{builtin}), "quirks: 1; no overrides"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	got := quirksLine([]platform.Quirk{builtin, {File: "/q/a.yaml", Override: true}, {File: "/q/a.yaml", Override: true}, {File: "/q/b.yaml", Override: true}})
	if want := "quirks: 4; overrides: /q/a.yaml, /q/b.yaml"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLoadQuirksErrorNamesTheDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x.yaml"), []byte("match: {}\nwhy: x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := loadQuirks(dir)
	if err == nil || !strings.HasPrefix(err.Error(), filepath.Join(dir, "x.yaml")+":1:") {
		t.Fatalf("err = %v", err)
	}
}
