## Packages (OpenWrt 25.12+, apk)

OpenWrt 25.12 and later use apk-tools 3 and `.apk` packages. There are two ways to
get a package: Build it from the prebuilt binaries (quick, no SDK), or build it in
the OpenWrt SDK / add it to a feed.

### Build from the prebuilt binaries

```sh
nix develop                # Go, apk-tools 3 and the other tools; once per shell
tools/build.sh             # cross-compile dist/openwrt/bin/uow-{armv7,aarch64,mipsel,mips,x86_64}
tools/mkapk.sh             # packages for common arches, into dist/apk/
tools/mkapk.sh arm_cortex-a15_neon-vfpv4   # or only the arch(es) you need
```

`tools/mkapk.sh` needs an apk-tools 3 that has `mkpkg` (the `apk` on OpenWrt devices
does not); the dev shell has one. It looks at `$APK`, then
`~/.local/opt/apk-tools/bin/apk`, then `apk` in `PATH`. Without Nix,
`tools/mkapk.sh --get-apk` (x86_64 hosts) downloads Alpine's `apk-tools-static` and
checks it against the Alpine package index before installing it.

Set `VERSION=<semver>` for `tools/build.sh` (stamped into the binary, shown by
`uow -version`) and `SEMVER=<semver>` for `tools/mkapk.sh` (becomes the apk version).

apk installs a package only if its arch is listed in the device's `/etc/apk/arch`, so
there is one package per OpenWrt arch. Find yours with `cat /etc/apk/arch` on the
device. The packages are small (about 3.5 MB); a single package holding every binary
would be about 40 MB, too big for most flash. Arches without a matching binary
(ARMv5/v6, ARM cores without an FPU, mips64, i386) are skipped; use the SDK route for
those.

Output: `dist/apk/unifi-openwrt_<version>_<arch>.apk`. The version comes from `SEMVER`
(or `VERSION`, the apk version itself), else from
`packaging/openwrt/unifi-openwrt/Makefile`.

### Install

Copy the package for your arch to the device, then:

```sh
apk update
apk add --allow-untrusted ./unifi-openwrt_*.apk
```

`--allow-untrusted` is needed because the package is not signed with a key in
`/etc/apk/keys`. apk installs the dependencies (`hostapd-utils`, `kmod-nft-bridge`, `kmod-veth`,
`iw`, `nftables`) from the OpenWrt repositories, so run `apk update` first.

After installing, the service is installed but does nothing: `option enabled '0'` in
`/etc/config/unifi-openwrt` is the default. To see which UniFi models suit the AP, run:

```sh
uow -ap local -mac "$(cat /sys/class/net/br-lan/address)" -suggest
```

Then turn it on:

```sh
uci set unifi-openwrt.main.model='<code from the list>'
uci set unifi-openwrt.main.inform_url='http://192.168.1.1:8080/inform'   # your controller
uci set unifi-openwrt.main.enabled='1'; uci commit unifi-openwrt
/etc/init.d/unifi-openwrt start
```

and click Adopt in the UniFi controller. Logs: `logread -e uow`.

A full hostapd is recommended (802.11k/v, runtime deny list), but the
package does not require one. Every wpad/hostapd variant, basic or full, provides the
same virtual names, so a dependency could only name one concrete variant. That would
choose the TLS library for you and would conflict with the `wpad-basic-*` that images
ship. If a basic variant is installed, the install script says so. To swap it (Wi-Fi
restarts, so do this over a cable). Removing the basic package stops the `wpad`
service, so enable and start it again after:

```sh
apk del wpad-basic-mbedtls && apk add wpad-mbedtls
/etc/init.d/wpad enable && /etc/init.d/wpad start
```

Optional extras: `usteer` (band steering), `alsa-utils` (Locate beep), `snmpd`.

The package keeps `/etc/config/unifi-openwrt` as a conffile. It adds
`/etc/unifi-openwrt/` (adoption state, including the device key) to sysupgrade's keep
list, so an upgraded AP stays adopted.

### Upgrade and remove

```sh
apk add --allow-untrusted ./unifi-openwrt_<newer>.apk   # upgrade; a running daemon restarts
apk del unifi-openwrt                                    # stops and disables the service
rm -rf /etc/unifi-openwrt                                # optional: forget the adoption state
```

Removing the package leaves the Wi-Fi settings the controller applied in
`/etc/config/wireless` as they are. Forget the device in the UniFi controller too.

If unifi-openwrt was installed earlier with `dist/openwrt/install.sh`, the package
takes over `/usr/bin/uow` and `/etc/init.d/unifi-openwrt`. apk protects files under
`/etc`, so an existing `/etc/config/unifi-openwrt` that differs from the packaged one is
kept, and the package's version is saved next to it as `.apk-new`.

### The apk feed

