# capsule

A runtime that runs nothing unless it is sealed, trusted and allowed.

capsule makes sure your Linux servers run only software you have approved, and keeps a signed record of every run.

**English** · [Русский](docs/i18n/README.ru.md) · [简体中文](docs/i18n/README.zh.md) · [Türkçe](docs/i18n/README.tr.md) · [Français](docs/i18n/README.fr.md) · [Português](docs/i18n/README.pt.md) · [Español](docs/i18n/README.es.md) · [Deutsch](docs/i18n/README.de.md) · [Italiano](docs/i18n/README.it.md)

[![Tests](https://github.com/efops/capsule/actions/workflows/tests.yml/badge.svg?branch=main)](https://github.com/efops/capsule/actions/workflows/tests.yml)
[![Packages](https://github.com/efops/capsule/actions/workflows/packages.yml/badge.svg)](https://github.com/efops/capsule/actions/workflows/packages.yml)
[![Project page](https://github.com/efops/capsule/actions/workflows/pages.yml/badge.svg?branch=main)](https://github.com/efops/capsule/actions/workflows/pages.yml)
[![Latest release](https://img.shields.io/github/v/release/efops/capsule?label=release)](https://github.com/efops/capsule/releases/latest)

<p align="center"><img src="site/art/gate.svg" width="880" alt="A capsule moves through three checks, sealed, trusted and allowed, and then runs in a kernel sandbox. A second capsule, with one byte changed, is stopped at the first check."></p>

<a href="https://www.producthunt.com/products/capsule-21?embed=true&amp;utm_source=badge-featured&amp;utm_medium=badge&amp;utm_campaign=badge-capsule-22"><img src="https://api.producthunt.com/widgets/embed-image/v1/featured.svg?post_id=1354740&amp;theme=light" alt="capsule on Product Hunt: a Linux runtime where the security check is the only way in" width="185" height="40"></a>&nbsp;
<a href="https://www.buymeacoffee.com/efkanisazade"><img src="https://cdn.buymeacoffee.com/buttons/v2/default-yellow.png" alt="Buy me a coffee" height="40"></a>

```sh
curl -fsSL https://runcapsule.io/install.sh | sudo sh
```

That adds capsule's signed repository and installs the package with `apt`,
`dnf`, `yum`, `zypper` or `apk`, whichever the host has; [docs/INSTALL.md](docs/INSTALL.md)
has the same steps by hand.

<p align="center"><a href="https://runcapsule.io/demo/#real"><img src="site/demo/real.gif" width="880" alt="A terminal recording, 87 seconds: capsule is installed with one line on a clean Ubuntu host; Prometheus is built into a capsule from its release archive, sealed, run as a systemd service and queried; one line of it is changed and the host refuses to run it; the signed log shows the run and the refusal."></a></p>

That is a real session, not a drawing: [`demo/prometheus/demo.sh`](demo/prometheus/demo.sh)
typed and ran each command on Ubuntu 24.04. With controls and as text:
[runcapsule.io/demo](https://runcapsule.io/demo/#real).

A capsule is a plain directory: a manifest, a root filesystem and a signature
over both. `capsule run` checks the signature against keys the host trusts,
checks the conditions sealed into the manifest, and only then starts the
program in a kernel sandbox. There is no daemon, no image format and no
registry: `capsule run` is the capsule's parent process, and everything else
is files.

## Why choose it

Three reasons, in this order.

| | |
|---|---|
| **Secure by construction** | Nothing starts unchecked: a valid seal, a signer the host trusts, and the conditions sealed inside are the only way in. The rules for a release (two named approvers, a time window, a list of hosts) are signed into it, so nobody relaxes them afterwards. Every run and every refusal goes into a signed, chained log. Where the filesystem can, the kernel holds each file to the seal while the program runs. Signatures and key exchange are hybrid post-quantum. |
| **Simple to run** | One static binary and plain files. No daemon, no registry, no control plane, no cluster to upgrade: if nothing runs, nothing of capsule runs. A release is a directory you can open, diff and copy. It installs in one line from signed packages, runs without root, and costs about 6 MB per running capsule. |
| **Scales both ways** | Up: limits change on a running capsule, and memory can grow by itself before it runs out. Out: replicas are added under load and removed after it, behind one port, on one host or across a fleet that places and heals itself with no scheduler. How far a capsule may grow is part of its seal. [docs/SCALING.md](docs/SCALING.md) |

**In a large company** it is a way to prove what runs: each start is tied
to a signature and a log, separation of duties is in the release and not in
a pipeline someone can edit, there is no new central system that holds the
keys to every machine, and hosts keep working when nothing central can be
reached.

**In a startup** it is something one person can run: no platform team, the
storage you already have, the same capsule from one machine to a fleet, and
the security you would otherwise add later there from the first run.

What it is not: audited by anyone independent, old, or the work of many.
[Why capsule](#why-capsule) below says where something else fits better.

**New here? Start with [docs/GUIDE.md](docs/GUIDE.md)**, a step-by-step
walkthrough. Then:

| Document | For |
|---|---|
| [docs/INSTALL.md](docs/INSTALL.md) | Requirements, installing, upgrading, removing |
| [docs/GUIDE.md](docs/GUIDE.md) | Learning capsule from the first run to a fleet |
| [docs/SCALING.md](docs/SCALING.md) | Growing a capsule up and out: what each way needs, costs and cannot do |
| [docs/GPU.md](docs/GPU.md) | Giving a capsule the host's GPUs: how to ask, what it is given, what is not there yet |
| [docs/AGENT.md](docs/AGENT.md) | Letting an agent run code in a sealed capsule: the tool, the tool server, what the code cannot do |
| [docs/RELEASING.md](docs/RELEASING.md) | What a version number promises, release candidates, and how a release is made and checked |
| [docs/CLI.md](docs/CLI.md) | Every command and option |
| [examples/](examples/README.md) | Python and Java applications to build and run |

This README is the design reference.

## Why capsule

Most ways to run software on Linux have one of two shapes: an engine that
pulls and runs images, or a cluster with a control plane. capsule is neither.

| | An engine that runs images | A cluster with a control plane | capsule |
|---|---|---|---|
| What is running when nothing is running? | Often a daemon, as root. Where there is none, there are still images and a registry | An API server, a store, a scheduler, and an agent on every machine | Nothing. `capsule run` is the parent of the program and ends with it |
| What decides that a program may start? | Whoever can reach the engine. Signatures are optional and checked by separate tools | Access rules in the control plane, and admission add-ons you install and keep working | The host itself: a valid seal, a signer it trusts, and the conditions sealed inside. The check is the only way in |
| Where do the rules for a release live? | Outside it: in pipelines and in habits | Outside it: in policies that someone can change later | Inside what is signed: approvals by named people, time windows, host lists, run counts |
| What is a release? | Layers in an image format, pulled by name from a registry | The same images, with documents that describe how to run them | A directory you can open, diff and copy, kept wherever you keep files |
| Who places work across machines? | Nobody; you add an orchestrator | A scheduler and a leader, which must stay up and be defended | Every host, by itself, from one signed file and a public random beacon |
| What do you have to operate? | The engine, a registry, and signing tools if you want them | A cluster: its upgrades, its certificates and its store | One static binary and plain files |
| What stands against a quantum computer? | Classical signatures, where releases are signed at all | Classical certificates between its parts | Hybrid everywhere: Ed25519 with ML-DSA-87, X25519 with ML-KEM-1024, and more at higher key levels |

**When something else fits better.** If you need a large catalogue of
ready-made images, hosts that are not Linux, a managed service from a cloud,
or software that many companies have audited, use what you have. capsule is
young, written by one author, and has not had an independent security audit.
It fits where you would rather prove what runs than trust that it is right:
regulated workloads, releases that need two signatures, and hosts that must
keep working when nothing central can be reached.

Everyone taking part in this project is asked to follow its
[code of conduct](CODE_OF_CONDUCT.md). Vulnerabilities are reported as
[SECURITY.md](SECURITY.md) says. What has been checked for accessibility, and what
has not, is in [ACCESSIBILITY.md](ACCESSIBILITY.md).

## Cryptography

Everything is hybrid: a classical scheme and a post-quantum one together, so
an attacker must break both.

| Use | Schemes |
|---|---|
| Signatures: seals, approvals, revocations, cards, delegations, the host log | Ed25519 and ML-DSA-87; both must verify |
| Wrapping an encrypted capsule's key for a host | X25519 and ML-KEM-1024; both shared secrets feed the wrapping key, derived with HKDF-SHA-512 |
| Encrypting the rootfs itself | AES-256-GCM |

<p align="center"><img src="site/art/walls.svg" width="880" alt="The key of an encrypted capsule sits behind four walls: X25519, ML-KEM-1024, a shared secret and Classic McEliece. A quantum computer breaks the first; if lattices fell too, the last two would still hold."></p>

The post-quantum half is at level 5, the strongest of the levels NIST
standardised (FIPS 203 and 204) and the one CNSA 2.0 asks for. Keys and hosts
made before 0.8.0 are level 3 (ML-DSA-65, ML-KEM-768, HKDF-SHA-256). They keep
their ids and go on working beside the new ones: a key's level is told by its
length, and nothing is verified or opened at a level other than the key's own.
`capsule host` says which level a host is. To raise an older host, give it a
new secret (move `host.key` away); that makes it a new host, with new ids. To
raise an older signing key, make a new one with `keygen` and trust it.

### Level 7: a third wall

ML-KEM and ML-DSA both rest on the same mathematics, lattices. Level 7 is for
whoever does not want to rest on that alone. It is level 5 with a third part
that shares nothing with the other two, and it is asked for, not the default.
capsule invents no cipher for it: each part is a published standard.

| Use | Level 7 adds | Why it is independent |
|---|---|---|
| Signatures | A third signature, SLH-DSA-SHA2-256f (FIPS 205). All three must verify | It needs only a hash function to hold: no lattices, no curves |
| Wrapping a capsule's key for a host | A secret the sealer and the host share, mixed into the wrapping key: 512 bits on a host made by 0.15.0 or later, 256 on an earlier one | No public-key scheme is involved at all |

- `capsule keygen -level 7 dev` makes a level 7 signing key. Each of its signatures is about 50 KB (73 KB as written in a file) and takes under a tenth of a second to make.
- A host is level 7 if `CAPSULE_LEVEL=7` is set when its secret is first made. It then signs its log, receipts and cards with three signatures, and refuses nothing it accepted before.
- `capsule host -secret` on that host prints the secret it shares. Take it to whoever seals for the host by a way you trust (not beside the host file on a public channel: the host file is public, the secret is what the third wall is made of). They pass it with `capsule seal -shared <file>` or keep it in `shared.d/` in their settings folder. A host seals for itself with no file.
- Sealing for a level 7 host without its secret is refused. A wrap made with another secret does not open, even with both of the host's private keys.
- One secret per host, for all who seal for it. Whoever holds it has that wall and still faces the other two.
- **A host of level 7 or 9 made by 0.15.0 or later is 512 bits wide all the way.** Its own secret has 512 bits, so has the secret it shares, so has the key that wraps a capsule's content key for it; and since AES has no key that long, the wrap itself is made with SHAKE-256 and HMAC-SHA-512. With `seal -outer` the content key has 512 bits too. On that path nothing can be searched for in fewer than 2^256 steps of Grover's algorithm: not the host's secret, not the shared secret, not the wrap, not the content key. `capsule host` says so on its `level` line. A host made earlier keeps its 256-bit secret and everything sealed for it goes on working; to have a wide one, make a new host.

**Each sealer their own secret.** `capsule host -secret -for alice` prints a
secret that is alice's alone. A seal says which name went into it, and the
host works that secret out again from its own. Putting `alice` on a line of
`shared.withdrawn` in the host's settings folder withdraws it: nothing sealed
with it opens there any more, and the others' secrets are untouched. The
unnamed secret is withdrawn as `-`.

### Level 9: a fourth exchange, of another kind

Level 7's third wall for encrypted capsules is a secret that has to be
carried. Level 9 adds a public-key scheme that is not built on lattices:
Classic McEliece (mceliece6688128, level 5), which rests on error-correcting
codes and has stood since 1978.

| A key wrap for a level 9 host takes all of | |
|---|---|
| X25519 | elliptic curves |
| ML-KEM-1024 | lattices |
| Classic McEliece 6688128 | codes |
| The shared secret | no public-key scheme at all |

- A host is level 9 if `CAPSULE_LEVEL=9` is set when its secret is first made. It signs as a level 7 host does.
- A Classic McEliece public key is a megabyte. It travels only in the host file (`capsule host -export`, then about 1.4 MB); the host's key carries its hash, so the host's id names it, and a host file with another key under that id is refused. Seals, orders, cards and the ledger stay the size they were: a seal grows by 300 bytes.
- Whoever wraps a key for a level 9 host needs its host file as well as its shared secret: given with `-host`, or kept as `<name>.host` in `shared.d/`.
- The host works its key out once, which takes a second or two, and keeps it beside its secret in `host.mceliece`, readable by its owner only.

The implementation is the one written for Cloudflare's CIRCL and never
merged there; no Go module under a licence capsule can ship offers the
scheme. capsule carries it under CIRCL's BSD licence in
`internal/mceliece/`, and checks it two ways: against the known answers of
the reference implementation, and against the hash PQClean publishes for its
own, separate implementation in C. What it has not had is a review by
cryptographers of whether it runs in constant time, which is why it is one
wall among four and never stands alone.

### capsule's own cipher, as one more layer

Everything above is a published standard. capsule also has a cipher of its
own, and it is used in one way only: as a layer over the standard one.
`capsule seal -outer` encrypts a capsule's root filesystem with AES-256-GCM
as always, and then encrypts the result again with capsule's cipher under a
key of its own.

A cipher that only its author has tried to break protects nothing by itself,
and this one is in that state. As an outer layer it cannot take anything
away: what it encrypts is already ciphertext, its key tells nothing of the
AES key (both come from the content key by HKDF, under different names),
and with the layer removed the archive is exactly the one AES made, checked
exactly as before. If the cipher is weak, the capsule is as safe as it was
without it. If it is not, an attacker who one day breaks AES still has a
cipher of a quite different design in the way.

**Which code sees unchecked bytes first: a standard hash.** This cipher is
the outer layer, so it comes off before AES-GCM has checked anything, and
code that only its author has reviewed should not be the first to handle
bytes nobody has vouched for. So a seal made with `-outer` names its
archive: the SHA-512 of `rootfs.enc` is in the seal, under the signature.
On opening, the whole archive is hashed and compared with that name before
this cipher is given a byte of it, and hashed again as it is opened, so
that an archive exchanged between the two readings is refused as well.
Only then is the keystream taken off (a nonce of 16 bytes read, a
keystream XORed that is made from the key, the nonce and a counter and
never from the data), AES-GCM checks each chunk before any of it is
unpacked, this cipher's tag is checked last, and nothing runs before all
of it has passed and the unpacked files match the signed seal. The name
cannot be taken out of a seal or put into one: a seal with it is signed
under another heading than one without.

This is so from 0.23.0 (#139). A capsule sealed with `-outer` by 0.15.0 to
0.22.0 has no such name and opens as it always did, with this cipher the
first to handle its archive; sealing it again gives it one. Releases before
0.23.0 refuse a seal that names its archive, as a signature they cannot
check.

The design is a neural network in whole numbers, and since 0.15.0 it is in
its second version:

- twelve fully connected layers of eight units, **alternating between two number systems**: one layer counts modulo 2^64, the next modulo the prime 2^64 - 59. A pattern that survives one kind of arithmetic is not a pattern in the other;
- **the weights and biases are the key**: 892 numbers drawn out of a 64-byte key and a 16-byte nonce with SHAKE-256. Nothing is trained and there is no model file; another key is another network, and so is another archive under the same key;
- each layer multiplies by its matrix (a lower and an upper triangle, which can always be undone), adds its biases, and bends every sum: with `mix(v·(2v+1))` modulo 2^64, with the cube modulo the prime. Each layer is a permutation;
- the input is a counter, the output is the last layer plus the input, and each evaluation gives 64 bytes of keystream, XORed onto the data;
- a tag of 32 bytes over the whole archive, made by the same network, says whether anything was changed. The seal's hash of the archive says so first (see above), and AES-GCM underneath says so too.

**The key has 512 bits.** Searching for it takes 2^512 tries, and about
2^256 steps on a quantum computer running Grover's algorithm. For a host of
level 7 or 9 made by 0.15.0 or later the same holds for the whole way the
key travels: the host's secret, the secret it shares and the wrap are 512
bits wide as well (see level 7 above). For a level 5 host, which has no
shared secret, the wrap rests on ML-KEM-1024 alone, the strongest
public-key encryption there is a standard for; nothing wider exists to put
there.

It has a [specification](docs/CIPHER.md) with test vectors, a
[reference implementation](docs/cipher/reference.py) written from the
specification alone, and a [challenge](docs/cipher/challenge/README.md):
keystream under keys nobody has, of the whole cipher and of versions cut
down to 1, 2, 3, 4 and 6 layers, for anyone who wants to try.

Being whole-number arithmetic, it gives the same bytes on every machine.
Every block of its stream stands alone, so it runs on all processors at
once.

**It is implemented twice, in Go and in Rust.** The Go code is part of
capsule. The Rust code is a crate with no dependencies, [`cipher/`](cipher/),
built as a small program, `capsule-cipher`. When that program lies beside
the capsule binary (the installer puts it there), capsule hands the cipher
to it; when it does not, capsule does the same work itself and gives the
same bytes. `CAPSULE_CIPHER=off` keeps to Go, `CAPSULE_CIPHER=require`
refuses to go on without the program.

| Keystream | Go, one core | Go, all cores | Rust, one core | Rust, all cores |
|---|---|---|---|---|
| Eight-core laptop (arm64) | 40 MB/s | 190 MB/s | 71 MB/s | 434 MB/s |
| Four-core virtual server (x86-64) | 30 MB/s | 117 MB/s | 66 MB/s | 259 MB/s |

Sealing a 600 MB capsule on that server takes 2.6 s without `-outer`,
10.7 s with it in Go and 6.3 s with it in Rust. Version 1 of the cipher ran
at 177 and 129 MB/s on one core.

Its tests show that it behaves as a keystream must,
that every layer loses nothing, that its statistics are already those of
noise with 2 of its 12 layers, that it is a layer and nothing more, and that
four implementations sharing no code agree (Go, Rust, Python, and the JavaScript of the demo page). They do not show that it is
strong. Only people trying to break it could, and nobody has yet.

Capsules sealed with version 1 (0.12.0 to 0.14.1) go on opening.

**A host can require it.** A line `outer` in the settings file `require`
(`/etc/capsule/require`) makes a host refuse an encrypted capsule that was
sealed without `-outer`, and lay the cipher over what it encrypts itself: the
snapshots a tissue moves between hosts. A word in that file the host does
not know is an error, not something it ignores.

**The archive is checked again when it changes.** A host that has opened an
encrypted capsule keeps the opened copy in its encrypted store and runs
that. Since 0.13.0 it also remembers which archive the copy came from. An
archive nobody touched costs nothing more; one whose bytes differ is opened
again and compared with the seal, and the capsule is refused if it is not
what was sealed, as a changed folder of a plain capsule always was. A folder
with no archive is refused too.

The classical half (X25519, Ed25519) is there in case a flaw is found in the
newer schemes, and is about as strong as level 1 against an ordinary
computer. Key ids are SHA-256.

Hybrid public keys are 2 to 3 KB, so manifests name keys by **id**, the
SHA-256 of the public key. `capsule keygen dev` writes `dev.key` (private),
`dev.pub` (give this to hosts) and `dev.id` (put this in manifests).

Mesh and cell traffic uses the kernel's WireGuard with an ML-KEM-1024 secret
mixed in as its preshared key (see Post-quantum tunnels), for cards that
carry an ML-KEM key. One part is not post-quantum: `timelock` and ticks rely
on the drand network's own cryptography.

## Requirements

- Linux 5.11 or later with cgroup v2. Every suite is run on Ubuntu, Debian 12, Rocky Linux 9, Fedora 43 and openSUSE Leap 15.6; and on Alpine, which has no systemd: there OpenRC and two small services of capsule's do its part. [docs/INSTALL.md](docs/INSTALL.md) lists what each needs.
- Go 1.26 to build.
- For mesh networking: the WireGuard and nftables kernel modules.
- Without root: a systemd user session (or a cgroup already delegated to you); on a host without systemd, the helper and membership of the `capsule` group. On Ubuntu 24.04 and later, also the AppArmor profile that `make install` installs. Membership of the `capsule` group adds what otherwise needs root (see "Without root" below).
- For orders: `nsenter` (util-linux) for `exec`.

`keygen`, `init`, `build`, `render`, `seal`, `approve`, `verify`, `inspect`, `card` and `delegate` also work on macOS, so capsules can be built and signed on a laptop.

## Install

```sh
make linux                                        # on a machine with Go
sudo sh dist/install.sh bin/capsule-linux-amd64   # on the host; or -arm64
```

The script installs the binary, the systemd units, the AppArmor profile where
needed, the `capsule` group, and creates `/etc/capsule` and `/var/lib/capsule`.

## Quick start

```sh
# 1. A signing key. Hosts run only what a key they trust has sealed.
capsule keygen dev
sudo cp dev.pub /etc/capsule/trust.d/

# 2. A capsule, from any root filesystem: a directory or a tarball.
curl -LO https://dl-cdn.alpinelinux.org/alpine/v3.20/releases/x86_64/alpine-minirootfs-3.20.3-x86_64.tar.gz
capsule init -rootfs alpine-minirootfs-3.20.3-x86_64.tar.gz hello

# 3. Seal it, and run it.
capsule seal -key dev.key hello
sudo capsule run hello          # or without sudo, in a user namespace
```

Change anything in `hello/` and `run` refuses until it is sealed again.
`capsule inspect hello` says whether this host would run a capsule, and if
not, why.

## Demos

Without installing anything: [three demos in the browser](https://runcapsule.io/demo/).
The dashboard on telemetry recorded from ten capsules, what each key level
still holds when a kind of mathematics falls, and capsule's own cipher,
computed in the page and checked against this code's answers.

On a Linux host with capsule and `busybox`: four scripts in [`demo/`](demo/)
that make their own capsules in a temporary folder, show each command as it
runs, and remove everything when they end.

| | |
|---|---|
| `sh demo/first.sh` | Sealed, trusted, allowed: a capsule runs, then is refused once a file changes or its signer is unknown |
| `sh demo/encrypted.sh` | A capsule encrypted for one host, with capsule's own cipher over it |
| `sh demo/dashboard.sh` | Four capsules behaving differently, and the dashboard over them |
| `sh demo/scale.sh` | Up and out: limits changed while a capsule runs, memory raised in time, one replica becoming three under load |

![What demo/first.sh prints](demo/first.svg)

## Building and deploying from CUE

Capsules and fleets can be declared in [CUE](https://cuelang.org). The schema
is built in and closed, so a misspelt field is an error with a file and line.

**A build file** declares the manifest and how to assemble the rootfs:

```cue
_port: 8080
capsule: {
	name: "web"
	command: ["/usr/bin/server", "--port", "\(_port)"]
	publish: [_port]
	limits: {memory: "256M", cpus: 1, pids: 256}
}
rootfs: {
	from:   "https://dl-cdn.alpinelinux.org/alpine/v3.20/releases/x86_64/alpine-minirootfs-3.20.3-x86_64.tar.gz"
	sha256: "<hash of that file>"   // required for a URL; the download is refused if it differs
	files: {
		"/usr/bin/server": {source: "dist/server", mode: 0o755}
		"/etc/app.conf":   contents: "port=\(_port)\n"
	}
}
```

```sh
capsule build -key dev.key web.cue        # writes ./web, sealed
```

`rootfs.add` lays further archives or folders over the base, in order, before
`files`: a language runtime, then your application. Each entry is
`{from, sha256?, to, strip}`, where `strip` drops leading folders that a
runtime's archive wraps everything in.

What gets sealed is the rendered `capsule.json`, never the template, so the
signed artifact stays plain JSON anyone can read.

**Rules** are CUE files of the same shape. Pass them to `build -rules`, and
install them on a host in `/etc/capsule/policy.d/` to have that host refuse
any capsule that breaks them, however validly it is sealed:

```cue
capsule: limits: {memory: string, pids: int}   // both must be set
capsule: network: *"none" | "mesh"             // no host networking here
```

**A fleet file** says which sealed capsules run where:

```cue
hosts: {"web-1": address: "10.0.0.5", "web-2": address: "10.0.0.6"}
deploy: [for h, _ in hosts {capsule: "web", host: h, listen: 51820, publish: ["8080:8080"]}]
```

```sh
capsule render -o deploy fleet.cue
```

This writes one directory per host, laid out as that host's own filesystem,
and prints the `rsync` and `systemctl` commands to put it there and start it.

## The manifest

`capsule.json` is everything a capsule is allowed to be and do. Unknown
fields are rejected.

```json
{
  "name": "web",
  "command": ["/usr/bin/server", "--port", "8080"],
  "env": {"MODE": "production"},
  "limits": {"memory": "256M", "cpus": 1, "pids": 256},
  "publish": [8080],
  "egress": [{"host": "api.example.com", "port": 443}],
  "network": "mesh",
  "mesh": {"peers": [{"name": "db", "out": [5432]}, {"name": "gateway", "in": [8080]}]},
  "policy": {
    "not_before": "2026-12-01T00:00:00Z",
    "expires": "2027-12-01T00:00:00Z",
    "max_runs": 0,
    "hosts": ["<host id>"],
    "approvals": {"required": 2, "signers": ["<key id>", "<key id>", "<key id>"]}
  },
  "unlock": [{"at": "2027-01-01T00:00:00Z", "env": {"FEATURE_X": "on"}}],
  "syscalls": ["read", "write", "..."]
}
```

| Field | Meaning |
|---|---|
| `name`, `command`, `env`, `hostname` | What runs. |
| `limits` | cgroup limits. `capsule resize` changes them on a running capsule. |
| `limits.time` | How long one run may last, such as `"10m"`. A run that is not over by then is ended with everything it started, its exit status is 124, and the log says that the time limit ended it. Not with `scale`. |
| `secrets` | The names of what may be handed to one run with `run -secret`. Each arrives as a file under `/run/secrets` that only the capsule's user can read, held in memory, and is gone when the run ends. A secret the manifest does not name is refused. |
| `network` | `none` (default: loopback only), `host`, or `mesh`. |
| `publish` | Ports the host operator may expose with `run -publish hostport:capsuleport`. |
| `egress` | Outside hosts the capsule may reach, by name and port. Nothing else is reachable. |
| `mesh.peers` | Other capsules, by name, and the TCP (`in`, `out`) and UDP (`in_udp`, `out_udp`) ports allowed each way. |
| `policy` | Conditions that must hold before it runs; see below. |
| `unlock` | Environment variables that apply once their time has come. |
| `volumes` | Directories that persist between runs. Everything else is read-only or discarded. |
| `data` | Data capsules it is given, read-only: `name`, `path`, and `seal`, `signer` or both. See [Data](#data-a-model-sealed-apart-from-the-program). |
| `kind` | `"data"` for a capsule that holds only files and has no command. |
| `scale` | Run as replicas that grow and shrink with load, and grow memory when needed. |
| `gpus` | Graphics processors of the host it may compute on: `{"count": 1}`, `{"all": true}` or `{"ids": [...]}`, optionally with `"driver"`, the oldest driver it works with, `"own"`, for GPUs no other capsule is given, and `"memory"`, the most GPU memory it may hold on each. See [docs/GPU.md](docs/GPU.md). |
| `syscalls` | An allow list that narrows the default profile. |

## What the sandbox does

- Own PID, mount, network, IPC and hostname namespaces.
- Read-only root filesystem, with a private writable `/tmp`.
- No capabilities, no new privileges, and a syscall allow list. Calls not on it fail as if the kernel lacked them, including calls newer than this build.
- cgroup limits on memory, CPU and process count.
- The rootfs that runs is a verified private copy, not the directory you pointed at. A killed supervisor is cleaned up after, tunnel included, by the next capsule command on the host.
- The kernel holds that copy's files under fs-verity where the filesystem does it, which is the next section.

## The kernel guards what was sealed

A seal says what a capsule's files are. Until 0.18.0 it was capsule alone
that held a host to it: the stored copy was read against the seal, and
between one reading and the next its files were ordinary files. Now the
kernel holds them.

Every file of a stored root filesystem is put under
[fs-verity](https://docs.kernel.org/filesystems/fsverity.html), a part of
Linux since 5.4. The filesystem keeps a Merkle tree over the file's
contents, and from then on the kernel:

- refuses to open the file for writing, to truncate it or to map it
  writable, **whoever asks, root included**;
- checks every block it reads from the disk against the tree, so a block
  changed underneath the filesystem is an I/O error to the program that
  reads it, never data;
- names the file's digest, the root of its tree, to whoever asks.

capsule puts the files under it first and reads them against the seal
after, so what was read is what the kernel holds. A later start asks the
kernel for the digests and compares them with the ones it recorded: no
contents are read again, and no modification time is trusted.

```sh
capsule guard            # whether this host's store is under it, and how
sudo capsule guard on    # turn it on where it is not
```

| The store is on | What happens |
|---|---|
| btrfs, or ext4 with the `verity` feature | Nothing to do. Every stored file is under fs-verity from the first run |
| ext4 without the feature, which is how most distributions make it | `sudo capsule guard on` turns the feature on for the mounted filesystem (`tune2fs -O verity`) and puts what is already stored under it. The feature stays: kernels before 5.4 then mount that filesystem read-only |
| XFS, or anything else without fs-verity | `capsule guard on` has each capsule's files kept in an ext4 filesystem of their own, in one file, mounted while the capsule runs. With root, and without it through the helper. The files of different capsules are then not shared on disk |

**A host can require it.** A line `verity` in `/etc/capsule/require` makes
the host refuse to run a capsule from files the kernel does not hold, and
say what is missing. On a filesystem without fs-verity that line alone gets
each capsule its own filesystem. An encrypted capsule is guarded in its
encrypted store; one that can only be opened into memory (no root, no
helper) is refused on such a host.

What it does not do: fs-verity guards a file's contents, not the folder the
file is in. Whoever may write to the store, which is root or the user whose
store it is, can still take a file away and put another in its place. The
digests then differ, so the next start sees it, reads everything against
the seal and imports the capsule again; a capsule already running has the
other file until then. Root on a host can do as it likes with what the host
runs, with or without this. What fs-verity ends is the quieter kind of
change: a write into a stored file, by a bug, a tool or an intruder who
does not replace whole files, and a disk returning other bytes than were
written.

## Policy

All of it is inside the signed manifest, so it cannot be edited after sealing.

| Policy | Effect |
|---|---|
| `not_before`, `expires` | Refused outside the window. |
| `timelock` | With `not_before`: the rootfs is encrypted to a future round of the public [drand](https://drand.love) network. Nobody, root included, can decrypt it before that round is published. Sealing and the first run after unlock need internet access. |
| `hosts` | Host ids (`capsule host` prints one). The rootfs is encrypted to these hosts; only they can decrypt it, and the plaintext never reaches the disk (see below). Sealing needs each host's public file: run `capsule host -export > web-1.host` on the host and pass `-host web-1.host` to `seal` or `build`. |
| `approvals` | Needs M of N signers, listed by key id, to run `capsule approve`. An approval covers one exact seal and can expire. |
| `max_runs` | Refused after N runs on a host; with `fleet`, after N runs across all hosts. |
| `permits` | Key ids allowed to issue run permits. A host then needs a permit naming it: `capsule permit -key <key> -host <host id> -runs 2 <dir>`. Checked offline. |
| `fleet` | Run count and revocation go through the fleet ledger; the capsule is refused if the ledger cannot be reached. |

Without `fleet`, the count of runs is kept in the host's data folder: `/var/lib/capsule` for root, and for another user a folder of that user's own, or wherever `CAPSULE_DATA` points. A user who can choose that folder can start the count again, so a `max_runs` that has to hold against the people who run the capsule belongs on a host where they run it through root's service, or in the fleet ledger with `fleet`.

`capsule revoke <dir>` stops one exact seal on this host.
`capsule revoke -key <key> <dir>` prints a signed notice that stops it on every
host whose `/etc/capsule/revoked.d/` receives it; with `-publish` it goes into
the fleet ledger instead and applies everywhere at once.

## The fleet ledger

Some facts need the whole fleet to agree: how many times something has run,
what has been revoked, and what each host's record looked like. Three layers
cover this, and a capsule uses only what its policy asks for.

| Layer | Gives | Needs |
|---|---|---|
| Permits | A run limit per host, checked with no network | Nothing |
| Witnessing | A record no single host can rewrite unnoticed | A ledger |
| Run slots and published revocations | A true fleet-wide count; revocation everywhere at once | A ledger, reachable at start |

A ledger is a shared store, named by one URL in `/etc/capsule/ledger`:

```
file:///mnt/shared/capsule                              a shared directory
s3://bucket/prefix?region=eu-west-1                     AWS S3
s3://bucket/prefix?endpoint=https://store.internal:9000 any S3-compatible store
vault://vault.internal:8200/secret/capsule              Vault KV version 2
artifactory://acme.jfrog.io/artifactory/capsule-ledger  a generic repository in Artifactory
```

Credentials come from `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY`,
`VAULT_TOKEN`, or `ARTIFACTORY_TOKEN` (or `ARTIFACTORY_USER` and
`ARTIFACTORY_PASSWORD`), in the environment or in `/etc/capsule/ledger.env`.

The store is asked for one thing: create a key only if it does not exist.
Everything put in it is signed, so it must stay available and keep what it is
given, but it is never trusted to tell the truth. A run slot is a key that can
be created once, which is why two hosts can never both take the same one.

**Set a ledger up once.** A ledger has an id, a random name it is given once and keeps:

```sh
capsule ledger init
```

Run it on one host when the ledger is new. For a shared directory, this is also what makes the directory: no other command does. Each host records the id the first time it uses the ledger, in `/etc/capsule/ledger.id`, and from then on believes that ledger and no other. A store without an id, or with another id, is refused as a ledger that cannot be reached. This is what keeps an empty store at the same address from being taken for the fleet's ledger: a shared directory that is not mounted, a bucket named wrongly, a server set up afresh. Such a store holds no revocations and no claimed runs, so believing it would let through what the ledger is there to refuse. To move a fleet to a new ledger on purpose, remove `ledger.id` on each host.

**Check a store before relying on it.** Not every S3-compatible store applies
"create only if absent" atomically. One tested here told up to 9 of 12
simultaneous writers that each had created the same key, and kept only the
last value. So a claimed run slot is always read back, and counts only if the
stored value is the claimant's own. For S3-compatible endpoints that read-back
waits one second by default (`settle=` in the URL changes it). To measure a
store:

```sh
capsule ledger check
```

It races writers for fresh keys and reports whether create-once held, whether
the read-back resolved every race to one winner, and what `settle` to keep. A
shared directory, Vault and AWS S3 itself are atomic and need no pause.

The check runs on one host, so it cannot see what a network filesystem hides
between hosts. A directory shared over NFS must be mounted with
`noac,lookupcache=none`: with the default caching, a host goes on believing
for up to a minute that a key another host just created is not there. NFS
version 4 also holds a dead client's state for its lease time (90 seconds by
default), which can stall the surviving hosts' reads for that long.

Artifactory has no conditional upload, so it also relies on the read-back
unless the ledger's credentials are denied the Delete/Overwrite permission on
the repository, in which case Artifactory refuses a second upload itself. The
Artifactory backend has been tested against an imitation server only; run
`capsule ledger check` against yours before relying on it.

**Witnessing.** Each host publishes a signed statement of its log after every
entry, and co-signs the newest statement of every other host. A host that
later rewrites its log contradicts statements others have already signed:

```sh
capsule witness         # publish and co-sign now; `capsule run` also does this after each run
capsule log -ledger     # check a log against what its host published
```

A witness also remembers what it saw, so it reports published entries that
have since been removed from the store or replaced.

**What a host has.** A host with a ledger also says there, signed with its
own key and about once a minute, what a decision about it rests on: the keys
it trusts, the seals it has revoked, what it requires, its own rules, its
capsule version, and its GPUs. `capsule host -facts` prints it. Nothing in
it is secret, and nothing is about what the host runs. Two things use it.
A tissue puts a cell that asks for GPUs only on a host that has said it has
them. And before a release goes out, one command says which hosts would run
it:

```sh
capsule inspect -fleet tissue app          # every host of the tissue: would run it, or would refuse and why
capsule inspect -against app-1.4 app       # what this release changes in what a host decides by
```

`inspect -fleet` exits with 0 only if every host would run the release. It is
a forecast from what the hosts said: each host's own check at the start is
still the only one that counts.

**When the ledger is unreachable**, a capsule with `fleet` is refused, because
the alternative is guessing. Every other capsule runs and prints a warning.
A ledger that answers but is not the one this host has used counts as unreachable too.

**Distributing capsules.** The same store carries capsules between machines.
`capsule publish -key <key> <dir>` uploads a sealed capsule, named by its
seal, and signs a pointer saying it is the current release.
`capsule fetch <name>` on a host installs it into `/var/lib/capsule/apps/`.
Fetch accepts only a release signed by a trusted key, checks the capsule
against its seal, and refuses a release older than one it has already
fetched. The systemd unit fetches before each start. A bucket, Artifactory or
a shared directory can hold capsules; Vault cannot.

## Networking

A capsule starts with loopback and nothing else. Three things can open it up,
all declared in the manifest:

- **Publish.** `run -publish 8080:8080` forwards a host port into the capsule.
- **Egress.** Each listed outside host resolves, inside the capsule, to a loopback address that the supervisor forwards to the real host. TLS runs end to end from the application.
- **Mesh.** The capsule's only interface is a WireGuard tunnel, so all traffic between capsules is encrypted and tied to a key.

### Mesh

A peer is a name, not a machine. Which machines currently run `db` comes from
**cards**: small signed statements that a mesh key is an instance of a name,
kept in `/etc/capsule/peers.d/`.

- A capsule reaches a peer by name. The kernel sends each new connection to one of that peer's live instances at random.
- Instances that stop serving get no new connections. Capsule first reads what the kernel already knows (an instance that is accepting or answering this capsule's connections is plainly up) and opens a check connection only when that leaves doubt: at once if it is sending and nothing comes back, every two seconds for an instance that is down, and at a gap lengthening to thirty seconds for one that is idle and healthy.
- Cards are re-read while capsules run, so instances come and go with no reseal and no restart.

Cards can be signed by hand (`capsule card`), or a host can issue its own once
a trusted key has delegated the names to it:

```sh
capsule delegate -key dev.key -host "$(sudo capsule host | awk '/^sign/{print $2}')" web db \
  | sudo tee /etc/capsule/delegation
sudo capsule run -listen 51820 -advertise 10.0.0.5 web   # writes its card, removes it on exit
```

Share `peers.d` between hosts (NFS, rsync, a synced repository) and instances
discover each other. The directory does not need to be trusted: cards are
verified against trusted keys.

Two replicas on one host need different `-instance` labels and `-listen` ports.

### Cells

`"network": "cell"` uses the same tunnels and cards, but replaces port lists
with named **receptors**: a cell `offers` services to named cells and
`needs` services from them.

- **Each receptor is carried on a mesh port derived from its name,** so nobody chooses or coordinates port numbers. `capsule inspect` shows it.
- **Port to port, the kernel carries it.** A need with a `port` resolves, by name, to the offering cell's service address. The caller's firewall rewrites the connection to a live instance and to the receptor's port in one step, the same balancing step the mesh uses. The offering cell's firewall admits it by the caller's address, which only the holder of that cell's key can send from, and rewrites it to the port the program listens on. No capsule process is in the path.
- **The supervisor carries only what the kernel cannot.** It listens on every receptor's port as well, and the firewall hands a receptor to the program directly only while the program is seen listening for it on every address (checked every two seconds). Until then, and for a program that listens on IPv4 only, the supervisor accepts the connection and joins it to the program. It always does so for socket files (`/run/cell/need/<name>`, `/run/cell/offer/<name>`), for offers with a grant, and for `proxy_protocol`. Those bytes are moved between sockets inside the kernel (`splice`), not copied into the supervisor.
- **What the program may send.** Its own packets may go only to instances of a cell it needs, on the port of a receptor it needs by `port`. Everything else that leaves must carry a mark that only the supervisor can set.
- **An offer can demand a grant:** a statement signed by a trusted key that cell A may use receptor R of cell B from one tick to another (`capsule grant`). Supervisors exchange these on a control channel, a UDP port of the cell's mesh address: the caller's sends each instance a hello per need with the grant it holds, at the start (it waits up to a second for the answers before the program runs), when its grants or the instances change, and every thirty seconds. The offering supervisor records until when each caller is covered, turns away connections and datagrams from callers that are not, and closes connections when their cover runs out.
- **Ticks are drand rounds.** A supervisor fetches the latest round, verifies its signature against the chain's key, and counts forward on the monotonic clock, refreshing in the background every five minutes. Without the beacon it uses the host clock, bounded below by the last proven tick, which is kept in the data folder.
- **A cell with no `port` anywhere may not create network sockets.** Its syscall filter then allows `socket()` for local sockets only.

### Post-quantum tunnels

WireGuard's key exchange is not post-quantum, but it mixes in an optional
preshared key, and capsule fills that with an ML-KEM secret per pair of
instances: ML-KEM-1024 to an instance on a level 5 host, ML-KEM-768 to one on
a host from before 0.8.0. The secret is made for the receiving instance's key,
so hosts of both levels share tunnels.

- A card may carry the instance's ML-KEM key (`capsule identity` prints it; self-issued cards always include it). It is covered by the card's signature.
- For each pair, the instance with the lower mesh key encapsulates a fresh secret to the other's ML-KEM key and writes the ciphertext to `<a>-<b>.psk` in the cards folder. Both derive the preshared key from the secret, both mesh keys and the epoch.
- The maker replaces it every epoch (1200 ticks, an hour). Sessions already established continue; the next handshake uses the new key. The cards folder is watched with inotify, so on one host the other side follows within milliseconds; changes arriving another way are found by a two-second poll.
- The maker keeps its copy of the secret under the data folder, root-only, so a restart reuses it.
- A handshake between ends holding different secrets fails silently and WireGuard waits five seconds to retry, so the ends coordinate. The end that takes a secret up writes `<a>-<b>.psk.ack`; the maker, at its start, waits up to a fifth of a second for that before any traffic is sent, which covers a peer on the same host. If a tunnel may have been tried too early, exactly one end restarts it once both hold the secret: the taker if the maker's card has an endpoint, otherwise the maker.
- If the cards folder cannot be written, or a card has no ML-KEM key, that tunnel is WireGuard alone, as before.
- **A mesh secret is a third wall for tunnels.** Put the same 32 random bytes, base64, in `mesh.secret` in the settings folder of every host of a mesh (`head -c 32 /dev/urandom | base64`). It goes into every tunnel secret beside WireGuard's own exchange and the ML-KEM chain, and no public-key scheme has a part in it. A host that has one makes no tunnel without it: a peer that lacks it, or holds another, cannot complete a handshake, and a peer whose card has no ML-KEM key is reached under the mesh secret alone. A running capsule follows the file: give a host a secret, another one, or take it away, and within seconds its tunnels are made anew under what is there now. They connect again once the other end has been given the same.
- A forged `.psk` file can only make a tunnel fail to connect, which anyone able to write to the cards folder could already do by deleting cards.

**The secrets form a chain that does not end.** Since 0.9.0 a new secret is not made afresh each epoch but from the one before:

- The end that takes a secret up publishes, in `<a>-<b>.psk.chain`, the id of the key it now holds and a one-time ML-KEM-1024 key, made for the next step and no other.
- The maker's next secret is the hash of the previous key, a secret exchanged with the peer's lasting ML-KEM key, and a secret exchanged with that one-time key. The `.psk` file names the key it continues from.
- Each end then overwrites what it kept: the previous key and the used one-time key are gone.
- So reading a tunnel's traffic takes breaking every exchange since its chain began, not one. And what is taken from a host later, its secret included, does not open what was sent under a chained secret before: the one-time keys that would be needed no longer exist.
- The first secret of a chain has no one-time key behind it yet. Since 0.13.0 it is replaced as soon as the other end has taken it up and published a one-time key, which on one host takes milliseconds, and no longer lasts until the epoch ends.
- An end that cannot follow (it lost what it kept, or a whole step passed while it was away) says so in the same file, and the maker begins a new chain at once. A new chain's first secret stands alone until it too has been taken up.
- An end from before 0.9.0 publishes no `.psk.chain`, and for it nothing changes.
- What each end keeps is under the data folder, `psk/`, readable by its owner only.

## State

A capsule's root filesystem is read-only and its `/tmp` is discarded when it
stops. State lives in volumes:

```json
"volumes": [{"name": "data", "path": "/var/lib/app"}]
```

- A volume belongs to the capsule's **name**, not to one seal, so data carries over when you seal and run a new version.
- With `run -instance <label>`, each instance gets its own. Only one running instance may hold a set of volumes at a time.
- It is mounted without device files or setuid, and without execute permission unless the volume says `"exec": true`.
- Data is kept in `/var/lib/capsule/volumes/<name>/`. `capsule volumes` lists it; `capsule volumes -rm <name>` deletes it, and refuses while the capsule runs.

Give a volume a `size` and it becomes its own small filesystem, which adds
three things (and needs root, or the helper for a user in the `capsule` group):

```json
"volumes": [{"name": "data", "path": "/var/lib/app", "size": "10G", "encrypt": true}]
```

- **A hard limit.** Writes fail once it is full; it takes disk space only as it fills.
- **Encryption at rest**, with `"encrypt": true`. File contents and file names are encrypted by the filesystem with a key derived from the host secret, so the volume is unreadable off that host. On kernels whose ext4 cannot encrypt (the RHEL family), the whole volume is put on a dm-crypt device instead; capsule tries the first and falls back by itself.
- **Snapshots while running.** `capsule volumes -snapshot <name>` freezes the volume for the moment of the copy and prints the snapshot's name; `capsule volumes -restore <name> <snapshot>` puts it back once the capsule is stopped. A plain directory volume can be snapshotted only while stopped.

An encrypted volume's key is random and stored beside it, wrapped for each
host allowed to open it: the host that made it, any hosts in
`/etc/capsule/recovery.d/` at that time, and any added later with
`capsule volumes -grant <name> <host file>`. Losing one host therefore does
not lose the data, as long as another holds the key.

Volume contents are your application's data and are not part of the seal.
Snapshots are kept in `/var/lib/capsule/snapshots/`; copy them off the host
for a real backup, and back up the host secret with them if they are encrypted.

## Data: a model sealed apart from the program

A model is tens of gigabytes that change rarely, used by a program that
changes often. Sealed together, every change to the program seals and copies
the model again. A **data capsule** holds only files: its manifest is a name
and `"kind": "data"`, with a policy if it needs one, and its files go in
`rootfs/` as a program's do. It is sealed, verified, approved, revoked,
published and fetched like any capsule, and it is never run.

```json
{"name": "llm-weights", "kind": "data"}
```

A host is given it once, and a program names it:

```sh
capsule data add llm-weights        # checks the seal, keeps the files; the folder is then not needed
```

```json
"data": [{"name": "llm-weights", "path": "/models/llm", "signer": "<key id>"}]
```

- **The host checks data as it checks a program**, at every start: sealed by a key it trusts, not revoked, within its own policy (`not_before`, `expires`, `approvals`), and its files still what was sealed. If any of that fails the program is refused, and the refusal is in the host's log. The host's own rules in `policy.d` are about programs and are not applied to data.
- **One copy.** The files are in the host's store once, however many programs name them, and each program sees them read-only at its `path`.
- **`seal` names one exact data capsule.** `signer` alone means the one of that name, sealed by that key, that the host was given last: a newer model then reaches the program without sealing the program again. With both, both must match.
- **The log says which model answered.** The entry of every run names the data it ran with, by seal.
- **In a fleet it comes with the program.** A host that starts a capsule for an order or a tissue fetches the data it names from the ledger, where it does not hold it yet; named by `signer`, it takes the release that is current there.
- `capsule data ls` lists what a host holds, `capsule data rm` forgets one, and `capsule prune` then removes its files, once no running capsule has them.

A data capsule is not encrypted, and on a host with `require: verity` it is
taken only where the store's own filesystem has fs-verity.

## Scaling

[docs/SCALING.md](docs/SCALING.md) is the way in: both directions, what each
needs and its limits, with a demo. This section is the reference.

**By hand.** `capsule resize -memory 1G -cpus 2 <id>` changes a running
capsule's limits. Running more copies, each with its own `-instance` label,
adds capacity; on the mesh, callers find them through their cards.

**Automatically.** Add a `scale` section and `capsule run` keeps a set of
replicas instead of one capsule:

```json
"limits": {"memory": "256M", "cpus": 1},
"scale": {"min": 1, "max": 4, "cpu": 70, "cooldown": "30s", "memory_max": "1G"}
```

| Setting | Effect |
|---|---|
| `min`, `max` | How many replicas on this host. |
| `cpu` | Add a replica when average CPU use stays above this percentage of `limits.cpus`; remove one when it stays below half of it. |
| `gpu` | The same by GPU, for a capsule that asks for `gpus`: add a replica when its replicas keep a GPU busier than this percentage of the time, on a GPU that has room and is not itself that busy. See [docs/SCALING.md](docs/SCALING.md). |
| `cooldown` | Minimum time between changes. Default 30s. |
| `memory_max` | When a replica reaches 85% of its memory limit, raise the limit by half, up to this. |
| `restart` | When a replica exits: `always` start it again (default), only `on-failure`, or `never`. With the last two, the run ends once every replica has finished. |
| `balance` | How a published port is shared: `least-connections` (default), `round-robin` or `random`. |
| `fleet` | Scale together with the other hosts running this capsule. |
| `idle` | With `min` 0 and a published port: nothing runs until a connection comes, which starts a replica and is held until it answers; after this long with no connection, every replica stops. See [docs/SCALING.md](docs/SCALING.md). |

Each replica has its own volumes. CPU is sampled every two seconds, and it
takes three samples above target to add a replica and five well below to
remove one. Memory is watched four times a second, and a soft limit just
below the hard one makes the kernel slow a capsule down, not kill it, in the
moments before its limit is raised.

**Reaching the replicas.** Two ways, and they can be combined:

- `run -publish 8080:8080` gives all replicas one host port. The autoscaler
  hands each connection to a replica as `balance` says, passing over any that
  is not answering. This needs neither the mesh nor root.
- On the mesh, each replica registers its own card and callers reach it
  within seconds. That needs root and the host to be delegated the capsule's
  name (see Mesh).

**Across hosts.** With `"fleet": true` and a ledger, every host running the
capsule shares its load, and they scale as one:

- The next replica goes to the host that has the fewest; one is taken from the host that has the most.
- Each host works that out from the same shared figures and only the named host acts, so two hosts do not both jump at once.
- `min` may be 0, for a host that only takes overflow. The fleet never scales itself below one replica in total.

Only hosts that a trusted key has delegated the capsule's name to are
counted, so a machine that merely has write access to the ledger cannot steer
scaling. The capsule must be installed on each host that is to take part;
`capsule fetch` does that from the ledger (below). The policy is sealed in
the manifest.

**How callers spread their connections** is chosen per peer in the caller's manifest:

```json
"mesh": {"peers": [{"name": "db", "out": [5432], "balance": "failover"}]}
```

| `balance` | Each new connection goes to |
|---|---|
| `random` (default) | a random live instance |
| `round-robin` | each live instance in turn |
| `sticky` | the same instance every time for this caller, while it lives |
| `least-connections` | the instance holding the fewest of this caller's open connections, re-counted every two seconds |
| `failover` | the one instance every caller agrees on, moving on only when it dies |

`failover` suits a single-writer service such as a primary database.

## Orchestration: the tissue

A tissue keeps a set of cells alive across a fleet with no scheduler, no
control plane and no leader. An operator signs one file naming the roots,
how many of each may live and which hosts may carry them. Each host then
applies three rules by itself, from the same public facts, on the timer that
already pulls orders (`capsule tend`):

<p align="center"><img src="site/art/tissue.svg" width="880" alt="Three hosts run the capsules web, api and db and read the same public random beacon. Host b stops answering and its lease lapses; host c takes the lease and runs api."></p>

- **Need.** A cell lives because it is a root or because a living cell needs it; needs are read from the sealed manifests (`needs`, and mesh peers with `out` ports). What nothing needs is stopped. A cell that is only needed gets one instance: nothing grows past a number an operator signed.
- **Draw.** A vacant slot goes to the host with the lowest `hash(beacon signature, slot, host id)`, scaled by the host's signed weight. The drand beacon's signature for a round cannot be known before it is published and is the same for everyone, so every host computes the same winner without talking to the others, placement cannot be steered towards a chosen host, and each lease records the round so the draw can be checked afterwards. Of the two best-placed hosts, the one that has committed less takes it.
- **Lease.** A slot is a ledger key that can be created once per term, renewed by a signed pulse every pass. A lease that lapses is taken with the next term; a host that sees a higher term than its own stops its copy.

```sh
capsule tissue -key ops.key prod.json
capsule tissue status
```

What follows from those:

- **Failover.** A host that stops renewing loses its slots after one lease. With `standby: warm` the runner-up of the same draw already has the capsule fetched and verified and goes first; with `standby: hot` it is already running it.
- **Milliseconds where asked.** With `standby: hot` and `detect: "50ms"`, the supervisors of a cell's instances send each other a datagram over the mesh every fifth of that time. A standby that hears nothing for the whole of it promotes itself at once by rewriting `/run/capsule/role`, which the program watches; the lease follows on the next pass. Neither the ledger nor the timer is on that path. Measured from the holder's supervisor freezing to the standby's role changing, with `detect` at 100 ms: 99 to 118 ms on the arm64 test machine, 260 to 297 ms on the emulated x86-64 one.
- **Data follows its cell.** With `snapshot: "5m"`, a holder ships its volumes that often: frozen and copied, encrypted under a fresh key, the key wrapped with the hybrid wrap for every host of the tissue. A host that takes the cell over verifies and restores the latest snapshot first. Draining a host (`"drain": true`) stops the cell, ships a last snapshot and gives the slot up at once, so a planned move loses nothing.
- **Split brain is a choice per cell.** `takeover: fast` keeps running when the ledger cannot be reached, because nothing can take its slot meanwhile either, but a host cut off alone may overlap with its replacement until it is back. `takeover: strict` stops the cell just before its lease runs out, and it is the capsule's own supervisor that does so, from a deadline each renewal moves forward: it holds even if nothing else on the host is running.
- **Generations.** A new release is rolled out `step` instances at a time in an order fixed by the beacon round of its publication. An instance must stay up to count; if it does not, the previous release is put back, the host records a signed halt, and every host skips that release.
- **Load.** Hosts are never asked how busy they are for placement: what a host has committed is the sum of the sealed limits of the leases it holds, compared with what the tissue says it offers. Growth between `min` and `max` follows the instances' own CPU use, one step per epoch, inside the tissue's `budget`.
- **GPUs.** A cell whose capsule asks for `gpus` goes only to a host that has said, signed, in the ledger that it has them: enough GPUs, a new enough driver, memory that can be limited where the capsule limits its own. If no such host is alive the cell waits, and `capsule tissue status` says what keeps each host from taking it. A host that claims GPUs it has not wins a slot it cannot start, and loses it.
- **Trust.** The tissue needs operator signatures (`tissue 2` in `/etc/capsule/orders` for two). Every lease and pulse is signed by its host and checked against the host keys in the tissue, so a writer to the ledger can hide or delay facts but not invent them. A host never goes back to an older tissue.
- **The beacon is not a dependency.** A round's signature proves itself, so one host that can reach drand shares it through the ledger. With no beacon at all hosts still agree, from a value derived from the round number, and such leases are marked unproven.

### Latency profile

`"latency"` in the manifest is for programs that measure themselves in
microseconds. It only changes how the capsule is set up; after start nothing
of capsule is on the program's path.

| Field | Effect |
|---|---|
| `cores` | Whole cores from the host's reserved set (`/etc/capsule/latency`: `cores 2-7`), exclusive to the capsule, no CPU quota, memory from the cores' NUMA node. Ordinary capsules are confined to the other cores |
| `memory_lock` | `RLIMIT_MEMLOCK` is lifted, so the program can `mlockall` |
| `realtime` | `RLIMIT_RTPRIO` is raised to 99, so the program can give its threads `SCHED_FIFO` or `SCHED_RR` |
| `hugepages` | `hugetlbfs` mounted at `/dev/hugepages` |
| `nic` | A host network interface moved into the capsule's network and configured there; returned when the capsule ends |
| `devices` | Host device files bound into the capsule's `/dev`, for stacks that bypass the kernel |

A capsule with a `latency` section also sees the host's `/sys`, read-only,
because programs of this kind lay themselves out by it. A tissue places such
a cell only on hosts that offer the cores and the interface.

**Without root** the same profile comes through the helper, as far as the
operator's `/etc/capsule/latency` allows: cores from the reserved set, and
`memory_lock`, `realtime`, `hugepages` and each `nic` only if the file has a
line for them. Device files are opened with the host's own permissions, so
the operator gives a device to a user in the usual way.

**Measured** on a Xeon E3-1245 v5 (4 cores, 8 threads, kernel 5.15, cores
2, 3 and their siblings isolated at boot), with `stress-ng` in an ordinary
capsule loading every other core, 120 seconds per line, in microseconds:

| Where the program ran | Instrument | Min | Average | Worst |
|---|---|---|---|---|
| Host, isolated core | `oslat` (busy polling) | 1 | 1.000 | 23 |
| **Capsule, latency profile** | `oslat` | 1 | 1.000 | **20** |
| Host, shared core | `oslat` | 1 | 1.001 | 11686 |
| Capsule, shared cores | `oslat` | 1 | 1.000 | 8001 |
| Host, isolated core | `cyclictest` (wake-up, FIFO 95) | 2 | 2 | 20 |
| **Capsule, latency profile** | `cyclictest` | 2 | 2 | **14** |
| Host, shared core | `cyclictest` | 3 | 7 | 1930 |
| Capsule, shared cores | `cyclictest` | 3 | 7 | 2376 |

A capsule with the profile is indistinguishable from the program run
directly on the host; the differences between those two lines are within
what repeated runs show. `test/bench-latency.sh` repeats this on your own
hardware.

**Kernel bypass.** DPDK's `testpmd` runs in a capsule, as root and without
root: it took an Intel I350 port through `vfio-pci`, brought the link up and
received packets with the kernel out of the path. It needed `cores`,
`memory_lock`, `hugepages`, and `devices` naming `/dev/vfio/vfio` and the
card's group. `test/dpdk.sh` repeats it. Latency across a wire between two
machines has not been measured.

## Operating it

```sh
capsule ps                          # running capsules, with usage and limits
capsule kill <id>
capsule resize -memory 1G -cpus 2 <id>
capsule metrics                     # how each capsule has done, and what is out of the ordinary
capsule dashboard                   # the same as a page with charts, while this command runs
capsule log                         # every run, exit and refusal; verifies the chain
capsule prune                       # delete stored rootfs copies nothing uses
capsule guard                       # whether the kernel guards what is stored (fs-verity)
```

**As a service.** Put the capsule in `/var/lib/capsule/apps/<name>` and:

```sh
echo 'CAPSULE_ARGS=-publish 8080:8080' | sudo tee /etc/capsule/apps/<name>.env
sudo systemctl enable --now capsule@<name>
```

systemd restarts it if it fails. That is the supervision model: there is no
capsule daemon to keep alive.

**Orders: no SSH.** A host can be operated without anyone logging in to it,
and without it listening on any port. An operator signs an order for one of
a fixed set of actions (`fetch`, `run`, `stop`, `resize`, `revoke`, `ps`,
`log`, `exec`) and puts it in the fleet ledger; each named host pulls it,
checks it, carries it out once and publishes a signed receipt.

```sh
sudo install -m 644 ops.pub /etc/capsule/operators.d/   # on the host: whose orders it obeys
sudo systemctl enable --now capsule-orders.timer        # look every 5 seconds
capsule order -key ops.key -host web-1.host -wait 30s run hello    # from anywhere with the ledger
```

- **No action runs a command on the host.** `exec` runs one inside a running capsule: it joins the capsule's namespaces and cgroup, drops every capability and applies the capsule's own system call filter before the command starts, so it can do nothing the capsule's program could not. It is off until `/etc/capsule/orders` turns it on.
- **Operators are their own set of keys** (`operators.d`), separate from the keys trusted to sign capsules. `/etc/capsule/orders` says how many of them must sign each action (`exec 2`, `run 2`, `* 1`, or `off`); `capsule order -o`, `order sign` and `order send` collect the signatures.
- **An order cannot be reused.** Its signature covers the hosts it names and a span of ticks (at most a day); a host marks an order before acting on it, so it is carried out at most once even if the host is interrupted; a lapsed order put back in the ledger is refused by the beacon's tick.
- **Results are sealed** with the hybrid key wrap to the machine that wrote the order, and signed by the host. The ledger holds ciphertext only.
- **Operators' orders and their outcomes go in the host's signed log.** Orders from anyone else are refused and leave nothing there, so whoever can write to the ledger cannot fill the record.
- **The ledger stays untrusted.** Its writers can delay or delete orders, not forge, alter or redirect them.
- **There is no daemon.** A systemd timer runs `capsule orders`, which looks once and exits; each look is one list request to the ledger. A started capsule is handed to systemd (`capsule@<name>`, or a transient unit without root). On a host without systemd something has to wait in its place: the service `capsule-orders` looks every 5 seconds, and one keeper process holds each capsule an order started. Neither keeps state.

What orders do not do: maintain the host's own operating system, or give an
interactive terminal. Keep unattended upgrades or replaceable hosts for the
first and the machine's console for emergencies.

**Without root.** An ordinary user can seal, run, limit, mesh and scale
capsules. What the kernel reserves for root is done for members of the
`capsule` group by a helper: `capsule-helper.socket` has systemd start the
same binary as root for one request, and it exits when the request is over
(on a host without systemd, a small listener, the service `capsule-helper`,
starts it, and the helper also gives the user's capsule its cgroup)
(a volume or store stays mounted exactly as long as the capsule holds its
connection, and is unmounted however the capsule ended). There is no setuid
program. The helper accepts these requests, those of the latency profile, and no paths or commands:

| Request | What the user gains | What the helper checks |
|---|---|---|
| tunnel | Mesh and cells on the kernel's WireGuard | The network namespace passed belongs to a user namespace that user created. It sets only the port (1024 and up); the tunnel's key never reaches it |
| volume | Volumes with a `size`, and `encrypt` | Names are plain names; the image is one it made, kept where the user cannot write; one capsule at a time |
| store | An encrypted capsule decrypted once to an encrypted store on disk, instead of into memory at every start; and, where the user's filesystem has no fs-verity, a filesystem that has for a capsule's files | The same |
| listen | Publishing on ports below 1024 | The port is below 1024; it hands back the listening socket and nothing else |
| gpumemory | A limit on the GPU memory of the user's own capsules (`gpus.memory`) | Nothing of the caller's is taken in: it turns the kernel's controller for device memory on in the cgroups above the caller's that are root's. A limit can only take away |
| prune | `capsule prune` also removes the stores the helper keeps for the user | Only that user's, and only those no run holds; each is made again when next needed |

Group members can therefore take low ports and disk space under
`/var/lib/capsule/users/`. Snapshots and removal of a user's sized volumes
are root's: `sudo CAPSULE_DATA=/var/lib/capsule/users/<uid> capsule volumes`.

**Receipts.** `run -receipt out.json` writes a host-signed statement of which
seal ran, when, its exit status and a hash of its output.
`capsule receipt -host <signing key id> out.json` checks one.

**Log size.** Each entry carries a hybrid signature, about 4.9 KB in all. The
host's full key is written only on the first entry of a file. At 64 MB the
file is set aside as `log-<last entry>.jsonl` and a new one continues the
same chain; `capsule log` checks the current file and `capsule log -all` the
whole history across files.

**Log forwarding.** Put a URL in `/etc/capsule/log-forward` and every log entry
is posted there before the run starts; if the collector cannot be reached, the
run is refused. `capsule log -file <copy>` verifies a copy anywhere.

### Telemetry

Each capsule's supervisor writes a line every ten seconds for as long as the
capsule runs: cores in use, how often the CPU limit held it back, memory, kills
for memory, processes, time spent waiting for a CPU, memory or a disk, and
bytes read and written. There is no collector and nothing listens; the lines
are files under `/var/lib/capsule/telemetry/`, kept for a week and then
removed. `/etc/capsule/telemetry` changes the pace (`every 10s`, `keep 7d`)
or turns it `off`.

`capsule metrics` reads them back and says what is out of the ordinary, in
two ways. Some things are wrong whatever came before: a kill for memory, a
CPU limit that holds the capsule back, memory near or climbing steadily
towards its limit, repeated failures. The rest is judged against the
capsule's own past: CPU, memory, processes, waiting, and what it reads and
writes on disk. A program that has always been busy is not reported for
being busy, and neither is one with a rhythm, such as a job every few
minutes or a busy hour every day: where it has been several times before is
its usual too. This is arithmetic, not a model, and it runs on any host. A `metrics` order returns
the same from a host you are not logged in to.

`capsule dashboard` shows the same as a page with charts, for as long as that
command runs: it listens on the machine itself only, reads the same files,
and is gone when it is ended. It is not a service, and nothing is collected
for it.

## Files

| Path | Purpose |
|---|---|
| `/etc/capsule/trust.d/*.pub` | Keys whose seals, cards and revocations this host accepts. |
| `/etc/capsule/host.key` | The host's one secret. Its decryption key, signing key and mesh keys derive from it. |
| `/etc/capsule/peers.d/`, `revoked.d/` | Signed cards and revocations; may be shared directories. |
| `/etc/capsule/grants.d/` | Signed grants this host presents when its cells call others. |
| `/etc/capsule/policy.d/*.cue` | Rules every capsule run on this host must satisfy. |
| `/etc/capsule/delegation`, `log-forward` | Optional, described above. |
| `/etc/capsule/require`, `mesh.secret`, `telemetry` | What this host requires of what it runs (`outer`, `verity`), its mesh's secret, and how often capsules are measured. |
| `/etc/capsule/guard` | Written by `capsule guard on` where the filesystem has no fs-verity: `image`, each capsule in a filesystem of its own. |
| `/etc/capsule/operators.d/*.pub`, `orders` | Keys whose orders this host obeys, and how many must sign each action. |
| `/etc/capsule/ledger`, `ledger.env` | The fleet ledger's URL and its credentials. |
| `/var/lib/capsule/` | Verified rootfs copies, run counters, the log, and `apps/`. |

Without root the same files live under `~/.config/capsule` and
`~/.local/share/capsule`. `CAPSULE_CONFIG`, `CAPSULE_DATA` and `CAPSULE_RUN` override them.

## What capsule itself costs

Measured by `test/bench.sh` on a 4-core arm64 virtual machine; your numbers
will differ, the proportions should not.

The rows for 10 GB and 50 GB were measured on a 4-core x86-64 virtual machine
whose disk reads 565 MB a second and copies a 10 GB file in 44 s, with a
folder on that same disk as the fleet's store; over a network the link sets
the time.

| | Cost |
|---|---|
| Starting a capsule that has run before | 17 to 50 ms, whether its root filesystem is 9 MB or 350 MB |
| Starting one for the first time | About 0.5 s per 150 MB of root filesystem, to copy and verify it |
| Sealing or verifying 10 GB, and 50 GB | 58 s, and 4 min 50 s: about 175 MB a second, in 27 MB of memory at either size |
| Publishing 10 GB, and 50 GB | 2 min 40 s, and 19 min: read once to check it, written once as an archive and once to the store; 28 MB of memory |
| Fetching 10 GB, and 50 GB | 2 min 34 s, and 18 min; 26 MB of memory. A fetch that was cut off goes on from where it stopped |
| Giving a host a model of 10 GB, and 50 GB | 4 min 36 s, and 27 min, once: copied into the store, guarded by the kernel and checked; 27 MB of memory |
| Starting a program whose model of 50 GB the host holds | 0.3 to 0.5 s under fs-verity: the model is not read again |
| Memory per running capsule | About 6 MB for its supervising process, with ten running |
| CPU of an idle capsule's supervisor | None measurable |
| The autoscaler of a scaled capsule | About 4 MB, and 10 ms of CPU per 20 s |
| Disk for a second capsule on the same runtime, or a new version | Only the files that differ |
| The host's log | About 4.9 KB per entry, two entries per run; set aside in 64 MB files |
| A running encrypted capsule | No extra memory with root or the helper; its full size in RAM without either |
| Mesh health checks from an idle caller | 4 connections a minute per instance, not 30 |

How it stays small:

- **A check that passed is remembered.** Verifying a root filesystem means reading all of it. Under fs-verity that is done once: afterwards the kernel is asked for each file's digest, and nothing is read. Without it capsule keeps a fingerprint of the tree taken from file metadata alone (paths, sizes, times, inodes) and re-reads the contents only if that changes, and once a day regardless.
- **Each distinct file is stored once.** The store keeps files in a pool named by content and hard-links them into each root filesystem, so capsules sharing a runtime, successive versions of one capsule, and every replica share the same bytes on disk and in the page cache.
- **Supervisors sleep.** A capsule's supervisor waits on its child and nothing else, and returns the memory it used for start-up. The autoscaler is woken by the kernel when a replica nears its memory limit, not by a timer.
- **Nothing sits in the data path** on the mesh: packets go through the kernel's WireGuard and firewall. Published ports and egress are copied by the kernel between sockets.
- **One process per capsule and no daemon.** Nothing runs when no capsule does.

- **An encrypted capsule is decrypted once.** With root, it goes into a small filesystem of its own, encrypted with a key derived from the host secret and mounted only while a capsule is using it. On disk there is only ciphertext, later starts and all replicas share the one copy, and no RAM is spent holding it. `capsule prune` removes stores nothing is using.

Where it is not frugal: without root and without the helper, an encrypted capsule is still
decrypted into memory on every start, costing its full size in RAM while it
runs. That copy is kept off the disk: the supervisor sets its own swap limit
to zero, so the kernel cannot write those pages to swap, and where that
cannot be set on a host with swap, `run` says so. If the supervisor is killed
outright, the copy stays in memory until the next `capsule` command of any
kind, which removes it. The binary is about 31 MB, most of it the CUE and drand libraries,
which costs disk but not memory.

## What it does not protect against

- **Root on the host.** Root can read a running capsule's memory and alter the host's own state. Closing that needs confidential-computing hardware.
- **A wrong clock, for `expires`.** `not_before` can be made cryptographic with `timelock`. `expires` still uses the host's clock: a clock set back behind the host's own log is refused, on every attempt until the clock has caught up with the latest time the log holds, but a host cannot prove what time it is.
- **A stored copy altered without changing any file's size, time or inode, on a host without fs-verity.** There the stored copy is re-read in full once a day, not on every run. The store is writable only by its owner, so this is the same boundary as root on the host. Under fs-verity the kernel refuses the write (see [above](#the-kernel-guards-what-was-sealed)).
- **A stored file replaced by root while a capsule runs.** fs-verity holds a file's contents, not its place in a folder. The next start notices; the running capsule does not.
- **A rewritten log, unless it is published or forwarded.** Whoever holds the host secret can rewrite the local log. With a ledger, other hosts co-sign it and a rewrite is caught; without one, forward it or keep the head hash `capsule log` prints somewhere else.
- **A fleet-wide count without a ledger.** Permits divide runs between hosts in advance. A single shared count needs `fleet` and a reachable ledger.
- **A ledger whose operator deletes everything.** Witnesses notice entries they saw being removed, but a store wiped before anyone witnessed it leaves nothing to compare against. Use object versioning or a retention lock on the store.

**capsule carries connections and does not open them.** Traffic between capsules stays in the kernel wherever it can, and capsule never ends a TLS session or reads a request. That keeps the traffic fast, and it keeps code that reads input from strangers out of the runtime every service depends on. Routing by HTTP path or host, retries and tracing are the work of a proxy, and a proxy runs as a capsule like any other service.

Other limits: autoscaling goes by CPU and memory only, and you choose which
hosts run a capsule; least-connections on the mesh counts only the caller's
own connections, refreshed every two seconds, not the instance's total load;
sized and encrypted volumes need root or the helper; with neither, mesh and
cell tunnels run in the supervisor (wireguard-go on a tun interface inside
the capsule's network, which the supervisor owns) because only root may
create a kernel WireGuard device in the host's network, and that is slower;
a tissue reacts on a timer (seconds to place, about a lease to take over
from a dead host) except for hot standbys with `detect`; data follows a
cell by periodic snapshot, not replication, so a crash loses up to one
interval; the latency profile is benchmarked on one machine only, and
not across a wire between two;
the helper is root code reachable by a group, small and fixed in what it
accepts but a boundary to keep reviewed; orders give no interactive terminal
and no way to maintain the host's operating system; health checks
are TCP connects, so peers reached only over UDP are not checked; publish and
egress forward TCP only and add no request-level features such as retries;
receipts are a host's signature, not a zero-knowledge proof.

## Tests

```sh
go test .                                       # unit tests; most run on macOS too
CAPSULE_NETWORK_TESTS=1 go test -run Timelock . # against the live drand network
```

The unit tests cover sealing, encryption, archive unpacking, policy, the log,
cards, CUE builds and, on Linux, the syscall filter, which is run through an
interpreter for every known syscall.

On a Linux test machine with `busybox-static` and `nftables` installed:

```sh
make test
```

`test/cell.sh` covers cells: needs by name and port and by socket file,
offers on a port and on a socket, the kernel carrying port-to-port traffic by
itself, a program that listens on IPv4 only, spreading over instances, a
program trying to reach what it does not need, cells not named by an offer,
grants that are missing, untrusted, made out to someone else, in date,
expired and renewed, a connection cut when its grant runs out, datagram
receptors, a sockets-only cell, tunnel secrets rotating every 15 seconds
throughout, and ticks without the beacon. It and `test/mesh.sh` run both
with root (the kernel's WireGuard) and without (the tunnel in the
supervisor).

`test/placement.sh` plays three hosts on one machine too, one of them with
two stand-in GPUs: what a host says of itself, a GPU cell placed on the host
with the GPUs and waiting when that host is gone, `capsule inspect -fleet`
saying of each host what that host says of itself, and `inspect -against`.

`test/data.sh`, as root and without: a data capsule is sealed and not run, a
host takes it only from a signer it trusts, two programs read one copy of it
and cannot write to it, the log names it, a newer one reaches a program that
names it by signer, its own policy holds, one changed byte in the store
refuses every program that names it, and `prune` leaves it while one runs.

`test/idle.sh`, as root and without: a capsule with `min` 0 and `idle` runs nothing until a connection comes, that connection is held and answered, five at once are answered by one start, an open connection keeps it running, it stops after the idle time, and with systemd holding the port nothing of capsule's runs while it is idle.

`test/agent.sh`, as root and without: `init -agent` makes a capsule that runs what it is given in a workspace that is kept, with no network and nothing else writable; a run past its time limit is ended with status 124 and the log says so; a secret is handed to one run as a file, is not in the environment, the log or the store, and the next run does not find it; and a receipt carries the digest of what the run was given.

`test/mcp.sh`, as root and without: the tool server answers the protocol's handshake and lists its one tool, a call runs the sealed capsule and returns its output, status and log entry, the workspace is kept between calls, a call past the time limit is ended and the next one runs, output beyond the limit is dropped and counted, a secret reaches the calls and the server's own environment does not, it runs when started with a bare environment, and it ends when its input is closed.

`test/offline.sh`, as root, in a network namespace with nothing in it: a capsule is sealed, carried as an archive and run; it is refused when changed on the way, by a host that does not trust the key, past its date, without its approvals and without its permit; one sealed for a host is unreadable on the way and opened by that host alone; a folder serves as the store for publish and fetch; a revocation notice carried in stops a capsule; a receipt carried out verifies; and the log has all of it.

`test/tissue.sh` plays three hosts on one machine, as root and without:
growth from needs, placement on different hosts, the draw, a warm and a hot
standby, takeover with a new term and the old holder standing down, rolling
out a release, holding back one that does not come up, tissues that are
forged or replayed, a strict cell cut off from the ledger, and a host
leaving. `test/latency.sh` checks dedicated cores, memory locking, real-time
priority, huge pages and an interface handed to a capsule, as root and
without root; `test/bench-latency.sh` measures what the profile gains and
`test/dpdk.sh` runs a kernel-bypass stack, both on real hardware only.

`test/fleet.sh root@host1 root@host2 root@host3` runs a tissue on three
separate machines over SSH, with the installed timers doing the work: an
order answered by all three, placement, a caller reaching instances on other
machines through their tunnels, one machine rebooted and its instance taken
over, a hot standby on another machine taking over in milliseconds, and a
drained machine's cell restarting elsewhere with its data. It has been run on
three 2-CPU servers (Ubuntu 26.04, kernel 7.0) on a private network, with the
ledger in a folder shared over NFS and in an S3-compatible object store. Set
`LEDGER` and the store's keys in the environment for the second.

`test/takeover.sh` covers what a tissue does for cells that must not be
missed or that keep data: roles, a hot standby taking over in milliseconds
when the holder's supervisor is frozen, a strict cell stopped by its own
supervisor with nothing else running, data restored on another host after a
drain and after a crash, and the snapshot being unreadable in the ledger.

`test/order.sh` covers orders, as root and without: every action, the
signatures an action needs, exec's confinement inside the capsule, sealed
results, and orders that are replayed, lapsed, altered, misaddressed or
signed by an outsider. `test/helper.sh` covers the helper as a user in the
`capsule` group: sized and encrypted volumes, the encrypted store, a low
port, a kernel tunnel, and the requests the helper refuses.

`test/guard.sh` covers the kernel's guard, as root and without: stored
files under fs-verity, a write and a truncation refused to their owner and
to root, a start that reads nothing again, a file put in another's place,
a filesystem per capsule where the store's has no fs-verity, the feature
turned on for a mounted ext4 (with `GUARD_TUNE=1`), and a host that
requires it.

`test/smoke.sh` covers sealing, the sandbox, limits, policy, encryption,
volumes, publish, egress and the log, as root and as an ordinary user.
`test/scale.sh` covers autoscaling, `test/guide.sh` runs the beginner's
guide's commands in order, `test/examples.sh` builds and runs the examples,
`test/bench.sh` measures capsule's own overhead, and `test/ledger.sh` the fleet ledger against real
servers (it downloads them). `test/mesh.sh`
covers the mesh. `test/e2e.sh` builds a capsule from an Alpine rootfs and runs
it as a systemd service.

## Versions and releases

| | Looks like | What it is |
|---|---|---|
| Release | `0.22.0` | New features and changes; tested on every supported distribution before it is published |
| Patch release | `0.22.1` | Fixes only, for the latest release; the system's updates bring it |
| Release candidate | `0.22.0-rc.1` | The next release, for trying out; a pre-release on GitHub, never in the package repositories |

While the version starts with 0, a release may change how something behaves,
and says so in the [changelog](CHANGELOG.md) under *Changed*; a patch release
never does. Only the latest release gets patch releases. Releases come about
every two weeks, fixes as soon as they are ready, and releases that change
how capsules run are published as a candidate first, for about a week.

**What you sealed keeps opening.** A capsule sealed by a release opens with
every later 0.x release, unless a release's changelog says otherwise under
*Breaking*. Capsules sealed by released versions are kept in the repository
and opened by the tests of every change.

Every file of a release is built in CI and can be checked with
`gh attestation verify <file> --repo efops/capsule`.
[docs/RELEASING.md](docs/RELEASING.md) has all of it.

## License

[Functional Source License 1.1, with Apache 2.0 as its future licence](LICENSE)
(FSL-1.1-ALv2), from version 0.14.0.

- You may use capsule, change it, and pass it on, for any purpose but one: offering it, or something that substitutes for it or does substantially the same, to others as a commercial product or service. Running it inside your own company is not that.
- Each version becomes Apache 2.0 two years after its release.
- Versions up to 0.13.0 were released under Apache 2.0 and stay so.
- Selling capsule, or a licence for a use the terms above do not allow, is with its author: [COMPANIES.md](COMPANIES.md) says what a company can get, with paid support and sponsorship beside it.

This is a source-available licence, not an open source one as the Open Source
Initiative defines the term. The code in `internal/mceliece/` is CIRCL's and
stays under its BSD licence, which is in that folder.
