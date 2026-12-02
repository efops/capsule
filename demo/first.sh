#!/bin/sh
# Sealed, trusted, allowed: what capsule checks before anything runs.
#   sh demo/first.sh            (as root, or as yourself)
set -eu
. "$(dirname "$0")/lib.sh"

say "A signing key. A host runs only what a key it trusts has sealed."
show capsule keygen dev

say "A capsule is a directory: a manifest and a root filesystem."
rootfs hello
cat > hello/capsule.json <<'JSON'
{"name":"hello","command":["/bin/sh","-c","echo hello from inside a capsule"],"limits":{"memory":"32M","pids":16}}
JSON
show cat hello/capsule.json

say "Sealing signs both. Then it runs."
show capsule seal -key dev.key hello
show capsule run -trust dev.pub hello

say "Change one file after sealing, and the host refuses."
show 'echo "one more line" >> hello/rootfs/motd'
show capsule run -trust dev.pub hello

say "Sealed again by the same key, it runs again."
show capsule seal -key dev.key hello
show capsule run -trust dev.pub hello

say "Sealed by a key this host does not trust, it is refused."
show capsule keygen stranger
show capsule seal -key stranger.key hello
show capsule run -trust dev.pub hello

say "inspect says whether this host would run it, and why not."
show capsule inspect -trust dev.pub hello
