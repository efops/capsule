#!/bin/bash
# The demo that runs a real application: Prometheus, from the one-line install to a refusal.
#
#   bash demo/prometheus/demo.sh
#
# Run it on a machine you can throw away: it installs capsule with the one
# line (Debian or Ubuntu, x86-64), trusts a new key in /etc/capsule/trust.d,
# and starts the service capsule@prometheus on 127.0.0.1:9090. It needs sudo
# without a password, curl and jq. Every command is typed out and then really
# run; nothing it shows is canned.
#
# The recording on runcapsule.io/demo is this script under asciinema on a
# clean Ubuntu 24.04, with pauses longer than 2.5 s shortened:
#
#   asciinema rec --cols 104 --rows 32 -i 2.5 -c 'bash demo/prometheus/demo.sh' real.cast
#
# To put the machine back afterwards:
#
#   sudo systemctl stop capsule@prometheus
#   curl -fsSL https://runcapsule.io/install.sh | sudo sh -s -- remove
#   sudo rm -rf /var/lib/capsule/apps/prometheus /etc/capsule/apps/prometheus.env /etc/capsule/trust.d/dev.pub
HERE=$(dirname "$(realpath "$0")")
W=$(mktemp -d); cp "$HERE/prometheus.cue" "$W/"; cd "$W"
P=$'\033[1;38;5;208m$\033[0m '
note() { printf '\n\033[1;97m# %s\033[0m\n' "$1"; sleep "${2:-1.6}"; }
run() { # run "<command as shown>"   (a trailing-backslash newline inside is typed as it is)
  printf '%s' "$P"; sleep 0.5
  local s=$1 i c
  for ((i = 0; i < ${#s}; i++)); do c=${s:i:1}; printf '%s' "$c"; if [ "$c" = $'\n' ]; then printf '  '; sleep 0.15; else sleep 0.022; fi; done
  sleep 0.55; printf '\n'
  eval "$s"
  sleep "${AFTER:-1.1}"
}
clear
printf '\033[1;97m# capsule: a real application, sealed and running. Ubuntu 24.04, nothing installed yet.\033[0m\n'; sleep 2

note "1. Install. One line: it adds capsule's signed apt repository and installs the package."
run 'curl -fsSL https://runcapsule.io/install.sh | sudo sh'

note "2. A signing key. This host will run only what a key it trusts has sealed."
run 'capsule keygen dev'
run 'sudo cp dev.pub /etc/capsule/trust.d/'

note "3. The application: Prometheus, from its own release archive, on a 3 MB Alpine base."
run 'curl -fsSLO https://dl-cdn.alpinelinux.org/alpine/v3.20/releases/x86_64/\
alpine-minirootfs-3.20.3-x86_64.tar.gz'
run 'curl -fsSLO https://github.com/prometheus/prometheus/releases/download/v3.16.0/\
prometheus-3.16.0.linux-amd64.tar.gz'
AFTER=3.5 run 'cat prometheus.cue'
run 'capsule build -key dev.key prometheus.cue'

note "4. Run it as a service. No daemon, no image, no registry: a signed folder, and systemd."
run 'sudo cp -a prometheus /var/lib/capsule/apps/'
run "echo 'CAPSULE_ARGS=-publish 127.0.0.1:9090:9090' | sudo tee /etc/capsule/apps/prometheus.env"
run 'sudo systemctl start capsule@prometheus'
for i in $(seq 1 40); do curl -s localhost:9090/api/v1/status/buildinfo 2>/dev/null | grep -q '"version"' && break; sleep 0.5; done
AFTER=2 run 'sudo capsule ps'
AFTER=2.5 run "curl -s localhost:9090/api/v1/status/buildinfo | jq '.data | {version, goVersion}'"
AFTER=2.5 run "curl -s 'localhost:9090/api/v1/query?query=up' | jq -c '.data.result[0].value'"

note "5. Change one line of it after sealing, and the host refuses to run it."
run "echo '# one more line' >> prometheus/rootfs/etc/prometheus.yml"
AFTER=2.5 run 'sudo capsule run prometheus'

note "6. Every run and every refusal is in the host's signed, chained log."
AFTER=3.5 run 'sudo capsule log | tail -3'

printf '\n\033[1;97m# That is all of it.  https://runcapsule.io\033[0m\n'; sleep 4
