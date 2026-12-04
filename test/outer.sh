#!/bin/sh
# capsule's own cipher, laid over the standard one. As root or without:
#   sudo sh test/outer.sh /usr/local/bin/capsule [a capsule binary older than 0.12.0] [one of 0.12.0 to 0.14.1]
# The third binary is one that writes version 1 of the cipher: what it sealed must go on opening.
set -eu
CAPSULE=$(realpath "$1")
OLD=${2:+$(realpath "$2")}
V1=${3:+$(realpath "$3")}
BUSYBOX=$(command -v busybox)
W=$(mktemp -d)
trap 'chmod -R u+rwx "$W" 2>/dev/null; rm -rf "$W"' EXIT
cd "$W"
unset CAPSULE_LEVEL
export CAPSULE_CONFIG="$W/conf" CAPSULE_DATA="$W/data" CAPSULE_RUN="$W/run"
fail() { echo "FAIL: $1"; exit 1; }
pass() { echo "ok   $1"; }
"$CAPSULE" keygen dev >/dev/null
"$CAPSULE" host -export > self.host
ID=$("$CAPSULE" host | sed -n 's/^id *//p')
capsule() { # $1 = what it prints; a root filesystem of its own each time, so nothing already held is run instead
  rm -rf app; mkdir -p app/rootfs/bin; cp "$BUSYBOX" app/rootfs/bin/busybox
  for a in sh echo; do ln -s busybox app/rootfs/bin/$a; done
  echo "$1" > app/rootfs/label; head -c 300000 /dev/zero > app/rootfs/zeros
  printf '{"name":"app","command":["/bin/sh","-c","echo %s"],"limits":{"memory":"32M","pids":16},"policy":{"hosts":["%s"]}}\n' "$1" "$ID" > app/capsule.json
}
run() { "$CAPSULE" run -trust "$W/dev.pub" app 2>&1 | tail -1; }
flip() { # one byte of a file becomes its opposite: writing a fixed value would, one time in 256, change nothing
  b=$(dd if="$1" bs=1 skip=5000 count=1 2>/dev/null | od -An -tu1 | tr -d ' ')
  printf "\\$(printf %o $((b ^ 255)))" | dd of="$1" bs=1 seek=5000 conv=notrunc 2>/dev/null
}

capsule plain; "$CAPSULE" seal -key dev.key -host self.host app >/dev/null
[ "$(head -c 13 app/rootfs.enc)" = CAPSULE-ENC-1 ] && [ "$(run)" = plain ] || fail "test: an encrypted capsule without the outer cipher does not run"
size=$(wc -c < app/rootfs.enc)

capsule layered; "$CAPSULE" seal -key dev.key -host self.host -outer app >/dev/null
[ "$(head -c 13 app/rootfs.enc)" = CAPSULE-ENC-3 ] && pass "seal -outer marks the archive as carrying version 2 of capsule's own cipher" || fail "seal -outer did not mark the archive: $(head -c 13 app/rootfs.enc)"
[ "$(wc -c < app/rootfs.enc)" = "$((size + 48))" ] && pass "the outer cipher adds its nonce and its tag, 48 bytes, and nothing else" || fail "the layered archive is $(wc -c < app/rootfs.enc) bytes, the plain one $size"
# 300,000 zeros compress to nothing and repeat in every AES chunk position; under either cipher no long run of one byte may be left.
[ "$(tail -c 200000 app/rootfs.enc | tr -d '\000' | wc -c)" -gt 198000 ] || fail "the archive is not noise"
[ "$(run)" = layered ] && pass "a capsule sealed with the outer cipher runs" || fail "a capsule sealed with -outer did not run: $("$CAPSULE" run -trust "$W/dev.pub" app 2>&1 | tail -2)"

# The same capsule sealed again: a nonce of its own each time, so no stretch of the archive is the same.
cp app/rootfs.enc first.enc; "$CAPSULE" seal -key dev.key -host self.host -outer app >/dev/null
[ "$(cmp -l first.enc app/rootfs.enc | wc -l)" -gt $((size * 99 / 100)) ] && pass "sealed twice, the archive is another one from its first byte to its last" || fail "two seals of one capsule share $((size - $(cmp -l first.enc app/rootfs.enc | wc -l))) bytes"

