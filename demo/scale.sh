#!/bin/sh
# Up and out: a capsule gets more room while it runs, and more copies under load.
#   sh demo/scale.sh            (as root, or as yourself; about a minute and a half)
set -eu
. "$(dirname "$0")/lib.sh"
PORT=18080
# rootfs, with what a small server needs, and a manifest: $1 name, $2 what it runs, $3 the rest of the manifest
make() {
  rootfs "$1"
  for a in nc date cut; do ln -s busybox "$1/rootfs/bin/$a"; done
  printf '#!/bin/sh\ncat /tmp/id\n' > "$1/rootfs/bin/reply"; chmod 755 "$1/rootfs/bin/reply"
  printf '{"name":"%s",\n "command":["/bin/sh","-c","%s"],\n %b}\n' "$1" "$2" "$3" > "$1/capsule.json"
  capsule seal -key dev.key "$1" >/dev/null
}
first() { capsule ps | grep "^$1-" | head -n 1 | cut -d' ' -f1; }
ask() { for _ in $(seq "$1"); do "$BUSYBOX" nc -w 3 127.0.0.1 $PORT 2>/dev/null || echo "no answer"; done; }

say "A signing key. Everything below is sealed with it, like any capsule."
show capsule keygen dev

say "UP, by hand. A capsule is running with 32M of memory and half a core."
make notes 'sleep 600' '"limits":{"memory":"32M","cpus":0.5,"pids":32}'
"$CAPSULE" run -trust dev.pub notes >/dev/null 2>&1 & NOTES=$!
sleep 3
show capsule ps
say "Its limits are changed while it runs. Nothing restarts."
show capsule resize -memory 96M -cpus 1 "$(first notes)"
show capsule ps
kill $NOTES 2>/dev/null; wait $NOTES 2>/dev/null || true

say "UP, by itself. This one writes 48M at once, against a limit of 32M."
make grow 'dd if=/dev/zero of=/tmp/big bs=1M count=48 2>/dev/null && echo I wrote 48M and I am still here; sleep 600' \
  '"limits":{"memory":"32M","pids":32},\n "scale":{"min":1,"max":1,"memory_max":"128M"}'
show cat grow/capsule.json
"$CAPSULE" run -trust dev.pub grow > grow.out 2>&1 & GROW=$!
for _ in 1 2 3 4 5 6 7 8 9 10; do grep -q "still here" grow.out && break; sleep 1; done
show cat grow.out
show capsule ps
kill $GROW 2>/dev/null; wait $GROW 2>/dev/null || true # the run that keeps it: its replica goes with it

say "OUT. One capsule, as many replicas as the load needs, behind one port."
# Each replica answers with a name of its own, is busy for 25 seconds, then idles.
make web 'head -c 8 /proc/sys/kernel/random/uuid > /tmp/id; echo >> /tmp/id; nc -ll -p 8080 -e /bin/reply & end=$(( $(date +%s) + 25 )); while [ $(date +%s) -lt $end ]; do :; done; sleep 600' \
  '"publish":[8080],\n "limits":{"memory":"32M","cpus":0.2,"pids":32},\n "scale":{"min":1,"max":3,"cpu":50,"cooldown":"4s"}'
show 'tail -n 3 web/capsule.json'
show "capsule run -trust dev.pub -publish 127.0.0.1:$PORT:8080 web > web.out 2>&1 &"
sleep 4
show capsule ps

say "Every replica is busy. While that lasts, capsule adds replicas, up to the 3 the seal allows."
sleep 20
show capsule ps

say "One port for all of them. Twelve connections, and who answered:"
show "ask 12 | sort | uniq -c"

say "One replica dies. The port goes on answering, and the replica is started again."
show capsule kill "$(first web)"
show "ask 4 | sort | uniq -c"
sleep 7
show capsule ps

say "The load passes, and the replicas go, back to the 1 the seal asks for."
for _ in $(seq 40); do [ "$(capsule ps | grep -c '^web-')" = 1 ] && break; sleep 2; done
show capsule ps
say "What capsule did, in its own words:"
show cat web.out
