# Capsules sealed by released versions

Each folder here holds capsules that were sealed by the released package of
that version of capsule, on a Debian 12 host. `TestSealedByEarlierReleases`
(`compat_test.go`, and `compat_linux_test.go` for the encrypted ones) checks
that the code in this tree still verifies and opens every one of them. That
is the promise in [docs/RELEASING.md](../../docs/RELEASING.md): what a
release sealed, every later 0.x release opens.

| In each folder | What it is |
|---|---|
| `plain/` | A signed capsule with its files in the open |
| `encrypted/` | The same files, sealed for one host: only `rootfs.enc` |
| `outer/` | As `encrypted/`, with capsule's own cipher laid over the standard one (`seal -outer`) |
| `signer.id`, `signer.pub` | The key that signed them. Its private half was deleted on the host that sealed them |
| `host.secret` | The secret of the host they were sealed for (a host's `host.key`) |

**`host.secret` is a secret that is published on purpose.** It belongs to no
host that runs anything: it was made for these fixtures, so that the test
can open what was encrypted for it. Never use it for anything else.

**The fixtures are never made again.** A fixture that no longer opens is a
compatibility break, to be fixed in the code or declared under **Breaking**
in the changelog, not papered over by sealing a new fixture. A release adds
a folder of its own; it does not touch the earlier ones.

How a folder is made, on a host with the released package installed:

```sh
export CAPSULE_CONFIG=$PWD/host CAPSULE_DATA=$PWD/data
capsule keygen signer
capsule host -export > host.json                       # makes host/host.key
capsule seal -key signer.key plain
capsule seal -key signer.key -host host.json encrypted  # policy.hosts names the host's id
capsule seal -key signer.key -host host.json -outer outer
rm signer.key
```
