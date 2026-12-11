#!/bin/sh
# SPDX-License-Identifier: GPL-2.0-or-later
# Build the signed apk feed (the GitHub Pages site) from GitHub Releases.
#
#   tools/mkfeed.sh <outdir>
#
# For every channel (stable, beta, nightly) the last 5 versions are kept (see
# `relver feed-plan`), laid out as
#   <outdir>/<channel>/<arch>/unifi-openwrt_<version>_<arch>.apk
#   <outdir>/<channel>/<arch>/packages.adb      the signed index
#   <outdir>/keys/uow.pem                       the public key
#   <outdir>/index.html                         how to point an AP at the feed
#
# Needs gh (authenticated: GH_TOKEN), go, apk (apk-tools 3), all in `nix develop`.
# Environment: APK_SIGNING_KEY_FILE (the private key, PEM; required),
# GITHUB_REPOSITORY (default dangreco/uow), FEED_URL (default
# https://dangreco.github.io/uow), FEED_CACHE (download directory, default a
# temporary one).
set -eu
cd "$(dirname "$0")/.."

die() { echo "mkfeed: $*" >&2; exit 1; }

[ $# -eq 1 ] || die "usage: tools/mkfeed.sh <outdir>"
[ -n "${APK_SIGNING_KEY_FILE:-}" ] || die "APK_SIGNING_KEY_FILE is not set"
[ -r "$APK_SIGNING_KEY_FILE" ] || die "cannot read $APK_SIGNING_KEY_FILE"
repo=${GITHUB_REPOSITORY:-dangreco/uow}
url=${FEED_URL:-https://dangreco.github.io/uow}

out=$1
mkdir -p "$out"
out=$(cd "$out" && pwd)

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cache=${FEED_CACHE:-$tmp/cache}
mkdir -p "$cache"

gh release list --repo "$repo" --limit 200 \
	--json tagName,name,isPrerelease,publishedAt >"$tmp/releases.json"
go run ./cmd/relver feed-plan <"$tmp/releases.json" >"$tmp/plan"
[ -s "$tmp/plan" ] || die "no releases to build a feed from"
cat "$tmp/plan"

# each tag's apks are downloaded once, however many channels use it
for tag in $(awk '{print $2}' "$tmp/plan" | sort -u); do
	gh release download "$tag" --repo "$repo" --pattern '*.apk' --dir "$cache/$tag" --clobber
done

# channel tag -> <channel>/<arch>/ ; the arch is in the file name,
# unifi-openwrt_<apk version>_<arch>.apk, and the apk version ends in -rN
while read -r channel tag; do
	for f in "$cache/$tag"/unifi-openwrt_*.apk; do
		[ -e "$f" ] || die "release $tag has no unifi-openwrt apk"
		name=${f##*/}
		arch=${name#unifi-openwrt_*-r[0-9]*_}
		arch=${arch%.apk}
		[ "$arch" != "$name" ] && [ -n "$arch" ] || die "cannot read the arch from $name"
		mkdir -p "$out/$channel/$arch"
		cp "$f" "$out/$channel/$arch/"
	done
done <"$tmp/plan"

key=$(cd "$(dirname "$APK_SIGNING_KEY_FILE")" && pwd)/$(basename "$APK_SIGNING_KEY_FILE")
for dir in "$out"/*/*/; do
	(
		cd "$dir"
		# the release apks are unsigned: the signed index is what a device trusts
		apk mkndx --allow-untrusted --output packages.adb --sign-key "$key" ./*.apk
	)
done

mkdir -p "$out/keys"
cp packaging/files/etc/apk/keys/uow.pem "$out/keys/uow.pem"

cat >"$out/index.html" <<EOF
<!doctype html>
<meta charset="utf-8">
<title>uow apk feed</title>
<h1>uow apk feed</h1>
<p>Signed apk repositories for <a href="https://github.com/$repo">$repo</a>
(OpenWrt 25.12 and later). Channels: <code>stable</code>, <code>beta</code>,
<code>nightly</code>. Run this on the AP, replacing <code>stable</code> to
follow another channel:</p>
<pre>
wget -O /etc/apk/keys/uow.pem $url/keys/uow.pem
mkdir -p /etc/apk/repositories.d
echo "$url/stable/\$(cat /etc/apk/arch)/packages.adb" &gt; /etc/apk/repositories.d/uow.list
apk update &amp;&amp; apk add unifi-openwrt
</pre>
EOF
