#!/bin/sh
# What a host has, and what a fleet does with it: a tissue places a cell that
# asks for GPUs only on a host that has said it has them, and `capsule
# inspect -fleet` says beforehand which hosts would run a release. As root:
#   sudo sh test/placement.sh /usr/local/bin/capsule
# Without root (it uses sudo to make the stand-in device files and remove them):
#   sh test/placement.sh /usr/local/bin/capsule
# Three hosts are played on one machine, each with its own settings and
# data, sharing a ledger. Host b has two GPUs, stood in for by a folder as in
# test/gpu.sh; a and c have none. Needs busybox-static and python3.
set -eu
CAPSULE=$(realpath "$1")
BUSYBOX=$(command -v busybox)
W=$(mktemp -d /tmp/capsule-placement.XXXXXX)
chmod 755 "$W"
USERFLAG=--user
[ "$(id -u)" = 0 ] && USERFLAG=
if [ "$(id -u)" = 0 ]; then AS=; else AS=sudo; sudo -n true 2>/dev/null || { echo "needs sudo, to make the stand-in device files"; exit 1; }; fi
on() { # $1 = host, the rest = a capsule command; only b sees the stand-in GPUs
  h=$1; shift
  if [ "$h" = b ]; then env CAPSULE_CONFIG="$W/$h/conf" CAPSULE_DATA="$W/$h/data" CAPSULE_RUN="$W/$h/run" CAPSULE_GPU_ROOT="$W/gpus" "$CAPSULE" "$@"
  else env CAPSULE_CONFIG="$W/$h/conf" CAPSULE_DATA="$W/$h/data" CAPSULE_RUN="$W/$h/run" "$CAPSULE" "$@"; fi
}
oper() { env CAPSULE_CONFIG="$W/oper/conf" CAPSULE_DATA="$W/oper/data" "$CAPSULE" "$@"; }
cleanup() {
  set +e
  if [ -d /run/systemd/system ]; then systemctl $USERFLAG stop 'capsule-cell-*-????????.service' 2>/dev/null
  else for h in a b c; do on $h __units stop >/dev/null 2>&1; done; fi
  for h in a b c; do for id in $(on $h ps 2>/dev/null | tail -n +2 | cut -d' ' -f1); do on $h kill "$id"; done; done
  sleep 1
  $AS umount "$W/gpus/dev" 2>/dev/null; $AS rm -rf "$W/gpus/dev"
  rm -rf "$W"
}
trap cleanup EXIT
cd "$W"
fail() {
  echo "FAIL: $1"; oper tissue status 2>&1 | sed 's/^/  /'
  for h in a b c; do echo "  host $h runs: $(on $h ps 2>/dev/null | tail -n +2 | cut -d' ' -f1 | tr '\n' ' ')"; done
  tail -n 15 tend.log 2>/dev/null | sed 's/^/  tend: /'
  exit 1
}
pass() { echo "ok   $1"; }

# ---- the stand-in GPUs of host b: driver 999.1, two of them ----
V=999.1
LIB=$(ls /usr/lib/*/libz.so.1 /usr/lib64/libz.so.1 /lib/*/libz.so.1 /lib64/libz.so.1 /lib/libz.so.1 /usr/lib/libz.so.1 2>/dev/null | head -n 1 || true)
[ -n "$LIB" ] || LIB=$(ls /usr/lib/*/libc.so.6 /usr/lib64/libc.so.6 /lib/*/libc.so.6 /lib64/libc.so.6 /lib/ld-musl-*.so.1 2>/dev/null | head -n 1)
[ -n "$LIB" ] || { echo "found no shared library on this host to stand in for the driver's"; exit 1; }
mkdir -p gpus/sys/module/nvidia gpus/usr/lib64 gpus/dev
echo $V > gpus/sys/module/nvidia/version
n=0
for bus in ffff:41:00.0 ffff:01:00.0; do
  mkdir -p "gpus/proc/driver/nvidia/gpus/$bus"
  printf 'Model: \t\t Stand-in %s\nGPU UUID: \t GPU-0000000%s-aaaa-bbbb-cccc-000000000000\nBus Location: \t %s\nDevice Minor: \t %s\n' "$n" "$n" "$bus" "$n" > "gpus/proc/driver/nvidia/gpus/$bus/information"
  n=$((n + 1))
done
cp "$LIB" "gpus/usr/lib64/libcuda.so.$V"
$AS mount -t tmpfs -o mode=755 tmpfs "$W/gpus/dev"
for d in nvidiactl nvidia-uvm nvidia0 nvidia1; do $AS mknod -m 666 "$W/gpus/dev/$d" c 1 3; done

