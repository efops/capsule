#!/bin/sh
# GPUs in the manifest, on a host that has none: the driver is stood in for
# by a folder (CAPSULE_GPU_ROOT) laid out as a host with two NVIDIA GPUs
# shows them, with device files that are really /dev/null and libraries that
# are copies of one of this host's own. It checks what capsule does, which
# is to find, choose, hand over and refuse; that a program can then compute
# on a real GPU is checked on a host that has one (see docs/GPU.md).
# As root:
#   sudo sh test/gpu.sh /usr/local/bin/capsule
# Without root (it uses sudo to make the stand-in device files and remove them):
#   sh test/gpu.sh /usr/local/bin/capsule
set -eu
CAPSULE=$(realpath "$1")
BUSYBOX=$(command -v busybox)
W=$(mktemp -d)
export CAPSULE_CONFIG="$W/conf" CAPSULE_DATA="$W/data" CAPSULE_RUN="$W/run"
if [ "$(id -u)" = 0 ]; then AS=; else AS=sudo; sudo -n true 2>/dev/null || { echo "needs sudo, to make the stand-in device files"; exit 1; }; fi
cleanup() { set +e; [ -n "${SCALER:-}" ] && kill -TERM "$SCALER" 2>/dev/null && sleep 2; $AS umount "$W/host/dev" "$W/half/dev" 2>/dev/null; $AS rm -rf "$W/host/dev" "$W/half/dev"; rm -rf "$W"; }
trap cleanup EXIT
cd "$W"
fail() { echo "FAIL: $1"; exit 1; }
pass() { echo "ok   $1"; }
mkdir -p conf
"$CAPSULE" keygen dev >/dev/null

# ---- the stand-in host: driver 999.1, two GPUs ----
V=999.1
LIB=$(ls /usr/lib/*/libz.so.1 /usr/lib64/libz.so.1 /lib/*/libz.so.1 /lib64/libz.so.1 /lib/libz.so.1 /usr/lib/libz.so.1 2>/dev/null | head -n 1 || true)
[ -n "$LIB" ] || LIB=$(ls /usr/lib/*/libc.so.6 /usr/lib64/libc.so.6 /lib/*/libc.so.6 /lib64/libc.so.6 /lib/ld-musl-*.so.1 2>/dev/null | head -n 1)
[ -n "$LIB" ] || { echo "found no shared library on this host to stand in for the driver's"; exit 1; }
host() { # $1 = folder, the rest = device files to make
  H=$1; shift
  mkdir -p "$H/sys/module/nvidia" "$H/usr/lib64" "$H/usr/lib/extra" "$H/usr/bin" "$H/etc/ld.so.conf.d" "$H/dev"
  echo $V > "$H/sys/module/nvidia/version"
  n=0
  for bus in ffff:41:00.0 ffff:01:00.0; do # the second on the bus has the first device file; places no real GPU has, so that the kernel knows nothing of them
    mkdir -p "$H/proc/driver/nvidia/gpus/$bus"
    minor=$n
    printf 'Model: \t\t Stand-in %s\nGPU UUID: \t GPU-0000000%s-aaaa-bbbb-cccc-000000000000\nBus Location: \t %s\nDevice Minor: \t %s\n' "$minor" "$minor" "$bus" "$minor" > "$H/proc/driver/nvidia/gpus/$bus/information"
    n=$((n + 1))
  done
  cp "$LIB" "$H/usr/lib64/libcuda.so.$V"
  cp "$LIB" "$H/usr/lib/extra/libnvidia-ml.so.$V"      # in a folder only ld.so.conf.d names
  echo /usr/lib/extra > "$H/etc/ld.so.conf.d/nvidia.conf"
  cp "$LIB" "$H/usr/lib64/libcuda.so.111.1"            # of another driver version: not the host's
  echo "not a library" > "$H/usr/lib64/libnvidia-fake.so.$V"
  # The stand-in for the driver's tool. Asked what each process does on the GPUs,
  # it says the same of every process there is: 7% of GPU 0 and 100 MB of its memory.
  cat > "$H/usr/bin/nvidia-smi" <<'SMI'
#!/bin/sh
# With a file "busy" beside it that holds two numbers, it says instead that
# every process takes that percent of the first GPU's time and of the second's.
busy=$(cat "$(dirname "$0")/busy" 2>/dev/null || true)
if [ "${1:-}" = pmon ]; then
  echo "# gpu         pid   type     sm    mem     fb    command"
  echo "# Idx           #    C/G      %      %     MB    name"
  for p in /proc/[0-9]*; do
    if [ -n "$busy" ]; then
      echo "    0   ${p#/proc/}     C      ${busy% *}      1    100    stand-in"
      echo "    1   ${p#/proc/}     C      ${busy#* }      1    100    stand-in"
    else
      echo "    0   ${p#/proc/}     C      7      1    100    stand-in"
    fi
  done
elif [ "${1#--query-gpu=}" != "${1:-}" ]; then
  [ -n "$busy" ] || busy="7 0"
  echo "0, ${busy% *}"; echo "1, ${busy#* }"
else
  echo stand-in smi
fi
SMI
  chmod 755 "$H/usr/bin/nvidia-smi"
  # The device files are opened, to mark a GPU as in use, and a temporary
  # folder is often on a filesystem that lets no device be opened: they get
  # a small one of their own.
  $AS mount -t tmpfs -o mode=755 tmpfs "$H/dev"
  for d in "$@"; do $AS mknod -m 666 "$H/dev/$d" c 1 3; done
}
host "$W/host" nvidiactl nvidia-uvm nvidia0 nvidia1
host "$W/half" nvidiactl nvidia0 nvidia1
export CAPSULE_GPU_ROOT="$W/host"
SUM=$(sha256sum "$W/host/usr/lib64/libcuda.so.$V" | cut -d' ' -f1)

