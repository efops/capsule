---
title: What a host checks before it runs anything
description: A walk through capsule run: the three questions a host answers before a program's first instruction, what each refusal looks like, and what is left for the sandbox.
---

# What a host checks before it runs anything

Most runtimes start what they are handed. Checking a signature, where it is done at all, is a step someone adds in front: a policy in a pipeline, an admission rule, a habit. Steps in front can be skipped, and a host reached by another road never sees them.

capsule turns that around. There is one command that starts a program, `capsule run`, and the check is inside it. A host that runs capsules answers three questions before the program's first instruction, in this order, and a "no" to any of them is the end.

## What is being checked

A capsule is a plain directory:

```
vault/
  capsule.json    what the program is allowed to be and do
  rootfs/         its files
  capsule.seal    a signature over both
```

There is no image format and no registry. The directory can be copied with any tool that copies directories, and nothing needs to be running on the host for it to arrive.

## 1. Sealed: is this what was signed?

The seal covers every file of the root filesystem and the manifest. The host reads the directory against it. One byte changed, added or taken away, and it stops:

```
$ echo x >> vault/rootfs/etc/motd
$ capsule run vault
capsule: refusing to run: rootfs was changed after sealing
```

The manifest is covered in the same way, so a limit or a port cannot be edited in afterwards:

```
capsule: refusing to run: capsule.json was changed after sealing
```

What then runs is not the directory you pointed at but a private copy the host made while reading it, so nothing can be changed between the check and the start.

## 2. Trusted: did someone this host trusts sign it?

A correct seal proves only that somebody signed these files. The host keeps the public keys it trusts in `/etc/capsule/trust.d/`, and a seal by any other key is refused:

```
capsule: refusing to run: sealed by a key this host does not trust
```

A signature here is two signatures, Ed25519 and ML-DSA-87, and both must verify. One is the scheme everybody has relied on for years, the other is built to stand against a quantum computer; an attacker has to break both.

## 3. Allowed: do its own conditions hold?

This is the part that has no counterpart in a signature alone. The manifest can carry conditions, and because the manifest is under the seal, so are they:

- a window of time outside which it does not run;
- a list of hosts, to which its files are encrypted;
- approvals: M of N named people must each sign before it starts;
- a number of runs;
- a time lock, with the files encrypted until a moment that has not come yet.

```
$ capsule run vault
capsule: refusing to run: has 0 of 2 required approvals
```

The people who built a release decide these, and nobody on the way to the host can take one out without breaking the seal.

## Then, and only then, the sandbox

A program that passed all three starts in its own process, mount, network, IPC and hostname namespaces, on a read-only root filesystem, with no capabilities, a list of the system calls it may make, and cgroup limits on memory, CPU and processes. These are the same kernel features containers use. The difference is what stands before them.

Every run and every refusal goes into the host's log, which is signed and chained: an entry cannot be taken out later without the chain showing it.

## What this does not do

It does not make the program inside correct, and it does not protect a host from its own root user, who can do as they like with what the host runs. capsule is young, written by one author, and has not had an independent audit. What it does is narrower and, I think, worth having: on a host that runs capsules, there is no way to start a program that goes around the three questions.

The [guide](/docs/guide/) goes through all of this by hand in a few minutes, and the [project page](/#try) lets you try the refusals in the browser.
