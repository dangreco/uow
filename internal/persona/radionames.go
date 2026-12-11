// SPDX-License-Identifier: GPL-2.0-or-later

package persona

import (
	"fmt"

	"github.com/dangreco/uow/internal/domain/radio"
)

// RadioNames are the radio names reported for radios of the given bands, by
// position. The controller names each VAP after its radio. With Qualcomm
// naming radio wifiN gets wifiNap0, wifiNap1, ... With MediaTek naming a VAP
// is the radio name without its last character plus the VAP's index on the
// radio, so wifi0 and wifi1 would both give wifi0, wifi1, ... There the
// radios are ra0 (2.4 GHz) and rai0 (5 GHz), as on a MediaTek UAP, and a
// radio the persona does not have (a second 5 GHz, 6 GHz) is wifiN0, whose
// VAPs wifiN0, wifiN1, ... no other radio's VAP can be.
func RadioNames(n Naming, bands []radio.Band) []string {
	names := make([]string, len(bands))
	for i := range bands {
		names[i] = fmt.Sprintf("wifi%d", i)
	}
	switch n.(type) {
	case QualcommNaming:
	case MediaTekNaming:
		taken := map[string]bool{}
		for i, b := range bands {
			name := map[radio.Band]string{radio.Band2G: "ra0", radio.Band5G: "rai0"}[b]
			if name == "" || taken[name] {
				name = fmt.Sprintf("wifi%d0", i)
			}
			names[i], taken[name] = name, true
		}
	}
	return names
}

// DefaultBand is the band of a radio name when nothing else says: 2.4 GHz
// for wifi0 and ra0, 5 GHz otherwise.
func DefaultBand(name string) radio.Band {
	switch name {
	case "wifi0", "ra0":
		return radio.Band2G
	}
	return radio.Band5G
}
