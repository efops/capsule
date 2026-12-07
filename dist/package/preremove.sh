#!/bin/sh
# Run by the package manager before capsule's files are taken away. On an
# upgrade it does nothing: running capsules go on under the program that
# started them. Settings in /etc/capsule and data in /var/lib/capsule are
# never touched, by removal or by purge.
set -e
case "${1:-remove}" in
  remove|purge|0) ;;   # deb says remove, rpm says 0, apk says nothing
  *) exit 0 ;;         # an upgrade
esac

if [ -n "$(capsule ps 2>/dev/null | tail -n +2)" ]; then
  echo "capsule: capsules are still running; stop them first (capsule ps, capsule kill, systemctl stop 'capsule@*')" >&2
  exit 1
fi
if [ -d /run/systemd/system ]; then
  systemctl disable --now capsule-helper.socket capsule-orders.timer 2>/dev/null || true
elif command -v rc-service >/dev/null 2>&1; then
  if [ "$(cat /etc/modules-load.d/capsule.conf 2>/dev/null)" = tun ]; then rm -f /etc/modules-load.d/capsule.conf; fi
  for script in capsule-helper capsule-orders $(cd /etc/init.d && ls -d capsule-orders.* 2>/dev/null); do
    rc-service "$script" stop >/dev/null 2>&1 || true
    rc-update del "$script" default >/dev/null 2>&1 || true
  done
  rm -f /etc/init.d/capsule-orders.*
fi
if [ -f /etc/apparmor.d/capsule ]; then
  apparmor_parser -R /etc/apparmor.d/capsule 2>/dev/null || true
  rm -f /etc/apparmor.d/capsule
fi
exit 0
