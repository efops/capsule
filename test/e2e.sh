#!/bin/sh
# The whole path a user takes, on a Linux host with systemd or OpenRC and internet access:
#   sudo sh test/e2e.sh /usr/local/bin/capsule
# Builds a capsule from a real distribution rootfs, runs it, then runs it as a
# service that is published on a host port and restarted when it exits.
# It installs a test key, app and unit under /etc and /var/lib and removes
# them again, so run it on a test machine.
set -eu
CAPSULE=$(realpath "$1")
REPO=$(dirname "$(dirname "$(realpath "$0")")")
case $(uname -m) in aarch64) ARCH=aarch64 ;; *) ARCH=x86_64 ;; esac
ALPINE=https://dl-cdn.alpinelinux.org/alpine/v3.20/releases/$ARCH/alpine-minirootfs-3.20.3-$ARCH.tar.gz
# One capsule as a service, by whichever service manager this host has.
if command -v systemctl >/dev/null 2>&1; then
  svc_start() { systemctl start "capsule@$1"; }
  svc_stop() { systemctl stop "capsule@$1" 2>/dev/null || true; }
  svc_status() { systemctl status "capsule@$1" --no-pager 2>&1 | tail -5; }
  svc_failed() { [ "$(systemctl is-failed "capsule@$1" || true)" = failed ]; }
else
  svc_start() { ln -sf capsule "/etc/init.d/capsule.$1"; rc-service -q "capsule.$1" start; }
  svc_stop() { rc-service -q "capsule.$1" stop 2>/dev/null || true; rm -f "/etc/init.d/capsule.$1"; }
  svc_status() { rc-service "capsule.$1" status 2>&1; tail -5 "/var/log/capsule.$1.log" 2>/dev/null; }
  svc_failed() { rc-service "capsule.$1" status 2>&1 | grep -q crashed; }
fi
W=$(mktemp -d)
cleanup() {
  svc_stop e2e
  rm -rf "$W" /var/lib/capsule/apps/e2e /etc/capsule/apps/e2e.env /etc/capsule/trust.d/e2e.pub
}
trap cleanup EXIT
cd "$W"

fail() { echo "FAIL: $1"; exit 1; }
pass() { echo "ok   $1"; }

wget -q -O alpine.tar.gz "$ALPINE" || curl -fsSL -o alpine.tar.gz "$ALPINE" || fail "could not download $ALPINE"
"$CAPSULE" keygen e2e
"$CAPSULE" init -rootfs alpine.tar.gz e2e >/dev/null
[ -x e2e/rootfs/bin/busybox ] || fail "init did not unpack the rootfs"
pass "init builds a capsule from a distribution rootfs tarball"

"$CAPSULE" seal -key e2e.key e2e >/dev/null
out=$("$CAPSULE" run -trust e2e.pub e2e)
[ "$out" = "hello from e2e" ] || fail "starter capsule did not run: $out"
pass "starter capsule seals and runs"

cat > e2e/capsule.json <<JSON
{"name":"e2e","command":["/bin/sh","-c","cat /etc/alpine-release > /tmp/v; exec nc -lk -p 8080 -e cat /tmp/v"],
 "publish":[8080],"limits":{"memory":"64M","cpus":1,"pids":64}}
JSON
"$CAPSULE" inspect -trust e2e.pub e2e | grep -q "would refuse: capsule.json was changed" || fail "inspect did not explain the stale seal"
"$CAPSULE" seal -key e2e.key e2e >/dev/null
"$CAPSULE" inspect -trust e2e.pub e2e | grep -q "would run it" || fail "inspect does not say the sealed capsule would run"
pass "inspect explains why a capsule would or would not run"

# Several things wrong at once: sealed by a key the host does not know, and a
# file added since. A refusal names the first; -explain names both, and what
# would turn each.
cp -a e2e e2e-two
"$CAPSULE" keygen e2e-other >/dev/null
"$CAPSULE" seal -key e2e-other.key e2e-two >/dev/null
echo x > e2e-two/rootfs/added
out=$("$CAPSULE" inspect -trust e2e.pub -explain e2e-two) && fail "inspect -explain ends with 0 for a capsule the host would refuse"
echo "$out" | grep -q '^  signer  *NO  sealed by a key this host does not trust' || fail "inspect -explain does not name the unknown signer: $out"
echo "$out" | grep -q '^  files  *NO  rootfs was changed after sealing' || fail "inspect -explain does not name the changed file as well: $out"
[ "$(echo "$out" | grep -c 'to turn it: ')" = 2 ] || fail "inspect -explain does not say what would turn each: $out"
echo "$out" | grep -q '^this host  would refuse: sealed by a key this host does not trust' || fail "inspect -explain changed the decision: $out"
"$CAPSULE" inspect -trust e2e.pub -explain -json e2e-two | grep -q '"verdict": "refuse"' || fail "inspect -explain -json does not carry the decision"
out=$("$CAPSULE" inspect -trust e2e.pub -explain e2e) || fail "inspect -explain ends with an error for a capsule the host would run: $out"
echo "$out" | grep -q ' NO ' && fail "inspect -explain marks a check of a sound capsule: $out"
rm -rf e2e-two e2e-other.key e2e-other.pub e2e-other.id
pass "inspect -explain names everything that is wrong, and what would turn it"

