---
title: capsule and the usual ways to run software
description: Seven questions asked of an engine that runs images, of a cluster with a control plane, and of capsule: what runs in the background, who decides what may start, where the rules live, and what you have to operate.
---

# capsule and the usual ways to run software

Most ways to run software on Linux have one of two shapes: an engine that pulls and runs images, or a cluster with a control plane. capsule is neither. The same questions, asked of all three:

| Question | An engine that runs images | A cluster with a control plane | capsule |
|---|---|---|---|
| What is running when nothing is running? | Often a daemon, as root. Where there is none, there are still images and a registry. | A control plane: an API server, a store, a scheduler, and an agent on every machine. | Nothing. `capsule run` is the parent of the program and ends with it. |
| What decides that a program may start? | Whoever can reach the engine. Signatures are optional and checked by separate tools. | Access rules in the control plane, and admission add-ons you install and keep working. | The host itself: a valid seal, a signer it trusts, and the conditions sealed inside. The check is the only way in. |
| Where do the rules for a release live? | Outside it: in pipelines and in habits. | Outside it: in policies that someone can change later. | Inside what is signed: approvals by named people, time windows, host lists, run counts. Nobody can relax them afterwards. |
| What is a release? | Layers in an image format, pulled by name from a registry. | The same images, with documents that describe how to run them. | A directory you can open, diff and copy, kept wherever you already keep files. |
| Who places work across machines? | Nobody; you add an orchestrator. | A scheduler and a leader, which must stay up and be defended. | Every host, by itself: all work out the same placement from one signed file and a public random beacon, and take over by lease. |
| What do you have to operate? | The engine, a registry, and signing tools if you want them. | A cluster: its upgrades, its certificates and its store. | One static binary and plain files. |
| What stands against a quantum computer? | Classical signatures, where releases are signed at all. | Classical certificates between its parts. | Hybrid everywhere: Ed25519 with ML-DSA-87, X25519 with ML-KEM-1024, and more walls at higher key levels. |

## When something else fits better

If you need a large catalogue of ready-made images, hosts that are not Linux, a managed service from a cloud, or software that many companies have audited, use what you have. capsule is young, written by one author, and has not had an independent security audit. It fits where you would rather prove what runs than trust that it is right: regulated workloads, releases that need two signatures, and hosts that must keep working when nothing central can be reached.
