#!/bin/sh
# Key levels: keys and hosts made now are level 5 (ML-KEM-1024, ML-DSA-87);
# those made before 0.8.0 are level 3 and go on working; level 7, when asked
# for, adds a third signature and a shared secret. As root or without:
#   sudo sh test/levels.sh /usr/local/bin/capsule [a capsule binary older than 0.8.0] [one of 0.11.0 to 0.14.1]
# The third binary makes hosts of level 7 and 9 with a 256-bit secret, as all did before 0.15.0.
# With the older binary, what it really made is carried over to the new one.
set -eu
CAPSULE=$(realpath "$1")
OLD=${2:+$(realpath "$2")}
NARROW=${3:+$(realpath "$3")}
BUSYBOX=$(command -v busybox)
W=$(mktemp -d)
unset CAPSULE_LEVEL # this test says for itself which level it wants
trap 'chmod -R u+rwx "$W" 2>/dev/null; rm -rf "$W"' EXIT
cd "$W"
fail() { echo "FAIL: $1"; exit 1; }
pass() { echo "ok   $1"; }
on() { h=$1; shift; CAPSULE_CONFIG="$W/$h/conf" CAPSULE_DATA="$W/$h/data" CAPSULE_RUN="$W/$h/run" "$@"; }
secret() { mkdir -p "$1/conf"; head -c 32 /dev/urandom | base64 > "$1/conf/host.key"; chmod 600 "$1/conf/host.key"; } # as before 0.8.0
hostid() { on "$1" "${2:-$CAPSULE}" host | sed -n 's/^id *//p'; }
capsule() { # $1 = folder, $2 = what it prints, $3 = the host it is for, if any
  rm -rf "$1"; mkdir -p "$1/rootfs/bin"; cp "$BUSYBOX" "$1/rootfs/bin/busybox"
  for a in sh echo; do ln -s busybox "$1/rootfs/bin/$a"; done
  echo "$2" > "$1/rootfs/label" # no two alike: a host runs a root filesystem it already holds without opening it again
  printf '{"name":"%s","command":["/bin/sh","-c","echo %s"],"limits":{"memory":"32M","pids":16}%s}\n' "$1" "$2" "${3:+,\"policy\":{\"hosts\":[\"$(hostid "$3" "${4:-}")\"]}}" > "$1/capsule.json"
}
size() { base64 -d < "$1" | wc -c | tr -d ' '; }

# ---- what is made now ----
"$CAPSULE" keygen new >/dev/null
grep -q '^5:' new.key && [ "$(size new.pub)" = 2624 ] && pass "keygen makes a level 5 key: Ed25519 with ML-DSA-87" || fail "keygen did not make a level 5 key (public key of $(size new.pub) bytes)"
on five "$CAPSULE" host | grep -q '^level 5 (ML-KEM-1024 and ML-DSA-87' && pass "a new host is level 5" || fail "a new host is not level 5: $(on five "$CAPSULE" host)"
on five "$CAPSULE" host -export > five.host
[ "$(sed -n 's/.*"key": "\(.*\)",/\1/p' five.host | base64 -d | wc -c | tr -d ' ')" = 1600 ] && pass "its encryption key is X25519 with ML-KEM-1024" || fail "a new host's encryption key has the wrong size"

# ---- what was made before ----
head -c 32 /dev/urandom | base64 > old.key; chmod 600 old.key
secret three
on three "$CAPSULE" host | grep -q '^level 3 (ML-KEM-768 and ML-DSA-65' && pass "a host whose secret is from before 0.8.0 stays level 3" || fail "an older host is not level 3: $(on three "$CAPSULE" host)"
before=$(on three "$CAPSULE" host); on three "$CAPSULE" host -export > three.host
[ "$(on three "$CAPSULE" host)" = "$before" ] && ! grep -q '^5:' three/conf/host.key && pass "using it does not change its secret or its ids" || fail "an older host's identity changed"

# ---- every pairing of key and host ----
for key in old new; do
  for host in three five; do
    capsule app "$key-$host" "$host"
    "$CAPSULE" seal -key "$key.key" -host "$host.host" app >/dev/null
    [ -f app/rootfs.enc ] || fail "the capsule was not encrypted for its host"
    # A key file from before 0.8.0 is its seed alone; its public key is in what it sealed.
    [ -f "$key.pub" ] || sed -n 's/.*"public_key": *"\([^"]*\)".*/\1/p' app/capsule.seal > "$key.pub"
    out=$(on $host "$CAPSULE" run -trust "$W/$key.pub" app 2>&1 | tail -1)
    [ "$out" = "$key-$host" ] || fail "a capsule sealed with the $key key for host $host did not run there: $out"
    other=five; [ $host = five ] && other=three
    on $other "$CAPSULE" run -trust "$W/$key.pub" app 2>&1 | grep -q "$key-$host" && fail "host $other opened a capsule encrypted for host $host"
  done
