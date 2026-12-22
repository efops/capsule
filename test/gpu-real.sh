#!/bin/sh
# GPUs in the manifest, on a host that has one: a sealed capsule runs an
# inference program on the GPU, and a capsule sealed without `gpus` cannot.
# test/gpu.sh checks what capsule does with a stand-in for the driver, on any
# host; this checks that a real program then computes on a real GPU.
#
# The program is test/gpu-real.py: a small convolutional network in PyTorch.
# Its root filesystem is Ubuntu's base archive with Python and PyTorch put in,
# about 5.5 GB, fetched from Ubuntu and PyPI; ROOTFS=<folder> uses one made
# before. The keys are made for the run and thrown away with it.
# On a host with several GPUs it also checks the one named by index and by id,
# and all of them. On a host whose kernel limits GPU memory (Linux 6.14 or
# newer, with a driver that takes part) it checks that a capsule is held to
# the GPU memory it was sealed with; on any other, that such a capsule is refused.
#
# As root, on a host where nvidia-smi works:
#   sudo sh test/gpu-real.sh /usr/bin/capsule
# Without root as well, when USER_TOO names a user that is in the capsule
# group and has a session (loginctl enable-linger <user>):
#   sudo USER_TOO=tester sh test/gpu-real.sh /usr/bin/capsule
set -eu
CAPSULE=$(realpath "$1")
HERE=$(cd "$(dirname "$0")" && pwd)
[ "$(id -u)" = 0 ] || { echo "run it as root: it builds a root filesystem with chroot"; exit 1; }
command -v nvidia-smi >/dev/null && nvidia-smi >/dev/null 2>&1 || { echo "nvidia-smi does not work here: this test needs a host with an NVIDIA GPU"; exit 1; }
W=$(mktemp -d /var/tmp/capsule-gpu.XXXXXX)
export CAPSULE_CONFIG="$W/conf" CAPSULE_DATA="$W/data" CAPSULE_RUN="$W/run"
cleanup() { set +e; umount "$W/fs/proc" "$W/fs/dev" 2>/dev/null; [ -n "${USER_TOO:-}" ] && rm -rf "/home/$USER_TOO/capsule-gpu-real"; rm -rf "$W"; }
trap cleanup EXIT
cd "$W"
fail() { echo "FAIL: $1"; exit 1; }
pass() { echo "ok   $1"; }
quiet() { grep -v 'UserWarning\|_conversion_method_template' || true; }
mkdir -p conf/trust.d
"$CAPSULE" keygen dev >/dev/null
cp dev.pub conf/trust.d/

echo "host: $("$CAPSULE" host -gpus | sed -n 1,2p | tr '\n' ' ')"
HAVE=$("$CAPSULE" host -gpus | grep -c '^gpu ')

# ---- the root filesystem: Ubuntu's base, Python, PyTorch ----
# The CUDA runtime is in the capsule and the driver is the host's, and a runtime
# newer than the driver knows is refused by the driver: take the PyTorch built
# for the newest CUDA this driver has.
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
mkdir -p fs/app; cp "$HERE/gpu-real.py" fs/app/infer.py; cp "$HERE/gpu-real-fill.py" fs/app/fill.py

capsule() { # $1 = name, $2 = what follows the limits in the manifest
  mkdir -p "$1"; [ -d "$1/rootfs" ] || cp -a fs "$1/rootfs"
  printf '{"name":"%s","command":["/usr/bin/python3","/app/infer.py"],"env":{"PYTHONDONTWRITEBYTECODE":"1","HOME":"/tmp"},"limits":{"memory":"16G","pids":512}%s}\n' "$1" "$2" > "$1/capsule.json"
  "$CAPSULE" seal -key dev.key "$1" >/dev/null
}

# ---- sealed with a GPU: it computes on it ----
capsule infer ',"gpus":{"count":1}'
"$CAPSULE" inspect infer | grep -q 'this host  would run it' && pass "inspect: this host would run it" || fail "inspect: $("$CAPSULE" inspect infer | tail -2)"
out=$("$CAPSULE" run infer 2>&1 | quiet) || fail "run: $out"
echo "$out" | sed 's/^/     /'
echo "$out" | grep -q '^gpu: .*visible GPUs: 1$' && pass "the program sees one GPU, the one it was given" || fail "no GPU in the capsule"
echo "$out" | grep -q '^inference: ' && pass "inference ran on the GPU" || fail "no inference"
echo "$out" | grep -q '^network: none' && pass "it has no network, as sealed" || fail "network"
echo "$out" | grep -q '^root filesystem: read-only' && pass "its root filesystem is read-only, as sealed" || fail "rootfs"
ANSWER=$(echo "$out" | grep '^answer')

