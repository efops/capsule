#!/bin/sh
# A capsule that runs only while it is used: with scale.min 0 and scale.idle
# nothing runs until a connection comes to its published port, that connection
# is held until the capsule answers, and after the idle time it stops again.
#   sudo sh test/idle.sh /usr/local/bin/capsule     with the part where systemd holds the port
#        sh test/idle.sh /usr/local/bin/capsule     all but that
# Needs busybox-static. Takes about a minute.
set -eu
CAPSULE=$(realpath "$1")
BUSYBOX=$(command -v busybox)
W=$(mktemp -d)
chmod 755 "$W"
export CAPSULE_CONFIG="$W/conf" CAPSULE_DATA="$W/data" CAPSULE_RUN="$W/run"
UNIT=capsule-idle-test-$$
cleanup() {
  set +e
  if [ -f "/run/systemd/system/$UNIT.socket" ]; then
    systemctl stop "$UNIT.socket" "$UNIT.service" 2>/dev/null
    rm -f "/run/systemd/system/$UNIT.socket" "/run/systemd/system/$UNIT.service"
    systemctl daemon-reload
    systemctl reset-failed "$UNIT.service" 2>/dev/null
  fi
  pkill -TERM -P $$ 2>/dev/null
  sleep 2
  for id in $("$CAPSULE" ps 2>/dev/null | grep -E '^(lazy|slow|keep)-' | cut -d' ' -f1); do "$CAPSULE" kill "$id" 2>/dev/null; done
  sleep 1
  chmod -R u+rwx "$W" 2>/dev/null; rm -rf "$W" 2>/dev/null
}
trap cleanup EXIT
cd "$W"

fail() { echo "FAIL: $1"; exit 1; }
pass() { echo "ok   $1"; }
replicas() { "$CAPSULE" ps | grep -c "^$1-" || true; }
now() { date +%s%N | cut -c1-13; } # milliseconds

"$CAPSULE" keygen dev >/dev/null
capsule() { # $1 = name, $2 = shell script, $3 = further manifest fields
  rm -rf "$1"; mkdir -p "$1/rootfs/bin"
  cp "$BUSYBOX" "$1/rootfs/bin/busybox"
  for a in sh echo nc sleep cat; do ln -sf busybox "$1/rootfs/bin/$a"; done
  printf '#!/bin/sh\ncat /tmp/id\n' > "$1/rootfs/bin/reply"; chmod 755 "$1/rootfs/bin/reply"
  cat > "$1/capsule.json" <<JSON
{"name":"$1","command":["/bin/sh","-c","$2"]$3}
JSON
  "$CAPSULE" seal -key dev.key "$1" 2>&1
}
SERVE='cat /proc/sys/kernel/random/uuid > /tmp/id; nc -ll -p 8080 -e /bin/reply'
ask() { busybox nc -w "${2:-20}" 127.0.0.1 "$1" 2>/dev/null || echo failed; }

# ---- what the manifest may say ----
capsule bad "$SERVE" ',"publish":[8080],"scale":{"min":0,"max":1}' | grep -q 'min may be 0 with idle' && pass "min 0 with neither idle nor fleet is refused when it is sealed" || fail "min 0 alone was sealed"
capsule bad "$SERVE" ',"publish":[8080],"scale":{"min":1,"max":1,"idle":"5s"}' | grep -q 'idle is when a capsule with min 0 stops' && pass "idle with min above 0 is refused" || fail "idle with min 1 was sealed"
capsule bad "$SERVE" ',"scale":{"min":0,"max":1,"idle":"5s"}' | grep -q 'idle needs a published port' && pass "idle with no port to publish is refused" || fail "idle without publish was sealed"
capsule bad "$SERVE" ',"publish":[8080],"scale":{"min":0,"max":1,"idle":"5s","restart":"never"}' | grep -q 'idle needs restart' && pass "idle with a job's restart rule is refused" || fail "idle with restart never was sealed"

