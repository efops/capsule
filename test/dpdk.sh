#!/bin/sh
# A kernel-bypass network stack in a capsule: DPDK's testpmd, driving a real
# network card through vfio-pci with the kernel out of the way. Root, real
# hardware with an IOMMU switched on (intel_iommu=on or amd_iommu=on), huge
# pages set aside, reserved cores in CORES or isolated at boot, and the dpdk
# package installed:
#
#   sudo sh test/dpdk.sh /usr/local/bin/capsule 0000:01:00.1 [seconds, default 15]
#
# To run the capsule without root, through the helper, name a user who is in
# the capsule group: the card's vfio device is given to that user for the test.
#
#   sudo RUNAS=alice sh test/dpdk.sh /usr/local/bin/capsule 0000:01:00.1
#
# WARNING. The card is taken from the kernel for the length of the test, and
# so is every other device in the same IOMMU group: the kernel does not allow
# a group to be split. On a machine whose two network ports share a group
# this cuts the machine off the network until the test puts them back, so
# start it detached (systemd-run, nohup) and read dpdk.out afterwards.
set -eu
CAPSULE=$(realpath "$1")
CARD=$2
SECS=${3:-15}
OUT=${OUT:-$PWD/dpdk.out}
RUNAS=${RUNAS:-}
RULES=/etc/capsule/latency
[ "$(id -u)" = 0 ] || { echo "run this as root"; exit 1; }
TESTPMD=$(command -v dpdk-testpmd) || { echo "needs the dpdk package"; exit 1; }
[ -e "/sys/bus/pci/devices/$CARD/iommu_group" ] || { echo "$CARD is not a PCI device in an IOMMU group: is the IOMMU switched on?"; exit 1; }
[ "$(cat /proc/sys/vm/nr_hugepages)" -gt 0 ] || { echo "no huge pages are set aside"; exit 1; }
CORES=${CORES:-$(cat /sys/devices/system/cpu/isolated)}
[ -n "$CORES" ] || { echo "set CORES=2-3, or isolate cores at boot"; exit 1; }
GROUP=$(basename "$(readlink "/sys/bus/pci/devices/$CARD/iommu_group")")
W=$(mktemp -d)
export CAPSULE_CONFIG="$W/conf" CAPSULE_DATA="$W/data" CAPSULE_RUN="$W/run"
: > "$W/bound"

restore() {
  set +e
  for id in $("$CAPSULE" ps | grep '^bypass-' | cut -d' ' -f1); do "$CAPSULE" kill "$id"; done
  # Everything back to the driver it had.
  [ -e "/sys/bus/pci/devices/$CARD/driver" ] && echo "$CARD" > "/sys/bus/pci/devices/$CARD/driver/unbind"
  echo > "/sys/bus/pci/devices/$CARD/driver_override"
  while read -r dev driver; do
    echo "$dev" > "/sys/bus/pci/drivers/$driver/bind"
  done < "$W/bound"
  command -v netplan >/dev/null && netplan apply
  if [ -n "$RUNAS" ]; then
    if [ -e "$W/rules.kept" ]; then cp -p "$W/rules.kept" $RULES; else rm -f $RULES; fi
  fi
  rm -rf "$W"
}
trap restore EXIT

# Take the card, and its whole group, from the kernel's drivers. Bridges stay: vfio allows them.
modprobe vfio-pci
for path in /sys/kernel/iommu_groups/"$GROUP"/devices/*; do
  dev=$(basename "$path")
  [ -e "$path/driver" ] || continue
  driver=$(basename "$(readlink "$path/driver")")
  case "$(cat "$path/class")" in 0x0604*) continue;; esac
  echo "$dev $driver" >> "$W/bound"
  echo "$dev" > "$path/driver/unbind"
done
echo vfio-pci > "/sys/bus/pci/devices/$CARD/driver_override"
echo "$CARD" > /sys/bus/pci/drivers_probe
[ -c "/dev/vfio/$GROUP" ] || { echo "vfio-pci did not take $CARD"; exit 1; }

cd "$W"
mkdir -p conf bypass/rootfs/bin bypass/rootfs/tmp bypass/rootfs/var
ln -s /tmp bypass/rootfs/var/run # DPDK keeps its runtime files there, and a capsule's own files are read-only
echo "cores $CORES" > conf/latency
"$CAPSULE" keygen dev >/dev/null
# testpmd, the libraries it loads, and the drivers DPDK loads by itself at start.
R=bypass/rootfs
cp "$(command -v busybox)" $R/bin/busybox
for a in sh grep tr timeout; do ln -s busybox $R/bin/$a; done
cp "$TESTPMD" $R/bin/
copy_libs() { for lib in $(ldd "$1" | grep -o '/[^ ]*'); do mkdir -p "$R$(dirname "$lib")"; [ -e "$R$lib" ] || cp "$lib" "$R$lib"; done; }
copy_libs "$TESTPMD"
for dir in /usr/lib/*/dpdk/pmds-*; do
  [ -d "$dir" ] || continue
  mkdir -p "$R$dir"
  for pmd in "$dir"/*.so*; do cp -L "$pmd" "$R$pmd"; copy_libs "$pmd"; done
done
MINE='$(grep Cpus_allowed_list /proc/self/status | tr -dc 0-9,-)'
cat > bypass/capsule.json <<EOF
{"name":"bypass",
 "command":["/bin/sh","-c","timeout -s INT $SECS dpdk-testpmd -l $MINE -a $CARD --huge-dir /dev/hugepages --file-prefix capsule -- --forward-mode=rxonly --stats-period 5 2>&1"],
 "limits":{"memory":"2G","pids":64},
 "latency":{"cores":2,"memory_lock":true,"hugepages":true,"devices":["/dev/vfio/vfio","/dev/vfio/$GROUP"]}}
EOF
"$CAPSULE" seal -key dev.key bypass >/dev/null
if [ -z "$RUNAS" ]; then
  "$CAPSULE" run -trust "$W/dev.pub" bypass > "$OUT" 2>&1 || true
else
  # The operator's part: what capsules run without root may have, and whose the card is.
  [ -e $RULES ] && cp -p $RULES "$W/rules.kept"
  printf 'cores %s\nmemory_lock\nhugepages\n' "$CORES" > $RULES
  chown "$RUNAS" "/dev/vfio/$GROUP"
  chown -R "$RUNAS" "$W"; chmod 755 "$W"
  sudo -u "$RUNAS" env XDG_RUNTIME_DIR="/run/user/$(id -u "$RUNAS")" CAPSULE_CONFIG="$CAPSULE_CONFIG" CAPSULE_DATA="$CAPSULE_DATA" CAPSULE_RUN="$CAPSULE_RUN" \
    "$CAPSULE" run -trust "$W/dev.pub" "$W/bypass" > "$OUT" 2>&1 || true
fi
if grep -q 'Port 0: [0-9A-F:]\{17\}' "$OUT" && grep -q 'Start automatic packet forwarding\|rxonly packet forwarding' "$OUT"; then
  echo "ok   DPDK took the card and started forwarding inside the capsule" >> "$OUT"
else
  echo "FAIL: DPDK did not get as far as forwarding" >> "$OUT"
fi
tail -3 "$OUT"
