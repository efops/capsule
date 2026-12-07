#!/bin/sh
# The latency profile: dedicated cores, locked memory, huge pages and a
# network interface of the capsule's own, on a host with at least four cores.
# As root:
#   sudo sh test/latency.sh /usr/local/bin/capsule
# Without root, through the helper, as a member of the capsule group who may
# use sudo (the test writes /etc/capsule/latency and puts back what was there):
#   sg capsule -c "sh test/latency.sh /usr/local/bin/capsule"
# It checks that the profile is applied, not how fast anything is: for that
# see test/bench-latency.sh.
set -eu
CAPSULE=$(realpath "$1")
BUSYBOX=$(command -v busybox)
[ "$(nproc)" -ge 4 ] || { echo "needs at least four cores"; exit 1; }
W=$(mktemp -d)
export CAPSULE_CONFIG="$W/conf" CAPSULE_DATA="$W/data" CAPSULE_RUN="$W/run"
if [ "$(id -u)" = 0 ]; then
  ROOT=1; AS=; RULES="$W/conf/latency"
else
  # Without root the rules are the operator's, in /etc, and the helper applies them.
  ROOT=; AS=sudo; RULES=/etc/capsule/latency
  [ -S /run/capsule-helper.sock ] && [ -w /run/capsule-helper.sock ] || { echo "the helper is not available: install capsule and join the capsule group"; exit 1; }
  sudo -n true 2>/dev/null || { echo "needs sudo, to write $RULES and make a test interface"; exit 1; }
  # Without systemd the helper gives each run its cgroup, with every controller the host has.
  [ ! -d /run/systemd/system ] || grep -qw cpuset "/sys/fs/cgroup/user.slice/user-$(id -u).slice/user@$(id -u).service/cgroup.controllers" || { echo "the cpuset controller is not handed to this user yet: log in again after installing"; exit 1; }
  sudo test -e $RULES && sudo cp -p $RULES "$W/rules.kept"
fi
rules() { if [ -n "$ROOT" ]; then printf '%s\n' "$@" > "$RULES"; else printf '%s\n' "$@" | sudo tee $RULES >/dev/null; fi; }
cleanup() {
  set +e
  for id in $("$CAPSULE" ps | grep -E '^(fast|plain)' | cut -d' ' -f1); do "$CAPSULE" kill "$id"; done
  pkill -P $$ 2>/dev/null; wait
  $AS ip link del lat0 2>/dev/null
  if [ -z "$ROOT" ]; then
    if [ -e "$W/rules.kept" ]; then sudo cp -p "$W/rules.kept" $RULES; else sudo rm -f $RULES; fi
    sudo rm -f "$W/rules.kept"
  fi
  rm -rf "$W"
}
trap cleanup EXIT
cd "$W"
fail() { echo "FAIL: $1"; exit 1; }
pass() { echo "ok   $1"; }
mkdir -p conf
"$CAPSULE" keygen dev >/dev/null
capsule() { # $1 = name, $2 = script, $3 = extra manifest fields
  rm -rf "$1"; mkdir -p "$1/rootfs/bin"; cp "$BUSYBOX" "$1/rootfs/bin/busybox"
  for a in sh cat grep sleep ip mount echo ls tr cut; do ln -s busybox "$1/rootfs/bin/$a"; done
  printf '{"name":"%s","command":["/bin/sh","-c","%s"],"limits":{"memory":"32M","pids":16}%s}\n' "$1" "$2" "${3:-}" > "$1/capsule.json"
  "$CAPSULE" seal -key dev.key "$1" >/dev/null
}
run() { "$CAPSULE" run -trust "$W/dev.pub" "$1" 2>&1; }
ALLOWED='grep Cpus_allowed_list /proc/self/status | tr -dc 0-9,-'

