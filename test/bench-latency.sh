#!/bin/sh
# What the latency profile gains, measured. Run it on real hardware, as root,
# on a host whose spare cores the kernel was told to leave alone at boot
# (isolcpus, nohz_full, rcu_nocbs), with rt-tests and stress-ng installed:
#
#   sudo sh test/bench-latency.sh /usr/local/bin/capsule [seconds, default 60]
#
# Two instruments from rt-tests, each run the same way in four places while
# an ordinary capsule keeps every other core busy:
#
#   oslat       spins on a core and records every time the system took the
#               core away from it: what a busy-polling program suffers
#   cyclictest  sleeps and records how late it is woken, at real-time
#               priority: what a program waiting for an event suffers
#
#   host, isolated core      the program run directly on the host, pinned by hand
#   capsule, latency profile the same program in a capsule with a dedicated core
#   host, shared core        the program on the host on a core everything else uses
#   capsule, shared cores    in a capsule with no dedicated core
#
# The first two lines should match: that is the claim the profile makes.
# CORES picks the reserved cores (default: the cores the kernel has isolated).
set -eu
CAPSULE=$(realpath "$1")
SECS=${2:-60}
[ "$(id -u)" = 0 ] || { echo "run this as root"; exit 1; }
for tool in oslat cyclictest stress-ng busybox; do
  command -v $tool >/dev/null || { echo "needs $tool (packages rt-tests, stress-ng, busybox-static)"; exit 1; }
done
CORES=${CORES:-$(cat /sys/devices/system/cpu/isolated)}
[ -n "$CORES" ] || { echo "no cores are isolated on this host: boot with isolcpus=, or set CORES=2-3 to measure anyway"; exit 1; }
W=$(mktemp -d)
export CAPSULE_CONFIG="$W/conf" CAPSULE_DATA="$W/data" CAPSULE_RUN="$W/run"
cleanup() {
  set +e
  for id in $("$CAPSULE" ps | grep -E '^(bench|noise)' | cut -d' ' -f1); do "$CAPSULE" kill "$id"; done
  pkill -P $$ 2>/dev/null; wait
  rm -rf "$W"
}
trap cleanup EXIT
cd "$W"
mkdir -p conf
echo "cores $CORES" > conf/latency
"$CAPSULE" keygen dev >/dev/null

# One rootfs for every capsule here: busybox, the three programs and the libraries they load.
mkdir -p root/bin root/tmp
cp "$(command -v busybox)" root/bin/busybox
for a in sh grep tr cat; do ln -s busybox root/bin/$a; done
for tool in oslat cyclictest stress-ng; do
  cp "$(command -v $tool)" root/bin/
  for lib in $(ldd "$(command -v $tool)" | grep -o '/[^ ]*'); do
    mkdir -p "root$(dirname "$lib")"; cp -n "$lib" "root$lib"
  done
done
capsule() { # $1 = name, $2 = script, $3 = extra manifest fields
  rm -rf "$1"; mkdir "$1"; cp -a root "$1/rootfs"
  printf '{"name":"%s","command":["/bin/sh","-c","%s"],"limits":{"memory":"1G","pids":256}%s}\n' "$1" "$2" "${3:-}" > "$1/capsule.json"
  "$CAPSULE" seal -key dev.key "$1" >/dev/null
}
run() { "$CAPSULE" run -trust "$W/dev.pub" "$1" 2>&1; }

ONE=$(echo "$CORES" | tr ',' '\n' | head -1 | cut -d- -f1) # the core measured on the host
SHARED=0
MINE='$(grep Cpus_allowed_list /proc/self/status | tr -dc 0-9,-)'
OSLAT="oslat -q -D $SECS"
CYCLIC="cyclictest -q -m -p 95 -i 200 -D $SECS"

# The neighbour: as many spinning, allocating, context-switching workers as the host has cores.
capsule noise "stress-ng --temp-path /tmp --cpu $(nproc) --vm 2 --vm-bytes 128M --switch 2 --timeout $((SECS * 10 + 120)) 2>&1"
run noise > noise.out &
for i in $(seq 20); do "$CAPSULE" ps | grep -q '^noise-' && break; sleep 0.5; done
"$CAPSULE" ps | grep -q '^noise-' || { cat noise.out; echo "the load did not start"; exit 1; }
sleep 3

oslat_line() { # reads oslat's summary
  awk -v what="$1" '/Minimum:/ {min=$2} /Average:/ {avg=$2} /Maximum:/ {max=$2} END { if (max == "") { print "FAILED " what; exit 1 } printf "%-28s %-11s %8s %10s %8s\n", what, "oslat", min, avg, max }'
}
cyclic_line() { # reads cyclictest's
  awk -v what="$1" '/Max:/ { for (i = 1; i <= NF; i++) { if ($i == "Min:") min = $(i+1); if ($i == "Avg:") avg = $(i+1); if ($i == "Max:") max = $(i+1) } } END { if (max == "") { print "FAILED " what; exit 1 } printf "%-28s %-11s %8s %10s %8s\n", what, "cyclictest", min, avg, max }'
}
show() { cat "$1" >&2; }

echo "host: $(grep -m1 'model name' /proc/cpuinfo | cut -d: -f2 | sed 's/^ //'), kernel $(uname -r)"
echo "boot: $(tr ' ' '\n' < /proc/cmdline | grep -E '^(isolcpus|nohz_full|rcu_nocbs|irqaffinity|intel_idle|processor.max_cstate|idle)=' | tr '\n' ' ')"
echo "reserved cores: $CORES; load: stress-ng on the other cores; $SECS s per line; microseconds"
echo
printf "%-28s %-11s %8s %10s %8s\n" "" "" min average max

capsule bench-fast "$OSLAT -c $MINE -C $MINE" ',"latency":{"cores":1,"memory_lock":true,"realtime":true}'
capsule bench-plain "$OSLAT -c $SHARED -C $SHARED" ',"latency":{"memory_lock":true,"realtime":true}'
taskset -c "$ONE" $OSLAT -c "$ONE" -C "$ONE" > host.out 2>&1 || true;       oslat_line "host, isolated core" < host.out || show host.out
run bench-fast > fast.out || true;                                            oslat_line "capsule, latency profile" < fast.out || show fast.out
taskset -c "$SHARED" $OSLAT -c "$SHARED" -C "$SHARED" > shared.out 2>&1 || true; oslat_line "host, shared core" < shared.out || show shared.out
run bench-plain > plain.out || true;                                          oslat_line "capsule, shared cores" < plain.out || show plain.out

# cyclictest keeps the processor from dozing by holding /dev/cpu_dma_latency open, as many programs of this kind do.
capsule bench-fast "$CYCLIC -a $MINE" ',"latency":{"cores":1,"memory_lock":true,"realtime":true,"devices":["/dev/cpu_dma_latency"]}'
capsule bench-plain "$CYCLIC -a $SHARED" ',"latency":{"memory_lock":true,"realtime":true,"devices":["/dev/cpu_dma_latency"]}'
taskset -c "$ONE" $CYCLIC -a "$ONE" > host.out 2>&1 || true;        cyclic_line "host, isolated core" < host.out || show host.out
run bench-fast > fast.out || true;                cyclic_line "capsule, latency profile" < fast.out || show fast.out
$CYCLIC -a "$SHARED" > shared.out 2>&1 || true;   cyclic_line "host, shared core" < shared.out || show shared.out
run bench-plain > plain.out || true;              cyclic_line "capsule, shared cores" < plain.out || show plain.out
