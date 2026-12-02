#!/bin/sh
# capsule's own cipher, laid over the standard one. As root or without:
#   sudo sh test/outer.sh /usr/local/bin/capsule [a capsule binary older than 0.12.0]
set -eu
CAPSULE=$(realpath "$1")
OLD=${2:+$(realpath "$2")}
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
[ "$(head -c 13 app/rootfs.enc)" = CAPSULE-ENC-2 ] && pass "seal -outer marks the archive as carrying capsule's own cipher" || fail "seal -outer did not mark the archive: $(head -c 13 app/rootfs.enc)"
[ "$(wc -c < app/rootfs.enc)" = "$size" ] && pass "the outer cipher adds no bytes" || fail "the layered archive is $(wc -c < app/rootfs.enc) bytes, the plain one $size"
# 300,000 zeros compress to nothing and repeat in every AES chunk position; under either cipher no long run of one byte may be left.
[ "$(tail -c 200000 app/rootfs.enc | tr -d '\000' | wc -c)" -gt 198000 ] || fail "the archive is not noise"
[ "$(run)" = layered ] && pass "a capsule sealed with the outer cipher runs" || fail "a capsule sealed with -outer did not run: $("$CAPSULE" run -trust "$W/dev.pub" app 2>&1 | tail -2)"

# One byte changed, anywhere after the mark: the inner cipher's check refuses it.
capsule changed; "$CAPSULE" seal -key dev.key -host self.host -outer app >/dev/null
flip app/rootfs.enc
"$CAPSULE" run -trust "$W/dev.pub" app 2>&1 | grep -q '^changed$' && fail "a capsule whose archive was changed still ran"
pass "an archive changed under the outer cipher is refused"

# The mark is not what protects: an archive made without the outer cipher, marked as with it, does not open.
capsule relabelled; "$CAPSULE" seal -key dev.key -host self.host app >/dev/null
printf 'CAPSULE-ENC-2\n' | dd of=app/rootfs.enc bs=1 conv=notrunc 2>/dev/null
"$CAPSULE" run -trust "$W/dev.pub" app 2>&1 | grep -q '^relabelled$' && fail "an archive marked as layered, but not, was opened"
capsule unlabelled; "$CAPSULE" seal -key dev.key -host self.host -outer app >/dev/null
printf 'CAPSULE-ENC-1\n' | dd of=app/rootfs.enc bs=1 conv=notrunc 2>/dev/null
"$CAPSULE" run -trust "$W/dev.pub" app 2>&1 | grep -q '^unlabelled$' && fail "a layered archive with its mark changed was opened"
pass "changing the mark opens nothing, either way"

if [ -n "$OLD" ]; then
  capsule foreign; "$CAPSULE" seal -key dev.key -host self.host -outer app >/dev/null
  "$OLD" run -trust "$W/dev.pub" app 2>&1 | grep -q '^foreign$' && fail "a version that does not know the outer cipher ran a capsule sealed with it"
  pass "a version from before the outer cipher refuses such a capsule"
fi
echo "all outer cipher checks passed"