Every release is published as a signed apk repository on GitHub Pages,
`https://dangreco.github.io/uow/`, rebuilt by `tools/mkfeed.sh` (the `feed`
workflow) from the GitHub Releases after each stable, beta and nightly release:

```
<channel>/<arch>/unifi-openwrt_<version>_<arch>.apk
<channel>/<arch>/packages.adb      the signed index
keys/uow.pem                       the public key
index.html                         the bootstrap commands
```

`<channel>` is `stable`, `beta` or `nightly`; `<arch>` is an OpenWrt arch as in
`/etc/apk/arch` (the ten that `tools/mkapk.sh` builds, for example
`aarch64_cortex-a53`). An AP's repository line is
`https://dangreco.github.io/uow/<channel>/<arch>/packages.adb`. To add it by hand
(the package writes this line itself once installed, see below):

```sh
wget -O /etc/apk/keys/uow.pem https://dangreco.github.io/uow/keys/uow.pem
mkdir -p /etc/apk/repositories.d
echo "https://dangreco.github.io/uow/beta/$(cat /etc/apk/arch)/packages.adb" > /etc/apk/repositories.d/uow.list
apk update && apk add unifi-openwrt
uci set unifi-openwrt.main.channel='beta'   # the package would otherwise rewrite the line to stable
uci commit unifi-openwrt && /etc/init.d/unifi-openwrt restart
```

Each channel keeps the last 5 versions, so an AP can still reinstall the version it
had after newer ones appeared. A release that has no `unifi-openwrt` apk attached
is left out of the feed with a warning. A channel without a release (`stable`, until
the first stable release) still has a signed, empty index for every arch, so
`apk update` works on it; it just offers nothing. Until then an AP follows `beta`.

#### Signing

The index (`packages.adb`) is signed with an ECDSA P-256 key, the same kind as
OpenWrt 25.12's own package key. The apks in the releases are unsigned; a device
trusts the signed index, which carries their checksums. The public half is
`packaging/files/etc/apk/keys/uow.pem`: The package installs it as
`/etc/apk/keys/uow.pem` (the installer bundle does too) and the feed serves it at
`keys/uow.pem`. The private half is the repository secret `APK_SIGNING_KEY`, used
only by the `feed` workflow, and is never in the repository.

#### Channels

| Channel | Holds | Reached by |
|---|---|---|
| `stable` | Stable releases | Promoting a beta to `main`, then the stable release |
| `beta` | Betas and stable releases | Merging release-please's beta pull request on `dev` |
| `nightly` | The nightly build, betas and stable releases | The nightly workflow, from `dev` |

A channel lists the newest versions of everything below it, so an AP on a faster
channel is never behind one on a slower channel.

- **Beta**: release-please keeps a beta pull request open on `dev`. Merging it
  creates the tag `vX.Y.Z-beta.N` and a GitHub pre-release; the release workflow
  builds the binaries, one apk per arch and the installer bundle, attaches them with
  `SHA256SUMS`, and the feed is rebuilt.
- **Stable**: the Promote workflow opens a pull request from `release/vX.Y.Z`
  (cut at a beta tag) into `main`. Merging it lets release-please open the stable
  release pull request on `main`; merging that creates the tag `vX.Y.Z`, builds and
  publishes the same way, and rebuilds the feed. A sync pull request then brings
  `main` back into `dev`.
- **Nightly**: every day at 07:00 UTC, when `dev` changed since the last build, the
  rolling `nightly` pre-release is updated with a new build and the feed is rebuilt.
  The release keeps the files of its last 5 builds. Its apk versions sort above the
  release they are based on and below the next beta or stable release.

Apk versions are the release version with `-beta.N` written `_betaN`, a revision
`-r1`, and `_p<YYYYMMDDHHMM>` for a nightly: `0.4.0_beta1-r1`,
`0.4.0_beta1_p202612110700-r1`. `apk policy unifi-openwrt` lists what the feed offers.

### Update and rollback

The package's init script (`/etc/init.d/unifi-openwrt`) keeps two things in line
with `/etc/config/unifi-openwrt` every time the service starts or is reloaded,
also while the daemon is disabled, and only when the package was installed by apk
(the package ships `/lib/apk/packages/unifi-openwrt.list`; an install by
`install.sh` has none, and the init script then removes both items below):

- `/etc/apk/repositories.d/uow.list` holds the feed line for `option channel`
  (`stable`, `beta` or `nightly`; anything else is logged and treated as `stable`)
  and the AP's arch. Removing the package removes the file.
- With `option auto_update '1'` (the default), root's crontab has the line
  `<minute> <hour> * * * /usr/libexec/uow-update`. The hour is 3 or 4 (the last
  byte of the `br-lan` MAC is even or odd), the minute is the second-to-last byte
  modulo 60, in the AP's time zone. With `'0'` the line is removed. Removing the
  package removes it too.

After changing either option, run `/etc/init.d/unifi-openwrt restart`.