# One byte changed, anywhere after the mark: the inner cipher's check refuses it.
capsule changed; "$CAPSULE" seal -key dev.key -host self.host -outer app >/dev/null
flip app/rootfs.enc
"$CAPSULE" run -trust "$W/dev.pub" app 2>&1 | grep -q '^changed$' && fail "a capsule whose archive was changed still ran"
pass "an archive changed under the outer cipher is refused"
# The last 32 bytes are the outer cipher's own tag, which AES never sees.
capsule tagged; "$CAPSULE" seal -key dev.key -host self.host -outer app >/dev/null
last=$(($(wc -c < app/rootfs.enc) - 1)); b=$(tail -c 1 app/rootfs.enc | od -An -tu1 | tr -d ' ')
printf "\\$(printf %o $((b ^ 1)))" | dd of=app/rootfs.enc bs=1 seek=$last conv=notrunc 2>/dev/null
out=$("$CAPSULE" run -trust "$W/dev.pub" app 2>&1 || true)
echo "$out" | grep -q '^tagged$' && fail "a capsule ran although the outer cipher's tag had been changed"
echo "$out" | grep -q "tag of capsule's own cipher does not match" && pass "one bit of the outer cipher's tag changed: refused, and it says which check failed" || fail "the refusal does not name the tag: $out"
capsule shortened; "$CAPSULE" seal -key dev.key -host self.host -outer app >/dev/null
head -c $(($(wc -c < app/rootfs.enc) - 1)) app/rootfs.enc > short.enc; mv short.enc app/rootfs.enc
"$CAPSULE" run -trust "$W/dev.pub" app 2>&1 | grep -q '^shortened$' && fail "an archive one byte short was opened"
capsule lengthened; "$CAPSULE" seal -key dev.key -host self.host -outer app >/dev/null
printf x >> app/rootfs.enc
"$CAPSULE" run -trust "$W/dev.pub" app 2>&1 | grep -q '^lengthened$' && fail "an archive one byte long was opened"
pass "an archive a byte shorter or longer is refused"

# The mark is not what protects: an archive made without the outer cipher, marked as with it, does not open.
capsule relabelled; "$CAPSULE" seal -key dev.key -host self.host app >/dev/null
for mark in 2 3; do
  printf 'CAPSULE-ENC-%s\n' $mark | dd of=app/rootfs.enc bs=1 conv=notrunc 2>/dev/null
  "$CAPSULE" run -trust "$W/dev.pub" app 2>&1 | grep -q '^relabelled$' && fail "an archive marked as layered ($mark), but not, was opened"
done
for mark in 1 2; do
  capsule unlabelled; "$CAPSULE" seal -key dev.key -host self.host -outer app >/dev/null
  printf 'CAPSULE-ENC-%s\n' $mark | dd of=app/rootfs.enc bs=1 conv=notrunc 2>/dev/null
  "$CAPSULE" run -trust "$W/dev.pub" app 2>&1 | grep -q '^unlabelled$' && fail "a layered archive with its mark changed to $mark was opened"
done
pass "changing the mark opens nothing, either way"

# A host that has opened a capsule keeps the opened copy, and runs that. Its
# archive is still looked at: changed since, the capsule is refused; put
# back, it runs again without being opened a second time.
capsule kept; "$CAPSULE" seal -key dev.key -host self.host -outer app >/dev/null
[ "$(run)" = kept ] || fail "test: a sealed capsule did not run"
cp app/rootfs.enc good.enc
flip app/rootfs.enc
"$CAPSULE" run -trust "$W/dev.pub" app 2>&1 | grep -q '^kept$' && fail "a capsule already opened here ran although its archive had been changed since"
pass "a capsule this host has opened before is refused once its archive is changed"
cp good.enc app/rootfs.enc
[ "$(run)" = kept ] && pass "with the archive put back, it runs again" || fail "the capsule did not run with its archive restored: $("$CAPSULE" run -trust "$W/dev.pub" app 2>&1 | tail -2)"
rm app/rootfs.enc
"$CAPSULE" run -trust "$W/dev.pub" app 2>&1 | grep -q '^kept$' && fail "a capsule ran from the host's copy with no archive in its folder"
pass "without its archive, it does not run from the copy the host kept"

# ---- a host can require it ----
mkdir -p "$CAPSULE_CONFIG"; echo outer > "$CAPSULE_CONFIG/require"
capsule bare; "$CAPSULE" seal -key dev.key -host self.host app >/dev/null
out=$("$CAPSULE" run -trust "$W/dev.pub" app 2>&1 || true)
echo "$out" | grep -q '^bare$' && fail "a host that requires the outer cipher ran a capsule sealed without it"
echo "$out" | grep -q "sealed without -outer" && pass "a host that requires the outer cipher refuses a capsule sealed without it, and says why" || fail "the refusal does not say what is missing: $out"
capsule covered; "$CAPSULE" seal -key dev.key -host self.host -outer app >/dev/null
[ "$(run)" = covered ] && pass "the same host runs one sealed with it" || fail "a host that requires the outer cipher did not run a capsule sealed with it: $("$CAPSULE" run -trust "$W/dev.pub" app 2>&1 | tail -2)"
echo outr > "$CAPSULE_CONFIG/require"
"$CAPSULE" run -trust "$W/dev.pub" app 2>&1 | grep -q "not something a host can require" && pass "a requirement the host mistyped is an error, not ignored" || fail "a mistyped requirement was accepted: $("$CAPSULE" run -trust "$W/dev.pub" app 2>&1 | tail -2)"
rm "$CAPSULE_CONFIG/require"

