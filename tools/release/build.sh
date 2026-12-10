#!/bin/sh
# Builds a release of capsule from the source it stands in:
#
#   sh tools/release/build.sh <version> <output folder>
#
# The output folder then holds capsule-<version>-linux-amd64.tar.gz, the
# same for arm64, SHA256SUMS and notes.md (the changelog's section). It
# needs Go, cargo with the two musl targets, and GNU tar: it is written for
# the Release workflow, which is where releases are built, and runs the same
# on any Linux machine.
#
# The version must be the one the program reports and the changelog
# describes, so that a release cannot be cut from a tree that is not ready.
#
# A release candidate is asked for as <version>-rc.<n>, for example
# 0.22.0-rc.1. It is built from the source of the release it is a candidate
# for (the tree is at 0.22.0, the changelog has that section), and only the
# program's report of its version is different: capsule 0.22.0-rc.1.
set -eu
[ $# = 2 ] || { echo "usage: sh tools/release/build.sh <version> <output folder>"; exit 1; }
VERSION=$1; OUT=$2
cd "$(dirname "$(realpath "$0")")/../.."
printf '%s\n' "$VERSION" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+(-rc\.[1-9][0-9]*)?$' || { echo "$VERSION is not a version (0.22.0) or a candidate (0.22.0-rc.1)"; exit 1; }
BASE=${VERSION%%-*}
CANDIDATE=""; [ "$BASE" = "$VERSION" ] || CANDIDATE=${VERSION#*-}
grep -q "^const version = \"$BASE\"\$" scaffold.go || { echo "scaffold.go is not at $BASE"; exit 1; }
grep -q "^version = \"$BASE\"\$" cipher/Cargo.toml || { echo "cipher/Cargo.toml is not at $BASE"; exit 1; }
grep -q "^## $BASE\$" CHANGELOG.md || { echo "CHANGELOG.md has no section for $BASE"; exit 1; }
mkdir -p "$OUT"
OUT=$(realpath "$OUT")
work=$(mktemp -d); trap 'rm -rf "$work"' EXIT

# -trimpath: the binary does not carry the paths of the machine that built it.
for arch in amd64 arm64; do
  GOOS=linux GOARCH=$arch CGO_ENABLED=0 go build -trimpath ${CANDIDATE:+-ldflags "-X main.candidate=$CANDIDATE"} -o "$work/capsule-$arch" .
done
RUSTFLAGS="-C linker=rust-lld" cargo build --quiet --release --locked --manifest-path cipher/Cargo.toml \
  --target x86_64-unknown-linux-musl --target aarch64-unknown-linux-musl
cp cipher/target/x86_64-unknown-linux-musl/release/capsule-cipher "$work/capsule-cipher-amd64"
cp cipher/target/aarch64-unknown-linux-musl/release/capsule-cipher "$work/capsule-cipher-arm64"

# What was built is what it should be, where this machine can run it.
machine() { od -An -tx1 -j18 -N2 "$1" | tr -d ' \n'; }
for f in capsule capsule-cipher; do
  [ "$(machine "$work/$f-amd64")" = 3e00 ] || { echo "$f for amd64 is not an x86-64 program"; exit 1; }
  [ "$(machine "$work/$f-arm64")" = b700 ] || { echo "$f for arm64 is not an arm64 program"; exit 1; }
done
case "$(uname -sm)" in
  "Linux x86_64") mine=amd64 ;;
  "Linux aarch64") mine=arm64 ;;
  *) mine="" ;;
esac
if [ -n "$mine" ]; then
  [ "$("$work/capsule-$mine" version)" = "capsule $VERSION" ] || { echo "the program does not report $VERSION"; exit 1; }
  "$work/capsule-cipher-$mine" selftest
fi

# The time of the commit on every file, names in order and no owner: the
# same source gives the same archive, whoever packs it.
when=$(git log -1 --format=%cI 2>/dev/null || date -u +%Y-%m-%dT%H:%M:%SZ)
for arch in amd64 arm64; do
  name=capsule-$VERSION-linux-$arch
  mkdir -p "$work/$name/licenses"
  install -m 755 "$work/capsule-$arch" "$work/$name/capsule"
  install -m 755 "$work/capsule-cipher-$arch" "$work/$name/capsule-cipher"
  cp LICENSE CHANGELOG.md README.md "$work/$name/"
  cp internal/mceliece/LICENSE "$work/$name/licenses/mceliece-BSD.txt"
  git ls-files -z dist docs demo | tar --null -T - -cf - | tar -xf - -C "$work/$name"
  tar --sort=name --owner=0 --group=0 --numeric-owner --mtime="$when" -C "$work" -cf - "$name" | gzip -n -9 > "$OUT/$name.tar.gz"
done
(cd "$OUT" && sha256sum capsule-"$VERSION"-linux-amd64.tar.gz capsule-"$VERSION"-linux-arm64.tar.gz > SHA256SUMS && cat SHA256SUMS)
awk -v v="$BASE" '$0 == "## " v { on = 1; next } /^## / { on = 0 } on' CHANGELOG.md > "$work/section.md"
[ -s "$work/section.md" ] || { echo "the changelog's section for $BASE is empty"; exit 1; }
if [ -n "$CANDIDATE" ]; then
  {
    printf '**This is a release candidate of %s, for trying out before the release.** ' "$BASE"
    printf 'It is not in the package repositories and the one-line installer does not pick it unless asked: `curl -fsSL https://runcapsule.io/install.sh | sudo CAPSULE_VERSION=%s sh` installs it from its archive. ' "$VERSION"
    printf 'It has not been through the full test matrix; the release is. What follows is the changelog of %s as it stands, and may change before the release. Problems: https://github.com/efops/capsule/issues\n' "$BASE"
    cat "$work/section.md"
  } > "$OUT/notes.md"
else
  cp "$work/section.md" "$OUT/notes.md"
fi
echo "built capsule $VERSION in $OUT"
