# Demos

Three scripts that show capsule doing what it says. Each makes its own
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
[in the browser](https://efops.github.io/capsule/demo/).

## first.sh

Sealed, trusted, allowed. A capsule runs; it is refused once a file changes
after sealing, and refused when sealed by a key the host does not trust.

![What demo/first.sh prints](first.svg)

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
