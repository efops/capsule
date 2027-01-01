---
title: Questions people ask
description: Short answers about capsule: what it is, how it differs from a container runtime, how to install it, whether it needs root, its licence, and whether it has been audited.
---

# Questions people ask

Short answers. The [design reference](/docs/design/) has the long ones.

## What is capsule?

capsule is a runtime for Linux that starts a program only after three checks: it is sealed (nothing changed since it was signed), trusted (signed by a key this host trusts) and allowed (the conditions sealed inside it hold). A capsule is a plain directory with a manifest, a root filesystem and a signature. There is no daemon, no image format and no registry.

## Is capsule a container runtime?

It confines programs with the same kernel features containers use: its own process, mount, network, IPC and hostname namespaces, a read-only root filesystem, no capabilities, a system call allow list and cgroup limits. What differs is everything around that: nothing runs in the background, a release is a signed directory and not an image, and a host refuses whatever is not sealed, trusted and allowed.

## How is it different from an engine that runs images, or from a cluster orchestrator?

An engine that runs images will start whatever it is handed, and signing is an extra. A cluster orchestrator needs a control plane that must stay up and be secured. capsule has neither: the check is in the only path to starting a program, the rules are part of what is signed, and hosts place and take over work from one signed file and a public random beacon, with no scheduler and no leader.

## How do I install capsule?

One line on the Linux host: `curl -fsSL https://runcapsule.io/install.sh | sudo sh`. On Debian, Ubuntu, Fedora, the RHEL family, openSUSE, Alpine and Arch Linux it adds capsule's signed repository and installs the package with apt, dnf, yum, zypper, apk or pacman, so capsule is upgraded with the rest of the system. On other distributions it downloads the latest release's archive and checks it against the release's SHA-256 list. The repositories can also be [added by hand](/docs/install/#with-your-package-manager-by-hand).

## Which Linux distributions does it run on?

Every test suite is run on Ubuntu 22.04, 24.04 and 26.04, Debian 12, Rocky Linux 9, Fedora 43, openSUSE Leap 15.6 and Alpine 3.23. Releases are built for x86-64 and arm64. It needs Linux 5.11 or newer with cgroup v2.

## Does capsule need root?

No. Capsules run in a user namespace. A small helper adds what only root can do, such as fast tunnels, sized volumes and ports below 1024, to members of one group and as far as the operator allows. That holds on hosts without systemd too, such as Alpine: there the helper also gives a user's capsule its cgroup.

## Does the Linux kernel itself hold a capsule to its seal?

Yes, where the filesystem can. Every file of the copy a host runs is put under fs-verity, a part of Linux since 5.4: the kernel then refuses any write to those files, root's included, and checks every block it reads from the disk against a hash tree. A start compares the digests the kernel names with the ones recorded when the copy was read against the seal. On btrfs this needs nothing; on ext4, `sudo capsule guard on` turns the feature on; on XFS, which has no fs-verity, each capsule is kept in a small ext4 filesystem of its own. A host can refuse to run anything the kernel does not hold. fs-verity guards a file's contents, not the folder it is in: root can still replace a whole file, which the next start notices.

## Can I use the software I already package as images?

capsule does not read image formats or pull from registries. A capsule is built from any root filesystem as a tar archive or a directory, for example a distribution's minimal root filesystem with your program added, and can be declared in CUE.

## Is capsule ready for post-quantum cryptography?

Yes. Everything is hybrid, a classical scheme together with a post-quantum one, so an attacker must break both: Ed25519 with ML-DSA-87 for signatures and X25519 with ML-KEM-1024 for wrapping keys and for tunnels. Higher key levels add SLH-DSA, a shared secret and Classic McEliece.

## Is capsule open source?

It is source available under the Functional Source License: free to use, change and run, but not to resell as a competing product. Each version becomes Apache 2.0 two years after its release.

## Has capsule been audited?

No. capsule is young and written by one author, and it has not had an independent security audit. Its tests run on eight Linux distributions before every release, and its own cipher, which is only ever a second layer over AES-256-GCM, has an open challenge for anyone to break.
