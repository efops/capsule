#!/bin/sh
# A capsule encrypted for one host, with capsule's own cipher laid over it.
#   sh demo/encrypted.sh        (as root, or as yourself)
set -eu
. "$(dirname "$0")/lib.sh"

say "Every host has an id and a public key. This is this host's."
show capsule host
capsule host -export > this.host
ID=$(capsule host | sed -n 's/^id *//p')

say "A capsule that names the one host it is for."
capsule keygen dev >/dev/null
rootfs vault
echo "the contents of the vault, $(head -c 6 /dev/urandom | od -An -tx1 | tr -d ' ')" > vault/rootfs/secret
printf '{"name":"vault","command":["/bin/cat","/secret"],"limits":{"memory":"32M","pids":16},"policy":{"hosts":["%s"]}}\n' "$ID" > vault/capsule.json
show cat vault/capsule.json

say "Sealing with -host encrypts it for that host. -outer lays capsule's own cipher on top."
show capsule seal -key dev.key -host this.host -outer vault

say "What travels is the archive. The plain files stay with whoever sealed."
show rm -r vault/rootfs
show ls vault
show 'head -c 13 vault/rootfs.enc; echo'
show 'grep -c "contents of the vault" vault/rootfs.enc'

say "A copy with one byte of the archive changed is refused."
show cp -r vault changed
show "printf '\\377' | dd of=changed/rootfs.enc bs=1 seek=5000 conv=notrunc status=none"
show capsule run -trust dev.pub changed

say "The archive ends in the tag of capsule's own cipher, 32 bytes. Changed there, where AES never looks, it is refused as well."
show cp -r vault retagged
show "printf 'xy' | dd of=retagged/rootfs.enc bs=1 seek=\$((\$(wc -c < vault/rootfs.enc) - 2)) conv=notrunc status=none"
show capsule run -trust dev.pub retagged

say "This host opens the real one and runs it."
show capsule run -trust dev.pub vault

say "Another host, with another secret, cannot."
mkdir -p "$W/other"
show on_another_host capsule run -trust dev.pub vault