# ---- a host with several: the one named, by index and by its own id, and all of them ----
if [ "$HAVE" -ge 2 ]; then
  echo "$out" | grep -q 'devices in the capsule:.*/dev/nvidia0 ' && ! echo "$out" | grep -q '/dev/nvidia1 ' && pass "count 1 on a host with $HAVE: the first GPU's device file and no other" || fail "count 1 gave: $(echo "$out" | head -n 1)"
  again() { # $1 = the gpus the capsule asks for
    printf '{"name":"infer","command":["/usr/bin/python3","/app/infer.py"],"env":{"PYTHONDONTWRITEBYTECODE":"1","HOME":"/tmp"},"limits":{"memory":"16G","pids":512},"gpus":%s}\n' "$1" > infer/capsule.json
    "$CAPSULE" seal -key dev.key infer >/dev/null
    out=$("$CAPSULE" run infer 2>&1 | quiet) || fail "run with gpus $1: $out"
  }
  LAST=$((HAVE - 1))
  UUID=$("$CAPSULE" host -gpus | awk -v g="$LAST" '$1 == "gpu" && $2 == g { for (i = 3; i <= NF; i++) if ($i ~ /^GPU-/) print $i }')
  for which in "\"$LAST\"" "\"$UUID\""; do
    again "{\"ids\":[$which]}"
    echo "$out" | grep -q "devices in the capsule:.*/dev/nvidia$LAST " && ! echo "$out" | grep -q '/dev/nvidia0 ' && echo "$out" | grep -q 'visible GPUs: 1$' && [ "$(echo "$out" | grep '^answer')" = "$ANSWER" ] \
      && pass "ids [$which]: GPU $LAST and no other, and the same answers" || fail "ids [$which]: $out"
  done
  again '{"all":true}'
  echo "$out" | grep -q "visible GPUs: $HAVE$" && [ "$(echo "$out" | grep -c '^also on GPU .*: the same answers$')" = "$LAST" ] && pass "all: the program sees $HAVE GPUs and computes the same answers on each" || fail "all: $out"
  # A GPU of its own: while one capsule has the first to itself, the next
  # that asks for its own is given the second, and nobody is given the first.
  mkdir -p hold; cp -al infer/rootfs hold/rootfs
  printf '{"name":"hold","command":["/usr/bin/python3","-c","import time; time.sleep(600)"],"limits":{"memory":"1G","pids":64},"gpus":{"count":1,"own":true}}\n' > hold/capsule.json
  "$CAPSULE" seal -key dev.key hold >/dev/null
  "$CAPSULE" run hold > hold.out 2>&1 & HOLDER=$!
  for i in $(seq 1 50); do [ -n "$(pgrep -P $HOLDER 2>/dev/null)" ] && break; sleep 0.2; done; sleep 1
  again '{"count":1,"own":true}'
  echo "$out" | grep -q 'devices in the capsule:.*/dev/nvidia1 ' && ! echo "$out" | grep -q '/dev/nvidia0 ' && echo "$out" | grep -q 'visible GPUs: 1$' && [ "$(echo "$out" | grep '^answer')" = "$ANSWER" ] \
    && pass "own: while a capsule has GPU 0 to itself, the next that asks for its own is given GPU 1 alone, and the same answers" || fail "own: $out"
  printf '{"name":"infer","command":["/usr/bin/python3","/app/infer.py"],"limits":{"memory":"16G","pids":512},"gpus":{"all":true}}\n' > infer/capsule.json
  "$CAPSULE" seal -key dev.key infer >/dev/null
  "$CAPSULE" run infer 2>&1 | grep -q 'GPU 0 is given to another capsule alone' && pass "own: a capsule that asks for every GPU is refused meanwhile" || fail "own, all: $("$CAPSULE" run infer 2>&1 | tail -1)"
  if [ -n "${USER_TOO:-}" ]; then
    O=/home/$USER_TOO/capsule-gpu-own; OID=$(id -u "$USER_TOO")
    rm -rf "$O"; mkdir -p "$O/c/rootfs/bin" "$O/conf/trust.d"; cp "$CAPSULE" "$O/c/rootfs/bin/x"; cp dev.key dev.pub "$O/"; cp dev.pub "$O/conf/trust.d/"
    printf '{"name":"other","command":["/bin/x","version"],"gpus":{"ids":["0"]}}\n' > "$O/c/capsule.json"
    chown -R "$USER_TOO" "$O"
    msg=$(su - "$USER_TOO" -c "export XDG_RUNTIME_DIR=/run/user/$OID DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/$OID/bus CAPSULE_CONFIG=$O/conf CAPSULE_DATA=$O/data CAPSULE_RUN=$O/run; cd $O; $CAPSULE seal -key dev.key c >/dev/null; $CAPSULE run c" 2>&1 || true)
    echo "$msg" | grep -q 'GPU 0 is given to another capsule alone' && pass "own: nor is it given to a capsule of a user without root" || fail "own, another user: $msg"
    rm -rf "$O"
  fi
  kill $HOLDER 2>/dev/null; wait $HOLDER 2>/dev/null || true
  again '{"all":true}'
  echo "$out" | grep -q "visible GPUs: $HAVE$" && pass "own: when it has ended, every GPU can be given again" || fail "own, afterwards: $out"
  rm -rf hold
  again '{"count":1}'
