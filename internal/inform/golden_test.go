// SPDX-License-Identifier: GPL-2.0-or-later

package inform_test

import (
	"net"
	"testing"

	"github.com/dangreco/uow/internal/golden"
	"github.com/dangreco/uow/internal/inform"
	"github.com/dangreco/uow/internal/persona"
)

func TestGoldenDeviceFields(t *testing.T) {
	catalog, _, err := persona.LoadCatalog(persona.Builtin, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"U7PG2", "UAL6"} {
		pers, ok := catalog.Lookup(code)
		if !ok {
			t.Fatalf("persona %s not in the catalogue", code)
		}
		p := pers.Profile()
		d := inform.Device{
			MAC:          net.HardwareAddr{0x02, 0x00, 0x00, 0x00, 0x00, 0x01},
			IP:           "192.0.2.10",
			Netmask:      "255.255.255.0",
			Gateway:      "192.0.2.1",
			Hostname:     "OpenWrt",
			InformURL:    "http://192.0.2.1:8080/inform",
			Uptime:       100,
			Time:         1796947200,
			Radios:       inform.DefaultU7PG2Radios(),
			Model:        p.Model,
			ModelDisplay: p.Display,
		}
		f, err := inform.U7PG2Fields(d)
		if err != nil {
			t.Fatal(err)
		}
		golden.Assert(t, "device-"+code, golden.JSON(t, f))
	}
}
