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
| Name the oldest driver the program works with | `"gpus": {"count": 1, "driver": "580"}` |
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
| `/dev/nvidia-uvm is not there` | The driver is loaded but not set up for computing; the message has the command |
| `no library of that version was found` | The kernel module is there, its user-space part is not |
| `capsule.json was changed after sealing` | Someone added `gpus` to a sealed release |

Each refusal is written to the host's signed log, like every other.

## Limits

- **A given GPU is shared, not reserved.** Two capsules may be given the
  same GPU, and neither is held to a share of its memory or its time: the
  kernel has no control for that as it has for memory and processors.
- **A capsule can tell how many GPUs the host has**, though it can open only
  its own: the driver's control device answers that for every caller.
- **The GPU is not counted.** `capsule metrics` and the dashboard do not
  show GPU use yet, and `scale` does not follow it.
- **In a fleet, placement does not look for GPUs.** A host without one
  refuses the release; nothing steers the release to a host that has one.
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
  capsule with a small `pids` limit did not start, which is fixed.
- `test/gpu-real.sh`, on a host with a real GPU (three rented virtual machines: Ubuntu 22.04 with an NVIDIA RTX 6000 Ada and driver 580.95.05, Ubuntu 22.04 with an RTX 5090 and driver 575.51.03, and Red Hat Enterprise Linux 9.5 with SELinux enforcing, two RTX 5090 and driver 620.70.10; the RTX 5090 run on NVIDIA's open kernel modules): a sealed capsule runs an inference program in PyTorch on the GPU, with root, without root, and without root and without the helper, and gives the same answers each time. A capsule sealed from the same files without `gpus` has no device file and finds no GPU; `gpus` added after sealing, and one GPU more than the host has, are refused, and `inspect` says so beforehand. On the host with two GPUs, a capsule that asks for one gets the first and no other, one that names the second by its index or by its id gets that one, and one that asks for all computes the same answers on each. **Not tried on arm64.**
