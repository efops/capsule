---
title: Software for machines with no network
description: How capsule seals software on one machine and runs it on another that has no network, with every check done on the host itself and nothing to call.
---

# Software for machines with no network

Some machines are kept off every network on purpose: in a plant, on a ship,
in a room with a locked door. Software still has to reach them, and whoever
carries it in has to be able to show what it is.

capsule needs nobody to call. **Every check before a run is done on the
host, with what is on the host.** There is no daemon, no registry and no
licence server, and the program reports to nobody.

```sh
capsule seal -key dev.key app         # on the machine that builds
tar -cf /media/drive/app.tar app      # carried in
tar -xf /media/drive/app.tar          # on the host
sudo capsule run app
```

## What is carried, and what is checked

A capsule is a plain folder: a manifest, a root filesystem and a seal. It
travels as an archive on whatever you already carry things on. The host
needs the public key once, in `/etc/capsule/trust.d/`.

| On the host, with no network | What happens |
|---|---|
| A capsule sealed by a trusted key | It runs |
| One file changed on the way | Refused |
| A key this host does not trust | Refused |
| Past its `expires` date | Refused, by the host's own clock |
| Two approvals required, one given | Refused until the second is carried in |
| A permit for this host and one run | Runs once, then refused |
| Sealed for one host only | Unreadable on the way, opened by that host alone |
| A revocation notice, carried in | The capsule no longer runs |

Each run and each refusal goes into the host's signed, chained log. A run's
receipt can be carried back out and checked with the host's key id alone.

Where two machines share a folder, that folder is the store:
`capsule publish` on one and `capsule fetch` on the other.

## Installing without a network

Each release has its packages attached, for Debian, Red Hat, Alpine and
Arch, to be carried in and installed with the host's own package manager.
capsule itself is one static file.

## What is not claimed

- `timelock` needs the internet when sealing and at the first run, and a tissue chooses hosts by a public beacon. Neither is for these machines.
- The checks above are run by `test/offline.sh` in a network namespace with nothing in it, as root. Running without root was not tried there.
- capsule has one author and has had no independent review.

## Next

- [Conditions before it runs](/docs/guide/#6-conditions-before-it-runs): approvals, permits, dates and hosts.
- [Installing](/docs/install/): the packages, and how to check a download.
- [Post-quantum signing](/post-quantum-signing/): what the seal is made of.
