// SPDX-License-Identifier: GPL-2.0-or-later

package radio

import "testing"

func TestParseBand(t *testing.T) {
	tests := []struct {
		in      string
		want    Band
		wantErr bool
	}{
		{"2g", Band2G, false},
		{"5g", Band5G, false},
		{"6g", Band6G, false},
		{"ng", Band2G, false},
		{"na", Band5G, false},
		{"6e", Band6G, false},
		{"NG", Band2G, false},
		{"", BandUnknown, true},
		{"11a", BandUnknown, true},
	}
	for _, tt := range tests {
		got, err := ParseBand(tt.in)
		if got != tt.want || (err != nil) != tt.wantErr {
			t.Errorf("ParseBand(%q) = %v, %v; want %v, err=%v", tt.in, got, err, tt.want, tt.wantErr)
		}
	}
}

func TestBandRoundTrip(t *testing.T) {
	for _, b := range []Band{Band2G, Band5G, Band6G} {
		if got, err := ParseBand(b.UniFi()); err != nil || got != b {
			t.Errorf("ParseBand(%q) = %v, %v; want %v", b.UniFi(), got, err, b)
		}
		if got, err := ParseBand(b.UCI()); err != nil || got != b {
			t.Errorf("ParseBand(%q) = %v, %v; want %v", b.UCI(), got, err, b)
		}
		if b.String() != b.UCI() {
			t.Errorf("String() = %q, want %q", b.String(), b.UCI())
		}
	}
	if BandUnknown.UCI() != "" || BandUnknown.UniFi() != "" || BandUnknown.String() != "unknown" {
		t.Errorf("BandUnknown = %q, %q, %q", BandUnknown.UCI(), BandUnknown.UniFi(), BandUnknown)
	}
}
