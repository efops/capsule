#!/bin/sh
# The dashboard, on a host with a capsule really running. As root or without:
#   sudo sh test/dashboard.sh /usr/local/bin/capsule
# What the page does in a browser is checked by test/dashboard.mjs.
set -eu
CAPSULE=$(realpath "$1")
BUSYBOX=$(command -v busybox)
W=$(mktemp -d -p /var/tmp)
export CAPSULE_CONFIG="$W/conf" CAPSULE_DATA="$W/data" CAPSULE_RUN="$W/run"
PORT=$((20000 + $$ % 20000))
cleanup() {
  set +e
  for id in $("$CAPSULE" ps | grep -E '^(busy|brief)-' | cut -d' ' -f1); do "$CAPSULE" kill "$id"; done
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
capsule() { # $1 = name, $2 = script
  mkdir -p "$1/rootfs/bin"; cp "$BUSYBOX" "$1/rootfs/bin/busybox"
  for a in sh sleep true false; do ln -s busybox "$1/rootfs/bin/$a"; done
  printf '{"name":"%s","command":["/bin/sh","-c","%s"],"limits":{"memory":"48M","pids":16,"cpus":0.5}}\n' "$1" "$2" > "$1/capsule.json"
  "$CAPSULE" seal -key dev.key "$1" >/dev/null
}
capsule busy 'while true; do true; done'
capsule brief 'sleep 2; false'
"$CAPSULE" run -trust "$W/dev.pub" brief >/dev/null 2>&1 || true
"$CAPSULE" run -trust "$W/dev.pub" busy >/dev/null 2>&1 &
sleep 5

"$CAPSULE" dashboard -listen 0.0.0.0:$PORT 2>&1 | grep -q 'of this machine alone' && pass "it refuses to listen to anything but this machine" || fail "it would listen on every address"
"$CAPSULE" dashboard -listen 127.0.0.1:$PORT > dash.out 2>&1 &
for i in 1 2 3 4 5 6 7 8 9 10; do grep -q 'key=' dash.out && break; sleep 0.3; done
KEY=$(sed -n 's/.*key=\([0-9a-f]*\).*/\1/p' dash.out)
[ ${#KEY} = 32 ] || fail "it printed no address with a key: $(cat dash.out)"
U="http://127.0.0.1:$PORT"
code() { curl -s -o /dev/null -w '%{http_code}' "$@"; }
get() { curl -s -b "capsule_dashboard=$KEY" "$U$1"; }
[ "$(code "$U/api/overview")" = 403 ] && [ "$(code "$U/")" = 403 ] && [ "$(code "$U/?key=00000000000000000000000000000000")" = 403 ] && pass "without this run's key nothing is answered" || fail "the dashboard answered without its key"
[ "$(code -b "capsule_dashboard=$KEY" -H "Host: elsewhere.example:$PORT" "$U/api/overview")" = 403 ] && pass "it does not answer under another name than this machine's" || fail "it answered a request made under another name"
[ "$(code -b "capsule_dashboard=$KEY" -X POST "$U/api/overview")" = 405 ] && pass "it only reads" || fail "it accepted something other than a read"
[ "$(code "$U/?key=$KEY")" = 303 ] && get / | grep -q '<title>capsule dashboard</title>' && pass "with the key, the page is served" || fail "the page was not served with the key"

out=$(get '/api/overview?since=600')
echo "$out" | grep -q '"name":"busy","running":true' || fail "a running capsule is not shown as running: $out"
cpu=$(echo "$out" | sed -n 's/.*"name":"busy","running":true,"last":[0-9]*,"cpu":\([0-9.]*\).*/\1/p')
case "$cpu" in 0.3*|0.4*|0.5*) pass "a capsule spinning against a limit of half a core is shown using $cpu cores now";; *) fail "its CPU now reads $cpu: $out";; esac
echo "$out" | grep -q '"name":"brief","running":false' && pass "a capsule that ended is shown as stopped" || fail "an ended capsule is not shown as stopped: $out"
echo "$out" | grep -q '"code":"throttled"' && pass "the notes of capsule metrics are there" || fail "no note for a capsule held back by its limit: $out"
out=$(get '/api/capsule?name=brief&since=600')
echo "$out" | grep -q '"event":"exit","exit":1' && echo "$out" | grep -q '"record":\[{' && pass "a capsule's exits and the host's record of it are shown" || fail "exits or record missing: $(echo "$out" | cut -c1-400)"
[ "$(code -b "capsule_dashboard=$KEY" "$U/api/capsule?name=../../etc/passwd")" = 404 ] && pass "a name that is no capsule's is not looked up" || fail "an invalid name was accepted"
before=$(find "$CAPSULE_DATA" "$CAPSULE_CONFIG" -type f | sort | grep -v telemetry/busy); get '/api/overview' >/dev/null
[ "$(find "$CAPSULE_DATA" "$CAPSULE_CONFIG" -type f | sort | grep -v telemetry/busy)" = "$before" ] && pass "looking writes nothing" || fail "the dashboard wrote something"
pkill -P $$ -f "dashboard -listen" || true; sleep 0.5
[ "$(code "$U/" || true)" = 000 ] && pass "ended, it is gone" || fail "something still answers on its port"
echo "all dashboard checks passed"