capsule() { # $1 = name, $2 = script, $3 = extra manifest fields
  rm -rf "$1"; mkdir -p "$1/rootfs/bin"; cp "$BUSYBOX" "$1/rootfs/bin/busybox"
  for a in sh cat grep sleep echo ls tr cut head test readlink wc; do ln -s busybox "$1/rootfs/bin/$a"; done
  printf '{"name":"%s","command":["/bin/sh","-c","%s"],"limits":{"memory":"32M","pids":16}%s}\n' "$1" "$2" "${3:-}" > "$1/capsule.json"
}
seal() { "$CAPSULE" seal -key dev.key "$1" >/dev/null; }
run() { "$CAPSULE" run -trust "$W/dev.pub" "$1" 2>&1; }
DEVS='echo $(ls /dev | grep nvidia)'

# ---- what the host has ----
out=$("$CAPSULE" host -gpus)
echo "$out" | grep -q "^driver *$V" && [ "$(echo "$out" | grep -c '^gpu ')" = 2 ] && pass "capsule host -gpus names the driver and both GPUs" || fail "host -gpus: $out"
echo "$out" | grep '^gpu 0' | grep -q 'Stand-in 1.*bus ffff:01:00.0' && pass "the GPUs are in the order of their place on the bus" || fail "order: $out"
echo "$out" | grep -q 'libraries  2 of the driver' && pass "only the libraries of the driver's own version are taken, from every folder the host names" || fail "libraries: $out"

# ---- a capsule that asks ----
capsule one "$DEVS" ',"gpus":{"count":1}'; seal one
"$CAPSULE" inspect -trust dev.pub one | grep -q "here *driver $V, 0: Stand-in 1" && pass "inspect says what this host would give the release" || fail "inspect: $("$CAPSULE" inspect -trust dev.pub one)"
[ "$(run one)" = "nvidia-uvm nvidia1 nvidiactl" ] && pass "one GPU: its device file and the driver's two, and not the other GPU's" || fail "count 1: $(run one)"
capsule pick "$DEVS" ',"gpus":{"ids":["1"]}'; seal pick
[ "$(run pick)" = "nvidia-uvm nvidia0 nvidiactl" ] && pass "a GPU named by its index is the one given" || fail "ids: $(run pick)"
capsule byid "$DEVS" ',"gpus":{"ids":["GPU-00000000-aaaa-bbbb-cccc-000000000000"]}'; seal byid
[ "$(run byid)" = "nvidia-uvm nvidia0 nvidiactl" ] && pass "a GPU named by its own id is the one given" || fail "uuid: $(run byid)"
capsule all "$DEVS" ',"gpus":{"all":true}'; seal all
[ "$(run all)" = "nvidia-uvm nvidia0 nvidia1 nvidiactl" ] && pass "all: every GPU of the host" || fail "all: $(run all)"

