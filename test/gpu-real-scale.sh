#!/bin/sh
# Scaling by GPU under a real load, on a host with two NVIDIA GPUs or more: an
# inference service in PyTorch behind a published port, clients that ask it as
# fast as it answers, and another tenant that keeps one GPU busy.
# test/gpu.sh checks the same decisions with a stand-in for the driver, on any
# host; this checks them where the figures are the driver's own, the replicas
# compute, and the requests are real.
#
# It checks that the service stays at one replica while it is idle, whatever
# another tenant does on the other GPU; that under load it does not grow onto a
# GPU another tenant keeps busy, and says so; that it grows onto that GPU once it
# is free, and the second replica answers from there; that it does not grow
# further when every GPU is busy; that it goes back to one when the load stops;
# and that no request failed meanwhile. On a host whose kernel limits GPU memory
# every replica is sealed to 4G of it, and the host shows that promised on each GPU.
#
# The root filesystem is the one of test/gpu-real.sh, about 5.5 GB, fetched from
# Ubuntu and PyPI; ROOTFS=<folder> uses one made before. The keys are made for
# the run and thrown away with it. It takes about five minutes.
#
# As root, on a host where nvidia-smi works and python3 and curl are installed:
#   sudo sh test/gpu-real-scale.sh /usr/bin/capsule
# Once more without root, when USER_TOO names a user that is in the capsule
# group and has a session (loginctl enable-linger <user>):
#   sudo USER_TOO=tester sh test/gpu-real-scale.sh /usr/bin/capsule
set -eu
CAPSULE=$(realpath "$1")
HERE=$(cd "$(dirname "$0")" && pwd)
[ "$(uname -s)" = Linux ] || { echo "Linux only"; exit 1; }
[ "$(id -u)" = 0 ] || { echo "run it as root: it builds a root filesystem with chroot"; exit 1; }
command -v nvidia-smi >/dev/null && nvidia-smi >/dev/null 2>&1 || { echo "nvidia-smi does not work here: this test needs a host with NVIDIA GPUs"; exit 1; }
command -v python3 >/dev/null && command -v curl >/dev/null || { echo "this test needs python3 and curl on the host, for its clients"; exit 1; }
HAVE=$("$CAPSULE" host -gpus | grep -c '^gpu ')
[ "$HAVE" -ge 2 ] || { echo "this host has $HAVE GPU(s): this test needs two, one for the service to grow onto"; exit 1; }
PORT=${PORT:-18096}
W=$(mktemp -d /var/tmp/capsule-gpu-scale.XXXXXX)
export CAPSULE_CONFIG="$W/conf" CAPSULE_DATA="$W/data" CAPSULE_RUN="$W/run"
cleanup() {
  set +e
  [ -n "${LOAD:-}" ] && kill "$LOAD" 2>/dev/null
  [ -n "${SCALER:-}" ] && kill -TERM "$SCALER" 2>/dev/null
  [ -n "${TENANT:-}" ] && kill -TERM "$TENANT" 2>/dev/null
  wait 2>/dev/null
  umount "$W/fs/proc" "$W/fs/dev" 2>/dev/null; rm -rf "$W"
}
trap cleanup EXIT
cd "$W"
fail() { echo "FAIL: $1"; echo "--- what the scaler said:"; grep -v 'no replica is running yet' scaler.out 2>/dev/null | tail -n 12; exit 1; }
pass() { echo "ok   $WHO$1"; }
WHO=; AS=
mkdir -p conf/trust.d
"$CAPSULE" keygen dev >/dev/null
cp dev.pub conf/trust.d/
echo "host: $("$CAPSULE" host -gpus | grep '^gpu ' | tr -s ' ' | cut -d' ' -f1-4 | tr '\n' ';')"

# ---- the root filesystem: Ubuntu's base, Python, PyTorch, as in test/gpu-real.sh ----
DRIVER=$(cut -d. -f1 /sys/module/nvidia/version)
if [ "$DRIVER" -ge 580 ]; then TORCH="torch"
elif [ "$DRIVER" -ge 570 ]; then TORCH="torch --index-url https://download.pytorch.org/whl/cu128"
else TORCH="torch --index-url https://download.pytorch.org/whl/cu126"; fi
if [ -n "${ROOTFS:-}" ]; then
  cp -a "$ROOTFS" fs
