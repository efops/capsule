---
title: capsule doctor: is this host ready, and would it run this capsule
description: What capsule doctor prints on a host that is ready, and when one thing is wrong: a missing approval, an unknown signer, a changed file, restricted user namespaces, no GPU. The output is the command's own.
---

# capsule doctor says what stands in the way, before anything is run

A refusal at the moment of a start is one line. `capsule doctor` is the same answer ahead of time, and all of it: each thing capsule needs of the host, and each check a start makes of the capsule, on a line of its own, with what to do under any that does not hold. It changes nothing on the host.

It is part of 0.25.0, which is not released yet. The [changelog](https://github.com/efops/capsule/blob/main/CHANGELOG.md) says when it is.

```
capsule doctor            # this host
capsule doctor <dir>      # this host, and this capsule on it
capsule doctor -json      # the same, for a script
```

## What it says

Everything below is the command's own output, recorded on Ubuntu 24.04 with a development build of 0.25.0, run without root. `ok` holds, `NO` stands in the way, and `--` is something only some capsules ask for that this host does not have.

### A host that is ready

With no capsule named: what every capsule needs, then what only some ask for. This host has no GPU and is in no fleet, which stops nothing until a capsule asks for one.

```
$ capsule doctor
this host, for any capsule
  kernel           ok  6.8.0-163-generic
  cgroup v2        ok  mounted at /sys/fs/cgroup, with cpu, memory and pids
  seccomp          ok  the kernel filters system calls
  services         ok  systemd
  as               ok  an ordinary user, without root: in a user namespace
  user namespaces  ok  this user may make one, and mount in it
  own cgroup       ok  from this user's systemd session, with cpuset, cpu, io, memory, pids
  trusted keys     ok  1: 3W35t4TTWuVZ0SQnhdypIshZkMmMvLVsRGBj+1geGwI=
  host secret      ok  in /home/t/.config/capsule/host.key; this host's id is kb7aKnBEuzfOY5M86hdnlQLkJ3VPlIs7fox17CnpAzI=
  own rules        ok  none: it runs whatever a trusted key sealed

what only some capsules ask for
  helper             ok  answers this user: volumes with a size, and what /etc/capsule/latency allows
  mesh               ok  the wireguard module is there, and the kernel loads it when a tunnel is first made
  sized volumes      ok  mkfs.ext4 is installed (/usr/sbin/mkfs.ext4)
  encrypted volumes  ok  cryptsetup is installed (/usr/sbin/cryptsetup)
  gpus               --  this host has no NVIDIA driver loaded: a capsule that asks for gpus is refused
  fleet              --  this host is in no fleet: no ledger is named in /home/t/.config/capsule/ledger. A capsule whose policy says fleet is refused
  stored files       --  the store is on ext4. Whether the kernel guards what is kept there (fs-verity) is found by writing a file, which this command does not do: `capsule guard` says

ready: this host can run capsules
```

### A capsule it would run

Its seal, its signer and its files hold, and the limits it sets are ones this host can set. The command ends with status 0.

```
$ capsule doctor api
this host, for any capsule
  kernel           ok  6.8.0-163-generic
  cgroup v2        ok  mounted at /sys/fs/cgroup, with cpu, memory and pids
  seccomp          ok  the kernel filters system calls
  services         ok  systemd
  as               ok  an ordinary user, without root: in a user namespace
  user namespaces  ok  this user may make one, and mount in it
  own cgroup       ok  from this user's systemd session, with cpuset, cpu, io, memory, pids
  trusted keys     ok  1: 3W35t4TTWuVZ0SQnhdypIshZkMmMvLVsRGBj+1geGwI=
  host secret      ok  in /home/t/.config/capsule/host.key; this host's id is kb7aKnBEuzfOY5M86hdnlQLkJ3VPlIs7fox17CnpAzI=
  own rules        ok  none: it runs whatever a trusted key sealed

this capsule (api)
  seal        ok  sha256:d5b330f32cae9dd6ff64efe291e48f65936f6baa1c90fb2839fd1ad3efee0882
  signer      ok  3W35t4TTWuVZ0SQnhdypIshZkMmMvLVsRGBj+1geGwI=, which this host trusts
  signature   ok  made by that key over this seal
  manifest    ok  as it was sealed
  revoked     ok  not revoked
  host rules  ok  within this host's own rules
  files       ok  rootfs matches the seal
  limits      ok  on memory, pids, which this host can set

ready: this host would run it
```

### A missing approval

The capsule needs two approvals and has one. The line under it names whose is missing and the command that adds it.

```
$ capsule doctor payments
this host, for any capsule
  kernel           ok  6.8.0-163-generic
  cgroup v2        ok  mounted at /sys/fs/cgroup, with cpu, memory and pids
  seccomp          ok  the kernel filters system calls
  services         ok  systemd
  as               ok  an ordinary user, without root: in a user namespace
  user namespaces  ok  this user may make one, and mount in it
  own cgroup       ok  from this user's systemd session, with cpuset, cpu, io, memory, pids
  trusted keys     ok  1: 3W35t4TTWuVZ0SQnhdypIshZkMmMvLVsRGBj+1geGwI=
  host secret      ok  in /home/t/.config/capsule/host.key; this host's id is kb7aKnBEuzfOY5M86hdnlQLkJ3VPlIs7fox17CnpAzI=
  own rules        ok  none: it runs whatever a trusted key sealed

this capsule (payments)
  seal        ok  sha256:cf1a47f470526a27994fd6186f33c21e8983d49f9c7d423e62354882a5de8a36
  signer      ok  3W35t4TTWuVZ0SQnhdypIshZkMmMvLVsRGBj+1geGwI=, which this host trusts
  signature   ok  made by that key over this seal
  manifest    ok  as it was sealed
  revoked     ok  not revoked
  host rules  ok  within this host's own rules
  approvals   NO  has 1 of 2 required approvals
                  to turn it: 1 more, from: 9UxW7rg4ZisyMHtB25eytV8KsxcA7LlWvontX3ivTl0= (capsule approve -key <their key> <dir>)
  files       ok  rootfs matches the seal
  limits      ok  on memory, pids, which this host can set

would refuse: one thing stands in the way, marked NO above
```

### An unknown signer

Sealed by a key this host does not trust. Nothing else about the capsule is wrong, and the host still does not run it.

```
$ capsule doctor unknown
this host, for any capsule
  kernel           ok  6.8.0-163-generic
  cgroup v2        ok  mounted at /sys/fs/cgroup, with cpu, memory and pids
  seccomp          ok  the kernel filters system calls
  services         ok  systemd
  as               ok  an ordinary user, without root: in a user namespace
  user namespaces  ok  this user may make one, and mount in it
  own cgroup       ok  from this user's systemd session, with cpuset, cpu, io, memory, pids
  trusted keys     ok  1: 3W35t4TTWuVZ0SQnhdypIshZkMmMvLVsRGBj+1geGwI=
  host secret      ok  in /home/t/.config/capsule/host.key; this host's id is kb7aKnBEuzfOY5M86hdnlQLkJ3VPlIs7fox17CnpAzI=
  own rules        ok  none: it runs whatever a trusted key sealed

this capsule (unknown)
  seal        ok  sha256:d5b330f32cae9dd6ff64efe291e48f65936f6baa1c90fb2839fd1ad3efee0882
  signer      NO  sealed by a key this host does not trust
                  to turn it: if this host is to run what key Jlomdbt2oxRHhAh/nPcnZMVa4YZr+f32Gg6Bnc7cl48= seals, put its .pub file in /etc/capsule/trust.d, or pass -trust <file>
  signature   ok  made by that key over this seal
  manifest    ok  as it was sealed
  revoked     ok  not revoked
  host rules  ok  within this host's own rules
  files       ok  rootfs matches the seal
  limits      ok  on memory, pids, which this host can set

would refuse: one thing stands in the way, marked NO above
```

### A changed file

One file was added after sealing. The files no longer match the seal, and the host refuses the whole capsule.

```
$ capsule doctor changed
this host, for any capsule
  kernel           ok  6.8.0-163-generic
  cgroup v2        ok  mounted at /sys/fs/cgroup, with cpu, memory and pids
  seccomp          ok  the kernel filters system calls
  services         ok  systemd
  as               ok  an ordinary user, without root: in a user namespace
  user namespaces  ok  this user may make one, and mount in it
  own cgroup       ok  from this user's systemd session, with cpuset, cpu, io, memory, pids
  trusted keys     ok  1: 3W35t4TTWuVZ0SQnhdypIshZkMmMvLVsRGBj+1geGwI=
  host secret      ok  in /home/t/.config/capsule/host.key; this host's id is kb7aKnBEuzfOY5M86hdnlQLkJ3VPlIs7fox17CnpAzI=
  own rules        ok  none: it runs whatever a trusted key sealed

this capsule (changed)
  seal        ok  sha256:d5b330f32cae9dd6ff64efe291e48f65936f6baa1c90fb2839fd1ad3efee0882
  signer      ok  3W35t4TTWuVZ0SQnhdypIshZkMmMvLVsRGBj+1geGwI=, which this host trusts
  signature   ok  made by that key over this seal
  manifest    ok  as it was sealed
  revoked     ok  not revoked
  host rules  ok  within this host's own rules
  files       NO  rootfs was changed after sealing
                  to turn it: put the sealed files back, or seal it again with a key this host trusts
  limits      ok  on memory, pids, which this host can set

would refuse: one thing stands in the way, marked NO above
```

### A host that restricts user namespaces

Here the fault is the host's and the capsule is sound. The program was run from a folder where the AppArmor profile does not apply, which is what a missing profile looks like on Ubuntu 24.04.

```
$ ./capsule doctor api
this host, for any capsule
  kernel           ok  6.8.0-163-generic
  cgroup v2        ok  mounted at /sys/fs/cgroup, with cpu, memory and pids
  seccomp          ok  the kernel filters system calls
  services         ok  systemd
  as               ok  an ordinary user, without root: in a user namespace
  user namespaces  NO  the host restricts user namespaces
                       to turn it: the AppArmor profile is for the installed capsule, and this one is /home/t/rec/capsule: install it, or run the installer again
                       see: https://runcapsule.io/docs/install/#8-if-installation-goes-wrong
  own cgroup       ok  from this user's systemd session, with cpuset, cpu, io, memory, pids
  trusted keys     ok  1: 3W35t4TTWuVZ0SQnhdypIshZkMmMvLVsRGBj+1geGwI=
  host secret      ok  in /home/t/.config/capsule/host.key; this host's id is kb7aKnBEuzfOY5M86hdnlQLkJ3VPlIs7fox17CnpAzI=
  own rules        ok  none: it runs whatever a trusted key sealed

this capsule (api)
  seal        ok  sha256:d5b330f32cae9dd6ff64efe291e48f65936f6baa1c90fb2839fd1ad3efee0882
  signer      ok  3W35t4TTWuVZ0SQnhdypIshZkMmMvLVsRGBj+1geGwI=, which this host trusts
  signature   ok  made by that key over this seal
  manifest    ok  as it was sealed
  revoked     ok  not revoked
  host rules  ok  within this host's own rules
  files       ok  rootfs matches the seal
  limits      ok  on memory, pids, which this host can set

would refuse: one thing stands in the way, marked NO above
```

### A GPU the host does not have

The capsule asks for one GPU, and this host has no NVIDIA driver loaded.

```
$ capsule doctor train
this host, for any capsule
  kernel           ok  6.8.0-163-generic
  cgroup v2        ok  mounted at /sys/fs/cgroup, with cpu, memory and pids
  seccomp          ok  the kernel filters system calls
  services         ok  systemd
  as               ok  an ordinary user, without root: in a user namespace
  user namespaces  ok  this user may make one, and mount in it
  own cgroup       ok  from this user's systemd session, with cpuset, cpu, io, memory, pids
  trusted keys     ok  1: 3W35t4TTWuVZ0SQnhdypIshZkMmMvLVsRGBj+1geGwI=
  host secret      ok  in /home/t/.config/capsule/host.key; this host's id is kb7aKnBEuzfOY5M86hdnlQLkJ3VPlIs7fox17CnpAzI=
  own rules        ok  none: it runs whatever a trusted key sealed

this capsule (train)
  seal        ok  sha256:808d2b4982470f91fae7410033edf0c298279eeaf9cd67b46c7dbcf217782e06
  signer      ok  3W35t4TTWuVZ0SQnhdypIshZkMmMvLVsRGBj+1geGwI=, which this host trusts
  signature   ok  made by that key over this seal
  manifest    ok  as it was sealed
  revoked     ok  not revoked
  host rules  ok  within this host's own rules
  files       ok  rootfs matches the seal
  gpus        NO  this host has no NVIDIA driver loaded
  limits      ok  on memory, which this host can set

would refuse: one thing stands in the way, marked NO above
```

## What it does not do

- It decides nothing. A start goes by what it finds when it is made; these lines are made with the same parts, so that they say the same.
- It writes nothing: no host secret is made, no module is loaded, no ledger is changed.
- It does not speak for other users. Run it as the user who will run the capsules: as root it says what root has.

## Where to go from here

- [If installation goes wrong](/docs/install/#8-if-installation-goes-wrong): the faults of a host, and what mends each.
- [Conditions before it runs](/docs/guide/#6-conditions-before-it-runs): approvals, permits, dates and hosts.
- [Try to get one past it](/#try): the same refusals, in the browser.
