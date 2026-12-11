// SPDX-License-Identifier: GPL-2.0-or-later

package persona

import (
	"testing"

	"github.com/dangreco/uow/internal/golden"
	"github.com/dangreco/uow/internal/inform"
)

func TestGoldenProfiles(t *testing.T) {
	type row struct {
		Code       string         `json:"code"`
		Profile    inform.Profile `json:"profile"`
		RearUplink int            `json:"rear_uplink"`
		MediaTek   bool           `json:"mediatek"`
	}
	var rows []row
	for _, p := range builtinCatalog(t).All() {
		rows = append(rows, row{p.Code, p.Profile(), p.RearUplinkPort, NamingName(p.Naming) == "mediatek"})
	}
	golden.Assert(t, "profiles", golden.JSON(t, rows))
}
