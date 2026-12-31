#!/bin/sh
# A machine with no network: everything capsule checks before a run, and the
# way a capsule travels from the one who seals it to the host that runs it,
# with no network interface but an unconfigured loopback.
#   sudo sh test/offline.sh /usr/local/bin/capsule
# The script starts itself again in a network namespace of its own, which has
# nothing in it, so it needs root and `unshare` (util-linux or busybox). It
# changes nothing of the host's network. Needs busybox-static. About ten seconds.
set -eu
CAPSULE=$(realpath "$1")
BUSYBOX=$(command -v busybox)
if [ "${CAPSULE_OFFLINE:-}" != inside ]; then
  [ "$(id -u)" = 0 ] || { echo "offline.sh makes a network namespace with nothing in it, which needs root"; exit 1; }
  CAPSULE_OFFLINE=inside exec unshare -n sh "$0" "$@"
fi
W=$(mktemp -d -p /var/tmp)
cleanup() {
  set +e
  chmod -R u+rwx "$W" 2>/dev/null; rm -rf "$W"
}
trap cleanup EXIT
cd "$W"
fail() { echo "FAIL: $1"; exit 1; }
pass() { echo "ok   $1"; }
# Two machines: the one that seals, and the host. They share nothing but what is carried between them.
sealer() { CAPSULE_CONFIG="$W/sealer/conf" CAPSULE_DATA="$W/sealer/data" CAPSULE_RUN="$W/sealer/run" "$CAPSULE" "$@" 2>&1; }
host() { CAPSULE_CONFIG="$W/host/conf" CAPSULE_DATA="$W/host/data" CAPSULE_RUN="$W/host/run" "$CAPSULE" "$@" 2>&1; }
other() { CAPSULE_CONFIG="$W/other/conf" CAPSULE_DATA="$W/other/data" CAPSULE_RUN="$W/other/run" "$CAPSULE" "$@" 2>&1; }
mkdir -p sealer/conf host/conf/trust.d other/conf/trust.d carried
make() { # $1 = folder, $2 = what it runs, $3 = the rest of the manifest
  rm -rf "$1"; mkdir -p "$1/rootfs/bin"; cp "$BUSYBOX" "$1/rootfs/bin/busybox"
  for a in sh echo cat; do ln -s busybox "$1/rootfs/bin/$a"; done
  printf '{"name":"%s","command":["/bin/sh","-c","%s"]%s}\n' "$1" "$2" "${3:-}" > "$1/capsule.json"
}

# ---- there is no network here ----
[ "$(grep -c ':' /proc/net/dev)" = 1 ] && grep -q '^ *lo:' /proc/net/dev || fail "this namespace has interfaces: $(cat /proc/net/dev)"
"$BUSYBOX" nc -w 2 1.1.1.1 443 </dev/null >/dev/null 2>&1 && fail "a connection left this namespace"
pass "this test has no network: one loopback, not configured, and no way out"

# ---- seal, carry, run ----
sealer keygen dev >/dev/null
cp dev.pub host/conf/trust.d/ # the public key is carried to the host once
make hello 'echo hello from a sealed capsule'
sealer seal -key dev.key hello >/dev/null || fail "seal needed something it did not have"
pass "a key is made and a capsule is sealed"
tar -cf carried/hello.tar hello && rm -rf hello && tar -xf carried/hello.tar # as on a drive
host inspect hello | grep -q "would run it" || fail "inspect: $(host inspect hello)"
[ "$(host run hello)" = "hello from a sealed capsule" ] || fail "the host did not run what was carried to it: $(host run hello)"
pass "carried as an archive, it is checked against the host's trusted key and runs"
echo changed >> hello/rootfs/bin/note
host run hello | grep -q "changed after sealing" || fail "a capsule changed on the way ran"
pass "changed on the way, it is refused"
other run hello | grep -q "refusing to run" || fail "a host that does not trust the key ran it"
pass "a host that does not trust the key refuses it"