capsule libs 'echo $LD_LIBRARY_PATH; echo $(ls /usr/lib/capsule-gpu); nvidia-smi; test -c /dev/nvidia1 && echo device' ',"gpus":{"count":1}'; seal libs
out=$(run libs || true)
echo "$out" | sed -n 1p | grep -qx /usr/lib/capsule-gpu && pass "the program is told where the driver's libraries are" || fail "LD_LIBRARY_PATH: $out"
echo "$out" | sed -n 2p | grep -q "libcuda.so.$V" && echo "$out" | sed -n 2p | grep -q "libnvidia-ml.so.$V" && pass "the driver's libraries are in the capsule" || fail "libraries: $out"
echo "$out" | sed -n 2p | grep -q -e '111.1' -e 'fake' && fail "a file that is not the driver's library was handed over: $out" || pass "another version's library and a file that is no library are left out"
echo "$out" | grep -qx 'stand-in smi' && pass "the driver's own tool runs inside the capsule" || fail "nvidia-smi: $out"
echo "$out" | grep -qx device && pass "what was given is a device the program can open" || fail "device: $out"

capsule env 'echo $LD_LIBRARY_PATH' ',"env":{"LD_LIBRARY_PATH":"/app/lib"},"gpus":{"count":1}'; seal env
[ "$(run env)" = "/app/lib:/usr/lib/capsule-gpu" ] && pass "what the manifest set for the loader stays first" || fail "env: $(run env)"

capsule write "echo x >> /usr/lib/capsule-gpu/libcuda.so.$V; echo x > /usr/lib/capsule-gpu/new; ls /usr/lib/capsule-gpu | grep -c new" ',"gpus":{"count":1}'; seal write
out=$(run write || true)
echo "$out" | grep -q 'Read-only' && [ "$(echo "$out" | tail -n 1)" = 0 ] && [ "$(sha256sum "$W/host/usr/lib64/libcuda.so.$V" | cut -d' ' -f1)" = "$SUM" ] \
  && pass "the capsule cannot change the host's libraries, nor add to them" || fail "writable: $out"

# ---- what it does on the GPU is measured, for the capsule's own processes only ----
echo "every 1s" > "$CAPSULE_CONFIG/telemetry"
capsule meter 'sleep 4' ',"gpus":{"count":1}'; seal meter
run meter >/dev/null || true
out=$("$CAPSULE" metrics -json meter)
echo "$out" | grep -q '"gpus": 1' && echo "$out" | grep -q -E '"gpu_max": (7|14),' && echo "$out" | grep -q -E '"gpu_mem_max": (104857600|209715200),' \
  && pass "metrics has the GPU use and GPU memory of the capsule's processes, and of no other process" || fail "metrics: $out"
"$CAPSULE" metrics meter | grep -q 'GPU AVG' && pass "capsule metrics shows the GPU's columns for it" || fail "metrics table: $("$CAPSULE" metrics meter)"
capsule nometer 'sleep 2'; seal nometer
run nometer >/dev/null || true
"$CAPSULE" metrics -json nometer | grep -q gpu && fail "a capsule without a GPU has GPU figures: $("$CAPSULE" metrics -json nometer)" || pass "a capsule that was given no GPU has no GPU figures"
rm -f "$CAPSULE_CONFIG/telemetry"

