// SPDX-License-Identifier: GPL-2.0-or-later

package inform

// Profile is what a UniFi model reports about its capabilities. The
// controller gates features on these (WPA3, 80 MHz, mesh, ...), so a device
// that wants a model's behaviour reports that model's values, and the
// translator clamps whatever the real hardware cannot do.
type Profile struct {
	Model, Display, Version string
	FWCaps, FW2Caps         int64
	WifiCaps, WifiCaps2     int64
	Radios                  map[string]RadioProfile // by band: "ng", "na"
}

type RadioProfile struct {
	IEEEModes, RadioCaps, RadioCaps2 int64
	Is11ac, HasDFS, HasFCCDFS        bool
	MinTx, MaxTx, NSS                int
}
