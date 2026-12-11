// SPDX-License-Identifier: GPL-2.0-or-later

package platform

import (
	"fmt"
	"strings"
)

// LEDIdle is what the LED shows when nothing else is going on.
type LEDIdle uint8

const (
	LEDIdleUnset LEDIdle = iota // no quirk says
	LEDIdleOff
	LEDIdleSteady
	LEDIdleRainbow
)

// ParseLEDIdle reads "off", "steady" or "rainbow", in any case.
func ParseLEDIdle(s string) (LEDIdle, error) {
	switch strings.ToLower(s) {
	case "off":
		return LEDIdleOff, nil
	case "steady":
		return LEDIdleSteady, nil
	case "rainbow":
		return LEDIdleRainbow, nil
	}
	return LEDIdleUnset, fmt.Errorf("unknown led_idle_default %q (off, steady or rainbow)", s)
}

func (l LEDIdle) String() string {
	switch l {
	case LEDIdleOff:
		return "off"
	case LEDIdleSteady:
		return "steady"
	case LEDIdleRainbow:
		return "rainbow"
	case LEDIdleUnset:
		return "unset"
	}
	return "unset"
}