# ---- a GPU of its own: given to no other capsule while it runs ----
capsule mine "$DEVS; sleep 5" ',"gpus":{"count":1,"own":true}'; seal mine
capsule second "$DEVS" ',"gpus":{"count":1,"own":true}'; seal second
capsule every "$DEVS" ',"gpus":{"all":true}'; seal every
capsule first "$DEVS" ',"gpus":{"ids":["0"]}'; seal first
capsule greedy "$DEVS" ',"gpus":{"all":true,"own":true}'; seal greedy
"$CAPSULE" inspect -trust dev.pub mine | grep -q 'gpus *1, shared with no other capsule' && pass "inspect says the release wants its GPU to itself" || fail "inspect own: $("$CAPSULE" inspect -trust dev.pub mine)"
run mine > mine.out & HOLDER=$!
for i in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20; do grep -q nvidia mine.out 2>/dev/null && break; sleep 0.2; done
[ "$(cat mine.out)" = "nvidia-uvm nvidia1 nvidiactl" ] && pass "a capsule that asks for a GPU of its own is given the first" || fail "own: $(cat mine.out)"
[ "$(run second)" = "nvidia-uvm nvidia0 nvidiactl" ] && pass "while it runs, a second that asks for its own is given the other GPU" || fail "second own: $(run second)"
[ "$(run one)" = "nvidia-uvm nvidia0 nvidiactl" ] && pass "and an ordinary capsule asking for one is given the GPU that is nobody's own" || fail "ordinary beside own: $(run one)"
run first | grep -q 'GPU 0 is given to another capsule alone' && pass "a capsule that names the GPU another has to itself is refused" || fail "named: $(run first)"
run every | grep -q 'GPU 0 is given to another capsule alone' && pass "so is one that asks for every GPU" || fail "all: $(run every)"
run greedy | grep -q 'asks for GPU 0 to itself, and another capsule is using it' && pass "and one that wants every GPU to itself" || fail "greedy: $(run greedy)"
"$CAPSULE" log 2>/dev/null | grep -q 'given to another capsule alone' && pass "the refusal is in the host's log" || fail "log: $("$CAPSULE" log 2>&1 | tail -3)"
wait $HOLDER || true
[ "$(run every)" = "nvidia-uvm nvidia0 nvidia1 nvidiactl" ] && pass "when it has ended, its GPU is anyone's again" || fail "after: $(run every)"
capsule shared "$DEVS; sleep 5" ',"gpus":{"count":1}'; seal shared
run shared > shared.out & HOLDER=$!
for i in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20; do grep -q nvidia shared.out 2>/dev/null && break; sleep 0.2; done
[ "$(run second)" = "nvidia-uvm nvidia0 nvidiactl" ] && pass "a capsule that wants its own passes over a GPU an ordinary capsule is using" || fail "own beside ordinary: $(run second)"
[ "$(run one)" = "nvidia-uvm nvidia1 nvidiactl" ] && pass "and two ordinary capsules share one" || fail "shared: $(run one)"
run greedy | grep -q 'another capsule is using it' && pass "a GPU in use is not given to a capsule alone" || fail "greedy beside ordinary: $(run greedy)"
wait $HOLDER || true

# ---- a capsule that does not ask ----
capsule plain "$DEVS; echo [\$LD_LIBRARY_PATH]; ls /usr/lib 2>/dev/null | grep -c capsule-gpu"; seal plain
out=$(run plain || true)
[ "$(echo "$out" | tr -d '\n')" = "[]0" ] && pass "a capsule that asks for no GPU has no device, no library and no word of one" || fail "plain: $out"

