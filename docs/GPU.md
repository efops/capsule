# GPUs

A capsule can compute on the host's graphics processors when its manifest
asks for them. The request is part of what is sealed: a release cannot take
a GPU it was not signed for, and a host that cannot give what was sealed
refuses, with the reason, in its log.

This page says how to ask, what the capsule is given, what the host needs,
and what is not there yet.

## At a glance

| | |
|---|---|
| Ask for one GPU | `"gpus": {"count": 1}` |
| Ask for every GPU of the host | `"gpus": {"all": true}` |
| Ask for particular ones | `"gpus": {"ids": ["0", "GPU-951802d6-..."]}` |
| See what a host has | `capsule host -gpus` |
| See whether this host can run a release | `capsule inspect <dir>` |
| See which hosts of a fleet can | `capsule inspect -fleet tissue <dir>` |
| Run it in a fleet | A tissue puts it on a host that has the GPUs: see [In a fleet](#in-a-fleet) |
| Name the oldest driver the program works with | `"gpus": {"count": 1, "driver": "580"}` |
| Ask for a GPU that no other capsule is given | `"gpus": {"count": 1, "own": true}` |
| Hold a capsule to a part of a GPU's memory | `"gpus": {"count": 1, "memory": "8G"}` |
| More replicas while its GPUs are busy | `"scale": {"min": 1, "max": 4, "gpu": 70}`, see [Scaling with capsule](SCALING.md) |
| See it run | [The guide](GUIDE.md#a-model-on-a-gpu), and [a recording](https://runcapsule.io/demo/#gpu) |
| Whose GPUs | NVIDIA, with the driver the host already runs |
| With root, without root | Both, and nothing extra to set up for either |

## Asking

```json
{
  "name": "infer",
  "command": ["/usr/bin/python3", "/app/serve.py"],
  "limits": {"memory": "8G", "pids": 256},
  "publish": [8080],
  "gpus": {"count": 1}
}
```

Exactly one of the three is given:

| Field | Meaning |
|---|---|
| `count` | This many GPUs, taken in the host's order |
| `all` | Every GPU the host has |
| `ids` | These ones: by index (`"0"`), or by the GPU's own id (`"GPU-..."`), which stays the same when cards are moved |

`kind` may be added and may only be `"nvidia"`, which is also what is meant
without it. It is there so that other makers can be added without changing
what existing manifests mean.

`driver` may be added too: the oldest driver the program works with, as
`"580"` or `"580.65"`. The CUDA runtime is in the capsule and the driver is
the host's, and a runtime finds no GPU under a driver older than the one it
was made for. With `driver` set, such a host refuses the capsule before it
starts and names both versions, instead of the program finding out.

The host's order is the order of the cards on the bus, the same order the
driver's own tools use. `capsule host -gpus` prints it.

## A GPU of its own

`own` may be added: the GPUs are then given to no other capsule for as long as this one runs, as `latency.cores` does for processors.

```json
"gpus": {"count": 1, "own": true}
```

| Asked | Given |
|---|---|
| `count` with `own` | The first GPUs that no capsule is using, or a refusal when too few are left |
| `count` without `own` | The first GPUs that are no capsule's own; two such capsules may share one |
| `ids` or `all` with `own` | Those GPUs, or a refusal when a capsule is using one of them |
| `ids` or `all` without `own` | Those GPUs, or a refusal when one of them is another capsule's own |

On a host with two GPUs, two capsules sealed with `{"count": 1, "own": true}` are given one each, and a third is refused until one of them ends.

The mark is a lock that the kernel keeps on the GPU's device file, held by the process that looks after the capsule. It is the same for capsules started with root and without, nothing is written anywhere for it, and it is gone the moment the capsule is, however it ended.

**What is held.** No other capsule on the host is given that GPU, and the capsule itself has the device file of no other GPU, so its programs can open no second one.

**What is not held.** A program on the host outside capsule can still use the GPU: the driver makes its device files for every user of the host, and `own` is kept among capsules. And `capsule inspect` says what a host has, not what is in use at that moment: a release it would run may still be refused while another capsule has the GPU.

## A limit on GPU memory

`memory` may be added: the most GPU memory the capsule may hold on each GPU it is given.

```json
"gpus": {"count": 1, "memory": "8G"}
```

Two capsules can then share one GPU, and neither can take the memory the other counts on. A program that asks for more than its limit is told what it would be told on a full GPU, out of memory, and goes on running: it is not killed. Asked how large the GPU is, the driver may still name the whole of it: the limit shows when memory is taken, not before. What the driver itself needs for each process on a GPU, some hundreds of megabytes, counts toward the limit.

The limit is kept by the kernel, the way `limits.memory` is. capsule writes it into the capsule's cgroup (`dmem.max`) before the first process starts, and nothing in the capsule can lift it or step out of it. Nothing in it is particular to one maker's GPUs: the kernel's controller is the same for every driver that takes part in it.

| It takes | |
|---|---|
| The host's kernel | Linux 6.14 or newer, which has the cgroup controller for device memory (`dmem`) |
| The host's driver | One that accounts its memory to that controller: for NVIDIA, driver 620 or newer |
| Without root | The controller handed down to the user, once after each start of the host. The capsule helper does it when a capsule first asks. Without the helper, root writes `+dmem` to `cgroup.subtree_control` in the folders that the refusal names |
| To see what a host can do | `capsule host -gpus` has a `memory` line for each GPU |

**A host that cannot keep the limit refuses the capsule**, with the reason, and `capsule inspect` says so beforehand. A capsule sealed with a limit is never run without it.

**Placing.** capsule counts what each GPU has already promised. A limit counts in full, used or not, because its capsule may take it at any moment; a program without a limit counts as what it holds at that moment. With `count`, the capsule goes to the GPUs with the most memory not promised, and is refused when too few have enough. With `ids` or `all` it is refused when one of the GPUs it names has too little left. Capsules that start at the same moment are placed one after the other, by every user of the host.

On a GPU of 24 GB, three capsules sealed with `"memory": "8G"` do not all fit: the GPU keeps a part of its memory for itself, and `capsule host -gpus` shows how much there is to give.

**What is not held.**

- **GPU time.** The limit is on memory. Capsules on one GPU still take turns computing on it, and the kernel has nothing to give one of them a share.
- **Unified memory.** Memory a program asks for with `cudaMallocManaged` can be on the GPU or in the host's ordinary memory, and NVIDIA's driver does not count it toward the limit. Such memory gives way: when another program asks for GPU memory, the driver moves it out to ordinary memory, and there it counts toward `limits.memory`. So a capsule sealed with both limits cannot keep GPU memory from another by this means; it can slow the other down while the memory is moved.
- **A program outside capsule**, or a capsule sealed without a limit, counts as what it holds when another is placed, and may take more afterwards.
- **A running capsule's limit** is not changed by `capsule resize`: the kernel does not lower a limit below what is held.

## What the capsule is given

Only what it takes to use the GPUs it asked for:

- **The device files** of the chosen GPUs (`/dev/nvidia0`, ...) and the
  driver's two control devices (`/dev/nvidiactl`, `/dev/nvidia-uvm`). A GPU
  that was not given has no device file in the capsule.
- **The driver's libraries**, in `/usr/lib/capsule-gpu`, each one the host's
  own file, read-only. They have to be the host's: a driver's libraries only
  work with the kernel module of exactly their version. So a capsule does
  not carry them, and the same sealed capsule runs on hosts with different
  driver versions.
- **The driver's own tools** that the host has (`nvidia-smi`), in
  `/usr/lib/capsule-gpu/bin`.
- **Where to find them**: `LD_LIBRARY_PATH` ends with
  `/usr/lib/capsule-gpu` and `PATH` with its `bin`. What the manifest set in
  `env` stays in front.
- **`/sys`, read-only**, where the driver's libraries look for the card.

Everything else about the capsule is as always: its own filesystem from the
seal, its limits, its network, no privileges.

What goes **in the capsule** is the program and everything above the driver:
the CUDA runtime libraries, the framework, the model. Those are ordinary
files, sealed and checked like the rest.

## What the host needs

- The NVIDIA driver, loaded and working: if `nvidia-smi` works on the host,
  capsule has what it needs. No other software of the maker's is needed.
- The driver's device files present. They are made when the driver is first
  used; capsule says which is missing and the command that makes it.
- For a capsule run without root: nothing more. The device files are open to
  every user of the host, as the driver sets them up.

`capsule host -gpus` shows what capsule found: the driver's version, each
GPU, the device files and how many libraries, and from where.

```
driver     580.82.07
gpu 0      Tesla T4  GPU-951802d6-5936-4e8c-b7b8-859f344d1c79  /dev/nvidia0  bus 0000:00:04.0
devices    /dev/nvidiactl /dev/nvidia-uvm /dev/nvidia-uvm-tools /dev/nvidia0
libraries  33 of the driver, from /usr/lib64-nvidia
tools      /usr/bin/nvidia-smi /usr/bin/nvidia-debugdump /usr/bin/nvidia-cuda-mps-control /usr/bin/nvidia-cuda-mps-server
```

## When it is refused

| The host says | Because |
|---|---|
| `this host has no NVIDIA driver loaded` | The release asks for a GPU and the host has no driver |
| `the capsule asks for 2 and this host has 1` | Fewer GPUs than `count` |
| `this host has no GPU 3` | An index or id in `ids` that is not on this host |
| `the capsule needs driver 580 or newer and this host has 575.51.03` | The host's driver is older than the `driver` the release was sealed with |
| `GPU 0 is given to another capsule alone` | A running capsule has that GPU as its `own` |
| `asks for GPU 0 to itself, and another capsule is using it` | The release wants the GPU as its `own`, and a capsule is running on it |
| `only 0 are not in use by another capsule` | `count` with `own`, and too few GPUs are free |
| `limits its GPU memory to 8G, and this host's kernel cannot hold it to that` | The release has `memory`, and the kernel is older than 6.14 or has no `dmem` controller |
| `this host's driver does not account the memory of GPU 0 to the kernel` | The release has `memory`, and the driver does not take part in the kernel's controller |
| `the kernel's dmem controller has not been handed down to this user` | The release has `memory`, the capsule runs without root, and neither the helper nor root has handed the controller down |
| `asks for 8G of GPU memory, and of GPU 0's 22.5G only 2.5G is not promised to others` | The release has `memory`, and the GPU has less than that left |
| `asks for 64G of GPU memory and GPU 0 has 22.5G` | The release has `memory`, and no GPU is that large |
| `/dev/nvidia-uvm is not there` | The driver is loaded but not set up for computing; the message has the command |
| `no library of that version was found` | The kernel module is there, its user-space part is not |
| `capsule.json was changed after sealing` | Someone added `gpus` to a sealed release |

Each refusal is written to the host's signed log, like every other.

## In a fleet

A host with a ledger says what GPUs it has, signed with its own key, with
the rest of what it says of itself: `capsule host -facts` shows it. It names
the driver's version and each GPU, and for each whether a capsule can be held
to a part of its memory and how much there is.

A [tissue](CLI.md#tissue) places by it. A cell whose capsule asks for `gpus`
goes only to a host that has said it has them: enough GPUs, a driver new
enough for `driver`, memory that can be limited for `memory`. Where capsules
want GPUs to themselves or a part of their memory, the cells the ledger
already shows on a host are counted first, each laid out as the host would
lay it out, and the cell gets what is left. A standby for the cell is chosen
among the same hosts.

If no such host is alive the cell waits. It is not handed to a host that
would refuse it, and it starts when a host that can run it is there.
`capsule tissue status` lists it as waiting, with what keeps each host from
taking it:

```
waiting: llm slot 0 has no host to go to now
  3d184a54   the host has no NVIDIA GPU
  658fa306   silent
  a8b7fd9e   the host has no NVIDIA GPU
```

Before a release goes out, `capsule inspect -fleet tissue <dir>` says which
hosts would run it and why another would not, and exits with 0 only if all
would.

What a host says is taken at its word, and that is safe: a host that names
GPUs it has not wins the slot, cannot start the cell, and loses the slot to
the next host. The host's own check at the start is the one that counts.

## What a capsule used

For a capsule that was given GPUs, each line of its telemetry also has the share of GPU time its processes took and the GPU memory they hold. `capsule metrics` shows them as `GPU AVG`, `GPU MAX`, `GMEM AVG` and `GMEM MAX`, the dashboard as a column and two charts, and a level far from the capsule's own usual is noted like any other, as `gpu-unusual` or `gpu-memory-unusual`.

The figures are the driver's: capsule asks the host's `nvidia-smi` about the capsule's own processes, so two capsules on one GPU each show their own share. Time is in percent of one GPU, added up over the GPUs given: two GPUs in full use read 200%. On a host without `nvidia-smi` the figures are zero.

## Limits

- **No share of a GPU's time can be held.** The kernel has no control for it as it has for processors. Capsules given the same GPU take turns on it. What can be held is a part of its memory, with `memory`, on a host whose kernel and driver keep it, and a whole GPU, with `own`. A card that its maker lets the host split into separate parts (NVIDIA's MIG) is not handed over part by part: capsule has not been run on one.
- **A limit on GPU memory needs a recent host**: Linux 6.14 and, for NVIDIA, driver 620. An older host refuses a capsule that has one. It does not count unified memory: see [what is not held](#a-limit-on-gpu-memory).
- **A capsule can tell how many GPUs the host has**, though it can open only
  its own: the driver's control device answers that for every caller.
- **`scale` follows GPU use only as far as there are GPUs.** With `"scale": {"gpu": 70}` a replica is added while the capsule's replicas keep their GPUs busy, on a GPU that is not busy itself: see [Scaling with capsule](SCALING.md). On a host with one GPU that adds nothing once the GPU is full.
- **In a fleet, placement knows the fleet's own cells only.** It counts what the ledger shows on a host. A GPU that another program on the host keeps busy, or memory that a capsule started by hand holds, it does not see; the host then refuses the cell at the start and the slot goes on. Every host of the tissue needs 0.24.0 or newer: an older one does not know the rule, may take a GPU cell, and loses it again when it cannot start it.
- **NVIDIA only**, on x86-64 and arm64, and only programs built against the
  GNU C library: the driver's libraries need it, so a root filesystem built
  on musl (Alpine) cannot load them.
- **The CUDA runtime in a capsule must not be newer than the host's driver knows.** The driver is the host's and the runtime is sealed in the capsule, and a driver refuses a runtime made for a later CUDA than its own: driver 575 knows CUDA 12.9, and a program built for CUDA 13 finds no GPU there, though capsule has handed it the devices. capsule cannot tell this from the files: what is in the root filesystem is the program's business. Say it in the manifest with `driver`, and a host that is too old refuses beforehand; without it, the program's own message names the driver.
- **Display is not set up.** The libraries for drawing are handed over with
  the rest, but nothing is done for a screen: this is for computing.

## How it is tested

- `test/gpu.sh`, as root and without root, on a host with no GPU: a folder
  stands in for the driver (two GPUs, device files, libraries of the right
  and of the wrong version). It checks what capsule itself does: finding,
  choosing, handing over read-only, leaving out what was not asked for, and
  every refusal above. On a host with 61 cores it also found that a
  capsule with a small `pids` limit did not start, which is fixed. It also checks that a GPU one capsule has to itself is given to no other until that capsule ends, and, with the stand-in answering for what each process uses, the figures in `capsule metrics`. It passes on x86-64 and on arm64 (Ubuntu 25.04 in a virtual machine). It also checks that a capsule with a limit on GPU memory is refused there, where no kernel would keep it, and that `scale` adds a replica when the first one's GPU is busy and puts it on the GPU that is not.
- `test/gpu-real.sh`, on a host with a real GPU (three rented virtual machines: Ubuntu 22.04 with an NVIDIA RTX 6000 Ada and driver 580.95.05, Ubuntu 22.04 with an RTX 5090 and driver 575.51.03, and Red Hat Enterprise Linux 9.5 with SELinux enforcing, two RTX 5090 and driver 620.70.10; the RTX 5090 run on NVIDIA's open kernel modules): a sealed capsule runs an inference program in PyTorch on the GPU, with root, without root, and without root and without the helper, and gives the same answers each time. A capsule sealed from the same files without `gpus` has no device file and finds no GPU; `gpus` added after sealing, and one GPU more than the host has, are refused, and `inspect` says so beforehand. On the host with two GPUs, a capsule that asks for one gets the first and no other, one that names the second by its index or by its id gets that one, and one that asks for all computes the same answers on each. While one capsule had the first GPU to itself, the next that asked for its own was given the second alone, and one that asked for every GPU was refused, with root and without. Two capsules on one GPU there, one answering questions and one idle, each showed its own share of GPU time and memory in `capsule metrics` and on the dashboard. On a fourth rented machine, Ubuntu 24.04 with Linux 7.0, an NVIDIA L4 and driver 620.70.10, a capsule sealed with `"memory": "2G"` was stopped after 1,792 MiB with the error of a full GPU, with root and without; while one capsule held six tenths of the GPU a second that asked for as much was refused and one that asked for what was left ran beside it; on the Red Hat machine above, whose kernel is 5.14, the limit cannot be kept and a capsule that has one is refused. On a fifth, the same system with two NVIDIA L4, all of the above passed again, and with `count` a capsule with a limit was put on the GPU that had room for it. **A limit on GPU memory was tried on NVIDIA only**, though nothing in it is NVIDIA's. **No real GPU on arm64 was tried**: on arm64 only `test/gpu.sh` ran.
- `test/placement.sh`, as root and without root, on a host with no GPU: one machine plays three hosts that share a ledger, and for one of them a folder stands in for a driver with two GPUs, as in `test/gpu.sh`. The cell that asks for a GPU ran on that host and on no other; with that host gone it was started nowhere else, `status` said what kept each host from taking it, and it came back when the host did. `inspect -fleet` said of each host what that host said of itself. **Placement by GPUs was not run on a fleet of machines with real GPUs**: the GPUs there were stand-ins.
- `test/gpu-real-scale.sh`, on a host with two real GPUs or more (the machine with two NVIDIA L4 above), with root and without: `scale` by GPU under a real load. An inference service in PyTorch answers behind a published port, clients ask it as fast as it answers, and another capsule keeps the second GPU busy. The service stayed at one replica while it was idle, whatever the other capsule did; under load it did not grow onto the GPU the other kept busy, and said so; when that GPU was free it added a replica there, and the two answered twice as many requests as one had; with both GPUs busy it added no third; when the load stopped it went back to one. Each replica was held to 4G of its GPU's memory, and no request failed.