done
[ "$(size old.pub)" = 1984 ] || fail "a key from before 0.8.0 is not read as a level 3 key"
pass "a capsule sealed with a key of either level, encrypted for a host of either level, runs there and nowhere else"
capsule app forged; "$CAPSULE" seal -key new.key app >/dev/null
on five "$CAPSULE" run -trust "$W/old.pub" app 2>&1 | grep -q forged && fail "a seal by one key ran under trust in another"
pass "trust in a key of one level is not trust in a key of the other"

# ---- level 7: a third wall ----
"$CAPSULE" keygen -level 7 high >/dev/null
grep -q '^7:' high.key && [ "$(size high.pub)" = 2688 ] && pass "keygen -level 7 makes a key with a third part: SLH-DSA beside ML-DSA-87 and Ed25519" || fail "keygen -level 7 did not make a level 7 key (public key of $(size high.pub) bytes)"
"$CAPSULE" keygen -level 4 nope >/dev/null 2>&1 && fail "keygen made a key at a level that does not exist"
capsule app thrice; "$CAPSULE" seal -key high.key app >/dev/null
[ "$(wc -c < app/capsule.seal)" -gt 70000 ] || fail "a level 7 seal does not carry a third signature ($(wc -c < app/capsule.seal) bytes)"
[ "$(on five "$CAPSULE" run -trust "$W/high.pub" app 2>&1 | tail -1)" = thrice ] || fail "a capsule sealed with a level 7 key did not run: $(on five "$CAPSULE" run -trust "$W/high.pub" app 2>&1 | tail -2)"
# Cut the third signature off: what is left is a whole level 5 signature, and must not pass.
python3 - app/capsule.seal <<'PY' 2>/dev/null || skip_cut=1
import base64, json, sys
s = json.load(open(sys.argv[1])); raw = base64.b64decode(s["signature"])
s["signature"] = base64.b64encode(raw[:-49856]).decode(); json.dump(s, open(sys.argv[1], "w"))
PY
if [ -z "${skip_cut:-}" ]; then
  on five "$CAPSULE" run -trust "$W/high.pub" app 2>&1 | grep -q thrice && fail "a level 7 seal with its third signature cut off still ran"
  pass "a level 7 seal runs; with its third signature cut off it is refused"
else
  pass "a level 7 seal runs (no python3 here to cut its third signature off; the unit tests do)"
fi

on seven env CAPSULE_LEVEL=7 "$CAPSULE" host | grep -q '^level 7 ' && pass "a host made with CAPSULE_LEVEL=7 is level 7" || fail "CAPSULE_LEVEL=7 did not make a level 7 host: $(on seven "$CAPSULE" host)"
on seven "$CAPSULE" host | grep -q '^level 7 ' || fail "the host's level did not last beyond the command that made it"
on seven "$CAPSULE" host -export > seven.host
on seven "$CAPSULE" host -secret > seven.secret
on five "$CAPSULE" host -secret >/dev/null 2>&1 && fail "a level 5 host handed out a shared secret"
grep -q "$(sed -n 's/.*"secret": "\(.*\)".*/\1/p' seven.secret)" seven.host && fail "the host file gives the shared secret away"
capsule app walled seven
out=$("$CAPSULE" seal -key new.key -host seven.host app 2>&1) && fail "a capsule was sealed for a level 7 host without the secret it shares"
echo "$out" | grep -q "is level 7: the secret it shares is needed" && pass "sealing for a level 7 host without its shared secret is refused, and says what is missing" || fail "the refusal does not say what is missing: $out"
"$CAPSULE" seal -key new.key -host seven.host -shared seven.secret app >/dev/null
[ "$(on seven "$CAPSULE" run -trust "$W/new.pub" app 2>&1 | tail -1)" = walled ] && pass "with the secret, the capsule is sealed for the level 7 host and runs there" || fail "a capsule sealed for a level 7 host with its secret did not run: $(on seven "$CAPSULE" run -trust "$W/new.pub" app 2>&1 | tail -2)"
# Both key exchanges are right, only the shared secret is not.
sed 's/"secret": "[A-Za-z0-9+\/]\{8\}/"secret": "AAAAAAAA/' seven.secret > wrong.secret
capsule app mistaken seven
"$CAPSULE" seal -key new.key -host seven.host -shared wrong.secret app >/dev/null
on seven "$CAPSULE" run -trust "$W/new.pub" app 2>&1 | grep -q mistaken && fail "a capsule wrapped with another secret was opened"
pass "a wrap made with another secret does not open, though both key exchanges are the host's own"
mkdir -p keeper/conf/shared.d; cp seven.secret keeper/conf/shared.d/
capsule app kept seven
on keeper "$CAPSULE" seal -key "$W/new.key" -host "$W/seven.host" "$W/app" >/dev/null && [ "$(on seven "$CAPSULE" run -trust "$W/new.pub" app 2>&1 | tail -1)" = kept ] && pass "a secret kept in shared.d is found without being named" || fail "a secret in shared.d was not used"
capsule app own seven
on seven "$CAPSULE" seal -key "$W/new.key" -host "$W/seven.host" "$W/app" >/dev/null && [ "$(on seven "$CAPSULE" run -trust "$W/new.pub" app 2>&1 | tail -1)" = own ] && pass "a level 7 host seals for itself with no file to pass" || fail "a level 7 host could not seal for itself"

