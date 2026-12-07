#!/bin/sh
# Build capsule's packages from an unpacked release archive:
#
#   sh dist/package/build.sh <unpacked archive> <version> <amd64|arm64> <output folder>
#
# It makes a .deb, an .rpm and an .apk with nfpm (https://nfpm.goreleaser.com),
# which must be on PATH. The packages put the program in /usr/bin and the
# units in /usr/lib/systemd, where a distribution's packages belong, so the
# unit files are copied with that path in place of /usr/local/bin. The
# program comes from the archive; the units, the AppArmor profile and the
# scripts come from this checkout's dist/, which at a release is the same.
#
# One unit is the exception: capsule@.service goes in /etc/systemd/system.
# systemd 256 and later ships a unit of that very name for a feature of its
# own, in /usr/lib/systemd/system, and two packages cannot own one file. The
# copy in /etc is the one systemd uses, as it is after dist/install.sh.
#
#   GPG_KEY_FILE   an OpenPGP private key file: the .rpm is signed with it
#   APK_KEY_FILE   an RSA private key file named <name>.rsa: the .apk is signed with it
#
# The release workflow runs this; see docs/INSTALL.md for the repositories.
set -eu
[ $# = 4 ] || { echo "usage: sh dist/package/build.sh <unpacked archive> <version> <amd64|arm64> <output folder>"; exit 1; }
SRC=$(realpath "$1"); VERSION=$2; ARCH=$3; OUT=$4
HERE=$(dirname "$(realpath "$0")")
DIST=$(dirname "$HERE")
case "$ARCH" in amd64|arm64) ;; *) echo "arch must be amd64 or arm64"; exit 1 ;; esac
[ -x "$SRC/capsule" ] && [ -f "$SRC/LICENSE" ] || { echo "$SRC is not an unpacked capsule release"; exit 1; }
mkdir -p "$OUT"; OUT=$(realpath "$OUT")

stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
mkdir -p "$stage/systemd" "$stage/openrc"
for unit in capsule@.service capsule-orders.service capsule-orders.timer capsule-helper.socket capsule-helper@.service; do
  sed 's#/usr/local/bin/capsule#/usr/bin/capsule#g' "$DIST/systemd/$unit" > "$stage/systemd/$unit"
done
for script in capsule capsule-helper capsule-orders; do
  sed 's#/usr/local/bin/capsule#/usr/bin/capsule#g' "$DIST/openrc/$script" > "$stage/openrc/$script"
done
if grep -rq '/usr/local/bin' "$stage"; then echo "a unit still names /usr/local/bin"; exit 1; fi
# Hands users the cpu and cpuset controllers, so a capsule run without root can pin itself to cores.
printf '[Service]\nDelegate=cpu cpuset io memory pids\n' > "$stage/90-capsule.conf"

cipher=""
if [ -x "$SRC/capsule-cipher" ]; then
  cipher="
  - src: $SRC/capsule-cipher
    dst: /usr/bin/capsule-cipher
    file_info: {mode: 0755}"
fi
rpmsig=""; apksig=""
if [ -n "${GPG_KEY_FILE:-}" ]; then rpmsig="
  signature:
    key_file: $GPG_KEY_FILE"; fi
if [ -n "${APK_KEY_FILE:-}" ]; then apksig="
  signature:
    key_file: $APK_KEY_FILE
    key_name: $(basename "$APK_KEY_FILE" .rsa)"; fi

cat > "$stage/nfpm.yaml" <<YAML
name: capsule
arch: $ARCH
platform: linux
version: $VERSION
release: 1
section: admin
priority: optional
maintainer: capsule <efops@users.noreply.github.com>
vendor: capsule
homepage: https://runcapsule.io
license: FSL-1.1-ALv2
description: |-
  A runtime that runs nothing unless it is sealed, trusted and allowed.
  A capsule is a signed directory: a manifest, a root filesystem and a
  signature over both. There is no daemon, no image format and no registry.
