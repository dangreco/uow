#!/bin/sh
# SPDX-License-Identifier: GPL-2.0-or-later
# Test tools/mkfeed.sh with a stand-in gh, a throwaway signing key and real
# apk-tools 3: a feed with one beta release and no stable release must still
# have a signed, empty stable index (so `apk update` works on that channel),
# and every index must verify against the public key.
# Needs apk (apk-tools 3), openssl, jq, go in PATH. Run from anywhere.
cd "$(dirname "$0")/.." || exit 1
top=$PWD
tmp=$(mktemp -d) || exit 1
trap 'rm -rf "$tmp"' EXIT
fail=0
bad() { echo "FAIL: $*"; fail=1; }
arch=aarch64_cortex-a53
ver=0.4.0_beta1-r1
apkname=unifi-openwrt_${ver}_$arch.apk

openssl ecparam -name prime256v1 -genkey -noout -out "$tmp/key.pem" 2>/dev/null || { echo "FAIL: openssl"; exit 1; }
mkdir "$tmp/keys"
openssl ec -in "$tmp/key.pem" -pubout -out "$tmp/keys/test.pem" 2>/dev/null

# a tiny real package (files owned by root through a fake passwd)
mkdir -p "$tmp/ids/etc" "$tmp/pkgroot/usr/bin" "$tmp/fixture"
echo "root:x:$(id -u):$(id -g)::/root:/bin/sh" > "$tmp/ids/etc/passwd"
echo "root:x:$(id -g):" > "$tmp/ids/etc/group"
echo test > "$tmp/pkgroot/usr/bin/uow"
apk --root "$tmp/ids" mkpkg --info name:unifi-openwrt --info "version:$ver" \
	--info "arch:$arch" --info "description:test" --files "$tmp/pkgroot" \
	--output "$tmp/fixture/$apkname" >/dev/null || { echo "FAIL: apk mkpkg"; exit 1; }

# stand-in gh: the release list (one beta) and its download
mkdir "$tmp/bin"
cat > "$tmp/bin/gh" <<EOF
#!/bin/sh
case "\$1" in
api) cat <<JSON
[{"tag_name":"v0.4.0-beta.1","name":"v0.4.0-beta.1","prerelease":true,"draft":false,
  "published_at":"2026-12-11T00:00:00Z","assets":[{"name":"$apkname"}]}]
JSON
;;
release) while [ \$# -gt 0 ]; do [ "\$1" = --dir ] && dir=\$2; shift; done
	mkdir -p "\$dir"; cp "$tmp/fixture/$apkname" "\$dir/" ;;
esac
EOF
chmod +x "$tmp/bin/gh"

PATH=$tmp/bin:$PATH APK_SIGNING_KEY_FILE=$tmp/key.pem GOTOOLCHAIN=local CGO_ENABLED=0 \
	sh "$top/tools/mkfeed.sh" "$tmp/site" >"$tmp/log" 2>&1 || { cat "$tmp/log"; echo "FAIL: mkfeed.sh"; exit 1; }

for ch in stable beta nightly; do
	idx=$tmp/site/$ch/$arch/packages.adb
	[ -f "$idx" ] || { bad "$ch has no packages.adb"; continue; }
	apk --keys-dir "$tmp/keys" verify "$idx" >/dev/null 2>&1 || bad "$ch index does not verify"
	n=$(apk adbdump "$idx" | grep -c '^  - name: unifi-openwrt' || true)
	case $ch in
	stable) [ "$n" = 0 ] || bad "stable should be empty, has $n packages" ;;
	*) [ "$n" = 1 ] || bad "$ch should list 1 package, lists $n" ;;
	esac
done
[ -f "$tmp/site/beta/$arch/$apkname" ] || bad "beta lacks $apkname"
[ ! -f "$tmp/site/stable/$arch/$apkname" ] || bad "stable holds a beta apk"
cmp -s "$tmp/site/keys/uow.pem" packaging/files/etc/apk/keys/uow.pem || bad "keys/uow.pem is not the package's key"
grep -q "/beta/" "$tmp/site/index.html" || bad "index.html does not use the beta channel"

# apk update accepts the empty stable index
root=$tmp/root
mkdir "$root"
a="apk --root $root --no-cache --repositories-file /dev/null -X $tmp/site/stable/$arch/packages.adb"
$a --usermode --keys-dir "$tmp/keys" add --initdb >/dev/null 2>&1
$a --keys-dir "$tmp/keys" update >/dev/null 2>&1 || bad "apk update fails on the empty stable index"

[ "$fail" = 0 ] && echo "mkfeed: ok"
exit "$fail"