# ---- 512 bits from the host's secret to the content key ----
bytes() { sed -n 's/.*"secret": "\(.*\)".*/\1/p' "$1" | base64 -d | wc -c | tr -d ' '; }
[ "$(sed 's/^7://' seven/conf/host.key | base64 -d | wc -c | tr -d ' ')" = 64 ] && [ "$(bytes seven.secret)" = 64 ] && on seven "$CAPSULE" host | grep -q '^level 7 .*512 bits' && pass "a level 7 host made now has a secret of 512 bits, shares one of 512 bits, and says so" || fail "a new level 7 host is not a wide one: $(on seven "$CAPSULE" host | tail -1), shares $(bytes seven.secret) bytes"
capsule app wide seven
"$CAPSULE" seal -key new.key -host seven.host -shared seven.secret -outer app >/dev/null
wrap=$(sed -n 's/.*"key": "\(.*\)".*/\1/p' app/capsule.seal | head -1 | base64 -d | wc -c | tr -d ' ')
[ "$wrap" = 128 ] && [ "$(on seven "$CAPSULE" run -trust "$W/new.pub" app 2>&1 | tail -1)" = wide ] && pass "sealed with -outer for it, the content key part is 64 bytes under a 512-bit wrap, and the capsule runs" || fail "a capsule sealed with -outer for a wide host: wrap of $wrap bytes, $(on seven "$CAPSULE" run -trust "$W/new.pub" app 2>&1 | tail -1)"
if [ -n "$NARROW" ]; then
  on narrow env CAPSULE_LEVEL=7 "$NARROW" host >/dev/null
  id=$(hostid narrow "$NARROW")
  [ "$(hostid narrow)" = "$id" ] && on narrow "$CAPSULE" host | grep '^level 7 ' | grep -vq '512 bits' && pass "a level 7 host made before 0.15.0 is the same host under this version, with the secret it had" || fail "a host made by the earlier version changed: $id became $(hostid narrow)"
  on narrow "$CAPSULE" host -export > narrow.host; on narrow "$CAPSULE" host -secret > narrow.secret
  [ "$(bytes narrow.secret)" = 32 ] || fail "an earlier host shares a secret of $(bytes narrow.secret) bytes"
  capsule app carried narrow
  "$CAPSULE" seal -key new.key -host narrow.host -shared narrow.secret app >/dev/null
  [ "$(on narrow "$CAPSULE" run -trust "$W/new.pub" app 2>&1 | tail -1)" = carried ] || fail "a capsule sealed for an earlier level 7 host did not run: $(on narrow "$CAPSULE" run -trust "$W/new.pub" app 2>&1 | tail -2)"
  earlier=$(on narrow "$NARROW" run -trust "$W/new.pub" app 2>&1 | tail -1)
  case $earlier in
  carried) pass "what this version seals for it, the earlier version and this one both open";;
  *"operation not permitted"*) pass "what this version seals for it, this version opens (the earlier binary may not start capsules without root from where it lies on this system)";;
  *"no cgroup this user may manage"*) pass "what this version seals for it, this version opens (the earlier binary cannot run without root on a host without systemd)";;
  *) fail "the earlier version did not open what this one sealed for its host: $earlier";;
  esac
  capsule app back narrow
  "$NARROW" seal -key new.key -host narrow.host -shared narrow.secret app >/dev/null
  [ "$(on narrow "$CAPSULE" run -trust "$W/new.pub" app 2>&1 | tail -1)" = back ] && pass "and what the earlier version sealed for it still opens" || fail "a capsule sealed by the earlier version did not run: $(on narrow "$CAPSULE" run -trust "$W/new.pub" app 2>&1 | tail -2)"
  capsule app ahead seven
  out=$("$NARROW" seal -key new.key -host seven.host -shared seven.secret app 2>&1) && fail "a version that knows only 256-bit secrets sealed for a host with a 512-bit one"
  pass "the earlier version does not seal for a host with a 512-bit secret: $(echo "$out" | tail -1 | cut -c1-70)"
