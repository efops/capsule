# Shared by the demos: a folder of their own, and each command shown before it runs.
CAPSULE=$(command -v "${1:-capsule}") || { echo "capsule is not installed: see docs/INSTALL.md"; exit 1; }
BUSYBOX=$(command -v busybox) || { echo "these demos build their capsules from busybox: install it first"; exit 1; }
W=$(mktemp -d -p /var/tmp)
export CAPSULE_CONFIG="$W/conf" CAPSULE_DATA="$W/data" CAPSULE_RUN="$W/run"
cleanup() {
  set +e
  for id in $("$CAPSULE" ps 2>/dev/null | cut -d' ' -f1); do "$CAPSULE" kill "$id" >/dev/null 2>&1; done
  pkill -P $$ 2>/dev/null; wait 2>/dev/null
  "$CAPSULE" prune >/dev/null 2>&1 # the encrypted store a host keeps of a capsule it opened
  chmod -R u+rwx "$W" 2>/dev/null; rm -rf "$W"
}
trap cleanup EXIT
trap 'exit 0' INT TERM
cd "$W"
capsule() { "$CAPSULE" "$@"; }
say() { printf '\n\033[1m# %s\033[0m\n' "$*"; }
show() { printf '\033[2m$\033[0m %s\n' "$*"; eval "$@" 2>&1 || true; }
# The same command as a host with another secret would run it.
on_another_host() { ( export CAPSULE_CONFIG="$W/other/conf" CAPSULE_DATA="$W/other/data" CAPSULE_RUN="$W/other/run"; "$@" ); }
# rootfs <dir>: the smallest root filesystem there is, a shell and a few tools.
rootfs() {
  mkdir -p "$1/rootfs/bin"; cp "$BUSYBOX" "$1/rootfs/bin/busybox"
  for a in sh echo cat sleep head tr true false seq dd; do ln -s busybox "$1/rootfs/bin/$a"; done
}
