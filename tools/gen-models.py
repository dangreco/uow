#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-2.0-or-later
"""Generate internal/persona/data/personas/*.yaml (UniFi AP personas) from
unifi-emu's model_profiles.json (MIT, Copyright (c) 2026 James Braid; see
internal/persona/data/NOTICE). Run from the repository root:
python3 -I tools/gen-models.py <path to a unifi-emu checkout>"""
import json, os, re, sys

OUT = "internal/persona/data/personas"

# The models the controller configures with its MediaTek builder (Network
# 10.6), which names each VAP after its radio.
MEDIATEK = {"U7NHD", "UAE6", "UAIW6", "UAL6", "UALR6", "UALRPL6", "UAM6", "UAPA6B3", "UAPL6", "UDMB", "UFLHD", "UHDIW"}

# The in-wall models whose uplink is the jack on the back (PoE In + Data),
# numbered after the front ports: port 5 after four, port 3 on the AC-IW
# after two. The controller's model table gives the same port counts.
REAR_UPLINK = {"U6IW": 5, "UAIW6": 5, "U6ENTIW": 5, "UHDIW": 5, "U7IW": 3}

# corrections from measured devices (docs/internals.md: the real AC-Pro is 3x3)
FIX_NSS = {"U7PG2": 3}

# UniFi band names -> the UCI spelling the personas use
BANDS = {"ng": "2g", "na": "5g", "6e": "6g"}


def gen(display):
    s = display.upper()
    if s.startswith("U7-") or s.startswith("U7 ") or " BE" in s or "E7" in s:
        return 7
    if s.startswith("U6") or "WIFI 6" in s or s.startswith("UAP-6") or "AX" in s:
        return 6
    if "XG" in s or "ULTRA" in s or "AC" in s or "HD" in s or "SHD" in s or "NANOHD" in s or "FLEXHD" in s or "BEACONHD" in s or "IW HD" in s:
        return 5
    return 4


def scalar(s):
    """s as a YAML scalar: plain when that is safe, else double quoted."""
    return s if re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9 ._+/()-]*[A-Za-z0-9+)]|[A-Za-z0-9]", s) else json.dumps(s)


def render(m):
    """The persona file of one model dict (model, display, version, gen, radios)."""
    code = m["model"]
    lines = ["code: " + scalar(code), "display: " + scalar(m["display"]), "firmware: " + scalar(m["version"]),
             "gen: %d" % m["gen"], "naming: " + ("mediatek" if code in MEDIATEK else "qualcomm")]
    if code in REAR_UPLINK:
        lines.append("rear_uplink_port: %d" % REAR_UPLINK[code])
    lines += ["caps: base-ac-pro", "radios:"]
    for r in m["radios"]:
        lines.append("  - {band: %s, nss: %d, min_tx: %d, max_tx: %d}" % (BANDS[r["band"]], r["nss"], r["min_tx"], r["max_tx"]))
    return "\n".join(lines) + "\n"


def write_personas(models, out=OUT):
    os.makedirs(out, exist_ok=True)
    written = set()
    for m in models:
        name = m["model"].lower() + ".yaml"
        with open(os.path.join(out, name), "w") as f:
            f.write(render(m))
        written.add(name)
    for name in os.listdir(out):  # models upstream dropped
        if name.endswith(".yaml") and name not in written:
            os.remove(os.path.join(out, name))


def main(src):
    d = json.load(open(src + "/model_profiles.json"))
    models = []
    for m in d["models"]:
        if str(m.get("type", "")).lower() != "uap":
            continue
        radios = [{"band": r["radio"], "nss": r.get("nss", 2), "min_tx": r.get("min_txpower", 0),
                   "max_tx": r.get("max_txpower", 0)} for r in m.get("radios", [])]
        if not radios:
            continue
        disp = m.get("model_display") or m["model"]
        g = gen(disp)
        if disp == m["model"] and m["model"].startswith("UAPA"):
            g = 0  # codename only: generation unknown, not suggested
        if m["model"] in FIX_NSS:
            for r in radios:
                r["nss"] = FIX_NSS[m["model"]]
        models.append({"model": m["model"], "display": disp, "version": m.get("version", ""),
                       "gen": g, "radios": radios})
    write_personas(models)
    print(len(models), "models")


if __name__ == "__main__":
    main(sys.argv[1])