contents:
  - src: $SRC/capsule
    dst: /usr/bin/capsule
    file_info: {mode: 0755}$cipher
  - src: $DIST/apparmor/capsule
    dst: /usr/share/capsule/apparmor/capsule
    file_info: {mode: 0644}
  - src: $SRC/LICENSE
    dst: /usr/share/licenses/capsule/LICENSE
    file_info: {mode: 0644}
  - src: $SRC/licenses/mceliece-BSD.txt
    dst: /usr/share/licenses/capsule/mceliece-BSD.txt
    file_info: {mode: 0644}
  - src: $SRC/README.md
    dst: /usr/share/doc/capsule/README.md
    file_info: {mode: 0644}
  - src: $SRC/CHANGELOG.md
    dst: /usr/share/doc/capsule/CHANGELOG.md
    file_info: {mode: 0644}
  - src: $stage/systemd/capsule@.service
    dst: /etc/systemd/system/capsule@.service
    file_info: {mode: 0644}
    packager: deb
  - src: $stage/systemd/capsule-orders.service
    dst: /usr/lib/systemd/system/capsule-orders.service
    file_info: {mode: 0644}
    packager: deb
  - src: $stage/systemd/capsule-orders.timer
    dst: /usr/lib/systemd/system/capsule-orders.timer
    file_info: {mode: 0644}
    packager: deb
  - src: $stage/systemd/capsule-helper.socket
    dst: /usr/lib/systemd/system/capsule-helper.socket
    file_info: {mode: 0644}
    packager: deb
  - src: $stage/systemd/capsule-helper@.service
    dst: /usr/lib/systemd/system/capsule-helper@.service
    file_info: {mode: 0644}
    packager: deb
  - src: $stage/systemd/capsule-orders.service
    dst: /usr/lib/systemd/user/capsule-orders.service
    file_info: {mode: 0644}
    packager: deb
  - src: $stage/systemd/capsule-orders.timer
    dst: /usr/lib/systemd/user/capsule-orders.timer
    file_info: {mode: 0644}
    packager: deb
  - src: $stage/90-capsule.conf
    dst: /usr/lib/systemd/system/user@.service.d/90-capsule.conf
    file_info: {mode: 0644}
    packager: deb
  - src: $stage/systemd/capsule@.service
    dst: /etc/systemd/system/capsule@.service
    file_info: {mode: 0644}
    packager: rpm
  - src: $stage/systemd/capsule-orders.service
    dst: /usr/lib/systemd/system/capsule-orders.service
    file_info: {mode: 0644}
    packager: rpm
  - src: $stage/systemd/capsule-orders.timer
    dst: /usr/lib/systemd/system/capsule-orders.timer
    file_info: {mode: 0644}
    packager: rpm
  - src: $stage/systemd/capsule-helper.socket
    dst: /usr/lib/systemd/system/capsule-helper.socket
    file_info: {mode: 0644}
    packager: rpm
  - src: $stage/systemd/capsule-helper@.service
    dst: /usr/lib/systemd/system/capsule-helper@.service
    file_info: {mode: 0644}
    packager: rpm
  - src: $stage/systemd/capsule-orders.service
    dst: /usr/lib/systemd/user/capsule-orders.service
    file_info: {mode: 0644}
    packager: rpm
  - src: $stage/systemd/capsule-orders.timer
    dst: /usr/lib/systemd/user/capsule-orders.timer
    file_info: {mode: 0644}
    packager: rpm
  - src: $stage/90-capsule.conf
    dst: /usr/lib/systemd/system/user@.service.d/90-capsule.conf
    file_info: {mode: 0644}
    packager: rpm
  - src: $stage/openrc/capsule
    dst: /etc/init.d/capsule
    file_info: {mode: 0755}
    packager: apk
  - src: $stage/openrc/capsule-helper
    dst: /etc/init.d/capsule-helper
    file_info: {mode: 0755}
    packager: apk
  - src: $stage/openrc/capsule-orders
    dst: /etc/init.d/capsule-orders
    file_info: {mode: 0755}
    packager: apk
scripts:
  postinstall: $HERE/postinstall.sh
  preremove: $HERE/preremove.sh
  postremove: $HERE/postremove.sh
overrides:
  deb:
    recommends: [uidmap, wireguard-tools, cryptsetup-bin, e2fsprogs, nftables, dbus-user-session]
  rpm:
    recommends: [shadow-utils, wireguard-tools, cryptsetup, e2fsprogs, nftables]
  apk:
    depends: [shadow-uidmap, wireguard-tools, cryptsetup, e2fsprogs, nftables, util-linux]
rpm:
  group: System Environment/Base
  summary: A runtime that runs nothing unless it is sealed, trusted and allowed$rpmsig
apk:$apksig
YAML
# "apk:" with nothing under it is not valid YAML for nfpm; drop it when unsigned.
[ -n "$apksig" ] || sed -i.bak '$d' "$stage/nfpm.yaml"

for kind in deb rpm apk; do
  nfpm package --config "$stage/nfpm.yaml" --packager "$kind" --target "$OUT/"
done
ls -l "$OUT"