[ -n "$ROOT" ] || sudo rm -f $RULES
capsule fast "$ALLOWED" ',"latency":{"cores":1}'
run fast | grep -q 'has set no cores aside' && pass "dedicated cores are refused on a host that has set none aside" || fail "no latency file: $(run fast)"

rules 'cores 2-3   # kept for latency-critical capsules'
[ "$(run fast)" = 2 ] && pass "a capsule asking for one core is pinned to one of the reserved cores" || fail "pinned to: $(run fast)"
capsule plain "$ALLOWED"
expand() { echo "$1" | tr ',' '\n' | while IFS=- read a b; do seq "$a" "${b:-$a}"; done | tr '\n' ' '; }
case " $(expand "$(run plain)")" in
  " "|*" 2 "*|*" 3 "*) fail "ordinary capsule may use: $(run plain)";;
  " 0 1 "*) pass "an ordinary capsule is kept off every reserved core";;
  *) fail "ordinary capsule may use: $(run plain)";;
esac

capsule fast "$ALLOWED; sleep 30" ',"latency":{"cores":1}'
run fast > one.out & 
for i in 1 2 3 4 5 6 7 8 9 10; do "$CAPSULE" ps | grep -q '^fast-' && break; sleep 0.5; done
capsule fast2 "$ALLOWED" ',"latency":{"cores":1}'
[ "$(run fast2)" = 3 ] && pass "a second one gets a different core: no two share" || fail "second capsule got: $(run fast2), first: $(cat one.out)"
capsule fast3 "$ALLOWED" ',"latency":{"cores":2}'
run fast3 | grep -q '1 of this host.s 2 are free' && pass "a capsule is refused when too few reserved cores are free" || fail "over-asking: $(run fast3)"
id=$("$CAPSULE" ps | grep '^fast-' | cut -d' ' -f1)
CG=$(readlink "$CAPSULE_RUN/$id.cg")
[ "$(cut -d' ' -f1 "$CG/cpu.max")" = max ] && pass "dedicated cores carry no CPU quota: the program is never paused" || fail "cpu.max: $(cat "$CG/cpu.max")"
"$CAPSULE" kill "$id"; wait || true
[ "$(run fast3)" = 2-3 ] && pass "cores are free again when their capsule ends" || fail "after release: $(run fast3)"

capsule fast 'grep locked /proc/self/limits | grep -c unlimited.*unlimited' ',"latency":{"memory_lock":true}'
if [ -z "$ROOT" ]; then
  run fast | grep -q 'does not let capsules run without root lock their memory' && pass "without root, locking memory is refused until the operator allows it" || fail "memory_lock with no leave: $(run fast)"
  rules 'cores 2-3' 'memory_lock'
fi
[ "$(run fast)" = 1 ] && pass "memory_lock lets the program lock all its memory in RAM" || fail "memlock limit: $(run fast)"
capsule plain 'grep locked /proc/self/limits | grep -c unlimited.*unlimited'
[ "$(run plain)" = 1 ] && fail "an ordinary capsule may also lock unlimited memory"
pass "an ordinary capsule keeps the usual limit"

RT='grep -ic max.realtime.priority.*99.*99 /proc/self/limits'
capsule fast "$RT" ',"latency":{"realtime":true}'
if [ -z "$ROOT" ]; then
  run fast | grep -q 'does not let capsules run without root use real-time priority' && pass "without root, real-time priority is refused until the operator allows it" || fail "realtime with no leave: $(run fast)"
  rules 'cores 2-3' 'memory_lock' 'realtime'
fi
[ "$(run fast)" = 1 ] && pass "realtime lets the program give its threads real-time priority" || fail "rtprio limit: $(run fast)"
capsule plain "$RT"
[ "$(run plain)" = 1 ] && fail "an ordinary capsule may also use real-time priority"
pass "an ordinary capsule may not"

