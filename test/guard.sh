#!/bin/sh
# The kernel's guard over stored files (fs-verity): that a stored capsule is
# under it, that the kernel then refuses a write to it whoever asks, that a
# file put in another's place is noticed, and that a host can require it.
#   sudo sh test/guard.sh /usr/local/bin/capsule
#        sh test/guard.sh /usr/local/bin/capsule    (a user in the capsule group)
# Where the filesystem has no fs-verity (XFS, or ext4 without the feature)
# each capsule is kept in an ext4 filesystem of its own, and that is what is
# tested. On ext4, GUARD_TUNE=1 lets the run as root turn the feature on
# instead, with tune2fs, for the whole filesystem and for good.
# Needs busybox-static and, where there is no fs-verity, mkfs.ext4.
set -eu
CAPSULE=$(realpath "$1")
BUSYBOX=$(command -v busybox)
ME=$(id -u)
# Not under /tmp, which is often kept in memory, where there is no fs-verity.
W=$(mktemp -d "$HOME/.capsule-guard-test.XXXXXX")
export CAPSULE_CONFIG="$W/conf" CAPSULE_DATA="$W/data" CAPSULE_RUN="$W/run"
cleanup() {
  set +e
  for id in $("$CAPSULE" ps 2>/dev/null | grep -E '^guard-' | cut -d' ' -f1); do "$CAPSULE" kill "$id"; done
  wait
  sleep 1
  "$CAPSULE" prune >/dev/null 2>&1
  [ "$ME" = 0 ] || sudo rm -rf "/var/lib/capsule/users/$ME/guarded" "/var/lib/capsule/users/$ME/sealed" 2>/dev/null
  rm -rf "$W"
}
trap cleanup EXIT
cd "$W"
# Without the helper: on a host without systemd it still gives the cgroup, and nothing else.
NOHELPER=off; [ -d /run/systemd/system ] || NOHELPER=cgroup
fail() { echo "FAIL: $1"; exit 1; }
pass() { echo "ok   $1"; }
skip() { echo "skip $1"; }

mkdir -p app/rootfs/bin app/rootfs/etc conf
cp "$BUSYBOX" app/rootfs/bin/busybox
for a in sh cat echo sleep; do ln -s busybox app/rootfs/bin/$a; done
echo sealed-words > app/rootfs/etc/words
: > app/rootfs/etc/empty
"$CAPSULE" keygen dev >/dev/null
"$CAPSULE" host -export > self.host
manifest() { printf '{"name":"guard","command":["/bin/sh","-c","%s"],"limits":{"memory":"32M","pids":16}}\n' "$1" > app/capsule.json; }
run() { "$CAPSULE" run -trust "$W/dev.pub" app 2>&1; }
stored() { # the stored copy of a file of the capsule, wherever this host keeps it
  for d in "$CAPSULE_DATA/guarded" "/run/capsule-helper/$ME/guarded" "$CAPSULE_DATA/store"; do
    find "$d" -path "*/sha256-*/$1" 2>/dev/null || true
  done | head -1
}

manifest 'cat /etc/words'; "$CAPSULE" seal -key dev.key app >/dev/null
[ "$(run)" = sealed-words ] || fail "the capsule does not run at all: $(run)"

# ---- what this host can do ----
state=$("$CAPSULE" guard)
echo "$state" | sed 's/^/     /'
KIND=$(stat -f -c %T "$W" | sed "s|ext2/ext3|ext4|")
MODE=native
if echo "$state" | grep -q '^guarded:'; then
  pass "the store's filesystem ($KIND) does fs-verity, and capsule uses it unasked"
else
  echo "$state" | grep -q '^not guarded:' || fail "capsule guard says neither: $state"
  echo "$state" | grep -q 'capsule guard on' || fail "capsule guard does not say how to turn it on: $state"
  pass "where the filesystem ($KIND) has no fs-verity, capsule guard says so and what to do"
  f=$(stored etc/words); [ -n "$f" ] || fail "no stored copy found"
  ( echo more >> "$f" ) 2>/dev/null || fail "test expected an unguarded stored file to be writable by its owner"
  out=$(run)
  echo "$out" | grep -q 'importing it again' && [ "$(echo "$out" | tail -1)" = sealed-words ] || fail "a changed stored file was not noticed without fs-verity: $out"
  pass "without fs-verity a stored file can be written, and capsule notices at the next start"
  if [ "$ME" = 0 ] && [ "${GUARD_TUNE:-}" = 1 ] && echo "$KIND" | grep -q ext; then
    out=$("$CAPSULE" guard on 2>&1) || fail "capsule guard on: $out"
    echo "$out" | sed 's/^/     /'
    "$CAPSULE" guard | grep -q '^guarded: .*stored file (fs-verity on ext4)' || fail "the verity feature was not turned on: $("$CAPSULE" guard)"
    pass "capsule guard on turns the feature on for a mounted ext4 filesystem"
    "$CAPSULE" guard | grep -q 'stored: 1 of 1' || fail "the capsule already stored was not put under fs-verity: $("$CAPSULE" guard)"
    pass "and puts what is already stored under it"
  else
    MODE=image
    if echo "$KIND" | grep -q ext; then
      echo image > "$CAPSULE_CONFIG/guard" # what capsule guard on writes; as root it would change the filesystem instead
    else
      out=$("$CAPSULE" guard on 2>&1) || fail "capsule guard on: $out"
      echo "$out" | sed 's/^/     /'
      [ "$(cat "$CAPSULE_CONFIG/guard")" = image ] || fail "capsule guard on did not choose a filesystem per capsule"
    fi
    "$CAPSULE" guard | grep -q '^guarded: .*filesystem of its own' || fail "capsule guard does not report the mode: $("$CAPSULE" guard)"
    pass "capsule guard on: each capsule is kept in an ext4 filesystem of its own"
  fi