for k in dev op other; do "$CAPSULE" keygen $k >/dev/null; done
mkdir -p ledger oper/conf
echo "file://$W/ledger" > oper/conf/ledger
oper ledger init >/dev/null
for h in a b c d; do
  mkdir -p $h/conf/trust.d $h/conf/operators.d
  cp dev.pub $h/conf/trust.d/; cp op.pub $h/conf/operators.d/
  echo "file://$W/ledger" > $h/conf/ledger
  on $h host -export > $h.host
done
for h in a b c d; do for o in a b c d oper; do
  mkdir -p $o/conf/shared.d
  on $h host -secret > $o/conf/shared.d/$h.secret 2>/dev/null || rm -f $o/conf/shared.d/$h.secret
  cp $h.host $o/conf/shared.d/$h.host
done; done

release() { # $1 = name, $2 = extra manifest fields, $3 = a marker to tell releases apart
  rm -rf "src/$1"; mkdir -p "src/$1/rootfs/bin"
  cp "$BUSYBOX" "src/$1/rootfs/bin/busybox"; ln -s busybox "src/$1/rootfs/bin/sleep"
  echo "${3:-1}" > "src/$1/rootfs/release"
  printf '{"name":"%s","command":["/bin/sleep","3600"]%s,"limits":{"memory":"32M","pids":32}}\n' "$1" "${2:-}" > "src/$1/capsule.json"
  "$CAPSULE" seal -key dev.key "src/$1" >/dev/null
  oper publish -key dev.key -trust dev.pub "src/$1" >/dev/null
}
release web
release llm ',"gpus":{"count":1}'

count() { n=0; for h in a b c; do n=$((n + $(on $h ps 2>/dev/null | grep -c "^$1-" || true))); done; echo $n; }
where() { for h in a b c; do on $h ps 2>/dev/null | grep -q "^$1-" && printf '%s ' $h; done; true; }
tend() { for h in "$@"; do on $h tend 2>>tend.log & done; wait; }
until_true() { hosts=$1; shift; for i in $(seq 1 30); do tend $hosts; if "$@"; then return 0; fi; sleep 1; done; return 1; }
short() { python3 -c "import json,base64,sys; print(base64.b64decode(json.load(open(sys.argv[1]))['id']).hex()[:8])" "$1.host"; }

# ---- what a host says of itself ----
out=$(on b host -facts)
echo "$out" | grep -q "^gpus *2, nvidia driver $V" && pass "a host with GPUs says how many it has and of which driver" || fail "host -facts on b: $out"
echo "$out" | grep -q "^trusts *1 key" && pass "and which keys it trusts" || fail "host -facts on b: $out"
on a host -facts | grep -q '^gpus *none' && pass "a host without a GPU says so" || fail "host -facts on a: $(on a host -facts)"
on b host -facts -json | python3 -c "import json,sys; f=json.load(sys.stdin); assert len(f['gpus']['devices'])==2 and f['host'] and 'signature' not in f, f" \
  && pass "the same as data" || fail "host -facts -json"

# ---- the tissue places by it ----
cat > tissue.json <<JSON
{"name":"prod","lease":4,
 "cells":{"web":{"root":true,"min":3},"llm":{"root":true,"standby":"warm"}},
 "hosts":[{"file":"a.host"},{"file":"b.host"},{"file":"c.host"}]}
JSON
out=$(oper tissue -key op.key tissue.json 2>&1)
echo "$out" | grep -q 'llm asks for GPUs.*no host of the tissue has said it has them' && pass "before any host has spoken, publishing the tissue warns that the GPU cell will wait" || fail "publish: $out"
settled() { [ "$(count web)" = 3 ] && [ "$(count llm)" = 1 ]; }
until_true "a b c" settled || fail "did not converge: web $(count web), llm $(count llm)"
[ "$(ls ledger/hosts | wc -l)" = 3 ] && pass "each host put what it has in the ledger when it tended the tissue" || fail "ledger/hosts: $(ls ledger/hosts 2>&1)"
[ "$(where llm)" = "b " ] && pass "the cell that asks for a GPU runs on the host that has them" || fail "llm is on: $(where llm)"
[ "$(where web | wc -w)" = 3 ] && pass "a cell that asks for none goes to every host, as before" || fail "web is on: $(where web)"
status=$(oper tissue status)
echo "$status" | grep '^llm ' | grep -q ' warm' && fail "a host without a GPU stands by for the GPU cell: $status" || pass "no host without a GPU stands by for it"
out=$(oper tissue -key op.key tissue.json 2>&1)
echo "$out" | grep -q 'asks for GPUs' && fail "the warning is still given though host b has spoken: $out" || pass "once a host has said it has GPUs, publishing warns of nothing"