else
  echo "skip several GPUs: this host has one"
fi

# ---- a limit on GPU memory: kept by the kernel where it can be, refused where it cannot ----
fill() { # $1 = name, $2 = the gpus it asks for, $3 = seconds to hold what it took
  mkdir -p "$1"; [ -d "$1/rootfs" ] || cp -al infer/rootfs "$1/rootfs"
  printf '{"name":"%s","command":["/usr/bin/python3","/app/fill.py","%s"],"env":{"PYTHONDONTWRITEBYTECODE":"1","HOME":"/tmp"},"limits":{"memory":"16G","pids":512},"gpus":%s}\n' "$1" "$3" "$2" > "$1/capsule.json"
  "$CAPSULE" seal -key dev.key "$1" >/dev/null
}
fill limited '{"count":1,"memory":"2G"}' 0
if "$CAPSULE" host -gpus | grep -q '^memory .*gpu 0: .*a capsule can be held'; then
  LIMITS=yes
  "$CAPSULE" inspect limited | grep -q 'gpus *1, up to 2G of the memory of each' && pass "memory: inspect says the release limits its GPU memory" || fail "inspect limited: $("$CAPSULE" inspect limited | grep gpus)"
  out=$("$CAPSULE" run limited 2>&1 | quiet) || fail "limited: $out"
  got=$(echo "$out" | sed -n 's/^stopped after \([0-9]*\) MiB.*/\1/p')
  [ -n "$got" ] && [ "$got" -ge 1024 ] && [ "$got" -le 2048 ] && pass "memory: a capsule limited to 2G of GPU memory is stopped after $got MiB, with the error of a full GPU, and goes on running" || fail "limited: $out"
  fill unlimited '{"count":1}' 0
  "$CAPSULE" run unlimited 2>&1 | grep -q 'held 10240 MiB and was not stopped' && pass "memory: a capsule sealed without a limit takes what it likes, as before" || fail "unlimited: $("$CAPSULE" run unlimited 2>&1 | tail -2)"
  # What one capsule was promised is not promised again: two that each ask
  # for six tenths of the first GPU do not both go on it.
  PART=$(( $(nvidia-smi --query-gpu=memory.total --format=csv,noheader,nounits -i 0) * 6 / 10 ))M
  fill holder "{\"ids\":[\"0\"],\"memory\":\"$PART\"}" 600
  "$CAPSULE" run holder > holder.out 2>&1 & HOLDER=$!
  for i in $(seq 1 150); do grep -q 'not stopped\|stopped after' holder.out && break; sleep 0.2; done
  "$CAPSULE" host -gpus | grep '^memory .*gpu 0' | grep -qv 'of which 0K is promised' && pass "memory: capsule host -gpus shows what of the GPU is promised" || fail "host -gpus: $("$CAPSULE" host -gpus | grep '^memory')"
  fill next "{\"ids\":[\"0\"],\"memory\":\"$PART\"}" 0
  "$CAPSULE" run next 2>&1 | grep -q "asks for $PART of GPU memory, and of GPU 0's .* only .* is not promised to others" && pass "memory: while a capsule holds $PART of GPU 0, a second that asks for as much of it is refused" || fail "next: $("$CAPSULE" run next 2>&1 | tail -1)"
  "$CAPSULE" inspect next | grep -q 'would refuse: gpus: .*is not promised to others' && pass "memory: inspect says so beforehand" || fail "inspect next: $("$CAPSULE" inspect next | tail -1)"
  fill small '{"ids":["0"],"memory":"2G"}' 0
  "$CAPSULE" run small 2>&1 | grep -q '^stopped after' && pass "memory: one that asks for what is left of it runs beside it" || fail "small: $("$CAPSULE" run small 2>&1 | tail -1)"
  if [ "$HAVE" -ge 2 ]; then
    fill either "{\"count\":1,\"memory\":\"$PART\"}" 0
    "$CAPSULE" run either 2>&1 | grep -q '^devices in the capsule: /dev/nvidia1$' && pass "memory: with count, the capsule goes to the GPU with room" || fail "either: $("$CAPSULE" run either 2>&1 | head -2)"
  fi
  kill $HOLDER 2>/dev/null; wait $HOLDER 2>/dev/null || true
  "$CAPSULE" run next 2>&1 | grep -q '^held\|^stopped after' && pass "memory: when the first has ended, the second runs" || fail "next, afterwards: $("$CAPSULE" run next 2>&1 | tail -1)"
  fill huge '{"count":1,"memory":"4096G"}' 0
  "$CAPSULE" run huge 2>&1 | grep -q 'asks for 4096G of GPU memory and GPU . has' && pass "memory: more than a GPU has is refused" || fail "huge: $("$CAPSULE" run huge 2>&1 | tail -1)"
  rm -rf holder next small either huge unlimited