# ---- the cipher in Rust, when it lies beside capsule ----
PROGRAM="$(dirname "$CAPSULE")/capsule-cipher"
if [ -x "$PROGRAM" ]; then
  "$PROGRAM" selftest >/dev/null || fail "capsule-cipher does not pass its own check: $("$PROGRAM" selftest 2>&1)"
  capsule by-program; CAPSULE_CIPHER=require "$CAPSULE" seal -key dev.key -host self.host -outer app >/dev/null || fail "sealing with the program required failed"
  [ "$(CAPSULE_CIPHER=off "$CAPSULE" run -trust "$W/dev.pub" app 2>&1 | tail -1)" = by-program ] && pass "what the Rust program sealed, the Go code opens" || fail "the Go code did not open what the program sealed: $(CAPSULE_CIPHER=off "$CAPSULE" run -trust "$W/dev.pub" app 2>&1 | tail -2)"
  capsule by-code; CAPSULE_CIPHER=off "$CAPSULE" seal -key dev.key -host self.host -outer app >/dev/null
  [ "$(CAPSULE_CIPHER=require "$CAPSULE" run -trust "$W/dev.pub" app 2>&1 | tail -1)" = by-code ] && pass "what the Go code sealed, the Rust program opens" || fail "the program did not open what the Go code sealed: $(CAPSULE_CIPHER=require "$CAPSULE" run -trust "$W/dev.pub" app 2>&1 | tail -2)"
  capsule mistyped
  CAPSULE_CIPHER=sometimes "$CAPSULE" seal -key dev.key -host self.host -outer app 2>&1 | grep -q "off, require, or not set" && pass "a mistyped CAPSULE_CIPHER is an error, not ignored" || fail "a mistyped CAPSULE_CIPHER was accepted"
  # capsule looks for the program beside itself only, and only trusts one nobody else can write.
  mkdir alone beside; cp "$CAPSULE" alone/capsule; cp "$CAPSULE" beside/capsule; cp "$PROGRAM" beside/capsule-cipher
  capsule nowhere
  out=$(CAPSULE_CIPHER=require alone/capsule seal -key dev.key -host self.host -outer app 2>&1) && fail "the program was required, is not beside capsule, and the seal went ahead"
  echo "$out" | grep -q "not beside the capsule binary" || fail "the refusal does not say that the program is missing: $out"
  alone/capsule seal -key dev.key -host self.host -outer app >/dev/null && [ "$(head -c 13 app/rootfs.enc)" = CAPSULE-ENC-3 ] && pass "without the program beside it capsule does the work itself; required, it says there is none" || fail "capsule without the program beside it did not seal"
  CAPSULE_CIPHER=require beside/capsule seal -key dev.key -host self.host -outer app >/dev/null || fail "a program beside a copy of capsule was not used: $(CAPSULE_CIPHER=require beside/capsule seal -key dev.key -host self.host -outer app 2>&1)"
  chmod o+w beside/capsule-cipher
  out=$(CAPSULE_CIPHER=require beside/capsule seal -key dev.key -host self.host -outer app 2>&1) && fail "a program that anyone can write was given the key"
  echo "$out" | grep -q "only its owner can write" && pass "a program that others can write is not trusted with a key" || fail "the refusal does not say why: $out"
  beside/capsule seal -key dev.key -host self.host -outer app >/dev/null || fail "with an untrusted program beside it, capsule did not fall back to its own code"
else
  echo "note capsule-cipher is not installed beside $CAPSULE: the Go code did all of the above"
fi

if [ -n "$OLD" ]; then
  capsule foreign; "$CAPSULE" seal -key dev.key -host self.host -outer app >/dev/null
  "$OLD" run -trust "$W/dev.pub" app 2>&1 | grep -q '^foreign$' && fail "a version that does not know the outer cipher ran a capsule sealed with it"
  pass "a version from before the outer cipher refuses such a capsule"
fi
if [ -n "$V1" ]; then
  capsule earlier; "$V1" seal -key dev.key -host self.host -outer app >/dev/null
  [ "$(head -c 13 app/rootfs.enc)" = CAPSULE-ENC-2 ] || fail "test: the earlier binary did not write version 1 of the cipher"
  [ "$(run)" = earlier ] && pass "a capsule sealed under version 1 of the cipher still runs" || fail "a capsule sealed under version 1 did not run: $("$CAPSULE" run -trust "$W/dev.pub" app 2>&1 | tail -2)"
  echo outer > "$CAPSULE_CONFIG/require"
  [ "$(run)" = earlier ] && pass "and a host that requires the outer cipher accepts it" || fail "a host that requires the outer cipher refused version 1: $("$CAPSULE" run -trust "$W/dev.pub" app 2>&1 | tail -2)"
  rm "$CAPSULE_CONFIG/require"
  capsule later; "$CAPSULE" seal -key dev.key -host self.host -outer app >/dev/null
  "$V1" run -trust "$W/dev.pub" app 2>&1 | grep -q '^later$' && fail "a version that knows only version 1 ran a capsule sealed under version 2"
  pass "a version that knows only version 1 refuses a capsule sealed under version 2"
fi
echo "all outer cipher checks passed"