# ---- would this fleet run it? ----
A=$(short a); B=$(short b); C=$(short c)
out=$(oper inspect -fleet tissue src/web) && pass "every host of the tissue would run a plain release: exit status 0" || fail "inspect -fleet web: $out"
[ "$(echo "$out" | grep -c '^host .*would run it')" = 3 ] || fail "inspect -fleet web: $out"
oper inspect -fleet tissue -max-age 1h src/web >/dev/null && pass "with -max-age, hosts that spoke within it are gone by" || fail "inspect -fleet -max-age 1h: $(oper inspect -fleet tissue -max-age 1h src/web)"
sleep 2
set +e; out=$(oper inspect -fleet tissue -max-age 1s src/web); code=$?; set -e
[ "$code" = 1 ] && [ "$(echo "$out" | grep -c 'cannot tell: what it said of itself is .* old, and -max-age allows 1s')" = 3 ] && pass "a host whose word is older than -max-age is not gone by, and the exit status is 1" || fail "inspect -fleet -max-age 1s exit $code: $out"
oper inspect -max-age 1m src/web >/dev/null 2>&1 && fail "-max-age without -fleet was taken" || pass "-max-age without -fleet is refused"
set +e; out=$(oper inspect -fleet tissue src/llm); code=$?; set -e
[ "$code" = 1 ] && pass "one host that would refuse makes the exit status 1" || fail "inspect -fleet llm exit $code: $out"
echo "$out" | grep "^host *$B" | grep -q 'would run it' && pass "the host with the GPUs would run the GPU release" || fail "inspect -fleet llm: $out"
[ "$(echo "$out" | grep -c 'would refuse: gpus: the host has no NVIDIA GPU')" = 2 ] && pass "the two without are named, with the reason" || fail "inspect -fleet llm: $out"
echo "$out" | grep -q 'A forecast' && pass "it says that it is a forecast, and what it does not reckon with" || fail "inspect -fleet llm: $out"
oper inspect -fleet a.host -fleet b.host -json src/llm > forecast.json || true
python3 - <<'PY' && pass "the same as data, for hosts named by their files" || fail "inspect -fleet -json: $(cat forecast.json)"
import json
f = json.load(open("forecast.json"))
v = {h["label"]: h for h in f["hosts"]}
assert f["name"] == "llm" and f["seal"].startswith("sha256:") and len(f["hosts"]) == 2, f
assert v["a.host"]["verdict"] == "refuse" and "no NVIDIA GPU" in v["a.host"]["reason"], v
assert v["b.host"]["verdict"] == "run" and v["b.host"]["said"], v
assert 0 <= v["b.host"]["age"] < 600, v
PY
set +e; out=$(oper inspect -fleet d.host src/web); code=$?; set -e
[ "$code" = 1 ] && echo "$out" | grep -q 'cannot tell: it has said nothing of itself in this ledger' && pass "a host that has said nothing is not guessed at" || fail "inspect -fleet d: $out"

# Each host's own settings decide, and each is told with its reason.
cp other.pub a/conf/trust.d/; rm a/conf/trust.d/dev.pub
mkdir -p c/conf/policy.d; echo 'capsule: limits: cpus: number' > c/conf/policy.d/cpus.cue
SEAL=$(oper inspect -trust dev.pub src/web | grep '^seal' | tr -s ' ' | cut -d' ' -f2)
echo "$SEAL" >> b/conf/revoked
rm -f a/data/facts-said b/data/facts-said c/data/facts-said # as if a minute had passed
tend a b c
set +e; out=$(oper inspect -fleet tissue src/web); code=$?; set -e
echo "$out" | grep "^host *$A" | grep -q 'would refuse: sealed by a key this host does not trust' && pass "a host that does not trust the signer" || fail "forecast for a: $out"
echo "$out" | grep "^host *$B" | grep -q 'would refuse: this seal has been revoked' && pass "a host that has revoked the seal" || fail "forecast for b: $out"
echo "$out" | grep "^host *$C" | grep -q 'would refuse: host rule cpus.cue does not allow it' && pass "a host whose own rule forbids it" || fail "forecast for c: $out"
# The forecast is the host's own answer: each host says the same of itself.
for h in a b c; do
  mine=$(on $h inspect src/web | grep '^this host' | sed 's/^this host *//')
  theirs=$(echo "$out" | grep "^host *$(short $h)" | sed 's/^host *[0-9a-f]* *//')
  [ "$(echo "$mine" | cut -c1-40)" = "$(echo "$theirs" | cut -c1-40)" ] || fail "host $h says of itself \"$mine\", the forecast says \"$theirs\""
