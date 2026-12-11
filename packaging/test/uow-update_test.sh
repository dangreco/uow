#!/bin/sh
# SPDX-License-Identifier: GPL-2.0-or-later
# Test uow-update against a fake root with stand-ins for apk, logger, sleep,
# pidof, date, uci and flock. A fake clock advances only through the sleep
# stub, which can run a per-call hook (a daemon respawn, an inform). Plain sh
# (or UOW_TEST_SH="busybox sh"), no root, no network.
# shellcheck disable=SC2329,SC2016 # the scenario functions run from the loop at the end; stubs are single-quoted on purpose
cd "$(dirname "$0")/../.." || exit 1
update=$PWD/packaging/files/usr/libexec/uow-update
tmp=$(mktemp -d) || exit 1
trap 'rm -rf "$tmp"' EXIT
fail=0
t=
bad() { echo "FAIL: $t: $*"; fail=1; }
expect() { [ "$2" = "$3" ] || bad "$1: got [$2], want [$3]"; }

mkdir "$tmp/bin"
PATH=$tmp/bin:$PATH
export PATH

# state of the fake AP lives in $W; the fake root is $W/root
cat > "$tmp/bin/date" <<'EOF'
#!/bin/sh
[ "$1" = +%s ] && exec cat "$W/now"
exit 1
EOF
cat > "$tmp/bin/logger" <<'EOF'
#!/bin/sh
echo "$*" >> "$W/log"
EOF
cat > "$tmp/bin/flock" <<'EOF'
#!/bin/sh
[ -f "$W/flock_busy" ] && exit 1
exit 0
EOF
cat > "$tmp/bin/pidof" <<'EOF'
#!/bin/sh
[ "$1" = /usr/bin/uow ] || exit 1
p=$(cat "$W/pid")
[ -n "$p" ] || exit 1
echo "$p"
EOF
cat > "$tmp/bin/uci" <<'EOF'
#!/bin/sh
[ "$1" = -q ] && shift
key=${2##*.}
eval "v=\${UCI_$key-__unset}"
[ "$v" = __unset ] && exit 1
echo "$v"
EOF
cat > "$tmp/bin/sleep" <<'EOF'
#!/bin/sh
n=$(($(cat "$W/nsleep") + 1))
echo "$n" > "$W/nsleep"
echo "$1" >> "$W/sleeps"
echo $(($(cat "$W/now") + $1)) > "$W/now"
[ -f "$W/on_sleep_$n" ] && sh "$W/on_sleep_$n"
exit 0
EOF
cat > "$tmp/bin/apk" <<'EOF'
#!/bin/sh
echo "$*" >> "$W/apk.log"
rank() {
	case $1 in
	0.3.0-r1) echo 1 ;;
	0.3.1-r1) echo 2 ;;
	0.4.0_beta1-r1) echo 3 ;;
	0.4.0-r1) echo 4 ;;
	0.5.0-r1) echo 5 ;;
	esac
}
inst=$(cat "$W/installed")
case $1 in
update)
	[ -f "$W/update_fail" ] && exit 1
	exit 0 ;;
policy)
	echo "unifi-openwrt policy:"
	# like apk 3: one block per source, the installed one lists lib/apk/db/installed
	echo "  $inst:"; echo "    lib/apk/db/installed"
	for v in $(cat "$W/feed"); do
		echo "  $v:"
		echo "    https://example.org/uow/beta/aarch64_cortex-a53/packages.adb"
	done
	exit 0 ;;
version)
	ra=$(rank "$3"); rb=$(rank "$4")
	if [ "$ra" -lt "$rb" ]; then echo "<"; elif [ "$ra" -gt "$rb" ]; then echo ">"; else echo "="; fi
	exit 0 ;;
add)
	# add NAME drops a pinned version from the world; add NAME=V installs and pins V
	case $2 in
	unifi-openwrt) : > "$W/pin" ;;
	unifi-openwrt=*) echo "${2#unifi-openwrt=}" > "$W/installed"; echo "${2#unifi-openwrt=}" > "$W/pin" ;;
	*) exit 1 ;;
	esac
	exit 0 ;;
