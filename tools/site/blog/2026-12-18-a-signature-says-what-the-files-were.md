---
title: A signature says what the files were
description: Why checking a signature at the start is not enough, and how capsule has the Linux kernel hold a program's files to their seal with fs-verity, with what that does not cover.
---

# A signature says what the files were

A signature is a statement about the past. It says that at the moment of checking, these bytes were the bytes that were signed. A program then runs for hours or months from those files, and between one check and the next they are ordinary files: a bug, a tool run in the wrong folder or an intruder can write into them, and a failing disk can return other bytes than were written.

Until version 0.18.0 that was true of capsule as well. A host read its stored copy of a capsule against the seal, and after that it was capsule alone that vouched for it. Now the kernel does.

## What fs-verity is

[fs-verity](https://docs.kernel.org/filesystems/fsverity.html) has been part of Linux since 5.4. Turned on for a file, it has the filesystem keep a hash tree over the file's contents, and from then on the kernel:

- refuses to open the file for writing, to truncate it, or to map it writable, whoever asks, root included;
- checks every block it reads from the disk against the tree, so a block that was changed underneath the filesystem is an I/O error to the program reading it, and never data;
- names the file's digest, the root of its tree, to whoever asks.

## How capsule uses it

Every file of the copy a host runs is put under fs-verity first and read against the seal after. The order matters: what was read is then exactly what the kernel holds, with no moment in between.

A later start does not read the contents again. It asks the kernel for the digests and compares them with the ones recorded when the copy was checked. No modification time is trusted, and starting a large capsule the host has run before stays a matter of milliseconds.

```sh
capsule guard            # whether this host's store is under it, and how
sudo capsule guard on    # turn it on where it is not
```

What the second command does depends on the filesystem:

| The store is on | What happens |
|---|---|
| btrfs, or ext4 with the `verity` feature | Nothing to do: every stored file is under fs-verity from the first run |
| ext4 without the feature, as most distributions make it | The feature is turned on for the mounted filesystem, and what is already stored is put under it |
| XFS, or anything else without fs-verity | Each capsule's files are kept in a small ext4 filesystem of their own, mounted while the capsule runs |

A host can also require it. With the line `verity` in `/etc/capsule/require`, the host refuses to run a capsule from files the kernel does not hold, and says what is missing.

## What it does not do

fs-verity guards a file's contents, not the folder the file is in. Whoever may write to the store, which is root or the user whose store it is, can still take a whole file away and put another in its place. The digests then differ, so the next start sees it, reads everything against the seal again and imports the capsule afresh; a capsule that is already running has the other file until then.

Root on a host can do as it likes with what that host runs, with fs-verity or without. What it ends is the quieter kind of change: a write into a stored file by something that does not replace whole files, and a disk that returns the wrong bytes.

That is a smaller claim than "tamper-proof", and it is the true one. The check at the start says what the files were; with this, the kernel goes on saying what they are.

More in the [design reference](/docs/design/#the-kernel-guards-what-was-sealed).
