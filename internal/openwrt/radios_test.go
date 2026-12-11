// SPDX-License-Identifier: GPL-2.0-or-later

package openwrt

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dangreco/uow/internal/persona"
)

// network.wireless status gives every radio its band and wifi-device: a
// 5 GHz interface waiting on DFS (frequency 0) stays 5 GHz, and a radio with
// no interface up is still reported.
func TestRadiosFromWirelessStatus(t *testing.T) {
	out := `=== board
{"hostname":"ap","model":"m","release":{"description":"OpenWrt"}}
=== iface phy1-ap0 phy1
{"ssid":"x","bssid":"02:00:00:00:00:01","mode":"Master","channel":11,"frequency":2462}
=== assoc phy1-ap0
{"results":[]}
=== iface phy2-ap0 phy2
{"ssid":"x","bssid":"02:00:00:00:00:02","mode":"Master","channel":0,"frequency":0}
=== assoc phy2-ap0
{"results":[]}
=== wstatus
{"radio0":{"up":false,"disabled":false,"config":{"band":"5g","channel":"auto","htmode":"HE80"},"interfaces":[{"section":"default_radio0"}]},
 "radio1":{"up":true,"disabled":false,"config":{"band":"2g","channel":"11","htmode":"HE20"},"interfaces":[{"ifname":"phy1-ap0"}]},
 "radio2":{"up":true,"disabled":false,"config":{"band":"5g","channel":"100","htmode":"HE80"},"interfaces":[{"ifname":"phy2-ap0"}]},
 "radio3":{"up":false,"disabled":true,"config":{"band":"5g"},"interfaces":[]}}
`
	s, err := Parse([]byte(out), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if got := s.RadioNames(persona.QualcommNaming{}); !reflect.DeepEqual(got, map[string]string{"wifi0": "2g", "wifi1": "5g", "wifi2": "5g"}) {
		t.Errorf("radios = %v, want one 2.4 GHz and two 5 GHz (radio3 is disabled)", got)
	}
	want := map[string]string{"wifi0": "radio1", "wifi1": "radio0", "wifi2": "radio2"}
	if got := s.RadioSections(persona.QualcommNaming{}); !reflect.DeepEqual(got, want) {
		t.Errorf("sections = %v, want %v", got, want)
	}
	if r := s.Radios[1]; r.Phy != "" || len(r.VAPs) != 0 || r.Width != 80 || r.Channel != 0 {
		t.Errorf("idle radio = %+v", r)
	}

	// radio0 comes up (phy0, first in iwinfo order): the names must not move
	up := strings.Replace(out, `"interfaces":[{"section":"default_radio0"}]`, `"interfaces":[{"ifname":"phy0-ap0"}]`, 1)
	up = strings.Replace(up, "=== iface phy1-ap0 phy1", `=== iface phy0-ap0 phy0
{"ssid":"x","bssid":"02:00:00:00:00:00","mode":"Master","channel":36,"frequency":5180}
=== assoc phy0-ap0
{"results":[]}
=== iface phy1-ap0 phy1`, 1)
	s2, err := Parse([]byte(up), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if got := s2.RadioSections(persona.QualcommNaming{}); !reflect.DeepEqual(got, want) {
		t.Errorf("after radio0 came up: sections = %v, want %v (wifi1/wifi2 swapped)", got, want)
	}
	rt := s.Fields(nil, CfgInfo{}, nil, persona.Persona{Naming: persona.QualcommNaming{}})["radio_table"].([]map[string]any)
	if len(rt) != 3 || rt[2]["radio"] != "na" {
		t.Errorf("radio_table = %v", rt)
	}
}

// One wiphy for three bands (ath12k multi-radio, e.g. TP-Link Archer BE800 on
// ipq95xx): every interface is on phy "wl0", but each wifi-device is its own
// radio. Grouping by phy alone reported one radio once WLANs were up.
func TestRadiosMultiRadioWiphy(t *testing.T) {
	out := `=== board
{"hostname":"ap","model":"m","release":{"description":"OpenWrt"}}
=== iface wl0.0-ap0 wl0
{"ssid":"x","bssid":"02:00:00:00:00:00","mode":"Master","channel":33,"frequency":6115}
=== assoc wl0.0-ap0
{"results":[]}
=== iface wl0.0-ap1 wl0
{"ssid":"e","bssid":"02:00:00:00:00:10","mode":"Master","channel":33,"frequency":6115}
=== assoc wl0.0-ap1
{"results":[]}
=== iface wl0.1-ap0 wl0
{"ssid":"x","bssid":"02:00:00:00:00:01","mode":"Master","channel":36,"frequency":5180}
=== assoc wl0.1-ap0
{"results":[]}
=== iface wl0.2-ap0 wl0
{"ssid":"x","bssid":"02:00:00:00:00:02","mode":"Master","channel":3,"frequency":2422}
=== assoc wl0.2-ap0
{"results":[]}
=== wstatus
{"radio0":{"up":true,"disabled":false,"config":{"band":"6g","channel":"auto","htmode":"EHT40"},"interfaces":[{"ifname":"wl0.0-ap0"},{"ifname":"wl0.0-ap1"}]},
 "radio1":{"up":true,"disabled":false,"config":{"band":"5g","channel":"36","htmode":"EHT40"},"interfaces":[{"ifname":"wl0.1-ap0"}]},
 "radio2":{"up":true,"disabled":false,"config":{"band":"2g","channel":"auto","htmode":"EHT20"},"interfaces":[{"ifname":"wl0.2-ap0"}]}}
`
	s, err := Parse([]byte(out), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Radios) != 3 {
		t.Fatalf("got %d radios, want 3: %+v", len(s.Radios), s.Radios)
	}
	want := map[string]string{"wifi0": "radio2", "wifi1": "radio1", "wifi2": "radio0"}
	if got := s.RadioSections(persona.QualcommNaming{}); !reflect.DeepEqual(got, want) {
		t.Errorf("sections = %v, want %v", got, want)
	}
	for _, r := range s.Radios {
		if r.Section == "radio0" && len(r.VAPs) != 2 {
			t.Errorf("6 GHz radio has %d VAPs, want 2", len(r.VAPs))
		}
	}
}

// Without the status (older OpenWrt, ubus error) radios stay as iwinfo has them.
func TestRadiosWithoutWirelessStatus(t *testing.T) {
	r := withDevices([]Radio{{Phy: "phy0", Band: "na"}, {Phy: "phy1"}}, nil)
	if r[0].Band != "na" || r[1].Band != "ng" || len(r) != 2 {
		t.Errorf("radios = %+v", r)
	}
}

// A radio whose iwinfo htmodes include a 160 MHz mode gets has_ht160, the
// flag the controller needs before it offers 160 MHz.
func TestHT160(t *testing.T) {
	out := `=== board
{"hostname":"ap","model":"m","release":{"description":"OpenWrt"}}
=== iface phy0-ap0 phy0
{"ssid":"x","bssid":"02:00:00:00:00:01","mode":"Master","channel":36,"frequency":5180,"hwmodes":["a","n","ac","ax"],"htmodes":["HT20","VHT80","VHT160","HE80","HE160"]}
=== assoc phy0-ap0
{"results":[]}
=== iface phy1-ap0 phy1
{"ssid":"x","bssid":"02:00:00:00:00:02","mode":"Master","channel":6,"frequency":2437,"hwmodes":["b","g","n","ax"],"htmodes":["HT20","HT40","HE20","HE40"]}
=== assoc phy1-ap0
{"results":[]}
`
	s, err := Parse([]byte(out), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	got := map[any]any{}
	for _, r := range s.Fields(nil, CfgInfo{}, nil, persona.Persona{Naming: persona.QualcommNaming{}})["radio_table"].([]map[string]any) {
		got[r["radio"]] = r["has_ht160"]
	}
	if got["na"] != true || got["ng"] != nil {
		t.Errorf("has_ht160 by band = %v, want na only", got)
	}
}

// Channel use is the change of a radio's own survey counters. On a
// multi-radio wiphy the radios share one phy, so the earlier snapshot's radio
// is found by wifi-device, not by phy.
func TestChannelUseMultiRadioWiphy(t *testing.T) {
	snap := func(a2, b2, a5, b5 int64) *Snapshot {
		return &Snapshot{Radios: []Radio{
			{Phy: "wl0", Section: "radio2", Band: "ng", Channel: 3, Survey: Survey{Active: a2, Busy: b2}},
			{Phy: "wl0", Section: "radio1", Band: "na", Channel: 36, Survey: Survey{Active: a5, Busy: b5}},
		}}
	}
	prev, cur := snap(1000, 100, 50000, 40000), snap(2000, 200, 51000, 40500)
	rt := cur.Fields(prev, CfgInfo{}, nil, persona.Persona{Naming: persona.QualcommNaming{}})["radio_table"].([]map[string]any)
	if len(rt) != 2 {
		t.Fatalf("radio_table = %v", rt)
	}
	for i, want := range []int{10, 50} {
		if got := rt[i]["athstats"].(map[string]any)["cu_total"]; got != want {
			t.Errorf("radio %d (%v): cu_total = %v, want %d", i, rt[i]["radio"], got, want)
		}
	}
}

// A wifi-device that is switched off and has no interface is not a radio;
// it is listed in OffRadios so the daemon can say so.
func TestOffRadios(t *testing.T) {
	b, _ := os.ReadFile("testdata/onhub-collect.txt")
	raw := string(b)
	if i := strings.Index(raw, "=== wstatus"); i >= 0 {
		j := strings.Index(raw[i+1:], "\n=== ")
		raw = raw[:i] + raw[i+1+j+1:]
	}
	on := `"radio0": {"up": true, "disabled": false, "config": {"band": "2g", "channel": "6"}, "interfaces": [{"ifname": "phy1-ap0"}]},
		"radio1": {"up": true, "disabled": false, "config": {"band": "5g", "channel": "36"}, "interfaces": [{"ifname": "phy2-ap0"}]}`
	s, err := Parse([]byte(raw+"=== wstatus\n{"+on+`, "radio2": {"up": false, "disabled": true, "config": {"band": "5g", "channel": "149"}, "interfaces": []}}`+"\n"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Radios) != 2 || len(s.OffRadios) != 1 || s.OffRadios[0] != "radio2" {
		t.Fatalf("radios %d, off %v", len(s.Radios), s.OffRadios)
	}
	s, _ = Parse([]byte(raw+"=== wstatus\n{"+on+"}\n"), time.Now())
	if len(s.Radios) != 2 || len(s.OffRadios) != 0 {
		t.Fatalf("all on: radios %d, off %v", len(s.Radios), s.OffRadios)
	}
}

// AP interfaces come before the uplink interface whatever their names: the
// controller reads a radio's width from its first row.
func TestSortVAPs(t *testing.T) {
	v := []Radio{{Iface: "phy1-sta0", Mode: "Client"}, {Iface: "wlan-main", Mode: "Master"}, {Iface: "phy1-ap0", Mode: "Master"}}
	sortVAPs(v)
	if got := v[0].Iface + " " + v[1].Iface + " " + v[2].Iface; got != "phy1-ap0 wlan-main phy1-sta0" {
		t.Errorf("order: %s", got)
	}
}

// While a radio is being set up the wireless status lists its interfaces
// without their names. An interface that exists already (here the 5 GHz AP
// and a leaving uplink, as sampled on a Linksys E4200 v2 a few seconds after
// boot) belongs to the wifi-device of its wiphy, not to a radio of its own.
func TestRadiosUnnamedInterfaces(t *testing.T) {
	out := `=== board
{"hostname":"ap","model":"m","release":{"description":"OpenWrt"}}
=== iface phy1-sta0 phy1
{"bssid":"02:00:00:00:00:05","mode":"Client"}
=== assoc phy1-sta0
{"results":[]}
=== iface phy1-ap0 phy1
{"ssid":"x","bssid":"02:00:00:00:00:05","mode":"Master","channel":36,"frequency":5180}
=== assoc phy1-ap0
{"results":[]}
=== wstatus
{"radio0":{"up":false,"pending":true,"disabled":false,"config":{"band":"2g","channel":"auto","htmode":"HT20"},"interfaces":[{"section":"a","ifname":"phy0-ap0"},{"section":"b","ifname":"phy0-ap1"}]},
 "radio1":{"up":false,"pending":true,"disabled":false,"config":{"band":"5g","channel":"36","htmode":"HT40"},"interfaces":[{"section":"c"}]}}
=== devphy
radio0 phy0
radio1 phy1
`
	s, err := Parse([]byte(out), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := s.RadioNames(persona.QualcommNaming{}), map[string]string{"wifi0": "2g", "wifi1": "5g"}; !reflect.DeepEqual(got, want) {
		t.Errorf("radios = %v, want %v", got, want)
	}
	if got, want := s.RadioSections(persona.QualcommNaming{}), map[string]string{"wifi0": "radio0", "wifi1": "radio1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("sections = %v, want %v", got, want)
	}

	// two wifi-devices on one wiphy: the wiphy does not say which, so the
	// interface stays on its own (as before)
	multi := strings.Replace(out, "radio0 phy0", "radio0 phy1", 1)
	s, err = Parse([]byte(multi), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Radios) != 3 {
		t.Errorf("two wifi-devices on phy1: %d radios, want 3", len(s.Radios))
	}
}

// Adopted as a MediaTek model (U6+), the controller names each VAP after
// its radio: The radio name without its last character plus the VAP's
// index on the radio. Radios named wifi0 and wifi1 gave both radios' VAPs
// the devnames wifi0, wifi1, ..., so a devname named three interfaces and
// a WLAN's VLAN bridge picked up another WLAN's VAPs. A MediaTek UAP names
// its radios ra0 (2.4 GHz) and rai0 (5 GHz).
func TestRadioNamesMediaTek(t *testing.T) {
	out := `=== board
{"hostname":"ap","model":"m","release":{"description":"OpenWrt"}}
=== iface phy0-ap0 phy0
{"ssid":"home","bssid":"02:00:00:00:00:00","mode":"Master","channel":1,"frequency":2412}
=== assoc phy0-ap0
{"results":[]}
=== iface phy0-ap1 phy0
{"ssid":"guest","bssid":"02:00:00:00:00:01","mode":"Master","channel":1,"frequency":2412}
=== assoc phy0-ap1
{"results":[]}
=== iface phy1-ap0 phy1
{"ssid":"home","bssid":"02:00:00:00:00:10","mode":"Master","channel":36,"frequency":5180}
=== assoc phy1-ap0
{"results":[]}
=== iface phy1-ap1 phy1
{"ssid":"guest","bssid":"02:00:00:00:00:11","mode":"Master","channel":36,"frequency":5180}
=== assoc phy1-ap1
{"results":[]}
`
	s, err := Parse([]byte(out), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := s.RadioNames(persona.MediaTekNaming{}), map[string]string{"ra0": "2g", "rai0": "5g"}; !reflect.DeepEqual(got, want) {
		t.Errorf("radios = %v, want %v", got, want)
	}
	// system_cfg as the controller's MediaTek builder writes it
	info := InfoFromCfg(`wireless.1.ssid=home
wireless.1.parent=ra0
wireless.1.devname=ra0
wireless.2.ssid=guest
wireless.2.parent=ra0
wireless.2.devname=ra1
wireless.3.ssid=home
wireless.3.parent=rai0
wireless.3.devname=rai0
wireless.4.ssid=guest
wireless.4.parent=rai0
wireless.4.devname=rai1
`)
	want := map[string]string{"ra0": "phy0-ap0", "ra1": "phy0-ap1", "rai0": "phy1-ap0", "rai1": "phy1-ap1"}
	if got := s.IfnamesByDevname(info, persona.MediaTekNaming{}); !reflect.DeepEqual(got, want) {
		t.Errorf("ifnames = %v, want %v", got, want)
	}
	f := s.Fields(nil, info, nil, persona.Persona{Naming: persona.MediaTekNaming{}})
	var radios, vaps []string
	for _, r := range f["radio_table"].([]map[string]any) {
		radios = append(radios, r["name"].(string))
	}
	for _, v := range f["vap_table"].([]map[string]any) {
		vaps = append(vaps, v["name"].(string)+"@"+v["radio_name"].(string))
	}
	if got := strings.Join(radios, " "); got != "ra0 rai0" {
		t.Errorf("radio_table names = %s", got)
	}
	if got := strings.Join(vaps, " "); got != "ra0@ra0 ra1@ra0 rai0@rai0 rai1@rai0" {
		t.Errorf("vap_table names = %s", got)
	}

	// a radio the model does not have (a second 5 GHz): a name of its own
	// whose VAP devnames (wifi20, wifi21, ...) collide with no other radio's
	s.Radios = append(s.Radios, Radio{Band: "na"})
	if got, want := s.RadioNames(persona.MediaTekNaming{}), map[string]string{"ra0": "2g", "rai0": "5g", "wifi20": "5g"}; !reflect.DeepEqual(got, want) {
		t.Errorf("three radios = %v, want %v", got, want)
	}

	// a Qualcomm model keeps wifiN: its VAPs are wifiNapM
	if got, want := s.RadioNames(persona.QualcommNaming{}), map[string]string{"wifi0": "2g", "wifi1": "5g", "wifi2": "5g"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Qualcomm radios = %v, want %v", got, want)
	}
}

// With PPSK VLANs the kernel moves each client to hostapd's VLAN interface
// for its key (phy0-ap0-v120, iwinfo mode "Master (VLAN)", the BSSID of its
// BSS). The client belongs to the BSS: Read on the VLAN interface only, it
// was missing from the WLAN, and the VLAN interface was no WLAN.
func TestStationsOnVLANInterfaces(t *testing.T) {
	out := `=== board
{"hostname":"ap","model":"m","release":{"description":"OpenWrt"}}
=== iface phy0-ap0 phy0
{"ssid":"iot","bssid":"02:00:00:00:00:00","mode":"Master","channel":6,"frequency":2437}
=== assoc phy0-ap0
{"results":[]}
=== hostapd phy0-ap0
{"clients":{"02:00:00:00:01:01":{"he":true}}}
=== stats phy0-ap0
rx_bytes=100
tx_bytes=200
=== iface phy0-ap0-v120 phy0
{"ssid":"iot","bssid":"02:00:00:00:00:00","mode":"Master (VLAN)","channel":6,"frequency":2437}
=== assoc phy0-ap0-v120
{"results":[{"mac":"02:00:00:00:01:01","signal":-50,"authorized":true}]}
=== stats phy0-ap0-v120
rx_bytes=1000
tx_bytes=2000
`
	s, err := Parse([]byte(out), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Radios) != 1 || len(s.Radios[0].VAPs) != 1 {
		t.Fatalf("radios = %+v, want one radio with one VAP", s.Radios)
	}
	v := s.Radios[0].VAPs[0]
	if v.Iface != "phy0-ap0" || len(v.Stations) != 1 || v.Stations[0].MAC != "02:00:00:00:01:01" {
		t.Fatalf("VAP %s stations %+v, want the VLAN interface's client on phy0-ap0", v.Iface, v.Stations)
	}
	if !v.Stations[0].HE {
		t.Error("the BSS's hostapd flags were not applied to the client")
	}
	if v.Stats["rx_bytes"] != 1100 || v.Stats["tx_bytes"] != 2200 {
		t.Errorf("stats = %v, want the VLAN interface's traffic added", v.Stats)
	}
}