else
  LIMITS=
  "$CAPSULE" run limited 2>&1 | grep -q 'limits its GPU memory to 2G, and this host' && pass "memory: this host cannot hold a capsule to its GPU memory ($("$CAPSULE" host -gpus | sed -n 's/^memory *//p' | head -n 1)), and refuses one that asks" || fail "limited, no controller: $("$CAPSULE" run limited 2>&1 | tail -1)"
  "$CAPSULE" inspect limited | grep -q 'would refuse: gpus: the capsule limits its GPU memory' && pass "memory: inspect says so beforehand" || fail "inspect limited: $("$CAPSULE" inspect limited | tail -1)"
fi
rm -rf limited

# ---- sealed without: no device, no GPU ----
capsule plain ''
out=$("$CAPSULE" run plain 2>&1 | quiet)
echo "$out" | grep -q '^inference: ' && fail "a capsule sealed without gpus computed on one: $out"
echo "$out" | grep -q 'devices in the capsule: none' && echo "$out" | grep -q 'NO GPU' && pass "sealed without gpus: no device file, and CUDA is not there" || fail "plain: $out"

# ---- added afterwards: refused ----
sed -i 's/"limits"/"gpus":{"count":1},"limits"/' plain/capsule.json
"$CAPSULE" run plain 2>&1 | grep -q 'capsule.json was changed after sealing' && pass "gpus added after sealing is refused" || fail "tamper: $("$CAPSULE" run plain 2>&1 | tail -1)"

# ---- more than the host has: refused, and inspect says so beforehand ----
mkdir -p more; ln -s ../infer/rootfs more/rootfs 2>/dev/null || true
rm -f more/rootfs; mkdir -p more/rootfs/bin; cp "$(command -v busybox || echo /bin/true)" more/rootfs/bin/sh
printf '{"name":"more","command":["/bin/sh","-c","true"],"gpus":{"count":%s}}\n' "$((HAVE + 1))" > more/capsule.json
"$CAPSULE" seal -key dev.key more >/dev/null
"$CAPSULE" run more 2>&1 | grep -q "asks for $((HAVE + 1)) and this host has $HAVE" && pass "asking for one GPU more than the host has is refused" || fail "more: $("$CAPSULE" run more 2>&1 | tail -1)"
"$CAPSULE" inspect more | grep -q "would refuse: gpus: the capsule asks for $((HAVE + 1))" && pass "inspect says so beforehand" || fail "inspect more: $("$CAPSULE" inspect more | tail -1)"