fi

# ---- one sealer's own secret, and taking it back ----
on seven "$CAPSULE" host -secret -for alice > alice.secret
on seven "$CAPSULE" host -secret -for bob > bob.secret
[ "$(sed -n 's/.*"secret": "\(.*\)".*/\1/p' alice.secret)" != "$(sed -n 's/.*"secret": "\(.*\)".*/\1/p' bob.secret)" ] && grep -q '"name": "alice"' alice.secret || fail "named secrets are not each their own"
for who in alice bob; do
  capsule app "from-$who" seven
  "$CAPSULE" seal -key new.key -host seven.host -shared $who.secret app >/dev/null
  cp -R app "app-$who"
  [ "$(on seven "$CAPSULE" run -trust "$W/new.pub" "app-$who" 2>&1 | tail -1)" = "from-$who" ] || fail "a capsule sealed with $who's secret did not run: $(on seven "$CAPSULE" run -trust "$W/new.pub" "app-$who" 2>&1 | tail -2)"
done
pass "a level 7 host gives each sealer a secret of their own, and capsules sealed with either run"
echo alice > seven/conf/shared.withdrawn
capsule app after-alice seven; "$CAPSULE" seal -key new.key -host seven.host -shared alice.secret app >/dev/null
on seven "$CAPSULE" run -trust "$W/new.pub" app 2>&1 | grep -q after-alice && fail "a capsule sealed with a withdrawn secret ran"
capsule app after-bob seven; "$CAPSULE" seal -key new.key -host seven.host -shared bob.secret app >/dev/null
[ "$(on seven "$CAPSULE" run -trust "$W/new.pub" app 2>&1 | tail -1)" = after-bob ] && pass "one sealer's secret is withdrawn; the other's still opens" || fail "withdrawing alice's secret shut bob out too"
on seven "$CAPSULE" host -secret -for alice >/dev/null 2>&1 && fail "a withdrawn secret was handed out again"
rm seven/conf/shared.withdrawn

# ---- level 9: Classic McEliece as well ----
on nine env CAPSULE_LEVEL=9 "$CAPSULE" host | grep -q '^level 9 .*Classic McEliece' && pass "a host made with CAPSULE_LEVEL=9 is level 9" || fail "CAPSULE_LEVEL=9 did not make a level 9 host: $(on nine "$CAPSULE" host)"
[ "$(stat -c %a nine/conf/host.mceliece)" = 600 ] || fail "the host's Classic McEliece key is not its owner's alone"
on nine "$CAPSULE" host -export > nine.host
on nine "$CAPSULE" host -secret > nine.secret
[ "$(wc -c < nine.host)" -gt 1300000 ] && pass "its host file carries a Classic McEliece key, $(($(wc -c < nine.host) / 1024)) KB of it" || fail "a level 9 host file is only $(wc -c < nine.host) bytes"
capsule app fourfold nine
"$CAPSULE" seal -key new.key -host nine.host -shared nine.secret app >/dev/null
grep -q '"mceliece"' app/capsule.seal || fail "the seal carries no Classic McEliece ciphertext"
[ "$(wc -c < app/capsule.seal)" -lt 20000 ] || fail "the megabyte of key went into the seal ($(wc -c < app/capsule.seal) bytes)"
[ "$(on nine "$CAPSULE" run -trust "$W/new.pub" app 2>&1 | tail -1)" = fourfold ] && pass "a capsule sealed for the level 9 host runs there, through four exchanges" || fail "a capsule sealed for a level 9 host did not run: $(on nine "$CAPSULE" run -trust "$W/new.pub" app 2>&1 | tail -2)"
on seven "$CAPSULE" run -trust "$W/new.pub" app 2>&1 | grep -q fourfold && fail "another host opened a capsule sealed for the level 9 host"
# The host file with the Classic McEliece key taken out, or another host's put in, is refused.
if python3 - nine.host bare.host <<'PY' 2>/dev/null
import json, sys
c = json.load(open(sys.argv[1])); del c["mceliece"]; json.dump(c, open(sys.argv[2], "w"))
PY
then
  capsule app nokey nine
  out=$("$CAPSULE" seal -key new.key -host bare.host -shared nine.secret app 2>&1) && fail "sealed for a level 9 host without its Classic McEliece key"
  echo "$out" | grep -q "Classic McEliece" && pass "without the Classic McEliece key the host's id names, nothing is sealed for it" || fail "the refusal does not say what is missing: $out"
