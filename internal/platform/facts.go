// SPDX-License-Identifier: GPL-2.0-or-later

// Package platform holds what uow detects about the AP it runs on (board,
// release, Wi-Fi drivers) and the quirks: data files that say how a platform
// differs from the default.
package platform

// Facts is what was read from the AP.
type Facts struct {
	BoardName  string // "ubnt,unifi-6-plus" (ubus system board)
	BoardModel string // "Ubiquiti UniFi 6 Plus"
	Release    string // "OpenWrt 25.12.6 r33311-981c978eff"
	Phys       []Phy  // by name
}

// Phy is a wireless phy and the kernel driver bound to it.
type Phy struct{ Name, Driver string }