# ---- conditions ----
make aged 'echo hello' ',"policy":{"expires":"2001-01-01T00:00:00Z"}'
sealer seal -key dev.key aged >/dev/null
host run aged | grep -q "expired at 2001" || fail "an expired capsule ran: $(host run aged)"
pass "a capsule past its date is refused, by the host's own clock"
sealer keygen alice >/dev/null; sealer keygen bob >/dev/null
make vault 'echo opened' ",\"policy\":{\"approvals\":{\"required\":2,\"signers\":[\"$(cat alice.id)\",\"$(cat bob.id)\"]}}"
sealer seal -key dev.key vault >/dev/null
host run vault | grep -q "0 of 2 required approvals" || fail "ran without approvals: $(host run vault)"
sealer approve -key alice.key vault >/dev/null
host run vault | grep -q "1 of 2 required approvals" || fail "ran with one approval of two"
sealer approve -key bob.key vault >/dev/null
[ "$(host run vault)" = opened ] || fail "two approvals did not let it run: $(host run vault)"
pass "approvals: refused with none and with one of two, runs with both"
HOSTID=$(host host | grep ^id | tr -s ' ' | cut -d' ' -f2)
make once 'echo permitted' ",\"policy\":{\"permits\":[\"$(cat dev.id)\"]}"
sealer seal -key dev.key once >/dev/null
host run once | grep -q "refusing to run" || fail "ran without a permit"
sealer permit -key dev.key -host "$HOSTID" -runs 1 once >/dev/null || fail "permit: $(sealer permit -key dev.key -host "$HOSTID" -runs 1 once)"
[ "$(host run once)" = permitted ] || fail "a permit for this host did not let it run: $(host run once)"
host run once | grep -q "refusing to run" || fail "a permit for one run allowed a second"
pass "a permit for this host and one run: refused without, runs once, refused again"

# ---- for one host's eyes ----
host host -export > carried/host.json # the host's public file is carried to the sealer once
# A host of level 7 or 9 also shares a secret, carried by a way that is trusted: without it nothing is sealed for that host.
mkdir -p sealer/conf/shared.d
host host -secret > sealer/conf/shared.d/host.secret 2>/dev/null || rm -f sealer/conf/shared.d/host.secret
make secret 'cat /etc/word' ",\"policy\":{\"hosts\":[\"$HOSTID\"]}"
mkdir -p secret/rootfs/etc && echo "only this host reads this" > secret/rootfs/etc/word
sealer seal -key dev.key -host carried/host.json secret >/dev/null || fail "seal for a host: $(sealer seal -key dev.key -host carried/host.json secret)"
[ -f secret/rootfs.enc ] || fail "sealing for a host wrote no encrypted root filesystem"
rm -rf secret/rootfs
grep -rq "only this host reads this" secret && fail "what was sealed for one host can be read on the way"
[ "$(host run secret)" = "only this host reads this" ] || fail "the host could not open what was sealed for it: $(host run secret)"
cp dev.pub other/conf/trust.d/
other run secret | grep -q "refusing to run" || fail "another host opened what was sealed for one"
pass "sealed for one host: unreadable on the way, opened by that host, refused by another that trusts the key"

# ---- a shared folder as the store ----
mkdir store
echo "file://$W/store" > sealer/conf/ledger; echo "file://$W/store" > host/conf/ledger
sealer ledger init >/dev/null
make notes 'echo release one'
sealer seal -key dev.key notes >/dev/null
sealer publish -key dev.key -trust dev.pub notes >/dev/null || fail "publish to a folder: $(sealer publish -key dev.key -trust dev.pub notes)"
host fetch -o "$W/apps/notes" notes | grep -q "installed notes" || fail "fetch from a folder: $(host fetch -o "$W/apps/notes" notes)"
[ "$(host run "$W/apps/notes")" = "release one" ] || fail "what was fetched did not run"
pass "a folder both can reach is the store: published by one, fetched and run by the other"

# ---- revocation and the record ----
rm -rf hello && tar -xf carried/hello.tar
mkdir -p host/conf/revoked.d && sealer revoke -key dev.key hello > host/conf/revoked.d/hello.json
host run hello | grep -q "revoked" || fail "a revoked capsule ran: $(host run hello)"
pass "a revocation notice, carried to the host, stops the capsule"
host run -receipt receipt.json "$W/apps/notes" >/dev/null
SIGN=$(host host | grep ^sign | tr -s ' ' | cut -d' ' -f2)
sealer receipt -host "$SIGN" receipt.json | grep -q "^status   0" || fail "the receipt does not verify away from the host: $(sealer receipt -host "$SIGN" receipt.json)"
pass "a run's receipt, carried back, verifies with the host's signing key id alone"
host log | tail -1 | grep -q "chain intact" || fail "the log: $(host log | tail -2)"
[ "$(host log | grep -c ' refused ')" -ge 6 ] || fail "the refusals are not all in the log: $(host log)"
pass "every run and every refusal is in the host's signed log, and its chain is intact"
echo "all offline checks passed"
