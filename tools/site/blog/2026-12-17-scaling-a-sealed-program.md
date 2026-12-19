---
title: Scaling a sealed program: why the ceiling is signed
description: How a capsule grows up and out with no control plane, and why the limits it may grow to are part of what is signed and not a setting on the host.
---

# Scaling a sealed program: why the ceiling is signed

Scaling usually belongs to whatever sits above the programs: a control plane watches them, decides and acts. That works, at the price of a service that must stay up, must be secured, and can be asked by anyone who reaches it to run more of something.

capsule has no such service, and its programs scale all the same. The policy travels with the program, inside its signed manifest, and the host that runs it carries the policy out.

## Up: a limit that follows the program

A capsule's limits are cgroup limits. They can be changed on a running capsule by hand:

```sh
capsule resize -memory 1G -cpus 2 notes-1a2b3c4d
```

Nothing restarts and no connection is dropped. Or the capsule can be allowed to grow by itself:

```json
"limits": {"memory": "256M", "cpus": 1},
"scale": {"min": 1, "max": 1, "memory_max": "1G"}
```

Memory is watched four times a second. When the capsule reaches 85% of its limit, the limit is raised by half, and again if needed, up to `memory_max`. A soft limit just below the hard one makes the kernel slow the program down in the moments before the raise, so that it is not killed. In the test for this, a capsule with a 32 MB limit writes 48 MB at once and survives.

## Out: replicas behind one port

With `min` and `max` apart, `capsule run` keeps a set of replicas and not one capsule:

```json
"scale": {"min": 1, "max": 4, "cpu": 70, "cooldown": "30s"}
```

CPU is sampled every two seconds. Three samples above the target add a replica; five well below it remove one. `run -publish 8080:8080` gives all of them one port on the host, and each connection is handed to a replica that is answering. A replica that dies is started again, and the port goes on answering meanwhile.

A replica of a capsule the host has run before starts in 17 to 50 milliseconds whatever its size, and costs no disk: the files are shared. Each replica is the same sealed capsule, checked like any other before it starts.

Across hosts, with a shared ledger, every host running the capsule sees the same figures and works out the same answer: the next replica goes to the host with the fewest, and only the host that is named acts. There is no leader to elect and nothing to keep running between the hosts.

## Why the ceiling is in the seal

`max` and `memory_max` are in the manifest, and the manifest is signed. Three things follow.

- **Nobody raises the ceiling on a host without sealing a new release**, which the host then checks like any other: sealed, trusted, allowed. A setting on the host, or a request to a service, cannot do it.
- **A change from elsewhere is a signed order.** To resize a capsule on another host, an operator signs the order, the host demands as many signatures as it was told to, and writes the order into its signed log.
- **A machine that can merely write to the ledger cannot steer.** Across hosts, only hosts that a trusted key has delegated the capsule's name to are counted.

On the host itself, `resize` is for whoever runs the capsule there. Limits protect the host from the capsule, so they are the host operator's to change; that change lasts until the capsule stops, and the next start uses what was signed.

## What it does not do

Autoscaling goes by CPU and memory, not by request rate or a metric of your own. A host is the ceiling for growing up. Each replica has its own volumes, and capsule does not replicate data between them. A published port is per host; spreading callers over hosts is the mesh's work, or that of whatever already stands in front of your hosts.

The [scaling page](/docs/scaling/) has both directions with their limits, and there is a [recording](/demo/#scale) of all of it on one machine, without root.
