#!/bin/sh
# Install capsule on a Linux host:   sudo sh dist/install.sh <path to the capsule binary>
# Puts the binary in /usr/local/bin, creates the directories capsule uses,
# installs the systemd units (the helper's socket is turned on; the timer that
# makes a host obey orders is not, until you enable it), and on hosts with AppArmor the profile that lets
# capsule run without root. Safe to run again to upgrade.
set -eu
[ "$(id -u)" = 0 ] || { echo "run this as root (sudo)"; exit 1; }
[ $# = 1 ] && [ -f "$1" ] || { echo "usage: sudo sh dist/install.sh <path to the capsule binary>"; exit 1; }
HERE=$(dirname "$(realpath "$0")")

[ "$(realpath "$1")" = /usr/local/bin/capsule ] || install -D -m 755 "$1" /usr/local/bin/capsule
# capsule-cipher, capsule's own cipher in Rust, is optional: capsule uses it
# when it lies beside it and does the same work itself when it does not. It
# is taken from beside the binary given: capsule-cipher next to capsule, or
# capsule-cipher-linux-amd64 next to capsule-linux-amd64.
CIPHER="$(dirname "$(realpath "$1")")/$(basename "$1" | sed 's/^capsule/capsule-cipher/')"
if [ -f "$CIPHER" ] && [ "$CIPHER" != /usr/local/bin/capsule-cipher ]; then
  install -o root -g root -m 755 "$CIPHER" /usr/local/bin/capsule-cipher
fi
# On the RHEL family and openSUSE, sudo does not look in /usr/local/bin, so
# `sudo capsule` would not be found. A link where sudo does look fixes that.
if grep -rhs '^[^#]*secure_path' /etc/sudoers /etc/sudoers.d 2>/dev/null | grep -q . &&
   ! grep -rhs '^[^#]*secure_path' /etc/sudoers /etc/sudoers.d 2>/dev/null | grep -q '/usr/local/bin'; then
  if [ ! -e /usr/bin/capsule ] || [ "$(readlink /usr/bin/capsule 2>/dev/null)" = /usr/local/bin/capsule ]; then
    ln -sf /usr/local/bin/capsule /usr/bin/capsule
  fi
fi
install -d -m 755 /etc/capsule /etc/capsule/trust.d /etc/capsule/peers.d /etc/capsule/grants.d /etc/capsule/revoked.d \
  /etc/capsule/policy.d /etc/capsule/recovery.d /etc/capsule/apps
install -d -m 700 /var/lib/capsule
install -d -m 755 /var/lib/capsule/apps

install -d -m 755 /etc/capsule/operators.d
# Members of this group may use the helper: fast tunnels, sized and encrypted
# volumes, the encrypted store and ports below 1024, all without root.
grep -q '^capsule:' /etc/group 2>/dev/null || groupadd --system capsule 2>/dev/null || addgroup -S capsule 2>/dev/null || true

if [ -d /etc/systemd/system ]; then
  for unit in capsule@.service capsule-orders.service capsule-orders.timer capsule-helper.socket capsule-helper@.service; do
    install -m 644 "$HERE/systemd/$unit" "/etc/systemd/system/$unit"
  done
  # The same timer for a user who runs capsules without root: systemctl --user enable --now capsule-orders.timer
  install -d -m 755 /etc/systemd/user
  install -m 644 "$HERE/systemd/capsule-orders.service" "$HERE/systemd/capsule-orders.timer" /etc/systemd/user/
  # Lets a capsule run without root pin itself to dedicated cores: systemd
  # hands users no say over cores unless told to. It applies to each user
  # from their next login.
  install -d -m 755 /etc/systemd/system/user@.service.d
  # Named to sort after a distribution's own settings: openSUSE ships one that takes the controllers away.
  rm -f /etc/systemd/system/user@.service.d/10-capsule.conf # where capsule 0.4.0 put it
  printf '[Service]\nDelegate=cpu cpuset io memory pids\n' > /etc/systemd/system/user@.service.d/90-capsule.conf
  systemctl daemon-reload 2>/dev/null || true
  if grep -q '^capsule:' /etc/group 2>/dev/null; then
    systemctl enable --now capsule-helper.socket 2>/dev/null || true
  fi
fi
# A host with OpenRC in place of systemd (Alpine, Gentoo) gets the service
# scripts. The helper's is turned on, as its socket is on a host with systemd;
# the one that makes the host obey orders is not, until you add it.
if [ -d /etc/init.d ] && command -v openrc-run >/dev/null 2>&1; then
  for script in capsule capsule-helper capsule-orders; do
    install -m 755 "$HERE/openrc/$script" "/etc/init.d/$script"
  done
  # A capsule without root and without the helper makes its mesh tunnel
  # through /dev/net/tun, which is there only once the module is loaded.
  if [ ! -d /run/systemd/system ] && [ -d /etc/modules-load.d ]; then
    echo tun > /etc/modules-load.d/capsule.conf
    modprobe tun 2>/dev/null || true
  fi
  if [ ! -d /run/systemd/system ] && grep -q '^capsule:' /etc/group 2>/dev/null; then
    rc-update add capsule-helper default >/dev/null 2>&1 || true
    rc-service capsule-helper restart >/dev/null 2>&1 || true
  fi
fi
# The profile is for AppArmor 4 (Ubuntu 24.04 and later), which is what stops
# programs without one from running capsules without root. Older AppArmor
# neither needs the profile nor can read it.
if [ -d /etc/apparmor.d/abi ] && [ -e /etc/apparmor.d/abi/4.0 ] && command -v apparmor_parser >/dev/null 2>&1; then
  install -m 644 "$HERE/apparmor/capsule" /etc/apparmor.d/capsule
  apparmor_parser -r /etc/apparmor.d/capsule
fi
echo "installed $(/usr/local/bin/capsule version)"
# What this host is ready for, and what is still to do. It changes nothing,
# and a host that trusts no key yet has not failed to install. The one-line
# installer says it itself, after this.
if [ -z "${CAPSULE_INSTALLER:-}" ]; then
  echo
  /usr/local/bin/capsule doctor || true
fi