fi

# ---- the kernel holds the files ----
manifest 'cat /etc/words; sleep 20'; "$CAPSULE" seal -key dev.key app >/dev/null
run > out.log &
for i in $(seq 1 40); do grep -q sealed-words out.log 2>/dev/null && break; sleep 0.5; done
grep -q sealed-words out.log || fail "the capsule did not start: $(cat out.log)"
f=$(stored etc/words); [ -n "$f" ] || fail "no stored copy found ($MODE)"
case $MODE in
  image) echo "$f" | grep -q "/guarded/" || fail "the capsule was not run from a filesystem of its own: $f: $(cat out.log)"
         pass "the capsule runs from its own filesystem" ;;
esac
if ( echo more >> "$f" ) 2>/dev/null; then fail "a stored file could be written to"; fi
pass "the kernel refuses a write to a stored file"
if ( : > "$(stored bin/busybox)" ) 2>/dev/null; then fail "a stored program could be emptied"; fi
pass "and to empty a stored program"
[ "$ME" = 0 ] || if sudo sh -c "echo more >> '$f'" 2>/dev/null; then fail "root could write to a stored file"; fi
[ "$ME" = 0 ] || pass "root is refused as well"
if ( echo x >> "$(stored etc/empty)" ) 2>/dev/null; then fail "an empty stored file could be written to"; fi
pass "a file with nothing in it is held like any other"
[ "$(cat "$f")" = sealed-words ] || fail "the stored file does not read back"
rec=$(ls "$(dirname "$(dirname "$(dirname "$f")")")"/sha256-*.guard 2>/dev/null | head -1)
[ -n "$rec" ] || fail "no record of the guarded copy"
if [ "$MODE" = native ]; then
  "$CAPSULE" guard | grep -Eq 'stored: [1-9][0-9]* of' || fail "capsule guard does not count the stored capsule: $("$CAPSULE" guard)"
  pass "capsule guard counts what is under fs-verity"
fi

for id in $("$CAPSULE" ps | grep -E '^guard-' | cut -d' ' -f1); do "$CAPSULE" kill "$id"; done
wait; sleep 1
manifest 'cat /etc/words'; "$CAPSULE" seal -key dev.key app >/dev/null

# ---- a start asks the kernel, and reads nothing again ----
if [ "$MODE" = native ]; then
  # The record that lets an unguarded copy go a day without being read in full is taken away: a guarded one does not need it.
  rm -f "${rec%.guard}.ok"
  [ "$(run)" = sealed-words ] || fail "run of a guarded copy: $(run)"
  [ ! -e "${rec%.guard}.ok" ] && pass "a guarded copy is taken on the kernel's word, without reading it again" || fail "a guarded copy was read in full again"
fi

# ---- a file put in another's place ----
[ "$(run)" = sealed-words ] || fail "run before the swap: $(run)"
if [ "$MODE" = native ]; then
  f=$(stored etc/words)
  rm -f "$f"; echo forged-words > "$f"
  out=$(run)
  echo "$out" | grep -q forged-words && fail "a file put in a stored file's place was run: $out"
  echo "$out" | grep -q 'importing it again' && [ "$(echo "$out" | tail -1)" = sealed-words ] || fail "a swapped file was not noticed: $out"
  pass "a file put in a stored file's place is noticed at the next start, and the capsule imported again"
  f=$(stored etc/words)
  rm -f "$f"; echo forged-words > "$f"; chmod 644 "$f"
  # the forger puts its own file under fs-verity as well; the digest is still not the one recorded
  "$CAPSULE" guard >/dev/null
  out=$(run)
  echo "$out" | grep -q forged-words && fail "a forged file under fs-verity was run: $out"
  [ "$(echo "$out" | tail -1)" = sealed-words ] || fail "after a forged file: $out"
  pass "the same when the forged file is of the right size and mode"
