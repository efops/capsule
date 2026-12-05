---
title: Post-quantum signing for what you deploy
description: capsule signs every release with Ed25519 and ML-DSA-87 together and wraps keys with X25519 and ML-KEM-1024, so a host runs only what both schemes verify.
---

# Post-quantum signing for what you deploy

A signature on a release is a promise that has to hold for as long as the
release may run. Signatures made today with elliptic curves alone can be
forged by a large enough quantum computer, and anything encrypted today can
be stored and opened later.

capsule does not ask you to choose between the schemes that are proven in
use and the ones built for that future. **It uses both at once, everywhere,
and an attacker has to break both.**

## What is signed, and with what

| Use | Schemes | Rule |
|---|---|---|
| Seals, approvals, revocations, the host's log | Ed25519 and ML-DSA-87 (FIPS 204) | Both signatures must verify |
| Wrapping an encrypted capsule's key for a host | X25519 and ML-KEM-1024 (FIPS 203) | Both shared secrets feed the key |
| Tunnels between capsules | WireGuard, with an ML-KEM-1024 exchange mixed in | Both are needed to read traffic |
| Encrypting a capsule's files | AES-256-GCM | |

The post-quantum half is at NIST's level 5, the strongest standardised.

```sh
capsule keygen dev                      # a hybrid signing key
capsule seal -key dev.key hello         # signs the manifest and every file
sudo capsule run hello                  # refused unless both signatures verify
```

## Signing is not optional

In most deployment tooling, signing is an extra step that a separate tool
checks, if someone set it up. In capsule the check is in the only path to
starting a program. A host runs a capsule only if it is sealed (nothing
changed), trusted (a key this host trusts) and allowed (its sealed
conditions hold). There is no flag to skip it.

The conditions are part of what is signed, so nobody can relax them later:

```json
"policy": {"approvals": {"required": 2, "signers": ["<alice.id>", "<bob.id>"]}}
```

```sh
sudo capsule run vault
# capsule: refusing to run: has 0 of 2 required approvals
capsule approve -key alice.key vault
capsule approve -key bob.key vault
sudo capsule run vault
```

## More walls, for keys that must last

Lattices are young mathematics. For keys that have to hold for decades,
higher key levels add schemes that rest on something else, so that one
discovery does not open everything:

| Level | Adds |
|---|---|
| 5 (the default) | Ed25519 with ML-DSA-87; X25519 with ML-KEM-1024 |
| 7 | SLH-DSA signatures, which rest only on hash functions; a shared secret that no mathematics can break |
| 9 | Classic McEliece, which rests on error-correcting codes studied since 1978 |

```sh
capsule keygen -level 7 dev
```

Everything keeps working across levels: a key's level is told by the key,
and older keys go on verifying beside new ones.

## What is not claimed

- capsule has not had an independent security audit.
- The bundled Classic McEliece code has not been reviewed for running in
  constant time.
- capsule also has a cipher of its own. It is new, has been attacked by
  nobody but its author, and is only ever a second layer over AES-256-GCM.
  [Its specification](/docs/cipher/) comes with an open challenge.

## Next

- [The design reference](/docs/design/#cryptography) has every scheme and derivation.
- [Try the key levels in the browser](/demo/#walls): pick what an attacker can break and see what still holds.
- [Install capsule](/docs/install/) in one line.