`/usr/libexec/uow-update` does the following, and logs each step to the system log
under the tag `uow-update` (`logread -e uow-update`):

1. Exits when `auto_update` is off, or when another run holds its lock.
2. Runs `apk update`, then reads `apk policy unifi-openwrt`. If no repository
   offers a version newer than the installed one, it logs `up to date` and stops.
   It also stops if the offered version failed its health check before (see
   below), or if the installed version is no longer in the feed, because the
   rollback needs it (then run `apk add -u unifi-openwrt` once by hand).
3. Upgrades with `apk upgrade unifi-openwrt`, which leaves the AP's other
   packages alone unless the new version needs a newer one. Before that,
   `apk add unifi-openwrt` drops a version pinned in `/etc/apk/world` (a
   rollback or `apk add unifi-openwrt=<version>` leaves one). If the installed
   version is unchanged afterwards, it logs that and exits with an error. The
   package's upgrade script restarts a running daemon.
4. Watches the new daemon, when it is enabled and was running before the upgrade
   (otherwise a successful install is enough). It is healthy when its process is
   still the same 60 seconds after the upgrade and 10 minutes after it (it did not
   die or get respawned), and, if it had informed the controller within the 10
   minutes before the upgrade, when it has informed again since (the daemon writes
   the time of each successful inform to `/var/run/uow/last-inform`).
5. If it is unhealthy, it appends the version to `/etc/unifi-openwrt/update-failed`,
   reinstalls the previous version from the feed with
   `apk add unifi-openwrt=<previous>` and logs `rolled back`. A version in that
   file is not tried again; the next newer one is.

The wait times can be changed for a manual run with the environment variables
`UOW_UPDATE_SETTLE` (seconds, default 60) and `UOW_UPDATE_WAIT` (default 600), for
example `UOW_UPDATE_SETTLE=10 UOW_UPDATE_WAIT=90 /usr/libexec/uow-update`. The wait
must be longer than the settle time, because only informs after the settle count;
otherwise the script refuses to run. If `apk` fails to upgrade, or
the rollback itself fails, the script logs it and exits with an error; the version
left installed is the one `apk info unifi-openwrt` shows.

The script only upgrades: Switching the channel to a slower one does not downgrade
the AP. It needs `apk`: On opkg systems (installer bundle) the init script writes
no cron line, so there are no automatic updates.

### Downgrade by hand

Reinstall any version the channel still lists (`apk policy unifi-openwrt` shows
them):

```sh
apk update
apk add unifi-openwrt=<version>     # for example 0.4.0_beta1-r1
```

This is also the way back after switching `channel` to a slower one: Automatic
updates wait until the installed version is one the channel lists (the rollback
needs it), so install a version the new channel offers once (or
`apk add -u unifi-openwrt` if it offers a newer one).

The next daily update upgrades it again as soon as the channel offers something
newer, so set `uci set unifi-openwrt.main.auto_update='0'` (then `uci commit
unifi-openwrt` and `/etc/init.d/unifi-openwrt restart`) if the older version is
meant to stay.

### OpenWrt SDK or feed

`packaging/openwrt/unifi-openwrt/Makefile` is a standard OpenWrt package Makefile
(`golang-package.mk` from the packages feed; needs golang 1.26, which the
openwrt-25.12 packages feed has). It builds `cmd/uow` for the SDK's target, with the
right `GOARM`/`GOMIPS` for every arch, and makes a signed package when the SDK or
buildroot has signing keys. In the SDK:

```sh
echo "src-link unifi_openwrt $PWD/../unifi-openwrt/packaging/openwrt" >> feeds.conf.default
./scripts/feeds update packages unifi_openwrt
./scripts/feeds install unifi-openwrt
make defconfig
make package/unifi-openwrt/compile V=s
# result: bin/packages/<arch>/unifi_openwrt/unifi-openwrt-<version>.apk
```

By default the Makefile builds the source tree it sits in. Set `UOW_SRC_DIR=` to build
another checkout. For a published feed, switch to the commented `PKG_SOURCE_*` lines.
Its dependencies are `hostapd-utils`, `kmod-nft-bridge` and `kmod-veth`. `iw` and `nftables` come
with default images and are left out, because Kconfig cannot express "iw or iw-full".

## Tested

On one device only (OpenWrt 25.12, `arm_cortex-a15_neon-vfpv4`, apk-tools 3.0.5):
Installing over an install.sh setup (apk takes over `/usr/bin/uow` and the init script,
the existing `/etc/config/unifi-openwrt` is kept and the package default lands in
`unifi-openwrt.apk-new`, the running daemon restarts), `apk del` (service stopped and
disabled, config and `/etc/unifi-openwrt` kept) and reinstalling (service enabled and
started again, adoption kept). The other architectures are built the same way but untested.
The SDK/feed Makefile has not been built yet.