# ---- the driver's files are the host's, read-only ----
mkdir -p smi; mv infer/rootfs smi/rootfs
printf '{"name":"smi","command":["/bin/sh","-c","nvidia-smi --query-gpu=driver_version --format=csv,noheader; touch /usr/lib/capsule-gpu/x 2>&1"],"gpus":{"all":true}}\n' > smi/capsule.json
"$CAPSULE" seal -key dev.key smi >/dev/null
out=$("$CAPSULE" run smi 2>&1 || true)
echo "$out" | head -n 1 | grep -q "^$(cat /sys/module/nvidia/version)$" && pass "the host's own nvidia-smi runs in the capsule and names the host's driver" || fail "smi: $out"
echo "$out" | grep -q 'Read-only file system' && pass "the driver's libraries cannot be written from the capsule" || fail "libraries writable: $out"
"$CAPSULE" log | grep -q 'refused .*gpus: the capsule asks for' && "$CAPSULE" log | grep -q 'chain intact' && pass "runs and refusals are in the signed log, chain intact" || fail "log: $("$CAPSULE" log | tail -3)"

# ---- without root, with the helper and without it ----
if [ -n "${USER_TOO:-}" ]; then
  U=$USER_TOO; D=/home/$U/capsule-gpu-real; ID=$(id -u "$U")
  rm -rf "$D"; mkdir -p "$D/infer" "$D/conf/trust.d"; mv smi/rootfs "$D/infer/rootfs"; cp dev.key dev.pub "$D/"; cp dev.pub "$D/conf/trust.d/"
  printf '{"name":"infer","command":["/usr/bin/python3","/app/infer.py"],"env":{"PYTHONDONTWRITEBYTECODE":"1","HOME":"/tmp"},"limits":{"memory":"16G","pids":512},"gpus":{"count":1}}\n' > "$D/infer/capsule.json"
  chown -R "$U" "$D"
  as() { su - "$U" -c "export XDG_RUNTIME_DIR=/run/user/$ID DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/$ID/bus CAPSULE_CONFIG=$D/conf CAPSULE_DATA=$D/data CAPSULE_RUN=$D/run; cd $D; $1"; }
  as "$CAPSULE seal -key dev.key infer >/dev/null"
  for helper in "" off; do
    out=$(as "CAPSULE_HELPER=$helper $CAPSULE run infer 2>&1" | quiet) || fail "without root (helper '$helper'): $out"
    [ "$(echo "$out" | grep '^answer')" = "$ANSWER" ] && pass "without root${helper:+, CAPSULE_HELPER=off}: the same answers as with root ($(echo "$out" | grep -o '[0-9]* images/s'))" || fail "without root (helper '$helper'): $out"
  done
  if [ -n "$LIMITS" ]; then
    # Without root the kernel's controller has to be handed down to the
    # user once: the helper does it. Without the helper a capsule with a
    # limit runs only where that was done, and is refused otherwise.
    printf '{"name":"infer","command":["/usr/bin/python3","/app/fill.py","0"],"env":{"PYTHONDONTWRITEBYTECODE":"1","HOME":"/tmp"},"limits":{"memory":"16G","pids":512},"gpus":{"count":1,"memory":"2G"}}\n' > "$D/infer/capsule.json"
    as "$CAPSULE seal -key dev.key infer >/dev/null"
    out=$(as "CAPSULE_HELPER=off $CAPSULE run infer 2>&1" | quiet || true)
    echo "$out" | grep -q 'has not been handed down to this user\|^stopped after' && pass "without root, CAPSULE_HELPER=off: a limit on GPU memory is kept or the capsule is refused, never run without ($(echo "$out" | grep -o 'stopped after [0-9]* MiB\|has not been handed down'))" || fail "limit without root, no helper: $out"
    out=$(as "$CAPSULE run infer 2>&1" | quiet) || fail "limit without root: $out"
    got=$(echo "$out" | sed -n 's/^stopped after \([0-9]*\) MiB.*/\1/p')
    [ -n "$got" ] && [ "$got" -le 2048 ] && pass "without root: a capsule limited to 2G of GPU memory is stopped after $got MiB" || fail "limit without root: $out"
  fi
else
  echo "skip without root: give USER_TOO=<a user in the capsule group, with a session>"
fi
echo "all real gpu checks passed"