done
pass "what the forecast says of each host is what that host says of itself"
cp dev.pub a/conf/trust.d/; rm a/conf/trust.d/other.pub c/conf/policy.d/cpus.cue; sed -i "\|$SEAL|d" b/conf/revoked
rm -f a/data/facts-said b/data/facts-said c/data/facts-said
tend a b c
oper inspect -fleet tissue src/web >/dev/null && pass "with the settings put back, every host would run it again" || fail "after putting the settings back: $(oper inspect -fleet tissue src/web)"

# ---- what a release changes ----
cp -r src/llm older
release llm ',"gpus":{"count":2,"driver":"999"},"network":"mesh","mesh":{"peers":[{"name":"web","out":[80]}]}' 2
out=$(oper inspect -against older src/llm)
echo "$out" | grep -q 'gpus.count *1 -> 2' && echo "$out" | grep -q 'gpus.driver *(not set) -> 999' && echo "$out" | grep -q 'network *(not set) -> mesh' \
  && pass "inspect -against says what changed between two releases in what a host decides by" || fail "inspect -against: $out"
oper inspect -against src/llm src/llm | grep -q 'the same capsule' && pass "and that nothing did, of a capsule held against itself" || fail "inspect -against itself"
oper inspect -against older -json src/llm | python3 -c "import json,sys; c={x['field']:x for x in json.load(sys.stdin)['changes']}; assert c['gpus.count']['old']=='1' and c['gpus.count']['new']=='2', c" \
  && pass "the same as data" || fail "inspect -against -json"
moved() { [ "$(oper tissue status | grep '^llm ' | grep -c ' current ')" = 1 ] && settled; }
until_true "a b c" moved && [ "$(where llm)" = "b " ] && pass "the new release, which asks for both GPUs, went out on the same host" || fail "the new release of llm: $(where llm)"

# ---- the host with the GPUs goes away ----
for id in $(on b ps | grep '^llm-' | cut -d' ' -f1); do on b kill "$id"; done
if [ -d /run/systemd/system ]; then systemctl $USERFLAG stop 'capsule-cell-llm-????????.service' 2>/dev/null || true; else on b __units stop >/dev/null 2>&1 || true; fi
lapsed() { oper tissue status | grep '^llm ' | grep -q -e lapsed -e vacant; }
until_true "a c" lapsed || fail "the lease of llm did not lapse with its host gone"
for i in 1 2 3 4 5 6; do tend a c; sleep 1; done
[ "$(count llm)" = 0 ] && pass "with its only host gone, the GPU cell is not started anywhere else" || fail "llm runs on: $(where llm)"
status=$(oper tissue status)
echo "$status" | grep -q 'waiting: llm slot 0 has no host to go to now' && pass "status says the cell is waiting" || fail "status: $status"
echo "$status" | grep -A3 '^waiting: llm' | grep "$B" | grep -q 'silent' && [ "$(echo "$status" | grep -A3 '^waiting: llm' | grep -c 'the host has no NVIDIA GPU')" = 2 ] \
  && pass "and why each host was passed over" || fail "status: $status"
[ "$(on a ps | grep -c '^web-')" = 1 ] && [ "$(on c ps | grep -c '^web-')" = 1 ] && pass "the cells of the other hosts are not disturbed by it" || fail "web on a and c"
back() { [ "$(where llm)" = "b " ]; }
until_true "a b c" back && pass "when the host comes back, the cell is started on it again: it waited, and did not fail" || fail "llm did not come back on b"

# ---- an order nobody answers ----
set +e; out=$(oper order -key op.key -host d.host -wait 2s ps 2>&1); set -e
echo "$out" | grep -q 'no answer yet (the host has said nothing in this ledger' && pass "an order to a host that is not looking says that the host has said nothing" || fail "order to d: $out"
on d orders 2>/dev/null || true
[ "$(ls ledger/hosts | wc -l)" = 4 ] && pass "a host that looks for orders says what it has, whether or not it follows a tissue" || fail "ledger/hosts after d looked: $(ls ledger/hosts)"
for h in a b c; do on $h log >/dev/null 2>&1 || fail "the record of host $h does not verify"; done
pass "every host's record is intact"
echo "all placement checks passed"