# doctor, before this host trusts any key: it names that and what to do, ends
# with 1, and leaves the host as it found it. With the key, it is ready, and
# says of a capsule what inspect -explain says, and what the capsule asks for.
if [ -z "$(ls /etc/capsule/trust.d/*.pub 2>/dev/null)" ]; then
  out=$("$CAPSULE" doctor) && fail "doctor ends with 0 on a host that trusts no key"
  echo "$out" | grep -q '^  trusted keys  *NO  no trusted keys' || fail "doctor does not name the missing keys: $out"
  echo "$out" | grep -q 'to turn it: put their .pub file in /etc/capsule/trust.d' || fail "doctor does not say what to do about them: $out"
fi
before=$(ls -la /etc/capsule 2>/dev/null | cksum)
out=$("$CAPSULE" doctor -trust e2e.pub e2e) || fail "doctor ends with an error for a capsule this host would run: $out"
echo "$out" | grep -q '^  kernel  *ok  ' || fail "doctor does not say of the kernel: $out"
echo "$out" | grep -q '^  cgroup v2  *ok  ' || fail "doctor does not say of cgroup v2: $out"
echo "$out" | grep -q '^  limits  *ok  on memory, cpu, pids' || fail "doctor does not say of the limits the capsule sets: $out"
echo "$out" | grep -q '^ready: this host would run it' || fail "doctor does not say the host is ready for it: $out"
echo "$out" | grep -q ' NO ' && fail "doctor marks a check on a host that is ready: $out"
cp -a e2e e2e-two
echo x > e2e-two/rootfs/added
out=$("$CAPSULE" doctor -trust e2e.pub e2e-two) && fail "doctor ends with 0 for a capsule the host would refuse"
echo "$out" | grep -q '^  files  *NO  rootfs was changed after sealing' || fail "doctor does not name the changed file: $out"
echo "$out" | grep -q '^would refuse: one thing stands in the way' || fail "doctor does not say the capsule would be refused: $out"
"$CAPSULE" doctor -trust e2e.pub -json e2e-two | grep -q '"ready": false' || fail "doctor -json does not carry the answer"
"$CAPSULE" doctor -trust e2e.pub -json e2e | grep -q '"ready": true' || fail "doctor -json does not say a ready host is ready"
[ "$(ls -la /etc/capsule 2>/dev/null | cksum)" = "$before" ] || fail "doctor changed the host's settings"
rm -rf e2e-two
pass "doctor says what this host is ready for, and changes nothing"

# Install it the way an operator would: trusted key, app directory, service.
install -D -m 644 e2e.pub /etc/capsule/trust.d/e2e.pub
mkdir -p /var/lib/capsule/apps /etc/capsule/apps
cp -a e2e /var/lib/capsule/apps/e2e
echo 'CAPSULE_ARGS=-publish 127.0.0.1:18300:8080' > /etc/capsule/apps/e2e.env
# The tree's own unit, unless the capsule under test came from a package, which brings its own.
if [ "$CAPSULE" != /usr/local/bin/capsule ]; then
  :
elif command -v systemctl >/dev/null 2>&1; then
  install -D -m 644 "$REPO/dist/systemd/capsule@.service" /etc/systemd/system/capsule@.service
  systemctl daemon-reload
else
  install -m 755 "$REPO/dist/openrc/capsule" /etc/init.d/capsule
fi
svc_start e2e
sleep 3
answer() { busybox nc -w 3 127.0.0.1 18300 2>/dev/null || true; }
[ "$(answer)" = 3.20.3 ] || fail "service is not answering on its published port: $(svc_status e2e)"
pass "runs as a service and answers on its published port"

"$CAPSULE" kill "$("$CAPSULE" ps | grep '^e2e-' | cut -d' ' -f1)"
sleep 6
[ "$(answer)" = 3.20.3 ] || fail "service was not restarted after its capsule exited"
pass "the service manager restarts it after the capsule exits"

svc_failed e2e && fail "the service was already marked failed before it was stopped"
svc_stop e2e
sleep 1
"$CAPSULE" ps | grep -q '^e2e-' && fail "capsule still running after the service was stopped"
svc_failed e2e && fail "a requested stop left the service marked failed"
pass "stopping the service stops the capsule cleanly"

"$CAPSULE" log | tail -1 | grep -q "chain intact" || fail "host log does not verify"
pass "every run above is in the host's signed log"
echo "all checks passed"
