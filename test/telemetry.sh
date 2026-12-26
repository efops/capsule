#!/bin/sh
# Telemetry: each capsule's supervisor records what it does, and `capsule
# metrics` says how it compares with its own past. As root or without:
#   sudo sh test/telemetry.sh /usr/local/bin/capsule
set -eu
CAPSULE=$(realpath "$1")
BUSYBOX=$(command -v busybox)
W=$(mktemp -d -p /var/tmp) # not /tmp: where that is memory, a write never reaches a disk
export CAPSULE_CONFIG="$W/conf" CAPSULE_DATA="$W/data" CAPSULE_RUN="$W/run"
cleanup() {
  set +e
  for id in $("$CAPSULE" ps | grep -E '^(calm|hog|glut|flaky|quiet|scribe)-' | cut -d' ' -f1); do "$CAPSULE" kill "$id"; done
  pkill -P $$ 2>/dev/null; wait
  rm -rf "$W"
}
trap cleanup EXIT
cd "$W"
fail() { echo "FAIL: $1"; exit 1; }
pass() { echo "ok   $1"; }
mkdir -p conf
echo 'every 1s' > conf/telemetry
"$CAPSULE" keygen dev >/dev/null
capsule() { # $1 = name, $2 = script, $3 = limits
  rm -rf "$1"; mkdir -p "$1/rootfs/bin"; cp "$BUSYBOX" "$1/rootfs/bin/busybox"
  for a in sh sleep cat head tr dd true false seq; do ln -s busybox "$1/rootfs/bin/$a"; done
  printf '{"name":"%s","command":["/bin/sh","-c","%s"],"limits":%s}\n' "$1" "$2" "$3" > "$1/capsule.json"
  "$CAPSULE" seal -key dev.key "$1" >/dev/null
}
run() { "$CAPSULE" run -trust "$W/dev.pub" "$1" >/dev/null 2>&1 || true; }
lines() { cat "$CAPSULE_DATA/telemetry/$1/"*.jsonl 2>/dev/null; }

# ---- what is written ----
capsule calm 'sleep 6' '{"memory":"32M","pids":16}'
run calm
[ "$(lines calm | grep -c '"ev":"start"')" = 1 ] && [ "$(lines calm | grep -c '"ev":"exit","exit":0')" = 1 ] || fail "a run is not bracketed by a start and an exit line: $(lines calm)"
pass "a run leaves a start line and an exit line with its status"
n=$(lines calm | grep -vc '"ev"')
[ "$n" -ge 4 ] && [ "$n" -le 7 ] || fail "six seconds at one line a second left $n measurements"
pass "its supervisor wrote a measurement every second while it ran"
lines calm | grep -v '"ev"' | head -1 | grep -q '"mem":[1-9][0-9]*,"lim":33554432,"pids":[1-9]' || fail "a measurement lacks memory, limit or processes: $(lines calm | head -2)"
pass "a measurement carries memory in use, the limit and the number of processes"
for f in "$CAPSULE_DATA/telemetry/calm/"*.jsonl; do # one file a day: a run over midnight UTC leaves two
  [ "$(stat -c %a "$f")" = 600 ] || fail "telemetry is readable by others: $f"
done
pass "the file is the owner's alone"

# ---- what is wrong whatever came before ----
capsule hog 'while true; do true; done' '{"memory":"32M","pids":16,"cpus":0.2}'
run hog & 
sleep 8
"$CAPSULE" kill "$("$CAPSULE" ps | grep '^hog-' | cut -d' ' -f1)"; wait || true
"$CAPSULE" metrics hog > hog.out
grep -q 'held back by its CPU limit' hog.out && pass "a capsule spinning against its CPU limit is reported as throttled" || fail "throttling not reported: $(cat hog.out)"
cpu=$(lines hog | grep -v '"ev"' | sed -n '4s/.*"cpu":\([0-9.]*\).*/\1/p')
case "$cpu" in 0.1*|0.2*) pass "CPU use is measured in cores ($cpu against a limit of 0.2)";; *) fail "CPU of a capsule limited to 0.2 cores read as $cpu";; esac

