// SPDX-License-Identifier: GPL-2.0-or-later

package translate

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Private pre-shared keys (PPSK, docs/internals.md). With PPSK on, a WLAN's
// aaa section lists one key per network, with that network's VLAN:
//
//	aaa.1.dynamic_vlan=1
//	aaa.1.wpa.psk_file.status=enabled
//	aaa.1.wpa.psk_file.1.psk=<key>
//	aaa.1.wpa.psk_file.1.vlanid=120
//
// aaa.1.wpa.psk is then a random password nobody is given, and no bridge
// section names the keys' VLANs: The AP builds them itself.
//
// OpenWrt: a wifi-station per key (any client MAC; vid = the key's VLAN,
// none for VLAN 0, the WLAN's own network), a wifi-vlan per VLAN on that
// VLAN's bridge uow<vid> (vlan.go), and dynamic_vlan on the wifi-iface:
// hostapd puts each client on the VLAN of the key it used, and netifd
// bridges the VLAN interface.

type ppskKey struct{ n, key, vid string }

// ppskKeys reads the keys of aaa section a ("aaa.N."), with a note for each
// key that is left out.
func ppskKeys(cfg Cfg, a string) ([]ppskKey, []string) {
	if cfg[a+"wpa.psk_file.status"] != "enabled" {
		return nil, nil
	}
	var keys []ppskKey
	var notes []string
	for _, m := range indices(cfg, a+"wpa.psk_file") {
		p := a + "wpa.psk_file." + m + "."
		key, vid := cfg[p+"psk"], cfg[p+"vlanid"]
		if key == "" {
			continue
		}
		id := 0
		if vid != "" {
			var err error
			if id, err = strconv.Atoi(vid); err != nil || id < 0 || id > 4094 {
				notes = append(notes, fmt.Sprintf("%swpa.psk_file.%s: VLAN %q is not a VLAN id: key left out", a, m, vid))
				continue
			}
		}
		vid = ""
		if id > 0 {
			vid = strconv.Itoa(id)
		}
		keys = append(keys, ppskKey{m, key, vid})
	}
	return keys, notes
}

// ppskVLANs: the VLAN ids of every WLAN's keys.
func ppskVLANs(cfg Cfg) []string {
	var ids []string
	for _, n := range indices(cfg, "aaa") {
		keys, _ := ppskKeys(cfg, "aaa."+n+".")
		for _, k := range keys {
			if k.vid != "" {
				ids = append(ids, k.vid)
			}
		}
	}
	return ids
}

const anyMAC = "00:00:00:00:00:00"

// planPPSK returns the ops for wifi-iface ifs's stations and VLAN
// interfaces, and marks the sections it wants in keep.
func planPPSK(keys []ppskKey, ifs string, cur UCI, keep map[string]bool) []Op {
	var ops []Op
	vids := map[string]bool{}
	for _, k := range keys {
		s := "wireless.unifi_ppsk_" + ifs + "_" + k.n
		keep[s] = true
		want := map[string]string{"iface": ifs, "key": k.key}
		if k.vid != "" {
			want["vid"] = k.vid
			vids[k.vid] = true
		} else if old, ok := cur[s+".vid"]; ok {
			ops = append(ops, Op{Del: true, Key: s + ".vid", Old: old})
		}
		ops = append(ops, section(s, "wifi-station", want, cur)...)
		if !listEq(cur[s+".mac"], []string{anyMAC}) {
			ops = append(ops, Op{Key: s + ".mac", List: []string{anyMAC}, Old: cur[s+".mac"]})
		}
	}
	var ids []string
	for vid := range vids {
		ids = append(ids, vid)
	}
	sort.Strings(ids)
	for _, vid := range ids {
		s := "wireless.unifi_vlan_" + ifs + "_" + vid
		keep[s] = true
		ops = append(ops, section(s, "wifi-vlan", map[string]string{"iface": ifs, "name": "v" + vid, "vid": vid, "network": "uow" + vid}, cur)...)
	}
	return ops
}

// section creates UCI section s of type typ if needed and sets its options;
// a "key" option is secret.
func section(s, typ string, want map[string]string, cur UCI) []Op {
	var ops []Op
	if cur[s] != typ {
		ops = append(ops, Op{Key: s, Value: typ, Old: cur[s]})
	}
	for o, v := range want {
		if cur[s+"."+o] != v {
			ops = append(ops, Op{Key: s + "." + o, Value: v, Old: cur[s+"."+o], Secret: o == "key"})
		}
	}
	return ops
}

// stalePPSK deletes the stations and VLAN interfaces this translator made
// that keep does not hold.
func stalePPSK(cur UCI, keep map[string]bool) []Op {
	var ops []Op
	for k, v := range cur {
		s, ok := strings.CutPrefix(k, "wireless.")
		if !ok || strings.Contains(s, ".") || keep[k] {
			continue
		}
		if v == "wifi-station" && strings.HasPrefix(s, "unifi_ppsk_") || v == "wifi-vlan" && strings.HasPrefix(s, "unifi_vlan_") {
			ops = append(ops, Op{Del: true, Key: k, Old: v})
		}
	}
	return ops
}
