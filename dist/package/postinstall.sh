#!/bin/sh
# Run by the package manager after capsule's files are in place (deb, rpm and
# apk alike). It does what dist/install.sh does beyond copying files, and like
# it turns on nothing but the helper's socket (on OpenRC, its listener).
set -e

for d in /etc/capsule /etc/capsule/trust.d /etc/capsule/peers.d /etc/capsule/grants.d /etc/capsule/revoked.d \
         /etc/capsule/policy.d /etc/capsule/recovery.d /etc/capsule/apps /etc/capsule/operators.d; do
  [ -d "$d" ] || install -d -m 755 "$d"
done
[ -d /var/lib/capsule ] || install -d -m 700 /var/lib/capsule
[ -d /var/lib/capsule/apps ] || install -d -m 755 /var/lib/capsule/apps

# Members of this group may use the helper. It starts empty.
if ! grep -q '^capsule:' /etc/group 2>/dev/null; then
  groupadd --system capsule 2>/dev/null || addgroup -S capsule 2>/dev/null || true
fi

# The profile is for AppArmor 4 (Ubuntu 24.04 and later). Older AppArmor
# neither needs it nor can read it, so it is only put in place where it fits.
if [ -e /etc/apparmor.d/abi/4.0 ] && command -v apparmor_parser >/dev/null 2>&1; then
  install -m 644 /usr/share/capsule/apparmor/capsule /etc/apparmor.d/capsule
  apparmor_parser -r /etc/apparmor.d/capsule 2>/dev/null || true
fi

if [ -d /run/systemd/system ]; then
  systemctl daemon-reload 2>/dev/null || true
  systemctl enable --now capsule-helper.socket 2>/dev/null || true
elif [ -x /etc/init.d/capsule-helper ] && command -v rc-update >/dev/null 2>&1; then
  # OpenRC: the helper's listener stands in for the socket. In a container
  # being built there is no OpenRC running, and starting it fails quietly.
  # A capsule without root and without the helper makes its mesh tunnel
  # through /dev/net/tun, which is there only once the module is loaded.
  if [ -d /etc/modules-load.d ]; then
    echo tun > /etc/modules-load.d/capsule.conf
    modprobe tun 2>/dev/null || true
  fi
  rc-update add capsule-helper default >/dev/null 2>&1 || true
  rc-service capsule-helper restart >/dev/null 2>&1 || true
fi

# An earlier install by dist/install.sh would be found first and its units
# would be used in place of the package's.
if [ -e /usr/local/bin/capsule ] && [ -z "${CAPSULE_INSTALLER:-}" ]; then   # the one-line installer removes it itself
  echo "capsule: an earlier copy is in /usr/local/bin and will be used in place of this package."
  echo "         Remove it with:  curl -fsSL https://runcapsule.io/install.sh | sudo sh -s -- remove-archive"
fi
exit 0
