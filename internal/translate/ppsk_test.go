// SPDX-License-Identifier: GPL-2.0-or-later

package translate

import (
	"strings"
	"testing"
)

// A WLAN with private pre-shared keys, as the controller sends it for a
// MediaTek model (Network 10.6): one key per network, each with the VLAN
// of its network, and a random main password nobody is given. No bridge
// section carries the keys' VLANs: The AP builds them itself.
const ppskCfg = `radio.1.phyname=ra0
radio.1.ieee_mode=11nght20
wireless.1.devname=ra0
wireless.1.status=enabled
wireless.1.ssid=iot
wireless.1.parent=ra0
wireless.1.usage=user
aaa.1.devname=ra0
aaa.1.ssid=iot
aaa.1.status=enabled
aaa.1.wpa=2
aaa.1.wpa.key.1.mgmt=WPA-PSK
aaa.1.wpa.1.pairwise=CCMP
aaa.1.wpa.psk=0123456789abcdef0123456789abcdef
aaa.1.dynamic_vlan=1
aaa.1.wpa.psk_file.status=enabled
aaa.1.wpa.psk_file.1.psk=example-key-one
aaa.1.wpa.psk_file.1.vlanid=120
aaa.1.wpa.psk_file.2.psk=example-key-two
aaa.1.wpa.psk_file.2.vlanid=30
aaa.1.wpa.psk_file.3.psk=example-key-three
aaa.1.wpa.psk_file.3.vlanid=0
bridge.1.devname=br0
bridge.1.port.1.devname=eth0
bridge.1.port.2.devname=ra0
`

const ppskCur = `wireless.radio0=wifi-device
wireless.radio0.band='2g'
wireless.ap0=wifi-iface
wireless.ap0.device='radio0'
wireless.ap0.mode='ap'
wireless.ap0.ssid='iot'
wireless.ap0.network='lan'
wireless.ap0.encryption='psk2+ccmp'
wireless.ap0.key='0123456789abcdef0123456789abcdef'
wireless.unifi_ppsk_ap0_9=wifi-station
wireless.unifi_ppsk_ap0_9.iface='ap0'
wireless.unifi_ppsk_ap0_9.key='an-old-key'
network.d=device
network.d.name='br-lan'
network.d.ports='eth0'
network.lan=interface
`

// applyOps returns cur with ops applied, as uci batch would (a deleted
// section loses its options).
func applyOps(cur UCI, ops []Op) UCI {
	out := UCI{}
	for k, v := range cur {
		out[k] = v
	}
	for _, o := range ops {
		switch {
		case o.Del:
			for k := range out {
				if k == o.Key || strings.HasPrefix(k, o.Key+".") {
					delete(out, k)
				}
			}
		case o.List != nil:
			out[o.Key] = strings.Join(o.List, " ")
		default:
			out[o.Key] = o.Value
		}
	}
	return out
}

func TestPPSK(t *testing.T) {
	f := Features{Phys: map[string]string{"ra0": "2g"}}
	r := Plan(ParseCfg(ppskCfg), ParseUCI(ppskCur), f)
	got := map[string]string{}
	for _, o := range r.Ops {
		switch {
		case o.Del:
			got[o.Key] = "<del>"
		case o.List != nil:
			got[o.Key] = strings.Join(o.List, " ")
		default:
			got[o.Key] = o.Value
		}
	}
	want := map[string]string{
		// one station per key, any client MAC
		"wireless.unifi_ppsk_ap0_1": "wifi-station", "wireless.unifi_ppsk_ap0_1.iface": "ap0",
		"wireless.unifi_ppsk_ap0_1.key": "example-key-one", "wireless.unifi_ppsk_ap0_1.vid": "120",
		"wireless.unifi_ppsk_ap0_1.mac": "00:00:00:00:00:00",
		"wireless.unifi_ppsk_ap0_2":     "wifi-station", "wireless.unifi_ppsk_ap0_2.iface": "ap0",
		"wireless.unifi_ppsk_ap0_2.key": "example-key-two", "wireless.unifi_ppsk_ap0_2.vid": "30",
		"wireless.unifi_ppsk_ap0_2.mac": "00:00:00:00:00:00",
		// VLAN 0: the WLAN's own network, no vid
		"wireless.unifi_ppsk_ap0_3": "wifi-station", "wireless.unifi_ppsk_ap0_3.iface": "ap0",
		"wireless.unifi_ppsk_ap0_3.key": "example-key-three", "wireless.unifi_ppsk_ap0_3.mac": "00:00:00:00:00:00",
		// one VLAN interface per VLAN, on that VLAN's bridge
		"wireless.unifi_vlan_ap0_120": "wifi-vlan", "wireless.unifi_vlan_ap0_120.iface": "ap0",
		"wireless.unifi_vlan_ap0_120.name": "v120", "wireless.unifi_vlan_ap0_120.vid": "120",
		"wireless.unifi_vlan_ap0_120.network": "uow120",
		"wireless.unifi_vlan_ap0_30":          "wifi-vlan", "wireless.unifi_vlan_ap0_30.iface": "ap0",
		"wireless.unifi_vlan_ap0_30.name": "v30", "wireless.unifi_vlan_ap0_30.vid": "30",
		"wireless.unifi_vlan_ap0_30.network": "uow30",
		"wireless.ap0.dynamic_vlan":          "1",
		// the VLAN bridges, though no bridge section names them
		"network.uowvlan120": "device", "network.uowvlan120.ports": "eth0.120", "network.uow120.device": "br-uow120",
		"network.uowvlan30": "device", "network.uowvlan30.ports": "eth0.30", "network.uow30.device": "br-uow30",
		// a key the controller no longer sends
		"wireless.unifi_ppsk_ap0_9": "<del>",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	for _, k := range []string{"wireless.ap0.network", "wireless.unifi_ppsk_ap0_3.vid"} {
		if v, ok := got[k]; ok {
			t.Errorf("%s set to %q; want it left alone", k, v)
		}
	}
	for _, o := range r.Ops {
		if strings.HasSuffix(o.Key, ".key") && !o.Secret {
			t.Errorf("%s is not marked secret", o.Key)
		}
	}

	// applied: nothing left to do
	cur := applyOps(ParseUCI(ppskCur), r.Ops)
	if ops := Plan(ParseCfg(ppskCfg), cur, f).Ops; len(ops) != 0 {
		t.Errorf("second plan: %v", ops)
	}

	// PPSK off again: stations, VLAN interfaces and bridges go
	off := strings.NewReplacer("aaa.1.dynamic_vlan=1\n", "", "aaa.1.wpa.psk_file.status=enabled\n", "aaa.1.wpa.psk_file.status=disabled\n").Replace(ppskCfg)
	got = map[string]string{}
	for _, o := range Plan(ParseCfg(off), cur, f).Ops {
		if o.Del {
			got[o.Key] = "<del>"
		} else {
			got[o.Key] = o.Value
		}
	}
	for _, k := range []string{"wireless.unifi_ppsk_ap0_1", "wireless.unifi_ppsk_ap0_2", "wireless.unifi_ppsk_ap0_3",
		"wireless.unifi_vlan_ap0_120", "wireless.unifi_vlan_ap0_30", "network.uowvlan120", "network.uow30"} {
		if got[k] != "<del>" {
			t.Errorf("PPSK off: %s = %q, want deleted", k, got[k])
		}
	}
	if got["wireless.ap0.dynamic_vlan"] != "0" {
		t.Errorf("PPSK off: dynamic_vlan = %q, want 0", got["wireless.ap0.dynamic_vlan"])
	}
}
