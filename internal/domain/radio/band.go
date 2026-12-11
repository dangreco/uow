// SPDX-License-Identifier: GPL-2.0-or-later

// Package radio holds the vocabulary of Wi-Fi radios.
package radio

import (
	"fmt"
	"strings"
)

// Band is a Wi-Fi band. The zero value is BandUnknown.
type Band uint8

const (
	BandUnknown Band = iota
	Band2G
	Band5G
	Band6G
)

// ParseBand reads a band in its UCI spelling (2g, 5g, 6g) or its UniFi one
// (ng, na, 6e), in any case.
func ParseBand(s string) (Band, error) {
	switch strings.ToLower(s) {
	case "2g", "ng":
		return Band2G, nil
	case "5g", "na":
		return Band5G, nil
	case "6g", "6e":
		return Band6G, nil
	}
	return BandUnknown, fmt.Errorf("unknown radio band %q", s)
}

// UCI is the band as OpenWrt's wireless config names it, "" if unknown.
func (b Band) UCI() string {
	switch b {
	case Band2G:
		return "2g"
	case Band5G:
		return "5g"
	case Band6G:
		return "6g"
	case BandUnknown:
		return ""
	}
	return ""
}

// UniFi is the band as the controller names it, "" if unknown.
func (b Band) UniFi() string {
	switch b {
	case Band2G:
		return "ng"
	case Band5G:
		return "na"
	case Band6G:
		return "6e"
	case BandUnknown:
		return ""
	}
	return ""
}

func (b Band) String() string {
	if s := b.UCI(); s != "" {
		return s
	}
	return "unknown"
}
