#!/bin/sh
# Run by the package manager after capsule's files are gone.
if [ -d /run/systemd/system ]; then
  systemctl daemon-reload 2>/dev/null || true
fi
exit 0
