// SPDX-License-Identifier: GPL-2.0-or-later

package persona

import (
	"github.com/dangreco/uow/internal/domain/radio"
	"github.com/dangreco/uow/internal/inform"
)

// Profile is what the AP reports when adopted as p. Identity and firmware
// come from the persona, the capability words from its caps set. A set
// measured on another persona only lends its words: each radio takes the
// persona's own stream count and tx power range, and 802.11ac follows the
// generation. The translator still clamps what the hardware lacks.
func (p Persona) Profile() inform.Profile {
	out := inform.Profile{Model: p.Code, Display: p.Display, Version: p.Firmware,
		FWCaps: p.Caps.FWCaps, FW2Caps: p.Caps.FW2Caps,
		WifiCaps: p.Caps.WifiCaps, WifiCaps2: p.Caps.WifiCaps2,
		Radios: make(map[string]inform.RadioProfile, len(p.Radios))}
	measured := p.Caps.MeasuredOn == p.Code
	for _, r := range p.Radios {
		rp, ok := p.Caps.Radios[r.Band]
		if !ok && r.Band == radio.Band6G {
			rp = p.Caps.Radios[radio.Band5G]
		}
		if !measured {
			rp.NSS, rp.MinTx, rp.MaxTx = r.NSS, r.MinTx, r.MaxTx
			rp.Is11ac = r.Band != radio.Band2G && p.Gen >= 5
		}
		out.Radios[r.Band.UniFi()] = rp
	}
	return out
}
