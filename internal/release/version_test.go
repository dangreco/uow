// SPDX-License-Identifier: GPL-2.0-or-later

package release

import (
	"testing"
	"time"
)

func TestAPK(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"0.4.0", "0.4.0-r1"},
		{"0.4.0-beta.2", "0.4.0_beta2-r1"},
		{"0.4.0-beta", "0.4.0_beta-r1"},
	} {
		got, err := APK(c.in)
		if err != nil || got != c.want {
			t.Errorf("APK(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
	for _, in := range []string{"v0.4.0", "0.4.0-rc.1", "0.4", "", "0.4.0-beta.", "0.4.0+x"} {
		if got, err := APK(in); err == nil {
			t.Errorf("APK(%q) = %q; want error", in, got)
		}
	}
}

func TestNightly(t *testing.T) {
	tm := time.Date(2026, 12, 11, 3, 0, 0, 0, time.UTC)
	for _, c := range []struct{ base, semver, apk string }{
		{"0.6.0-beta.2", "0.6.0-beta.2+nightly.202612110300.2a3f422", "0.6.0_beta2_p202612110300-r1"},
		{"0.5.0", "0.5.0+nightly.202612110300.2a3f422", "0.5.0_p202612110300-r1"},
		{"0.6.0-beta", "0.6.0-beta+nightly.202612110300.2a3f422", "0.6.0_beta0_p202612110300-r1"},
	} {
		semver, apk, err := Nightly(c.base, tm, "2a3f422d42")
		if err != nil || semver != c.semver || apk != c.apk {
			t.Errorf("Nightly(%q) = %q, %q, %v; want %q, %q", c.base, semver, apk, err, c.semver, c.apk)
		}
	}
}

func TestNightlyUTC(t *testing.T) {
	tm := time.Date(2026, 12, 10, 22, 0, 0, 0, time.FixedZone("x", -5*3600))
	semver, _, err := Nightly("0.5.0", tm, "2a3f422d42")
	if err != nil || semver != "0.5.0+nightly.202612110300.2a3f422" {
		t.Errorf("Nightly with non-UTC time = %q, %v", semver, err)
	}
}

func TestNightlyErrors(t *testing.T) {
	tm := time.Date(2026, 12, 11, 3, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		base, sha string
		t         time.Time
	}{
		{"v0.5.0", "2a3f422", tm},
		{"0.5", "2a3f422", tm},
		{"0.5.0", "2a3f4", tm},
		{"0.5.0", "2a3f422", time.Time{}},
	} {
		if s, a, err := Nightly(c.base, c.t, c.sha); err == nil {
			t.Errorf("Nightly(%q, %v, %q) = %q, %q; want error", c.base, c.t, c.sha, s, a)
		}
	}
}