capsule glut 'sleep 2; head -c 200000000 /dev/zero | tr x y | cat > /dev/shm/big; sleep 2' '{"memory":"24M","pids":16}'
run glut
"$CAPSULE" metrics glut > glut.out
grep -q 'killed it for memory' glut.out && pass "a capsule killed for memory is reported, with the reason" || fail "OOM kill not reported: $(cat glut.out; lines glut | tail -3)"

capsule flaky 'sleep 1; false' '{"memory":"16M","pids":16}'
for i in 1 2 3; do run flaky; done
"$CAPSULE" metrics flaky | grep -q 'ended with an error 3 times' && pass "a capsule that keeps failing is reported" || fail "failures not reported: $("$CAPSULE" metrics flaky)"

# ---- compared with its own past ----
capsule quiet 'sleep 45' '{"memory":"64M","pids":16}'
run quiet
"$CAPSULE" metrics -since 10s quiet > quiet.out
grep -q 'nothing out of the ordinary' quiet.out && pass "a capsule doing what it always does raises nothing" || fail "a steady capsule was called unusual: $(cat quiet.out)"
capsule quiet 'head -c 30000000 /dev/zero > /dev/shm/held; sleep 12' '{"memory":"64M","pids":16}'
run quiet
"$CAPSULE" metrics -since 10s quiet > quiet.out
grep -q 'memory is far above its usual' quiet.out && pass "the same capsule holding far more memory than it ever did is reported" || fail "unusual memory not reported: $(cat quiet.out)"
"$CAPSULE" metrics -since 10s -json quiet | grep -q '"code": "memory-unusual"' && pass "the same is available as JSON, with a code for each note" || fail "JSON lacks the note's code"

# Writing to disk, on a volume: nothing for a while, then as fast as it goes.
scribe() {
  capsule scribe "$1" '{"memory":"64M","pids":16}'
  sed -i 's/}$/,"volumes":[{"name":"pages","path":"\/pages"}]}/' scribe/capsule.json
  "$CAPSULE" seal -key dev.key scribe >/dev/null
}
scribe 'sleep 45'
run scribe
scribe 'while true; do dd if=/dev/zero of=/pages/big bs=1M count=32 conv=fsync 2>/dev/null; done'
run scribe &
sleep 14
"$CAPSULE" metrics -since 10s scribe > scribe.out
"$CAPSULE" kill "$("$CAPSULE" ps | grep '^scribe-' | cut -d' ' -f1)"; wait || true
lines scribe | grep -q '"wb":[1-9]' && pass "what a capsule writes to disk is measured" || fail "no writes were recorded (is the io controller available to this user?): $(lines scribe | tail -2)"
grep -q 'writing to disk is far above its usual' scribe.out && pass "a capsule writing far more than it ever did is reported" || fail "a storm of writes not reported: $(cat scribe.out)"

# ---- the host decides ----
"$CAPSULE" metrics | grep -q '^calm ' && "$CAPSULE" metrics | grep -q '^hog ' && pass "with no name, every capsule the host has telemetry for is listed" || fail "the overview is missing capsules: $("$CAPSULE" metrics)"
echo off > conf/telemetry
rm -rf "$CAPSULE_DATA/telemetry/calm"
run calm
[ ! -e "$CAPSULE_DATA/telemetry/calm" ] && pass "with telemetry off, nothing is written" || fail "telemetry was written although the host turned it off"
echo 'every 5ms' > conf/telemetry
"$CAPSULE" metrics 2>&1 | grep -q 'want .every 10s.' && pass "a setting the host mistyped is an error, not a silent default" || fail "a bad setting was accepted: $("$CAPSULE" metrics 2>&1)"
echo "all telemetry checks passed"
