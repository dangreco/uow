#!/bin/sh
# SPDX-License-Identifier: GPL-2.0-or-later
# Test feed_setup from the init script against a fake root: the apk feed line,
# the auto-update cron line, and when crond is restarted. Plain sh, no root.
# shellcheck disable=SC2329 # the stubs below are called by feed_setup
cd "$(dirname "$0")/../.." || exit 1
init=$PWD/packaging/files/etc/init.d/unifi-openwrt
tmp=$(mktemp -d) || exit 1
trap 'rm -rf "$tmp"' EXIT
fail=0
bad() { echo "FAIL: $*"; fail=1; }

# stand-ins for /lib/functions.sh, config.sh and logger
# the stubs below are called by feed_setup
export CFG_channel CFG_auto_update
config_load() { :; }
config_get() { eval "$1=\${CFG_$3:-\$4}"; }
config_get_bool() { eval "$1=\${CFG_$3:-\$4}"; }
logger() { echo "$*" >> "$tmp/log"; }
cat > "$tmp/cron-init" <<'EOF'
#!/bin/sh
echo "$1" >> "${0%/*}/restarts"
EOF
chmod +x "$tmp/cron-init"
# shellcheck source=/dev/null
. "$init"
type feed_setup >/dev/null 2>&1 || { echo "FAIL: init script has no feed_setup"; exit 1; }

mac=f4:e2:c6:40:6f:32
# expected cron time from the MAC: minute = second-to-last octet % 60,
# hour = 3 + last octet % 2
want_cron() {
	last=${1##*:}; rest=${1%:*}; prev=${rest##*:}
	echo "$(($(printf '%d' "0x$prev") % 60)) $((3 + $(printf '%d' "0x$last") % 2)) * * * /usr/libexec/uow-update"
}
[ "$(want_cron "$mac")" = "51 3 * * * /usr/libexec/uow-update" ] || bad "test's own cron arithmetic"

# fresh root with arch, MAC and the given crontab content ("-" = no crontab)
setup() {
	ROOT=$tmp/root; export ROOT
	rm -rf "$ROOT"
	: > "$tmp/log"; : > "$tmp/restarts"
	mkdir -p "$ROOT/etc/apk" "$ROOT/etc/crontabs" "$ROOT/sys/class/net/br-lan" "$ROOT/lib/apk/packages"
	: > "$ROOT/lib/apk/packages/unifi-openwrt.list"
	echo aarch64_cortex-a53 > "$ROOT/etc/apk/arch"
	echo "$mac" > "$ROOT/sys/class/net/br-lan/address"
	[ "$1" = - ] || printf '%s' "$1" > "$ROOT/etc/crontabs/root"
	CRON_INIT=$tmp/cron-init; export CRON_INIT
	CFG_channel=; CFG_auto_update=
}
list() { cat "$ROOT/etc/apk/repositories.d/uow.list" 2>/dev/null; }
cron() { cat "$ROOT/etc/crontabs/root" 2>/dev/null; }
restarts() { wc -l < "$tmp/restarts" | tr -d ' '; }
logs() { wc -l < "$tmp/log" | tr -d ' '; }
expect() { [ "$2" = "$3" ] || bad "$1: got [$2], want [$3]"; }
url() { echo "https://dangreco.github.io/uow/$1/aarch64_cortex-a53/packages.adb"; }

# beta channel, auto-update on: feed line and cron line, one crond restart
setup ""
CFG_channel=beta; CFG_auto_update=1
feed_setup
expect "beta feed line" "$(list)" "$(url beta)"
expect "cron line" "$(cron)" "$(want_cron "$mac")"
expect "restart after adding" "$(restarts)" 1
feed_setup
expect "cron line unchanged on rerun" "$(cron)" "$(want_cron "$mac")"
expect "no restart when unchanged" "$(restarts)" 1

# other crontab lines survive; a stale uow line (other time) is replaced
setup '0 1 * * * /usr/bin/backup
7 7 * * * /usr/libexec/uow-update
'
CFG_auto_update=1
feed_setup
expect "stale line replaced, others kept" "$(cron)" "0 1 * * * /usr/bin/backup
$(want_cron "$mac")"
expect "restart after replacing" "$(restarts)" 1

# auto_update 0 removes only the uow line and restarts crond
CFG_auto_update=0
feed_setup
expect "line removed, others kept" "$(cron)" "0 1 * * * /usr/bin/backup"
expect "restart after removing" "$(restarts)" 2

# auto_update 0 with nothing to remove: no crontab line, no restart
setup ""
CFG_auto_update=0
feed_setup
expect "no cron line when off" "$(cron)" ""
expect "no restart when nothing changed" "$(restarts)" 0

# unknown channel: stable, one log line; default channel is stable
setup ""
CFG_channel=bogus
feed_setup
expect "bogus channel feed line" "$(list)" "$(url stable)"
expect "bogus channel logged once" "$(logs)" 1
setup ""
feed_setup
expect "default channel" "$(list)" "$(url stable)"
expect "default channel not logged" "$(logs)" 0
setup ""
CFG_channel=nightly
feed_setup
expect "nightly feed line" "$(list)" "$(url nightly)"

# no /etc/apk/arch: no feed line, one log line, cron still handled
setup ""
rm "$ROOT/etc/apk/arch"
CFG_auto_update=1
feed_setup
expect "no feed line without arch" "$(list)" ""
expect "missing arch logged once" "$(logs)" 1
expect "cron line without arch" "$(cron)" "$(want_cron "$mac")"

# not installed by apk (install.sh, opkg): the feed line and the uow cron line
# are removed, other cron lines kept, nothing is added
setup '0 1 * * * /usr/bin/backup
7 7 * * * /usr/libexec/uow-update
'
rm "$ROOT/lib/apk/packages/unifi-openwrt.list"
mkdir -p "$ROOT/etc/apk/repositories.d"
echo stale > "$ROOT/etc/apk/repositories.d/uow.list"
CFG_auto_update=1
feed_setup
expect "no feed line without the apk package" "$(list)" ""
[ ! -e "$ROOT/etc/apk/repositories.d/uow.list" ] || bad "uow.list not removed"
expect "no cron line without the apk package, others kept" "$(cron)" "0 1 * * * /usr/bin/backup"
expect "crond restarted after removing" "$(restarts)" 1
feed_setup
expect "nothing added on rerun" "$(cron)" "0 1 * * * /usr/bin/backup"
expect "no further restart" "$(restarts)" 1

[ "$fail" = 0 ] && echo "feed_setup: ok"
exit "$fail"