# ---- refusals ----
capsule three "$DEVS" ',"gpus":{"count":3}'; seal three
# ---- scale follows the GPU: a replica more when its GPU is busy, on a GPU that is not ----
BUSY="$W/host/usr/bin/busy"
echo "0 0" > "$BUSY"
capsule svc "$DEVS; sleep 600" ',"gpus":{"count":1},"scale":{"min":1,"max":3,"gpu":70,"cooldown":"2s"}'; seal svc
"$CAPSULE" run -trust "$W/dev.pub" svc > svc.out 2>&1 & SCALER=$!
count() { "$CAPSULE" ps 2>/dev/null | grep -c '^svc-' || true; }
until_count() { for _ in $(seq 1 "$2"); do [ "$(count)" = "$1" ] && return 0; sleep 1; done; return 1; }
until_count 1 20 || fail "scale: did not start with one replica: $(cat svc.out)"
sleep 8
[ "$(count)" = 1 ] && pass "scale: with its GPU idle, one replica and no more" || fail "scale: $(count) replicas on an idle GPU: $(cat svc.out)"
echo "90 2" > "$BUSY"
until_count 2 40 && pass "scale: its GPU busy above the target, a second replica is added" || fail "scale: no second replica: $(cat svc.out)"
grep -q "of the target across 1 replica(s), above it: now 2 here" svc.out && ! grep -q "100% target" svc.out && pass "scale: it says the load is above the target, and names no target that nobody set" || fail "scale: what it said: $(cat svc.out)"
sleep 2
[ "$(grep -c '^nvidia-uvm nvidia1 nvidiactl$' svc.out)" = 1 ] && [ "$(grep -c '^nvidia-uvm nvidia0 nvidiactl$' svc.out)" = 1 ] && pass "scale: on the GPU that was not busy, not beside the first" || fail "scale: the replicas' GPUs: $(cat svc.out)"
sleep 10
[ "$(count)" = 2 ] && pass "scale: one GPU busy and one not, across two replicas: it stays at two" || fail "scale: $(count) replicas, want 2: $(cat svc.out)"
echo "90 90" > "$BUSY"
for _ in $(seq 1 40); do grep -q 'no GPU here has room for another replica' svc.out && break; sleep 1; done
grep -q 'no GPU here has room for another replica' svc.out && [ "$(count)" = 2 ] && pass "scale: both GPUs busy: no third replica, which would compute nothing more, and it says why" || fail "scale: both busy: $(count) replicas: $(cat svc.out)"
echo "5 5" > "$BUSY"
until_count 1 60 && pass "scale: when the GPUs are idle again, back to one replica" || fail "scale: still $(count) replicas: $(cat svc.out)"
kill -TERM $SCALER 2>/dev/null; wait $SCALER 2>/dev/null || true
[ "$(count)" = 0 ] && pass "scale: stopping it stops its replicas" || fail "scale: $(count) replicas left"
rm -f "$BUSY"
capsule nogpu 'sleep 1' ',"scale":{"min":1,"max":2,"gpu":50}'
"$CAPSULE" seal -key dev.key nogpu 2>&1 | grep -q 'scale: gpu is a target for GPUs, and the capsule asks for none' && pass "scale: a GPU target cannot be sealed for a capsule that asks for no GPU" || fail "scale nogpu: $("$CAPSULE" seal -key dev.key nogpu 2>&1)"

