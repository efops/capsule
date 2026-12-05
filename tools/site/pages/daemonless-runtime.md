---
title: A Linux runtime without a daemon
description: How capsule runs sandboxed programs on Linux with no daemon, no images and no registry, and what you gain when nothing runs in the background.
---

# A Linux runtime without a daemon

Most tools that run packaged software on Linux keep a program running in the
background. It holds the sockets, pulls the images, starts the workloads and
usually runs as root. Everything on the machine depends on it staying up, and
whoever can talk to it can start anything.

capsule has no such program. **When no capsule is running, nothing of capsule
is running.**

```sh
curl -fsSL https://runcapsule.io/install.sh | sudo sh
capsule keygen dev && sudo cp dev.pub /etc/capsule/trust.d/
capsule seal -key dev.key hello
sudo capsule run hello          # or without sudo, in a user namespace
```

## What "no daemon" means here

`capsule run` is the parent process of the program it starts. It checks the
capsule, sets up the sandbox, starts the program and waits for it. When the
program ends, `capsule run` ends. If you kill it, the capsule is gone, and the
next capsule command on the host cleans up whatever was left.

There is nothing to connect to, so there is no socket that grants the power
to start programs, and no long-lived root process to attack or to keep
patched. To run a capsule as a service, systemd (or OpenRC) is the supervisor
it already knows how to be: `systemctl start capsule@hello`.

## No images, no registry

A capsule is a plain directory:

| In it | What it is |
|---|---|
| `capsule.json` | The manifest: the command, limits, network, volumes and the conditions for running |
| `rootfs/` | The root filesystem the program sees |
| `capsule.seal` | A signature over both |

You can open it, `diff` two releases, and copy it with the tools you already
have. Releases live wherever you keep files: a folder, a bucket, an artifact
store. There is no image format to learn and no registry to run, secure and
pay for.

## What the host checks before anything starts

Because there is no daemon to trust, the check sits in the only path to
starting a program. A host runs a capsule only if it is:

1. **Sealed.** The manifest and every file are what was signed. One changed
   byte and it is refused: `capsule: refusing to run: rootfs was changed after sealing`.
2. **Trusted.** The signature is by a key in this host's trust folder.
3. **Allowed.** The conditions sealed into the manifest hold: approvals by
   named people, a time window, a list of hosts, a number of runs.

## The sandbox is the kernel's

Each capsule gets its own process, mount, network, IPC and hostname
namespaces; a read-only root filesystem with a private `/tmp`; no
capabilities and no new privileges; a system call allow list; and cgroup
limits on memory, CPU and process count. Measured on the project's test
machine, a program inside a capsule with the latency profile is as fast as
the same program on the bare host.

It also runs **without root**, in a user namespace. A small helper adds what
only root can do (fast tunnels, sized volumes, ports below 1024) to members
of one group, as far as the operator allows.

## What you give up

capsule does not read image formats and has no catalogue of ready-made
images. You build a capsule from a root filesystem: a distribution's minimal
one with your program added, or one you assemble. If your work depends on
pulling other people's images by name, that is a real cost.

## Next

- [Install capsule](/docs/install/) and follow [the guide](/docs/guide/) from the first run.
- [Why capsule, and not the usual way](/#why): the same questions asked of three ways to run software.
- [Orchestration without a control plane](/orchestration-without-a-control-plane/): the same idea, across machines.
