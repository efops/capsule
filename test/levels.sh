#!/bin/sh
# Key levels: keys and hosts made now are level 5 (ML-KEM-1024, ML-DSA-87);
# those made before 0.8.0 are level 3 and go on working. As root or without:
#   sudo sh test/levels.sh /usr/local/bin/capsule [a capsule binary older than 0.8.0]
# With the older binary, what it really made is carried over to the new one.
set -eu
CAPSULE=$(realpath "$1")
OLD=${2:+$(realpath "$2")}
BUSYBOX=$(command -v busybox)
W=$(mktemp -d)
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
  pass "the older version refuses a level 5 host's secret rather than misreading it"
fi
echo "all level checks passed"
