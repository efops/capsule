#!/bin/sh
# Four capsules that behave differently, and the dashboard over them.
#   sh demo/dashboard.sh        (as root, or as yourself). Ctrl-C ends it and removes everything.
set -eu
. "$(dirname "$0")/lib.sh"
mkdir -p conf
echo 'every 1s' > conf/telemetry
capsule keygen dev >/dev/null

make() { # $1 = name, $2 = what it does, $3 = limits
  rootfs "$1"
  printf '{"name":"%s","command":["/bin/sh","-c","%s"],"limits":%s}\n' "$1" "$2" "$3" > "$1/capsule.json"
  capsule seal -key dev.key "$1" >/dev/null
}
say "Four capsules: one calm, one against its CPU limit, one whose memory grows, one that keeps failing."
make calm    'while true; do sleep 1; done'                                                         '{"memory":"64M","pids":16}'
make busy    'while true; do true; done'                                                            '{"memory":"64M","pids":16,"cpus":0.3}'
make growing 'while true; do head -c 2000000 /dev/zero >> /dev/shm/held; sleep 2; done'            '{"memory":"256M","pids":16}'
make flaky   'sleep 4; false'                                                                       '{"memory":"32M","pids":16}'
for name in calm busy growing; do capsule run -trust dev.pub "$name" >/dev/null 2>&1 & done
( while true; do capsule run -trust dev.pub flaky >/dev/null 2>&1; sleep 1; done ) &
sleep 5
show capsule ps

say "What capsule metrics says of them."
show capsule metrics

say "The dashboard: open the address it prints. From another machine: ssh -L 7070:127.0.0.1:7070 <this host>"
capsule dashboard
