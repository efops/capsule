---
title: Orchestration without a control plane
description: How capsule keeps programs running across a fleet of Linux hosts with no scheduler, no control plane and no leader, using one signed file and a public random beacon.
---

# Orchestration without a control plane

Running software on many machines usually means running a second system to
manage them: an API server, a database for its state, a scheduler, an agent
on every machine and the certificates between all of these. That system has
to stay up, be upgraded and be defended, and whoever controls it controls
everything.

capsule keeps a set of programs alive across a fleet with **no scheduler, no
control plane and no leader**. It calls this the tissue.

## One signed file

An operator signs one document that names what should run, how many of each
may live, and which hosts may carry them.

```sh
capsule tissue -key ops.key prod.json
capsule tissue status
```

Each host then applies the same three rules by itself, on the timer that
already fetches its orders:

| Rule | What it decides |
|---|---|
| **Need** | A cell lives because it is a root or because a living cell needs it. What nothing needs is stopped |
| **Draw** | A vacant slot goes to the host with the lowest hash of a public random beacon, the slot and the host's id. Every host computes the same winner without talking to the others |
| **Lease** | A slot is held by a lease that its host renews. A lease that lapses is taken by the next host of the same draw |

The beacon is the drand network's public randomness. Its value for a round
cannot be known before it is published and is the same for everyone, so
placement cannot be steered towards a chosen host, and each lease records
the round so the draw can be checked afterwards.

## What follows from those rules

- **Failover.** A host that stops renewing loses its slots after one lease.
  A warm standby already has the capsule fetched and verified; a hot standby
  is already running it.
- **Milliseconds where asked.** With a hot standby, the instances watch each
  other over the encrypted mesh. Measured from the holder freezing to the
  standby taking over, with detection set to 100 ms: 99 to 118 ms on the
  project's arm64 test machine.
- **Data follows its cell.** A holder ships encrypted snapshots of its
  volumes; a host that takes over restores the latest one first.
- **Rollouts that stop themselves.** A new release goes out a few instances
  at a time. If an instance does not stay up, the previous release is put
  back and every host skips the bad one.
- **Split brain is a choice per cell.** `takeover: fast` favours staying up;
  `takeover: strict` stops a cell just before its lease runs out, so two
  copies never overlap.

## What a host trusts

Nothing central. The tissue file needs operator signatures. Every lease and
renewal is signed by its host and checked against the host keys in the
tissue, so someone who can write to the shared ledger can hide or delay
facts but cannot invent them. And every start still passes the same three
checks as on a single machine: sealed, trusted and allowed.

## What it needs, honestly

- A place hosts can all read and write small signed records (the ledger): a
  shared folder, a bucket, Vault or Artifactory will do. What is kept
  there is signed, what is private is encrypted, and it makes no decisions.
- systemd on the hosts. On Alpine and other hosts without it, capsules run
  but the tissue does not.
- It is new. The suites that exercise placement, takeover and rollouts run
  on seven distributions before every release, but it has not run at the
  scale of the large orchestrators, and it does not try to match their
  ecosystems.

## Next

- [The design reference](/docs/design/#orchestration-the-tissue) describes every rule and guarantee.
- [The guide](/docs/guide/) walks from one host to a fleet.
- [A runtime without a daemon](/daemonless-runtime/): the same idea on one machine.