upgrade)
	[ "$2" = unifi-openwrt ] || exit 1
	[ -f "$W/on_add" ] && sh "$W/on_add"
	[ -f "$W/add_fail" ] && exit 1
	# like apk: a pinned version is kept, and that is not an error
	[ -s "$W/pin" ] || [ -f "$W/upgrade_noop" ] && exit 0
	best=; br=0
	for v in $(cat "$W/feed"); do
		r=$(rank "$v")
		[ "$r" -gt "$br" ] && { best=$v; br=$r; }
	done
	echo "$best" > "$W/installed"
	[ -f "$W/add_partial" ] && exit 1
	exit 0 ;;
esac
exit 1
EOF
chmod +x "$tmp"/bin/*

# fresh AP: 0.3.1-r1 installed, feed offers it and 0.4.0-r1, daemon pid 100 and
# informing 100 s ago, clock at 10000
setup() {
	W=$tmp/w; ROOT=$W/root; export W ROOT
	rm -rf "$W"
	mkdir -p "$ROOT/var/run/uow" "$ROOT/etc/unifi-openwrt"
	echo 10000 > "$W/now"; echo 0 > "$W/nsleep"
	: > "$W/sleeps"; : > "$W/log"; : > "$W/apk.log"; : > "$W/pin"
	echo 0.3.1-r1 > "$W/installed"
	printf '%s\n' 0.3.1-r1 0.4.0-r1 > "$W/feed"
	echo 100 > "$W/pid"
	echo 9900 > "$ROOT/var/run/uow/last-inform"
	unset UCI_auto_update UOW_UPDATE_SETTLE UOW_UPDATE_WAIT
	UCI_enabled=1; export UCI_enabled
}
# shellcheck disable=SC2086 # UOW_TEST_SH may be "busybox sh"
run() { ${UOW_TEST_SH:-sh} "$update"; }
# on_sleep N CMDS: run CMDS (sh) right after the Nth sleep returns
on_sleep() { printf '%s\n' "$2" > "$W/on_sleep_$1"; }
inform='cat "$W/now" > "$ROOT/var/run/uow/last-inform"'
# the apk commands that change things
apk_cmds() { grep -E "^(update|add|upgrade)" "$W/apk.log"; }
last_log() { tail -n 1 "$W/log"; }
failed() { cat "$ROOT/etc/unifi-openwrt/update-failed" 2>/dev/null; }
installed() { cat "$W/installed"; }
sleeps() { tr '\n' ' ' < "$W/sleeps"; }

upgrade_cmds="update
add unifi-openwrt
upgrade unifi-openwrt"
rollback_cmds="$upgrade_cmds
add unifi-openwrt=0.3.1-r1"

# check LABEL APK-COMMANDS FAILED-LIST OUTCOME: the three things every scenario asserts
check() {
	expect "$1: apk commands" "$(apk_cmds)" "$2"
	expect "$1: apk fetch calls" "$(grep -c "^fetch" "$W/apk.log")" 0
	expect "$1: failed list" "$(failed)" "$3"
	expect "$1: outcome" "$(last_log)" "-t uow-update $4"
}
up_ok="upgraded 0.3.1-r1 -> 0.4.0-r1"
rolled="rolled back 0.4.0-r1 -> 0.3.1-r1"

newer_available_healthy() {
	setup
	# the highest version wins, not the last one listed, and a beta is below its release
	printf '%s\n' 0.4.0_beta1-r1 0.4.0-r1 0.3.1-r1 > "$W/feed"
	on_sleep 2 "$inform"
	run; rc=$?
	expect rc "$rc" 0
	check healthy "$upgrade_cmds" "" "$up_ok"
	expect installed "$(installed)" 0.4.0-r1
	expect "watch time" "$(sleeps)" "60 540 "
}

daemon_respawned() {
	setup
	on_sleep 2 "echo 200 > \"\$W/pid\"
$inform"
	run; rc=$?
	expect rc "$rc" 0
	check respawned "$rollback_cmds" "0.4.0-r1" "$rolled"
	expect installed "$(installed)" 0.3.1-r1
}

daemon_down_after_settle() {
	setup
	on_sleep 1 ': > "$W/pid"'
	on_sleep 2 "$inform"
	run
	check "down after settle" "$rollback_cmds" "0.4.0-r1" "$rolled"
}

informed_before_not_after() {
	setup
	run; rc=$?
	expect rc "$rc" 0
	check "no inform after" "$rollback_cmds" "0.4.0-r1" "$rolled"
	expect installed "$(installed)" 0.3.1-r1
}

# the old daemon informs while apk installs; that must not vouch for the new one
old_daemon_informs_during_install() {
	setup
	# the install takes 30 s, and the old daemon informs at the end of it
	printf '%s\n' 'echo $(($(cat "$W/now") + 30)) > "$W/now"' "$inform" > "$W/on_add"
	run
	check "stamp from old daemon" "$rollback_cmds" "0.4.0-r1" "$rolled"
	expect installed "$(installed)" 0.3.1-r1
}

no_inform_before() {
	# no stamp at all
	setup
	rm "$ROOT/var/run/uow/last-inform"
	run
	check "no stamp" "$upgrade_cmds" "" "$up_ok"
	expect "no stamp: installed" "$(installed)" 0.4.0-r1
	# last inform 601 s before the upgrade
	setup
	echo 9399 > "$ROOT/var/run/uow/last-inform"
	run
	check "old stamp" "$upgrade_cmds" "" "$up_ok"
	expect "old stamp: installed" "$(installed)" 0.4.0-r1
}

candidate_in_failed_list() {
	# 0.4.0-r1 was rolled back to 0.3.1-r1, which left 0.3.1-r1 pinned in the
	# world; the feed keeps recent versions, so it still lists the installed one
	setup
	echo 0.4.0-r1 > "$ROOT/etc/unifi-openwrt/update-failed"
	echo 0.3.1-r1 > "$W/pin"
	run; rc=$?
	expect rc "$rc" 0
	check "failed candidate" "update" "0.4.0-r1" "up to date: installed 0.3.1-r1, feed offers 0.4.0-r1"
	expect installed "$(installed)" 0.3.1-r1
	# the feed moves on: the newer version is tried
	: > "$W/apk.log"
	printf '%s\n' 0.3.1-r1 0.4.0-r1 0.5.0-r1 > "$W/feed"
	on_sleep 2 "$inform"
	run
	check "newer than failed" "$upgrade_cmds" "0.4.0-r1" "upgraded 0.3.1-r1 -> 0.5.0-r1"
	expect "installed, newer" "$(installed)" 0.5.0-r1
	expect "pin dropped" "$(cat "$W/pin")" ""
}

installed_newer_than_feed() {
	setup
	echo 0.4.0-r1 > "$W/installed"
	echo 0.3.1-r1 > "$W/feed"
	run; rc=$?
	expect rc "$rc" 0
	check "installed newer" "update" "" "up to date: installed 0.4.0-r1, feed offers 0.3.1-r1"
	expect installed "$(installed)" 0.4.0-r1
}

auto_update_off() {
	setup
	UCI_auto_update=0; export UCI_auto_update
	run; rc=$?
	expect rc "$rc" 0
	check "auto_update off" "" "" "auto_update is off, nothing to do"
	expect "apk calls" "$(cat "$W/apk.log")" ""
	expect installed "$(installed)" 0.3.1-r1
}

# extras beyond the seven scenarios

lock_busy() {
	setup
	: > "$W/flock_busy"
	run; rc=$?
	expect rc "$rc" 0
	check "lock busy" "" "" "another update run is in progress"
	expect "apk calls" "$(cat "$W/apk.log")" ""
}

installed_not_in_feed() {
	setup
	echo 0.3.0-r1 > "$W/installed"
	echo 0.4.0-r1 > "$W/feed"
	run; rc=$?
	expect rc "$rc" 0
	check "not in feed" "update" "" "installed version 0.3.0-r1 is not in the feed: upgrade by hand once (apk add -u unifi-openwrt)"
	expect installed "$(installed)" 0.3.0-r1
}

upgrade_fails() {
	setup
	: > "$W/add_fail"
	run; rc=$?
	expect rc "$rc" 1
	check "upgrade fails" "$upgrade_cmds" "" "apk upgrade unifi-openwrt failed (0.3.1-r1 -> 0.4.0-r1)"
	expect installed "$(installed)" 0.3.1-r1
}

# apk upgrade succeeds but changes nothing: the run must not pass for an upgrade
upgrade_changes_nothing() {
	setup
	: > "$W/upgrade_noop"
	run; rc=$?
	expect rc "$rc" 1
	check "upgrade no-op" "$upgrade_cmds" "" "apk upgrade unifi-openwrt left 0.3.1-r1 installed (feed offers 0.4.0-r1)"
	expect installed "$(installed)" 0.3.1-r1
	expect "no watching" "$(sleeps)" ""
}

# apk exits non-zero after installing the new version (a dependency error)
upgrade_fails_after_install_healthy() {
	setup
	: > "$W/add_partial"
	on_sleep 2 "$inform"
	run; rc=$?
	expect rc "$rc" 0
	check "partial, healthy" "$upgrade_cmds" "" "$up_ok"
	expect installed "$(installed)" 0.4.0-r1
}

upgrade_fails_after_install_unhealthy() {
	setup
	: > "$W/add_partial"
	run
	check "partial, unhealthy" "$rollback_cmds" "0.4.0-r1" "$rolled"
	expect installed "$(installed)" 0.3.1-r1
}

daemon_disabled() {
	setup
	UCI_enabled=0
	: > "$W/pid"
	run; rc=$?
	expect rc "$rc" 0
	check disabled "$upgrade_cmds" "" "$up_ok"
	expect installed "$(installed)" 0.4.0-r1
	expect "no watching" "$(sleeps)" ""
}

# enabled, but the daemon was already down before the update: install success only
daemon_down_before() {
	setup
	: > "$W/pid"
	run; rc=$?
	expect rc "$rc" 0
	check "down before" "$upgrade_cmds" "" "$up_ok"
	expect installed "$(installed)" 0.4.0-r1
	expect "no watching" "$(sleeps)" ""
	grep -qF "the daemon was not running before the update" "$W/log" || bad "down before: not logged"
}

timing_overrides() {
	setup
	UOW_UPDATE_SETTLE=5; UOW_UPDATE_WAIT=20; export UOW_UPDATE_SETTLE UOW_UPDATE_WAIT
	on_sleep 2 "$inform"
	run
	check timing "$upgrade_cmds" "" "$up_ok"
	expect "watch time" "$(sleeps)" "5 15 "
	expect installed "$(installed)" 0.4.0-r1
}

# a wait no longer than the settle leaves no time for an inform: refused up front
wait_not_longer_than_settle() {
	setup
	UOW_UPDATE_SETTLE=60; UOW_UPDATE_WAIT=60; export UOW_UPDATE_SETTLE UOW_UPDATE_WAIT
	run; rc=$?
	expect rc "$rc" 1
	check "wait = settle" "" "" "UOW_UPDATE_WAIT (60) must be a number of seconds larger than UOW_UPDATE_SETTLE (60)"
	expect "apk calls" "$(cat "$W/apk.log")" ""
	expect installed "$(installed)" 0.3.1-r1
}

for t in newer_available_healthy daemon_respawned daemon_down_after_settle \
	informed_before_not_after old_daemon_informs_during_install \
	no_inform_before candidate_in_failed_list \
	installed_newer_than_feed auto_update_off lock_busy installed_not_in_feed \
	upgrade_fails upgrade_changes_nothing upgrade_fails_after_install_healthy \
	upgrade_fails_after_install_unhealthy daemon_disabled daemon_down_before \
	timing_overrides wait_not_longer_than_settle; do
	"$t"
done
t=

[ "$fail" = 0 ] && echo "uow-update: ok"
exit "$fail"
