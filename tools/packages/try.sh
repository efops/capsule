#!/bin/sh
# Tries capsule's repositories from inside a container of one distribution:
# installs with site/install.sh from the address in CAPSULE_SITE, checks what
# the package manager put in place, upgrades nothing and removes it again.
#
#   docker run --rm --network host -e CAPSULE_SITE=http://127.0.0.1:8099 \
#     -v "$PWD:/src:ro" debian:12 sh /src/tools/packages/try.sh
#
# The Packages workflow runs it on pull requests, against repositories signed
# with keys made for that run.
set -eu
. /etc/os-release
echo "== $PRETTY_NAME"
if ! command -v curl >/dev/null 2>&1 && ! command -v wget >/dev/null 2>&1; then
  if command -v apt-get >/dev/null 2>&1; then apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq curl ca-certificates >/dev/null
  elif command -v dnf >/dev/null 2>&1; then dnf install -y -q curl >/dev/null
  elif command -v zypper >/dev/null 2>&1; then zypper --non-interactive --quiet install curl >/dev/null
  elif command -v pacman >/dev/null 2>&1; then pacman -Sy --noconfirm --needed curl >/dev/null
  fi
fi
sh /src/site/install.sh
[ -x /usr/bin/capsule ] && [ -x /usr/bin/capsule-cipher ] || { echo "capsule is not in /usr/bin"; exit 1; }
/usr/bin/capsule version
/usr/bin/capsule-cipher version
[ -d /etc/capsule/trust.d ] && [ -d /var/lib/capsule/apps ] || { echo "the folders were not made"; exit 1; }
grep -q '^capsule:' /etc/group || { echo "the group was not made"; exit 1; }
if command -v dpkg-query >/dev/null 2>&1; then dpkg-query -W capsule
elif command -v rpm >/dev/null 2>&1; then
  rpm -q capsule
  rpm -qi capsule | grep -i '^Signature' | grep -qvi none || { echo "the rpm is not signed"; exit 1; }
elif command -v pacman >/dev/null 2>&1; then
  pacman -Q runcapsule-bin
  grep -q "^Server = $CAPSULE_SITE/arch/" /etc/pacman.conf || { echo "pacman was not told of the repository"; exit 1; }
  pacman -Si runcapsule-bin | grep -q '^Repository *: capsule' || { echo "pacman does not see the package in the repository"; exit 1; }
  # A package whose signature does not hold is refused: pacman checks each one it installs from a repository.
  pacman -Qi runcapsule-bin | grep -q '^Validated By *:.*Signature' || { echo "the package was installed without its signature being checked"; exit 1; }
else apk info -e capsule; fi
# The package manager, asked by itself, finds the package in the repository it was told of.
if command -v apt-cache >/dev/null 2>&1; then apt-cache policy capsule | grep -q "$CAPSULE_SITE/apt" || { echo "apt does not see the repository"; exit 1; }; fi
# What a host keeps there must outlive the package; pacman takes away folders it finds empty, so one is given something to keep.
echo kept > /etc/capsule/trust.d/try.pub
sh /src/site/install.sh remove
if [ -e /usr/bin/capsule ] || [ -e /usr/bin/capsule-cipher ]; then echo "capsule is still there after remove"; exit 1; fi
[ "$(cat /etc/capsule/trust.d/try.pub 2>/dev/null)" = kept ] || { echo "settings were removed without --purge"; exit 1; }
[ ! -e /etc/apt/sources.list.d/capsule.list ] && [ ! -e /etc/yum.repos.d/capsule.repo ] && [ ! -e /etc/zypp/repos.d/capsule.repo ] || { echo "the repository was left behind"; exit 1; }
if [ -f /etc/pacman.conf ] && grep -q -e '^\[capsule\]' -e 'capsule-key' /etc/pacman.conf; then echo "the repository was left behind in pacman.conf"; exit 1; fi
echo "ok: $PRETTY_NAME"