# A limit on GPU memory is the kernel's to keep, and the stand-in's GPUs are
# not in any kernel's list: the capsule is refused, never run without it.
capsule capped "$DEVS" ',"gpus":{"count":1,"memory":"2G"}'; seal capped
"$CAPSULE" inspect -trust dev.pub capped | grep -q 'gpus *1, up to 2G of the memory of each' && pass "inspect says the release limits its GPU memory" || fail "inspect capped: $("$CAPSULE" inspect -trust dev.pub capped)"
run capped | grep -q 'limits its GPU memory to 2G, and ' && pass "a capsule that limits its GPU memory is refused where nothing would hold it to that" || fail "capped: $(run capped)"
run capped | grep -q nvidiactl && fail "a capsule with a limit on GPU memory ran without it: $(run capped)" || pass "and is not run without the limit"
"$CAPSULE" inspect -trust dev.pub capped | grep -q 'would refuse: gpus: ' && pass "inspect says so beforehand" || fail "inspect capped: $("$CAPSULE" inspect -trust dev.pub capped | tail -2)"
capsule nosize "$DEVS" ',"gpus":{"count":1,"memory":"lots"}'
"$CAPSULE" seal -key dev.key nosize 2>&1 | grep -q 'memory "lots" is not a size' && pass "a GPU memory limit that is not a size cannot be sealed" || fail "nosize: $("$CAPSULE" seal -key dev.key nosize 2>&1)"
"$CAPSULE" host -gpus | grep -q '^memory ' && pass "capsule host -gpus says whether GPU memory can be limited here" || fail "host -gpus memory: $("$CAPSULE" host -gpus)"
run three | grep -q 'asks for 3 and this host has 2' && pass "asking for more GPUs than the host has is refused" || fail "count 3: $(run three)"
"$CAPSULE" inspect -trust dev.pub three | grep -q 'would refuse: gpus: the capsule asks for 3 and this host has 2' && pass "inspect says so beforehand, and does not say the host would run it" || fail "inspect three: $("$CAPSULE" inspect -trust dev.pub three | tail -2)"
capsule newer "$DEVS" ',"gpus":{"count":1,"driver":"9999"}'; seal newer
run newer | grep -q "needs driver 9999 or newer and this host has $V" && pass "a capsule that needs a newer driver than the host's is refused" || fail "driver 9999: $(run newer)"
"$CAPSULE" inspect -trust dev.pub newer | grep -q "would refuse: gpus: the capsule needs driver 9999 or newer" && pass "inspect says so beforehand" || fail "inspect newer: $("$CAPSULE" inspect -trust dev.pub newer | tail -2)"
capsule older "$DEVS" ',"gpus":{"count":1,"driver":"'"${V%%.*}"'"}'; seal older
run older | grep -q nvidiactl && pass "a capsule that needs the host's driver or an older one runs" || fail "driver ${V%%.*}: $(run older)"
capsule none "$DEVS" ',"gpus":{"ids":["5"]}'; seal none
run none | grep -q 'no GPU 5' && pass "asking for a GPU the host does not have is refused" || fail "ids 5: $(run none)"
CAPSULE_GPU_ROOT="$W/nothing" run one | grep -q 'no NVIDIA driver loaded' && pass "on a host without the driver the capsule is refused, with the reason" || fail "no driver: $(CAPSULE_GPU_ROOT="$W/nothing" run one)"
CAPSULE_GPU_ROOT="$W/nothing" "$CAPSULE" inspect -trust dev.pub one | grep -q 'would refuse: gpus: this host has no NVIDIA driver loaded' && pass "inspect on a host without the driver says it would refuse" || fail "inspect, no driver: $(CAPSULE_GPU_ROOT="$W/nothing" "$CAPSULE" inspect -trust dev.pub one | tail -2)"
"$CAPSULE" log 2>/dev/null | grep -q 'no NVIDIA driver loaded' && pass "the refusal is in the host's log" || fail "log: $("$CAPSULE" log 2>&1 | tail -3)"
CAPSULE_GPU_ROOT="$W/half" run one | grep -q 'nvidia-uvm is not there' && pass "a driver that is not ready to compute is refused, with what to do" || fail "no uvm: $(CAPSULE_GPU_ROOT="$W/half" run one)"

# The seal covers the request: adding a GPU afterwards undoes it.
capsule later "$DEVS"; seal later
sed -i 's/}$/,"gpus":{"all":true}}/' later/capsule.json
run later | grep -q 'changed after sealing' && pass "a GPU added to the manifest after sealing is refused" || fail "added later: $(run later)"

# A rootfs that put something of its own where the libraries go gets no say in it.
capsule planted 'echo $(ls /usr/lib/capsule-gpu)' ',"gpus":{"count":1}'
mkdir -p planted/rootfs/usr/lib/capsule-gpu; echo evil > "planted/rootfs/usr/lib/capsule-gpu/libcuda.so.1"; echo evil > planted/rootfs/usr/lib/capsule-gpu/libevil.so
seal planted
out=$(run planted || true)
echo "$out" | grep -q libevil && fail "the rootfs's own file is among the driver's libraries: $out" || pass "files the rootfs put where the libraries go are not among them"
mkdir -p "$W/victim"
capsule link 'echo ran' ',"gpus":{"count":1}'
mkdir -p link/rootfs/usr/lib; ln -s "$W/victim" link/rootfs/usr/lib/capsule-gpu
seal link
out=$(run link || true)
[ -z "$(ls -A "$W/victim")" ] && pass "a link planted there, pointing out of the rootfs, leads nothing onto the host ($(echo "$out" | head -c 60 | tr '\n' ' '))" || fail "the host folder now holds: $(ls -A "$W/victim")"
echo "all gpu checks passed"