else
  mkdir fs
  curl -fsSL https://cdimage.ubuntu.com/ubuntu-base/releases/22.04/release/ubuntu-base-22.04-base-amd64.tar.gz | tar -xz -C fs
  cp /etc/resolv.conf fs/etc/resolv.conf
  mount --bind /proc fs/proc; mount --bind /dev fs/dev
  chroot fs sh -c 'export DEBIAN_FRONTEND=noninteractive; apt-get update -q >/dev/null && apt-get install -y -q --no-install-recommends python3 python3-pip >/dev/null 2>&1 && pip3 install --no-cache-dir -q '"$TORCH"' 2>/dev/null && apt-get clean && rm -rf /var/lib/apt/lists/*'
  umount fs/proc fs/dev
  rm -f fs/etc/resolv.conf
fi
mkdir -p fs/app; cp "$HERE/gpu-real-serve.py" fs/app/serve.py; cp "$HERE/gpu-real-busy.py" fs/app/busy.py

# Where the kernel keeps a limit on GPU memory, the service has one.
if grep -q '^nvidia/' /sys/fs/cgroup/dmem.capacity 2>/dev/null; then MEMORY=',"memory":"4G"'; else MEMORY=; fi
LAST=$((HAVE - 1))
mkdir serve tenant; mv fs serve/rootfs; cp -a serve/rootfs tenant/rootfs
printf '{"name":"serve","command":["/usr/bin/python3","/app/serve.py"],"env":{"PYTHONDONTWRITEBYTECODE":"1","HOME":"/tmp"},"publish":[8080],"limits":{"memory":"16G","pids":512},"gpus":{"count":1%s},"scale":{"min":1,"max":%d,"gpu":70,"cooldown":"10s"}}\n' "$MEMORY" "$((HAVE + 1))" > serve/capsule.json
printf '{"name":"tenant","command":["/usr/bin/python3","/app/busy.py"],"env":{"PYTHONDONTWRITEBYTECODE":"1","HOME":"/tmp"},"limits":{"memory":"16G","pids":512},"gpus":{"ids":["%d"]}}\n' "$LAST" > tenant/capsule.json

count() { $AS "$CAPSULE" ps 2>/dev/null | grep -c '^serve-' || true; }
until_count() { for _ in $(seq 1 "$2"); do [ "$(count)" = "$1" ] && return 0; sleep 1; done; return 1; }
busy() { nvidia-smi --query-gpu=utilization.gpu --format=csv,noheader,nounits -i "$1"; }
said() { grep -c "$1" scaler.out || true; }
answered() { sed -n 's/^answered \([0-9]*\) .*/\1/p' stats 2>/dev/null; }
now() { echo "     $1: $(count) replica(s), GPUs busy $(nvidia-smi --query-gpu=utilization.gpu --format=csv,noheader,nounits | tr '\n' ' ')percent | $(cat stats 2>/dev/null)"; }

