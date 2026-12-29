# Scaling with capsule

A capsule grows in two directions. **Up**: the same capsule gets more
memory, more CPU or more processes while it runs. **Out**: more copies of
it run, on one host or on several, and share the work. Both are written in
the capsule's manifest, which is part of what is signed, and both are done
by `capsule run` itself. There is no autoscaler to install, no load
balancer to configure and no control plane to keep alive.

`sh demo/scale.sh` shows both on one machine in about a minute and a half,
without root. [The recording](https://runcapsule.io/demo/#scale) is that
script, run on Ubuntu 24.04.

![A recording of demo/scale.sh](../demo/scale.svg)

## At a glance

| You want | You write | What happens | Needs |
|---|---|---|---|
| More room for a running capsule, now | `capsule resize -memory 1G -cpus 2 <id>` | Its limits change while it runs | Nothing more |
| The same on another host | The order `resize <name> memory=1G cpus=2` | That host checks the order's signatures and does it | [Orders](GUIDE.md) set up |
| Memory that grows before it runs out | `"scale": {"memory_max": "1G"}` | At 85% of its limit a capsule's limit is raised by half, up to that | Nothing more |
| More copies under load | `"scale": {"min": 1, "max": 4, "cpu": 70}` | Replicas are added while CPU stays high and removed when it falls | Nothing more |
| More copies while its GPUs are busy | `"scale": {"min": 1, "max": 4, "gpu": 70}` | Replicas are added on GPUs that have room and are not busy themselves | A capsule that asks for `gpus` |
| Nothing running until it is used | `"scale": {"min": 0, "max": 1, "idle": "5m"}` | The first connection starts it and is held until it answers; after five minutes without one it stops | A published port |
| One address for all copies | `capsule run -publish 8080:8080` | One host port, shared among the replicas that answer | Nothing more |
| Copies on several hosts | `"scale": {..., "fleet": true}` | The hosts share their figures; the next replica goes where there are fewest | A ledger, and each host delegated the capsule's name |
| A whole application kept alive across a fleet | A [tissue](../README.md#orchestration-the-tissue): one signed file | Every host works out the same placement and takes over by lease | A ledger |

"Nothing more" means: one host, no root, no mesh, no ledger.

## Up: a bigger capsule

**By hand.** A capsule's limits are cgroup limits, and `capsule resize`
changes them on a running capsule. Nothing restarts and no connection is
dropped.

```sh
capsule ps                                   # the id is in the first column
capsule resize -memory 1G -cpus 2 -pids 512 notes-1a2b3c4d
```

The change lasts until the capsule stops; the next start uses the manifest's
values again, because those are what was signed. To change a capsule on
another host, an operator signs the order `resize notes memory=1G cpus=2`
and the host carries it out when it next looks for orders.

**By itself.** With `memory_max` a capsule's memory limit follows what the
program needs:

```json
"limits": {"memory": "256M", "cpus": 1},
"scale": {"min": 1, "max": 1, "memory_max": "1G"}
```

Memory is watched four times a second. When a capsule reaches 85% of its
limit, the limit is raised by half, and again if needed, up to `memory_max`.
A soft limit just below the hard one makes the kernel slow the capsule down
in the moments before the raise, so that it is not killed. In the test for
this, a capsule with a 32 MB limit writes 48 MB at once and survives.

What does not grow by itself is CPU: the `cpus` limit changes only by
`resize`. Under CPU load a capsule grows out, not up.

## Out: more capsules

**On one host.** With `min`, `max` and `cpu`, `capsule run` keeps a set of
replicas in place of one capsule:

```json
"limits": {"memory": "256M", "cpus": 1},
"publish": [8080],
"scale": {"min": 1, "max": 4, "cpu": 70, "cooldown": "30s"}
```

```sh
capsule run -publish 8080:8080 shop
```

- CPU is sampled every two seconds. Three samples above `cpu` percent of
  the CPU limit add a replica; five samples below half of it remove one.
  `cooldown` is the least time between two changes.
- The published port is one port for all replicas. Each connection goes to
  a replica that is answering, by `balance`: `least-connections` (the
  default), `round-robin` or `random`.
- A replica that exits is started again (`restart`: `always`, `on-failure`
  or `never`). Each replica has volumes of its own.
- Every replica is the same sealed capsule, checked like any other before
  it starts. Their files are stored once and shared.

**By GPU.** A capsule that computes on GPUs is short of GPU long before its CPU shows it. With `gpu` in place of `cpu`, or beside it, the replicas are counted by the GPU:

```json
"gpus": {"count": 1, "memory": "8G"},
"scale": {"min": 1, "max": 4, "gpu": 70}
```

- What is measured is the share of a GPU's time that this capsule's replicas on that GPU took between them, as the driver reports it. Two replicas that fill one GPU are each at 100; a GPU that another capsule keeps busy does not count.
- Three samples above `gpu` percent add a replica, five below half of it remove one, as with `cpu`. With both set, the one nearer its target decides.
- A new replica goes to the GPU that has the fewest replicas of this capsule, and never to one that is itself busier than the target: a replica more on a busy GPU computes nothing more. On a host whose GPUs are all busy the count stays where it is, and the autoscaler says why.
- With `gpus.memory`, a replica goes only where that much GPU memory is not promised to others, so replicas share a GPU as far as its memory goes and no further. With `gpus.own`, each replica has a GPU to itself and there are at most as many as GPUs.
- A capsule that names its GPUs (`ids`) or asks for `all` has every replica on the same ones.

On a host with one GPU, then, `gpu` adds a replica only while that GPU has time and memory to spare. Its use is on hosts with several GPUs, and across hosts.

**Only while it is used.** A GPU that holds a model nobody is asking is the most expensive thing in the room. With `min` 0 and `idle`, nothing runs until somebody connects:

```json
"publish": [8080],
"scale": {"min": 0, "max": 1, "idle": "5m"}
```

```sh
capsule run -publish 8080:8080 assistant
```

- At the start no replica runs. The first connection to the published port starts one, and is held until the program answers: the caller sees a slow first answer, not a refused connection. Connections that arrive meanwhile wait for the same replica.
- When no connection has been open, and none has come or gone, for the `idle` time, every replica stops. The next connection starts one again, checked as on any start.
- A connection that stays open counts as use for as long as it is open, whether or not anything is sent on it.
- With `max` above 1 and `cpu` or `gpu`, more replicas are added under load as usual. Load takes them back down to one; only idleness stops the last.
- A connection is held for up to five minutes. A program that needs longer than that to answer its first caller is one to keep running (`min` 1).
- What a caller waits for is the capsule's start and then the program's own start. With a model of 4 GB that the host holds as a [data capsule](GUIDE.md), the first connection was answered after 0.3 s by a program that listens at once, and after 11 s by one that first reads all 4 GB. The first is capsule's share; the rest is the time the program takes to load its model, on any runtime.

Something has to listen while nothing runs. Which process that is depends on how the capsule is run:

| Run as | While it is idle | Who starts it |
|---|---|---|
| `capsule run -publish ...`, by hand or as the `capsule@<name>` service | The `capsule run` process holds the port: about 4 MB, no capsule, no replica | That process |
| A systemd socket unit beside the service | Nothing of capsule's runs: systemd holds the port | systemd starts `capsule run` at the first connection, and it ends itself when the capsule goes idle |
| A host without systemd | The `capsule run` process, as in the first row | That process |

For the second row, give the service a socket unit of the same name with the address you publish, and enable the socket, not the service:

```ini
# /etc/systemd/system/capsule@assistant.socket
[Socket]
ListenStream=8080

[Install]
WantedBy=sockets.target
```

```sh
echo 'CAPSULE_ARGS=-publish 8080:8080' | sudo tee /etc/capsule/apps/assistant.env
sudo systemctl enable --now capsule@assistant.socket
```

`capsule run` finds that systemd already listens on the port it was told to publish and uses that socket. A connection that arrives while it is stopping is not lost: it stays with systemd and starts the next run. If the host refuses the capsule, the service fails as it does when started by hand and the caller is left waiting; `systemctl status` says why.

**Across hosts.** With `"fleet": true` and a ledger, every host that runs
the capsule publishes its figures, and they scale as one. The next replica
goes to the host that has the fewest, and one is taken from the host that
has the most. Each host works that out from the same figures and only the
host named acts, so two hosts never both jump. A host may have `min` 0 and
only take overflow. A host whose GPUs have no place for another replica counts as full, and the next replica goes to a host that has one.

**A whole application.** A tissue is one signed file that names the
capsules an application is made of, how many of each may live (`min`,
`max`) and which hosts may carry them. Every host applies the same rules to
the same public facts, so there is no scheduler and no leader:

- An instance grows towards `max` while every instance is busy and shrinks
  back when all are idle, inside the budget the file sets.
- Instances of one capsule are placed on different hosts.
- A host that stops answering loses its capsules to the next host after one
  lease. With a hot standby and `detect` set to 100 ms, the change was
  measured at 99 to 118 ms on the arm64 test machine.
- A new release is rolled out a few instances at a time, and put back if an
  instance does not stay up.

[The page on orchestration](https://runcapsule.io/orchestration-without-a-control-plane/)
goes through it.

## What scaling costs

| | Cost |
|---|---|
| The autoscaler of a scaled capsule | About 4 MB of memory, and 10 ms of CPU per 20 s |
| Each replica's supervising process | About 6 MB |
| Starting a replica of a capsule the host has run before | 17 to 50 ms, whatever its size |
| Disk for a second replica | None: the files are shared |
| A capsule at zero replicas (`idle`) | About 4 MB for the process that holds the port; nothing at all where systemd holds it |
| The first answer from zero replicas | About 0.3 s, plus the time the program itself takes to be ready |
| A control plane | There is none |

Measured by `test/bench.sh` on a 4-core arm64 virtual machine.

## Why the policy is in the seal

How far a capsule may grow is part of the manifest, and the manifest is
signed. So:

- Nobody raises `max` or `memory_max` on a host without sealing a new
  release, which the host checks like any other.
- A `resize` from elsewhere is an order, signed by as many operators as
  the host demands, and the host writes it into its signed log. On the host
  itself `resize` is for whoever runs the capsule there: root, or the user
  who started it. Limits protect the host from the capsule, so they are the
  host operator's to change; that change is not logged, and it ends when the
  capsule stops.
- Across hosts, only hosts that a trusted key has delegated the capsule's
  name to are counted. A machine that can merely write to the ledger cannot
  steer where replicas go, or make a fleet grow.

## Limits

- **capsule carries connections and does not open them.** Traffic between capsules stays in the kernel wherever it can, and capsule never ends a TLS session or reads a request. That keeps the traffic fast, and it keeps code that reads input from strangers out of the runtime every service depends on. Routing by HTTP path or host, retries and tracing are the work of a proxy, and a proxy runs as a capsule like any other service.
- **Autoscaling goes by CPU, GPU and memory**, since those are what capsule can see without reading the traffic. A service that is overloaded while its CPU and GPU are idle, because it waits on a database or drains a queue, is given a higher `min` in its manifest.
- **Scaling by GPU reads the driver's own tool.** How busy a GPU is comes from the host's `nvidia-smi`; on a host without it `gpu` adds no replica, and the autoscaler says so when it starts. A model takes seconds to minutes to load, so set `cooldown` to at least that.
- **Starting on the first connection is for one host.** `idle` cannot be combined with `fleet`, and a tissue does not take its cells to zero. Idleness is judged by connections to the published port only: a capsule that others reach over the mesh, or that works with no connection open, is not one to give `idle`. capsule holds the connection and does not read it, so a caller that gives up while waiting is noticed only when the replica answers.
- **A host is the ceiling for growing up.** A capsule cannot get more
  memory than its host has; past that, it grows out.
- **Each replica has its own volumes.** capsule does not replicate data
  between them. Programs that share state need to bring their own way, or
  a single writer (`"balance": "failover"` on the mesh).
- **Data follows a cell by snapshot.** A cell's volumes are shipped as often as you set and restored on the host that takes it over, so a crash loses at most one interval. Continuous replication is the database's own work: run its replicas as capsules on the mesh, with `"balance": "failover"` for a single writer.
- **A published port is per host.** Spreading callers over several hosts is
  done by the mesh, capsule to capsule, or by whatever already stands in
  front of your hosts.
- **Replicas found over the mesh, and scaling across hosts, need root** or
  the helper, and a delegation for the capsule's name.
- **A tissue acts on a timer.** Placement takes seconds, except where a hot
  standby is asked for.

## Where it is tested

`test/scale.sh` runs all of this on every release, on each supported
distribution: the memory limit raised in time, a published port shared
evenly and kept answering with a replica down, growth to the maximum under
load and back, a dead replica started again, and two hosts scaling as one.
`test/tissue.sh` and `test/takeover.sh` do the same for the tissue.
`test/gpu.sh` has the GPU's part, with a stand-in for the driver on a host
without a GPU: a second replica when the first one's GPU is busy, on the GPU
that is not; no third when both are; back to one when they are idle.
`test/gpu-real-scale.sh` runs it under a real load, on a host with two real
GPUs: an inference service behind a published port, clients that ask it as
fast as it answers, and another tenant that keeps the second GPU busy. On a
rented machine with two NVIDIA L4 (Ubuntu 24.04 with Linux 7.0, driver
620.70.10) the service stayed at one replica while that tenant was busy,
grew onto the second GPU when it was free and answered twice as many
requests, added no third replica with both GPUs busy, and went back to one
when the load stopped, with root and without and with no request failed.
**Scaling by GPU was run on that one machine only**, and on NVIDIA only.

`test/idle.sh` has the capsule that runs only while it is used: nothing running at the start, the first connection held and answered, five at once answered by one start, an open connection keeping it up, the stop after the idle time, and the same with systemd holding the port.
