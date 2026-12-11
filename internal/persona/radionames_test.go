// SPDX-License-Identifier: GPL-2.0-or-later

package persona

import (
	"slices"
	"testing"

	"github.com/dangreco/uow/internal/domain/radio"
)

func TestRadioNames(t *testing.T) {
	g2, g5, g6 := radio.Band2G, radio.Band5G, radio.Band6G
	tests := []struct {
		name   string
		naming Naming
		bands  []radio.Band
		want   []string
	}{
		{"qualcomm", QualcommNaming{}, []radio.Band{g2, g5}, []string{"wifi0", "wifi1"}},
		{"mediatek", MediaTekNaming{}, []radio.Band{g2, g5}, []string{"ra0", "rai0"}},
		{"mediatek second 5 GHz", MediaTekNaming{}, []radio.Band{g2, g5, g5}, []string{"ra0", "rai0", "wifi20"}},
		{"mediatek 6 GHz", MediaTekNaming{}, []radio.Band{g2, g5, g6}, []string{"ra0", "rai0", "wifi20"}},
		{"mediatek 5 GHz only", MediaTekNaming{}, []radio.Band{g5}, []string{"rai0"}},
	}
	for _, tt := range tests {
		if got := RadioNames(tt.naming, tt.bands); !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestDefaultBand(t *testing.T) {
	for name, want := range map[string]radio.Band{
		"wifi0": radio.Band2G, "ra0": radio.Band2G, "rai0": radio.Band5G, "wifi1": radio.Band5G,
	} {
		if got := DefaultBand(name); got != want {
			t.Errorf("DefaultBand(%q) = %v, want %v", name, got, want)
		}
	}
}