else
  cp nine.host bare.host # no python3 here to take the key out; the unit tests do
fi
# With the Classic McEliece ciphertext taken out of a seal, the host cannot open it.
capsule app cut nine; "$CAPSULE" seal -key new.key -host nine.host -shared nine.secret app >/dev/null
if python3 - app/capsule.seal <<'PY' 2>/dev/null
import json, sys
s = json.load(open(sys.argv[1])); assert s["recipients"][0].pop("mceliece"); json.dump(s, open(sys.argv[1], "w"))
PY
then on nine "$CAPSULE" run -trust "$W/new.pub" app 2>&1 | grep -q '^cut$' && fail "a seal with its Classic McEliece part cut out still opened"; pass "a seal changed after signing, or without its Classic McEliece part, does not open"
fi
mkdir -p keeper9/conf/shared.d; cp nine.secret nine.host keeper9/conf/shared.d/
capsule app stored nine
on keeper9 "$CAPSULE" seal -key "$W/new.key" "$W/app" >/dev/null 2>&1 && fail "sealed for a host whose host file was not given" || true
keys=$(on nine "$CAPSULE" host); t0=$(date +%s); for i in 1 2 3 4 5; do on nine "$CAPSULE" host >/dev/null; done
[ $(( $(date +%s) - t0 )) -le 4 ] && [ "$(on nine "$CAPSULE" host)" = "$keys" ] && pass "the Classic McEliece key is worked out once and kept: the host answers at once, and is the same host" || fail "a level 9 host works its key out again every time ($(( $(date +%s) - t0 )) s for five commands)"

# ---- carried over from an older capsule ----
if [ -n "$OLD" ]; then
  "$OLD" keygen was >/dev/null
  was=$(on kept "$OLD" host); on kept "$OLD" host -export > kept.host
  capsule app carried kept "$OLD"
  "$OLD" seal -key was.key -host kept.host app >/dev/null
  [ "$(on kept "$CAPSULE" host | grep -v '^level')" = "$was" ] && pass "a host keeps its ids when capsule is replaced by this version" || fail "the host's ids changed with the new version: $was / $(on kept "$CAPSULE" host)"
  [ "$(on kept "$CAPSULE" run -trust "$W/was.pub" app 2>&1 | tail -1)" = carried ] && pass "a capsule the older version sealed and encrypted runs under this one" || fail "a capsule sealed by the older version did not run: $(on kept "$CAPSULE" run -trust "$W/was.pub" app 2>&1 | tail -2)"
  # The other way round, where the older binary may run capsules at all from where it
  # lies (as an ordinary user, a host may allow that only to the installed one).
  capsule app probe; "$OLD" seal -key was.key app >/dev/null
  if [ "$(on kept "$OLD" run -trust "$W/was.pub" app 2>&1 | tail -1)" = probe ]; then
    capsule app back kept "$OLD"; "$CAPSULE" seal -key was.key -host kept.host app >/dev/null
    [ "$(on kept "$OLD" run -trust "$W/was.pub" app 2>&1 | tail -1)" = back ] && pass "with the older key and host, what this version seals still runs under the older one" || fail "the older version could not run what this one sealed with the older key: $(on kept "$OLD" run -trust "$W/was.pub" app 2>&1 | tail -3)"
  else
    echo "skip the older binary cannot run capsules from $OLD here; not checked that it runs what this version seals"
  fi
  on five "$OLD" host >/dev/null 2>&1 && fail "the older version read a level 5 host secret as its own kind"
  on seven "$OLD" host >/dev/null 2>&1 && fail "the older version read a level 7 host secret as its own kind"
  on nine "$OLD" host >/dev/null 2>&1 && fail "the older version read a level 9 host secret as its own kind"
  pass "the older version refuses a level 5 host's secret rather than misreading it"
fi
echo "all level checks passed"