else
  skip "swapping a stored file: its filesystem is mounted only while the capsule runs"
fi

# ---- a host can require it ----
echo verity > "$CAPSULE_CONFIG/require"
"$CAPSULE" guard | grep -q '^required:' || fail "capsule guard does not show the requirement: $("$CAPSULE" guard)"
[ "$(run)" = sealed-words ] && pass "a host that requires fs-verity runs a guarded capsule" || fail "a host that requires fs-verity did not run a guarded capsule: $(run)"
if [ "$MODE" = image ]; then
  rm -f "$CAPSULE_CONFIG/guard"
  [ "$(run)" = sealed-words ] && pass "requiring it is enough: the capsule gets its own filesystem without capsule guard on" || fail "require verity without guard on: $(run)"
  if [ "$ME" != 0 ]; then
    out=$(CAPSULE_HELPER=$NOHELPER "$CAPSULE" run -trust "$W/dev.pub" app 2>&1 || true)
    echo "$out" | grep -q sealed-words && fail "a host that requires fs-verity ran a capsule from unguarded files: $out"
    echo "$out" | grep -q 'only from files the kernel guards' && pass "where it cannot be had, the host refuses, and says why" || fail "the refusal does not say why: $out"
  fi
fi
# An encrypted capsule: its store is a filesystem of its own anyway, and has fs-verity too.
ID=$("$CAPSULE" host | sed -n 's/^id *//p')
cp -a app enc
printf '{"name":"guard","command":["/bin/sh","-c","cat /etc/words"],"limits":{"memory":"32M","pids":16},"policy":{"hosts":["%s"]}}\n' "$ID" > enc/capsule.json
"$CAPSULE" seal -key dev.key -host self.host enc >/dev/null
[ -f enc/rootfs.enc ] || fail "test: the capsule was not encrypted"
runenc() { "$CAPSULE" run -trust "$W/dev.pub" enc 2>&1; }
if [ "$ME" = 0 ] || [ -w /run/capsule-helper.sock ]; then
  out=$(runenc || true)
  [ "$(echo "$out" | tail -1)" = sealed-words ] && pass "an encrypted capsule is guarded as well, in its encrypted store" || fail "an encrypted capsule under require verity: $out"
fi
if [ "$ME" != 0 ]; then
  # Run state is in memory on a real host. This test keeps its own on disk, so for this one run it is put back there.
  out=$(CAPSULE_HELPER=$NOHELPER CAPSULE_RUN="/dev/shm/capsule-guard-test-$$" "$CAPSULE" run -trust "$W/dev.pub" enc 2>&1 || true)
  rm -rf "/dev/shm/capsule-guard-test-$$"
  echo "$out" | grep -q sealed-words && fail "an encrypted capsule ran from memory on a host that requires fs-verity: $out"
  echo "$out" | grep -q 'opened into memory cannot be put under fs-verity' && pass "an encrypted capsule that could only be opened into memory is refused" || fail "refusal for a capsule in memory: $out"
fi
echo verify > "$CAPSULE_CONFIG/require"
run | grep -q "not something a host can require" && pass "a requirement the host mistyped is an error, not ignored" || fail "a mistyped requirement was accepted"
rm "$CAPSULE_CONFIG/require"

# ---- inspect tells the truth about a changed folder ----
manifest 'cat /etc/words'; "$CAPSULE" seal -key dev.key app >/dev/null
echo changed > app/rootfs/etc/words
"$CAPSULE" inspect -trust dev.pub app | grep -q 'would refuse: rootfs was changed' && pass "inspect says a capsule whose files changed would be refused" || fail "inspect: $("$CAPSULE" inspect -trust dev.pub app | tail -3)"
run | grep -q 'rootfs was changed after sealing' || fail "a changed folder was run"

# ---- prune takes it all away ----
"$CAPSULE" prune >/dev/null
left=$(ls "$CAPSULE_DATA/store" 2>/dev/null | grep -v '^\.lock$' || true)
[ -z "$left" ] && pass "prune removes guarded copies: fs-verity stops a write, not a removal" || fail "prune left: $left"
if [ "$ME" != 0 ] && [ -w /run/capsule-helper.sock ]; then
  left=$(sudo sh -c "ls /var/lib/capsule/users/$ME/guarded/*.img /var/lib/capsule/users/$ME/sealed/*.img 2>/dev/null" || true)
  [ -z "$left" ] && pass "and the filesystems the helper kept for this user" || fail "prune left with the helper: $left"
fi
echo "all guard checks passed ($MODE, $KIND, $( [ "$ME" = 0 ] && echo root || echo "uid $ME"))"
