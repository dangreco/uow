// SPDX-License-Identifier: GPL-2.0-or-later

package openwrt

import (
	"reflect"
	"testing"

	"github.com/dangreco/uow/internal/platform"
)

func TestParseFacts(t *testing.T) {
	f := goldenSnapshot(t, "u6plus").Facts()
	want := platform.Facts{
		BoardName: "ubnt,unifi-6-plus", BoardModel: "Ubiquiti UniFi 6 Plus", Release: "OpenWrt 25.12.6 r33311-981c978eff",
		Phys: []platform.Phy{{Name: "phy0", Driver: "mt798x-wmac"}, {Name: "phy1", Driver: "mt798x-wmac"}},
	}
	if !reflect.DeepEqual(f, want) {
		t.Errorf("u6plus facts %+v, want %+v", f, want)
	}
	// no phydrv section (the fixture predates it): no phys, no error
	f = goldenSnapshot(t, "onhub").Facts()
	if f.BoardName != "tplink,onhub" || len(f.Phys) != 0 {
		t.Errorf("onhub facts %+v", f)
	}
}
