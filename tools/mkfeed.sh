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
# Needs gh (authenticated: GH_TOKEN), jq, go, apk (apk-tools 3), all in
# `nix develop`. <outdir> must be empty or new.
# Environment: APK_SIGNING_KEY_FILE (the private key, PEM; required),
# GITHUB_REPOSITORY (default dangreco/uow), FEED_URL (default
# https://dangreco.github.io/uow).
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
[ -z "$(ls -A "$out")" ] || die "$out is not empty"
out=$(cd "$out" && pwd)

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# Published releases that carry at least one unifi-openwrt apk, shaped like
# `gh release list --json tagName,name,isPrerelease,publishedAt` (what
# `relver feed-plan` reads). A release published before its build attached the
# files, or whose build failed, would break the download below and so the whole
# deploy; it is skipped with a warning and does not count toward a channel's
# last 5. Drafts are skipped too.
gh api --paginate "repos/$repo/releases?per_page=100" | jq -s 'add // []' >"$tmp/all.json"
jq -r '.[] | select(.draft == false)
	| select(any(.assets[]?; .name | test("^unifi-openwrt_.*[.]apk$")) | not)
	| "mkfeed: warning: release \(.tag_name) has no unifi-openwrt apk, skipped"' "$tmp/all.json" >&2
jq '[.[] | select(.draft == false)
	| select(any(.assets[]?; .name | test("^unifi-openwrt_.*[.]apk$")))
	| {tagName: .tag_name, name: .name, isPrerelease: .prerelease, publishedAt: .published_at}]' \
	"$tmp/all.json" >"$tmp/releases.json"
go run ./cmd/relver feed-plan <"$tmp/releases.json" >"$tmp/plan"
[ -s "$tmp/plan" ] || die "no releases to build a feed from"
cat "$tmp/plan"

# Each tag's apks are downloaded once into a fresh directory, however many
# channels use it. The nightly release holds the apks of its last 5 builds
# (each a distinct version); the plan counts it as one release, and all of its
# apks go into the nightly channel below.
cache=$tmp/dl
mkdir "$cache"
for tag in $(awk '{print $2}' "$tmp/plan" | sort -u); do
	gh release download "$tag" --repo "$repo" --pattern 'unifi-openwrt_*.apk' --dir "$cache/$tag"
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

# A channel without a release (stable, before the first stable release) still
# gets a signed, empty index for every arch the feed has, so `apk update` on an
# AP that follows it succeeds instead of failing on a 404.
for channel in stable beta nightly; do
	for dir in "$out"/*/*/; do
		arch=${dir%/}; arch=${arch##*/}
		mkdir -p "$out/$channel/$arch"
	done
done

key=$(cd "$(dirname "$APK_SIGNING_KEY_FILE")" && pwd)/$(basename "$APK_SIGNING_KEY_FILE")
for dir in "$out"/*/*/; do
	(
		cd "$dir"
		# The release apks are unsigned: the signed index is what a device
		# trusts. The files are named unifi-openwrt_<version>_<arch>.apk, not
		# apk's default ${name}-${version}.apk, so the index must say so. With
		# no apk the index is empty (apk-tools 3 accepts that).
		set -- ./*.apk
		[ -e "$1" ] || set --
		apk mkndx --allow-untrusted --pkgname-spec '${name}_${version}_${arch}.apk' \
			--output packages.adb --sign-key "$key" "$@"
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
(OpenWrt 25.12 and later), one per channel:</p>
<ul>
<li><code>stable</code>: stable releases</li>
<li><code>beta</code>: beta and stable releases</li>
<li><code>nightly</code>: nightly builds, betas and stable releases</li>
</ul>
<p>Run this on the AP. It follows the <code>beta</code> channel, because
<code>stable</code> has no release yet (its index is empty); once there is a
stable release, use <code>stable</code> instead. Setting the channel in the
package's config keeps the feed line in step with it:</p>
<pre>
wget -O /etc/apk/keys/uow.pem $url/keys/uow.pem
mkdir -p /etc/apk/repositories.d
echo "$url/beta/\$(cat /etc/apk/arch)/packages.adb" &gt; /etc/apk/repositories.d/uow.list
apk update &amp;&amp; apk add unifi-openwrt
uci set unifi-openwrt.main.channel='beta'
uci commit unifi-openwrt
/etc/init.d/unifi-openwrt restart
</pre>
EOF

# GitHub Pages sites are limited to 1 GB; stop before the deploy fails.
du -sh "$out"
size=$(du -sm "$out" | cut -f1)
max=${FEED_MAX_MB:-900}
[ "$size" -le "$max" ] || die "the feed is $size MB, over the $max MB limit (GitHub Pages allows 1 GB); keep fewer versions (FeedKeep in internal/release/feed.go)"
