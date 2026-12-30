---
title: Knowing what runs: signed and approved deployments
description: How capsule lets a host run only what a trusted key has sealed and the right people have approved, and keeps a signed record of every run and refusal.
---

# Knowing what runs: signed and approved deployments

After an incident the first question is what was running, and who allowed
it. Most systems answer from logs that the same machine could have
rewritten, about software that was only checked when it was downloaded.

capsule checks at the moment of running, every time. **A host runs only
what a key it trusts has sealed**, with the conditions the seal carries, and
writes each run and each refusal into a log it signs.

```sh
capsule inspect app
# seal       sha256:22848b8820dc21a9...
# rootfs     matches the seal
# this host  would run it
```

## Before it runs

The conditions are part of what is signed, so nobody can relax them later.

| In the manifest | What the host demands |
|---|---|
| `approvals: {required: 2, signers: [...]}` | Two of the named people have signed this exact release |
| `permits: [...]` | A permit that names this host, for a number of runs |
| `hosts: [...]` | It is one of the listed hosts; the capsule is encrypted for them |
| `not_before`, `expires` | The date is inside the window |
| `max_runs: 3` | It has not run three times already |

A host can add rules of its own, in `/etc/capsule/policy.d/`, that every
capsule there must satisfy. `capsule revoke` stops one exact release, on a
host or across a fleet.

## Afterwards

| Question | Answer |
|---|---|
| What ran here, and what was refused? | `capsule log`: signed by the host, each entry chained to the one before |
| Could the host have rewritten it? | `capsule witness`: hosts publish their logs and co-sign each other's |
| Can I prove one run to someone else? | `capsule run -receipt`: the seal, the time, the exit status and a hash of the output, signed |

Every release carries two signatures, Ed25519 and ML-DSA-87, and both must
verify.

## What is not claimed

- A seal says who signed a release, not that what they signed is good. Reviewing it is still your work.
- Root on a host can read a running capsule's memory.
- `expires` trusts the host's clock.
- capsule has one author and has had no independent review.

## Next

- [Conditions before it runs](/docs/guide/#6-conditions-before-it-runs), step by step.
- [Post-quantum signing](/post-quantum-signing/): the schemes behind the seal.
- [Machines with no network](/air-gapped/): the same checks, with nothing to call.