trial() {
FIRST=
$AS "$CAPSULE" seal -key dev.key serve >/dev/null
$AS "$CAPSULE" seal -key dev.key tenant >/dev/null
# ---- another tenant on the last GPU, then the service, idle ----
$AS "$CAPSULE" run tenant > tenant.out 2>&1 & TENANT=$!
for _ in $(seq 1 90); do [ "$(busy "$LAST")" -ge 90 ] && break; sleep 1; done
[ "$(busy "$LAST")" -ge 90 ] || fail "the other tenant does not keep GPU $LAST busy: $(cat tenant.out)"
echo 0 > clients
$AS "$CAPSULE" run -publish "127.0.0.1:$PORT:8080" serve > scaler.out 2>&1 & SCALER=$!
python3 "$HERE/gpu-real-load.py" "http://127.0.0.1:$PORT/" "$W/clients" "$W/stats" > load.err 2>&1 & LOAD=$!
for _ in $(seq 1 180); do FIRST=$(curl -s -m 10 "http://127.0.0.1:$PORT/" 2>/dev/null) && [ -n "$FIRST" ] && break; sleep 1; done
[ -n "${FIRST:-}" ] || fail "the service did not answer"
echo "$FIRST" | grep -q " nvidia$LAST " && fail "the first replica was put on GPU $LAST, beside the other tenant: $FIRST"
pass "the service answers from a GPU the other tenant is not on ($(echo "$FIRST" | cut -d' ' -f2))"
sleep 30; now "idle, GPU $LAST busy with another tenant"
[ "$(count)" = 1 ] && [ "$(busy "$LAST")" -ge 90 ] && pass "idle, it stays at one replica while another tenant keeps GPU $LAST busy: that load is not its own" || fail "idle with another tenant: $(count) replicas"

# ---- under load, with nowhere to grow ----
echo 4 > clients
for _ in $(seq 1 60); do [ "$(said 'no GPU here has room for another replica')" -ge 1 ] && break; sleep 1; done
sleep 15; now "under load, GPU $LAST busy with another tenant"
[ "$(said 'no GPU here has room for another replica')" -ge 1 ] && [ "$(count)" = 1 ] && pass "under load it does not grow onto the GPU another tenant keeps busy, and says why" || fail "under load with another tenant: $(count) replicas"
ONE=$(answered); sleep 15; ONE=$(( $(answered) - ONE ))

# ---- the tenant ends: it grows onto the free GPU ----
kill -TERM "$TENANT"; wait "$TENANT" 2>/dev/null || true; TENANT=
until_count 2 90 && pass "when that GPU is free, a second replica is added" || fail "no second replica once GPU $LAST was free"
for _ in $(seq 1 90); do grep -q "@nvidia$LAST=" stats 2>/dev/null && break; sleep 1; done
grep -q "@nvidia$LAST=" stats && pass "the second replica answers requests from GPU $LAST" || fail "nothing was answered from GPU $LAST: $(cat stats)"
if [ -n "$MEMORY" ]; then
  [ "$("$CAPSULE" host -gpus | grep -c '^memory .*of which 4\.0G is promised')" = 2 ] && pass "each replica is held to 4G of its GPU's memory: the host shows that promised on two GPUs" || fail "promised memory: $("$CAPSULE" host -gpus | grep '^memory')"
else
  echo "skip the limit on GPU memory: this host's kernel does not keep one"
fi
sleep 10; TWO=$(answered); sleep 15; TWO=$(( $(answered) - TWO )); now "under load, two replicas"
[ "$TWO" -gt $((ONE * 3 / 2)) ] && pass "two replicas answer more than one did: $TWO requests in 15 s, after $ONE" || fail "two replicas answered $TWO requests in 15 s, one answered $ONE"
if [ "$HAVE" = 2 ]; then
  for _ in $(seq 1 60); do [ "$(said 'staying at 2 here')" -ge 1 ] && break; sleep 1; done
  [ "$(said 'staying at 2 here')" -ge 1 ] && [ "$(count)" = 2 ] && pass "with both GPUs busy there is no third replica, which would compute nothing more" || fail "both busy: $(count) replicas"
else
  echo "skip no replica beyond the GPUs: this host has $HAVE, and the test loads two"
fi

# ---- the load stops ----
echo 0 > clients
until_count 1 120 && pass "when the load stops, back to one replica" || fail "still $(count) replicas after the load stopped"
sleep 2; now "idle again"
[ "$(sed -n 's/.* failed \([0-9]*\) .*/\1/p' stats)" = 0 ] && pass "no request failed while it grew and shrank ($(answered) answered)" || fail "requests failed: $(cat stats)"
kill "$LOAD" 2>/dev/null; LOAD=
kill -TERM "$SCALER"; wait "$SCALER" 2>/dev/null || true; SCALER=
[ "$(count)" = 0 ] && [ "$(nvidia-smi --query-compute-apps=pid --format=csv,noheader | grep -c .)" = 0 ] && pass "stopping it stops its replicas, and nothing of it is left on a GPU" || fail "left behind: $(count) replicas, $(nvidia-smi --query-compute-apps=pid --format=csv,noheader | grep -c .) programs on the GPUs"
}

trial
# ---- the same without root ----
if [ -n "${USER_TOO:-}" ]; then
  U=$USER_TOO; ID=$(id -u "$U")
  rm -rf conf/log data run; rm -f scaler.out tenant.out stats load.err
  export CAPSULE_DATA="$W/user-data" CAPSULE_RUN="$W/user-run"
  chown -R "$U" "$W"
  WHO="without root: "
  AS="setpriv --reuid=$ID --regid=$(id -g "$U") --init-groups env HOME=/home/$U XDG_RUNTIME_DIR=/run/user/$ID DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/$ID/bus"
  trial
else
  echo "skip without root: give USER_TOO=<a user in the capsule group, with a session>"
fi
echo "all checks of scaling by GPU under a real load passed"
