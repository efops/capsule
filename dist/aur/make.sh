#!/bin/sh
# Writes the Arch Linux package of a capsule release:
#
#   sh dist/aur/make.sh <version> <the release's SHA256SUMS> <output folder> [name]
#
# The output folder then holds PKGBUILD and capsule.install. The package
# installs the release's own binaries, checked against the release's SHA-256
# list, as the .deb and the .rpm do. `makepkg -si` in that folder builds and
# installs it; `makepkg --printsrcinfo > .SRCINFO` makes the third file the
# AUR wants.
#
# The name is `capsule` for capsule's own pacman repository, as every other
# distribution's package is named. Without a name it is `runcapsule-bin`, the
# recipe for the AUR, where `capsule-bin` is another program. Either takes
# the other's place.
#
# The Packages workflow runs this for every release, builds and installs
# both in an Arch container, puts the packages named capsule into the
# repository and attaches the recipe for the AUR to the release. Putting
# that in the AUR is the maintainer's to do: see docs/INSTALL.md.
set -eu
[ $# = 3 ] || [ $# = 4 ] || { echo "usage: sh dist/aur/make.sh <version> <SHA256SUMS> <output folder> [capsule|runcapsule-bin]"; exit 1; }
VERSION=$1; SUMS=$2; OUT=$3; NAME=${4:-runcapsule-bin}
case "$NAME" in
  capsule) RELATIONS="conflicts=('runcapsule-bin' 'capsule-bin')\\nreplaces=('runcapsule-bin')" ;;
  runcapsule-bin) RELATIONS="provides=(\"capsule=\$pkgver\")\\nconflicts=('capsule' 'capsule-bin')" ;;
  *) echo "the package is named capsule or runcapsule-bin, not $NAME"; exit 1 ;;
esac
HERE=$(dirname "$(realpath "$0")")
sum() { awk -v f="capsule-$VERSION-linux-$1.tar.gz" '$2 == f || $2 == "*" f { print $1 }' "$SUMS"; }
AMD64=$(sum amd64); ARM64=$(sum arm64)
[ ${#AMD64} = 64 ] && [ ${#ARM64} = 64 ] || { echo "$SUMS does not list the archives of $VERSION"; exit 1; }
mkdir -p "$OUT"
sed -e "s/@NAME@/$NAME/" -e "s/@RELATIONS@/$RELATIONS/" -e "s/@VERSION@/$VERSION/" -e "s/@SHA256_AMD64@/$AMD64/" -e "s/@SHA256_ARM64@/$ARM64/" "$HERE/PKGBUILD.in" > "$OUT/PKGBUILD"
cp "$HERE/capsule.install" "$OUT/capsule.install"
if grep -q '@[A-Z0-9_]*@' "$OUT/PKGBUILD"; then echo "PKGBUILD still has a placeholder"; exit 1; fi
echo "wrote $OUT/PKGBUILD and $OUT/capsule.install for capsule $VERSION, named $NAME"