# ---- nothing runs until a connection comes ----
capsule lazy "$SERVE" ',"publish":[8080],"limits":{"memory":"32M","pids":32},"scale":{"min":0,"max":1,"idle":"6s"}' >/dev/null
"$CAPSULE" run -trust dev.pub lazy 2>&1 | grep -q 'none is published' && pass "run without -publish is refused: nothing could ever start it" || fail "idle ran with no published port"
"$CAPSULE" run -trust dev.pub -publish 127.0.0.1:18096:8080 lazy > lazy.out 2>&1 & LAZY=$!
sleep 4
kill -0 $LAZY 2>/dev/null || fail "the run ended: $(cat lazy.out)"
[ "$(replicas lazy)" = 0 ] && grep -q 'nothing is running' lazy.out && pass "started with min 0: nothing is running, and it says so" || fail "replicas at the start: $(replicas lazy): $(cat lazy.out)"

t0=$(now); first=$(ask 18096); t1=$(now)
[ "$first" != failed ] && [ -n "$first" ] || fail "the first connection got no answer: $(cat lazy.out)"
[ "$(replicas lazy)" = 1 ] || fail "after the first connection there are $(replicas lazy) replicas"
pass "the first connection starts the capsule and is held until it answers ($((t1 - t0)) ms)"
t0=$(now); second=$(ask 18096); t1=$(now)
[ "$second" = "$first" ] && pass "the next connection reaches the same running capsule ($((t1 - t0)) ms)" || fail "second answer $second, first $first"

# ---- it stops when nobody has used it for the sealed time ----
sleep 3
[ "$(replicas lazy)" = 1 ] || fail "stopped before the idle time was over: $(cat lazy.out)"
sleep 9
[ "$(replicas lazy)" = 0 ] && grep -q 'no connection for 6s: stopped' lazy.out && pass "after 6s with no connection it stops" || fail "still $(replicas lazy) replicas after the idle time: $(cat lazy.out)"
kill -0 $LAZY 2>/dev/null && pass "what holds the port stays, and says that the next connection starts it" || fail "the run ended when the capsule went idle: $(cat lazy.out)"
third=$(ask 18096)
[ "$third" != failed ] && [ -n "$third" ] && [ "$third" != "$first" ] && [ "$(replicas lazy)" = 1 ] && pass "a later connection starts it again, as a new run" || fail "after idling, a connection got: $third: $(cat lazy.out)"

# ---- a connection that stays open keeps it running ----
# This one answers and then keeps the connection for 14 seconds.
capsule keep "cat /proc/sys/kernel/random/uuid > /tmp/id; nc -ll -p 8080 -e /bin/hold" ',"publish":[8080],"limits":{"memory":"32M","pids":32},"scale":{"min":0,"max":1,"idle":"6s"}' >/dev/null
printf '#!/bin/sh\ncat /tmp/id\nsleep 14\n' > keep/rootfs/bin/hold; chmod 755 keep/rootfs/bin/hold
"$CAPSULE" seal -key dev.key keep >/dev/null
"$CAPSULE" run -trust dev.pub -publish 127.0.0.1:18099:8080 keep > keep.out 2>&1 & KEEP=$!
sleep 2
ask 18099 30 > open.out & OPEN=$!
sleep 11
[ "$(replicas keep)" = 1 ] && pass "an open connection is use: the capsule is not stopped under it" || fail "stopped under an open connection: $(cat keep.out)"
wait $OPEN 2>/dev/null || true
[ -s open.out ] && ! grep -q failed open.out || fail "the held connection got no answer: $(cat open.out)"
sleep 3
[ "$(replicas keep)" = 1 ] || fail "stopped at once when the connection ended, not after the idle time: $(cat keep.out)"
sleep 8
[ "$(replicas keep)" = 0 ] && pass "and it stops once that connection has ended and the idle time has passed" || fail "still running after the open connection ended: $(cat keep.out)"
kill -TERM $KEEP; wait $KEEP 2>/dev/null || true

