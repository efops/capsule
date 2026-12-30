---
title: AI workloads on GPUs, sealed with their weights
description: How capsule runs a model on the host's NVIDIA GPUs with the weights, the runtime and the server signed together, and what it shows when one byte changes.
---

# AI workloads on GPUs, sealed with their weights

A model that answers questions is three things: a program, a runtime such as
PyTorch, and gigabytes of weights. If any of them is swapped, the answers
change and nothing else looks different.

capsule seals all three in one signed folder. **The model that answers is
the one that was signed**: change one byte of the weights and it does not
start.

```cue
capsule: {
	name: "llm"
	command: ["/opt/python/bin/python3", "/app/serve.py"]
	publish: [8080]
	gpus: count: 1
	limits: {memory: "16G", pids: 512}
}
```

## What a capsule is given

The manifest asks for GPUs, and the request is part of what is signed. A
release cannot take a GPU it was not signed for, and a host that cannot give
what was sealed refuses, with the reason, in its log.

| In the manifest | What it means |
|---|---|
| `gpus: count: 1` | One of the host's GPUs |
| `gpus: {count: 1, own: true}` | A GPU that no other capsule is given while this one runs |
| `gpus: {count: 1, memory: "8G"}` | At most that much of the GPU's memory, kept by the kernel |
| `scale: {min: 1, max: 4, gpu: 70}` | More replicas while its GPUs are busy |

The capsule gets the device files of its own GPUs and the driver's libraries
from the host, read-only. The driver stays the host's, so one sealed capsule
runs on hosts with different driver versions. Nothing of the maker's has to
be installed beside the driver, and it works with root and without.

## What it was run on

A language model of 1.7 billion parameters, built with PyTorch into a
capsule of 9 GB, answered at 35 tokens a second on an NVIDIA RTX 5090 under
Red Hat Enterprise Linux 9.5, without root.
[The recording](/demo/#gpu) shows it, with the refusal after one byte of
the weights was changed. It was also run on an RTX 6000 Ada and on two L4.

`capsule metrics` shows the GPU time and memory each capsule used.

## What is not claimed

- NVIDIA only, and only programs built against the GNU C library.
- A share of a GPU's time cannot be held for a capsule. A part of its memory can, on Linux 6.14 or newer with driver 620, and so can a whole GPU.
- capsule has one author and has had no independent review.

## Next

- [GPUs, in full](/docs/gpu/): asking, what the host needs, every refusal and every limit.
- [Scaling](/docs/scaling/): replicas by GPU load, and limits changed while a capsule runs.
- [Watch the recording](/demo/#gpu), or [install capsule](/docs/install/) in one line.
