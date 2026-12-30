# Demos

Six scripts that show capsule doing what it says, and a seventh that runs a
real application. Each of the six makes its own
capsules in a temporary folder, with settings and data of its own, prints
every command before running it, and removes all of it when it ends. Nothing
of the host's own capsule settings is read or changed.

They need a Linux host with `capsule` installed ([docs/INSTALL.md](../docs/INSTALL.md))
and `busybox`, from which they build their root filesystems. Run them as root
or as yourself:

```sh
sh demo/first.sh
```

The pictures below are recordings of the scripts' own output, made on Ubuntu
24.04 without root (`test/demo/cast.py` draws them).

Three more demos need no host at all: the dashboard on recorded telemetry,
the key levels, and capsule's own cipher run
[in the browser](https://runcapsule.io/demo/).

## prometheus/demo.sh

A real application from start to finish, on a machine you can throw away
(Debian or Ubuntu, x86-64, `sudo` without a password, `curl`, `jq`). Unlike
the four above it does change the host: it installs capsule with the one
line, trusts a new key, and starts Prometheus as the service
`capsule@prometheus` on `127.0.0.1:9090`, built from
[`prometheus/prometheus.cue`](prometheus/prometheus.cue) and Prometheus's own
release archive. Then it changes one line of the capsule and shows the
refusal and the signed log. The top of the script says how to undo it.

```sh
bash demo/prometheus/demo.sh
```

![A recording of demo/prometheus/demo.sh on Ubuntu 24.04](../site/demo/real.gif)

The recording is that script under [asciinema](https://asciinema.org) on a
clean Ubuntu 24.04, with pauses longer than 2.5 seconds shortened; nothing
in it is canned. It is on [the demo page](https://runcapsule.io/demo/#real)
with controls and as text.

## first.sh

Sealed, trusted, allowed. A capsule runs; it is refused once a file changes
after sealing, and refused when sealed by a key the host does not trust.

![What demo/first.sh prints](first.svg)

## scale.sh

Up and out, on one machine and without root, in about a minute and a half.
A running capsule's limits are changed from 32M to 96M. Another writes 48M
against a limit of 32M, and its limit is raised before it is killed. A third
starts as one replica and becomes three while they are busy; one port shares
the connections among them, goes on answering when one is killed, and the
replicas go again when the load has passed.
[docs/SCALING.md](../docs/SCALING.md) says what each step needs and its
limits; [the same as a video](https://runcapsule.io/demo/#scale).

![What demo/scale.sh prints](scale.svg)

## gpu.sh

A language model served from a sealed capsule on one of the host's GPUs.
Unlike the others it needs an NVIDIA GPU on which `nvidia-smi` works, `curl`
and 25 GB of disk, and its first run downloads about 10 GB into
`examples/.cache`. It builds [`examples/gpu-llm`](../examples/README.md#gpu-llm-a-model-on-a-gpu),
runs it, asks the model two questions, then changes one byte of the model's
weights and shows the refusal, and seals a capsule that asks for one GPU
more than the host has. [docs/GPU.md](../docs/GPU.md) says what a capsule is
given; [the same as a video](https://runcapsule.io/demo/#gpu).

![What demo/gpu.sh prints](gpu.svg)

The recording is of Red Hat Enterprise Linux 9.5 with two RTX 5090, without
root.

## encrypted.sh

A capsule encrypted for one host, with capsule's own cipher laid over
AES-256-GCM (`seal -outer`). The archive holds nothing readable; a copy with
one byte changed is refused, and so is one changed only in the cipher's own
tag at its end; the host it was sealed for runs it; a host with
another secret does not.

![What demo/encrypted.sh prints](encrypted.svg)

## dashboard.sh

Four capsules that behave differently: one calm, one against its CPU limit,
one whose memory grows, one that keeps failing. Then `capsule metrics` over
them, and `capsule dashboard`, which prints an address to open. Ctrl-C ends it.

![What demo/dashboard.sh prints before the dashboard starts](dashboard.svg)

From another machine, reach the dashboard through SSH:
`ssh -L 7070:127.0.0.1:7070 <host>`, then open the printed address.

## agent.sh

A tool for an agent. Unlike the first ones it needs `curl` and `python3`,
and its first run downloads about 55 MB into `examples/.cache`. It builds
[`examples/agent-tool`](../examples/README.md#agent-tool-a-tool-for-an-agent),
Python in a capsule with a workspace, no network and ten seconds for each
call, runs one program by hand, then lets an agent's program send seven
through the tool server: three run, the network, a file of the host and a
write outside the workspace are refused, and a loop is ended at its time
limit. The signed log shows every call, and a tool changed after sealing is
refused. [docs/AGENT.md](../docs/AGENT.md) goes through it;
[the same as a video](https://runcapsule.io/demo/#agent).

![What demo/agent.sh prints](agent.svg)

The recording is of Ubuntu 26.04, without root.