capsule fast 'mount | grep -c hugetlbfs' ',"latency":{"hugepages":true}'
if [ -z "$ROOT" ]; then
  run fast | grep -q 'does not let capsules run without root use huge pages' && pass "without root, huge pages are refused until the operator allows them" || fail "hugepages with no leave: $(run fast)"
  rules 'cores 2-3' 'memory_lock' 'realtime' 'hugepages'
fi
[ "$(run fast)" = 1 ] && pass "hugepages gives the capsule the host's huge pages at /dev/hugepages" || fail "hugepages: $(run fast)"
if [ -z "$ROOT" ]; then
  capsule fast ': > /dev/hugepages/probe; ls /dev/hugepages | grep -c probe' ',"latency":{"hugepages":true}'
  [ "$(run fast | tail -1)" = 1 ] && pass "without root, the capsule can make files in its huge pages" || fail "writing huge pages: $(run fast)"
  [ -z "$(sudo sh -c "ls /run/capsule-helper/$(id -u)/hugepages" 2>/dev/null)" ] && pass "the helper's mount is gone when the capsule ends" || fail "a huge page mount was left behind"
fi

$AS ip link add lat0 type dummy
NIC=',"latency":{"nic":{"name":"lat0","address":"10.9.8.7/24","gateway":"10.9.8.1"}}'
if [ -z "$ROOT" ]; then
  capsule fast 'echo hi' "$NIC"
  run fast | grep -q 'does not hand "lat0" to capsules run without root' && pass "without root, an interface the operator has not listed is refused" || fail "nic with no leave: $(run fast)"
  ip link show lat0 >/dev/null 2>&1 || fail "a refused interface left the host"
  rules 'cores 2-3' 'memory_lock' 'realtime' 'hugepages' 'nic lat0 nosuch0'
fi
capsule fast 'ip addr show lat0 | grep -c inet.10.9.8.7/24; ip route | grep -c default.via.10.9.8.1; ip link | grep -c ^[0-9]' ',"latency":{"nic":{"name":"lat0","address":"10.9.8.7/24","gateway":"10.9.8.1"}}'
out=$(run fast | tr '\n' ' ')
[ "$out" = "1 1 2 " ] && pass "a network interface is handed to the capsule, addressed and routed, beside only its loopback" || fail "nic: $out"
ip link show lat0 >/dev/null 2>&1 && pass "the interface is back on the host when the capsule ends" || fail "the interface did not come back"
capsule fast 'sleep 20' ',"latency":{"nic":{"name":"lat0"}}'
run fast >/dev/null &
for i in 1 2 3 4 5 6 7 8 9 10; do "$CAPSULE" ps | grep -q '^fast-' && break; sleep 0.5; done
ip link show lat0 >/dev/null 2>&1 && fail "the host can still see an interface a capsule holds"
pass "while the capsule runs, the host no longer has the interface"
"$CAPSULE" kill "$("$CAPSULE" ps | grep '^fast-' | cut -d' ' -f1)"; wait || true
capsule fast 'echo hi' ',"latency":{"nic":{"name":"nosuch0"}}'
run fast | grep -q 'no network interface nosuch0' && pass "asking for an interface the host does not have is refused" || fail "missing nic: $(run fast)"
if [ -c /dev/net/tun ]; then
  capsule fast 'grep -c /dev/net/tun /proc/self/mountinfo' ',"latency":{"devices":["/dev/net/tun"]}'
  [ "$(run fast)" = 1 ] && pass "a device file the manifest names is there for the capsule to open" || fail "device: $(run fast)"
  capsule plain 'grep -c /dev/net/tun /proc/self/mountinfo'
  [ "$(run plain)" = 0 ] && pass "an ordinary capsule has no such device" || fail "an ordinary capsule has the device"
fi
capsule fast 'echo hi' ',"latency":{"devices":["/dev/nosuchdevice0"]}'
run fast | grep -q 'not a device on this host' && pass "a device the host does not have is refused" || fail "missing device: $(run fast)"
echo "all latency checks passed"