# ---- several connections at once, with nothing running: one start, all answered ----
for i in 1 2 3 4 5; do ask 18096 > "many.$i" & done
for i in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20; do [ "$(cat many.* 2>/dev/null | wc -l)" -ge 5 ] && break; sleep 1; done
[ "$(cat many.* | sort -u | wc -l)" = 1 ] && ! grep -q failed many.* && [ "$(replicas lazy)" = 1 ] && pass "five connections at once start one replica, and all five are answered" || fail "five at once: $(cat many.* | sort | uniq -c): $(tail -4 lazy.out)"
kill -TERM $LAZY; wait $LAZY 2>/dev/null || true
[ "$(replicas lazy)" = 0 ] || fail "stopping the run left the capsule running"
pass "stopping the run stops the capsule"

# ---- a capsule slow to answer: the connection waits for the program, not only for the start ----
capsule slow "sleep 4; $SERVE" ',"publish":[8080],"limits":{"memory":"32M","pids":32},"scale":{"min":0,"max":1,"idle":"30s"}' >/dev/null
"$CAPSULE" run -trust dev.pub -publish 127.0.0.1:18097:8080 slow > slow.out 2>&1 & SLOW=$!
sleep 2
t0=$(now); got=$(ask 18097); t1=$(now)
[ "$got" != failed ] && [ -n "$got" ] && [ $((t1 - t0)) -ge 3500 ] && pass "a program that takes 4s to listen: the connection is held that long and then answered ($((t1 - t0)) ms)" || fail "slow start: got '$got' after $((t1 - t0)) ms: $(cat slow.out)"
kill -TERM $SLOW; wait $SLOW 2>/dev/null || true

if [ "$(id -u)" != 0 ] || [ ! -d /run/systemd/system ]; then
  echo "all checks passed (run as root on a host with systemd to also check the port held by systemd)"
  exit 0
fi

# ---- systemd holds the port: while the capsule is idle, no process of capsule's exists ----
cat > "/run/systemd/system/$UNIT.socket" <<EOF
[Socket]
ListenStream=127.0.0.1:18098
EOF
cat > "/run/systemd/system/$UNIT.service" <<EOF
[Service]
Environment=CAPSULE_CONFIG=$W/conf CAPSULE_DATA=$W/data CAPSULE_RUN=$W/run
ExecStart=$CAPSULE run -trust $W/dev.pub -publish 127.0.0.1:18098:8080 $W/lazy
KillMode=process
TimeoutStopSec=15
EOF
systemctl daemon-reload
systemctl start "$UNIT.socket" || fail "the socket unit did not start"
sleep 1
[ "$(systemctl is-active "$UNIT.service")" != active ] && [ "$(replicas lazy)" = 0 ] && pass "systemd listens; neither the capsule nor anything of capsule's is running" || fail "the service is $(systemctl is-active "$UNIT.service") before any connection"
t0=$(now); first=$(ask 18098); t1=$(now)
[ "$first" != failed ] && [ -n "$first" ] && [ "$(systemctl is-active "$UNIT.service")" = active ] && [ "$(replicas lazy)" = 1 ] && pass "the first connection starts capsule, which starts the capsule, and is answered ($((t1 - t0)) ms)" || fail "first connection through systemd: '$first', service $(systemctl is-active "$UNIT.service"): $(journalctl -u "$UNIT.service" -n 8 --no-pager 2>&1 | tail -8)"
sleep 13
state=$(systemctl is-active "$UNIT.service" || true)
[ "$state" = inactive ] && [ "$(replicas lazy)" = 0 ] && [ "$(systemctl is-active "$UNIT.socket")" = active ] && pass "idle: the capsule stopped and capsule itself ended cleanly; systemd still listens" || fail "after the idle time the service is $state with $(replicas lazy) replicas: $(journalctl -u "$UNIT.service" -n 8 --no-pager 2>&1 | tail -8)"
again=$(ask 18098)
[ "$again" != failed ] && [ -n "$again" ] && [ "$again" != "$first" ] && pass "the next connection starts it all again" || fail "second start through systemd: '$again': $(journalctl -u "$UNIT.service" -n 8 --no-pager 2>&1 | tail -8)"
systemctl stop "$UNIT.socket" "$UNIT.service"
sleep 1
[ "$(replicas lazy)" = 0 ] || fail "stopping the units left the capsule running"
pass "stopping the units stops the capsule"
echo "all checks passed"
