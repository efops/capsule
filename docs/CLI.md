# capsule command reference

Every command and every option. For a walkthrough, see [the guide](GUIDE.md);
for the manifest's fields, see section 13 there.

## Conventions

- **Options come before the folder or name.** `capsule run -publish 8080:8080 notes` works; `capsule run notes -publish 8080:8080` does not.
- **`<dir>`** is a capsule folder: `capsule.json`, `rootfs/` and, once sealed, `capsule.seal`.
- **`<id>`** is a running capsule's id from `capsule ps`, such as `notes-1a2b3c4d`.
- **Options marked "repeatable"** can be given more than once.
- **Linux only:** `run`, `ps`, `kill`, `resize`, `volumes`, `prune`, `guard` and `identity`. Everything else also works on macOS.
- Run a command with `-h` to see its options.

**Exit status**

| Status | Meaning |
|---|---|
| `0` | Success. For `run`: the capsule exited with 0, or you stopped `capsule run` with a termination signal (as `systemctl stop` does) |
| `1` | Refused, or an error, or missing arguments. The reason is printed |
| `2` | Unknown command or unknown option |
| other | For `run`: the capsule's own exit status. `137` means it was killed, usually for exceeding its memory limit or by `capsule kill` |

## Commands at a glance

| Making capsules | Running | This host and the fleet |
|---|---|---|
| [`keygen`](#keygen) | [`run`](#run) | [`doctor`](#doctor), [`host`](#host) |
| [`init`](#init) | [`ps`](#ps) | [`revoke`](#revoke) |
| [`build`](#build) | [`kill`](#kill) | [`delegate`](#delegate) |
| [`seal`](#seal) | [`resize`](#resize) | [`card`](#card) |
| [`verify`](#verify) | [`volumes`](#volumes) | [`identity`](#identity) |
| [`inspect`](#inspect) | [`log`](#log), [`metrics`](#metrics), [`dashboard`](#dashboard) | [`ledger init`](#ledger-init), [`ledger check`](#ledger-check) |
| [`approve`](#approve) | [`receipt`](#receipt) | [`publish`](#publish) |
| [`permit`](#permit) | [`prune`](#prune) | [`fetch`](#fetch) |
| [`render`](#render) | [`data`](#data), [`guard`](#guard), [`version`](#version) | [`witness`](#witness) |
| | [`mcp`](#mcp) | [`grant`](#grant), [`tick`](#tick) |
| | | [`order`](#order), [`orders`](#orders) |
| | | [`tissue`](#tissue), [`tend`](#tend) |

## Making capsules

### keygen

```
capsule keygen [-level 5|7] <name>
```

Makes a signing key and writes three files:

| File | Use |
|---|---|
| `<name>.key` | Private. Signs seals, approvals, permits, cards. Keep it off hosts |
| `<name>.pub` | Public. Put it in a host's `/etc/capsule/trust.d/` to be trusted there |
| `<name>.id` | A short name for the key. Use it inside manifests (`policy.approvals.signers`, `policy.permits`) |

The key is level 5: Ed25519 with ML-DSA-87. A key made before 0.8.0 is level 3
(ML-DSA-65) and goes on working; to replace it, make a new key and trust that.

| Option | Meaning |
|---|---|
| `-level 7` | A key whose signatures carry a third signature, SLH-DSA-SHA2-256f, which rests on a hash function alone. Each signature is about 50 KB. Default 5, or what `CAPSULE_LEVEL` says |

It refuses to overwrite an existing `.key`.

### init

```
capsule init [-agent] [-rootfs <dir or tarball>] <dir>
```

Creates a capsule folder with a starter manifest.

| Option | Meaning |
|---|---|
| `-rootfs <path>` | Fill the root filesystem from a folder or a `.tar` / `.tar.gz` archive. Without it, `rootfs/` starts empty |
| `-agent` | A manifest for the tools of an agent, in place of the plain one |

Device files in an archive are skipped; a capsule gets its own `/dev`.

With `-agent` the capsule's command is a shell that runs what it is given on its input, in `/workspace`. That folder is a volume and is kept between runs; nothing else is. It has no network, 512M of memory, one CPU, 128 processes and `limits.time` of `10m`. What the agent writes is input to a sealed capsule, and never something the host is asked to trust. Put the programs it may use in `rootfs/` and change the manifest to suit before sealing.

### build

```
capsule build [-o <dir>] [-key <file>] [-force] [-rules <file.cue>]... [-host <file> [-shared <file>]]... <file.cue>
```

Builds a capsule from a CUE build file: assembles the root filesystem,
writes the manifest, and seals it if given a key.

| Option | Meaning |
|---|---|
| `-o <dir>` | Where to write the capsule. Default: a folder named after the capsule |
| `-key <file>` | Seal the result with this private key |
| `-force` | Replace the output folder if it exists |
| `-rules <file.cue>` | A CUE file of rules the capsule must satisfy. Repeatable |
| `-host <file>` | A host file from `capsule host -export`, one for each id in `policy.hosts`. Repeatable |

In the build file, `rootfs` takes:

| Field | Meaning |
|---|---|
| `from` | The base: a folder, a `.tar` / `.tar.gz`, or an `https://` URL |
| `sha256` | The base's hash. Required for a URL |
| `add` | A list of further archives or folders laid over the base, each `{from, sha256?, to, strip}`. `to` is where it goes (default `/`); `strip` drops that many leading folders from each entry |
| `files` | Single files: `"/path": contents: "text"` or `"/path": {source: "file", mode: 0o755}` |

Paths are relative to the build file. Downloads are kept in your cache folder
and reused.

### seal

```
capsule seal -key <file> [-host <file>]... <dir>
```

Hashes the root filesystem and the manifest and signs them, writing
`capsule.seal`. Seal again after any change.

| Option | Meaning |
|---|---|
| `-key <file>` | The private key to sign with. Required |
| `-host <file>` | A host file from `capsule host -export`. Needed once for each id in `policy.hosts`. Repeatable |
| `-outer` | When the capsule is encrypted: lay capsule's own cipher over AES-256-GCM, under a key of its own. It can only add; see the README and [the specification](CIPHER.md). Since 0.15.0 this is version 2 of the cipher: the archive is 48 bytes longer (a nonce and a tag) and is marked `CAPSULE-ENC-3`. Hosts older than 0.15.0 refuse such a capsule; capsules sealed with `-outer` by 0.12.0 to 0.14.1 still open. Since 0.23.0 the seal also names the archive (`"archive"`, its SHA-512, under the signature), and a host compares the archive with it before capsule's cipher reads any of it; hosts older than 0.23.0 refuse such a seal, and capsules sealed with `-outer` by 0.15.0 to 0.22.0 still open |
| `-shared <file>` | For a host of level 7 or 9: the secret from `capsule host -secret` there. Repeatable. Not needed if the file is in `shared.d/` in your settings folder, or if you seal on that host itself |

If the policy lists `hosts` or sets `timelock`, sealing also writes
`rootfs.enc`, the encrypted root filesystem. `timelock` needs internet access.

`-host` on a manifest without `policy.hosts` is an error: nothing would be
encrypted or held to a host. A manifest that sets no limit on memory or on
the number of processes is sealed with a warning, since such a capsule may
use all the host has.

### verify

```
capsule verify [-trust <pub>]... <dir>
```

Checks that the seal was made by a trusted key and that nothing has changed.
Prints `ok` or the reason it failed.

| Option | Meaning |
|---|---|
| `-trust <pub>` | Trust this public key file as well as those in `/etc/capsule/trust.d/`. Repeatable |

### inspect

```
capsule inspect [-trust <pub>]... [-explain [-json]] <dir>
capsule inspect [-fleet tissue | -fleet <host file>]... [-explain] [-max-age <duration>] [-against <older dir>] [-json] <dir>
```

Describes a capsule (command, network, limits, policy, seal, approvals) and
ends with `this host  would run it` or `would refuse:` and why. When it would
run it and that is known to end, a line `until` gives the first moment it no
longer would, and what ends then: the policy's window closing, an approval
lapsing that it cannot do without, or the last of this host's permits. It
starts nothing.

The answer is the one `run` would give, run limits included: a capsule that
has used its `max_runs` or its permits is `would refuse`, and asking counts
nothing. The `signer` line is the id of the key that sealed it, as
`capsule keygen` prints it.

A refusal names the first thing that is wrong, as `run` does. With
`-explain` every check a host makes is on a line of its own, in the order a
start makes them: the seal, its signer, the signature, the manifest, whether
it is revoked, the host's own rules, the window, the hosts, the approvals,
the runs left, the files, the data and the GPUs it names. A check that does
not hold is marked `NO`, and the line under it says what would turn it: whose
approvals are missing and whose have lapsed, when a window opens, which key
the host would have to trust. So a capsule with three things wrong shows all
three at once:

```
checks
  seal        ok  sha256:d5321142fd88...
  signer      NO  sealed by a key this host does not trust
                  to turn it: if this host is to run what key BjMW... seals, put its .pub file in /etc/capsule/trust.d, or pass -trust <file>
  signature   ok  made by that key over this seal
  manifest    ok  as it was sealed
  revoked     ok  not revoked
  host rules  ok  within this host's own rules
  approvals   NO  has 1 of 2 required approvals
                  to turn it: 1 more, from: mIbS... (capsule approve -key <their key> <dir>)
  files       NO  rootfs was changed after sealing
                  to turn it: put the sealed files back, or seal it again with a key this host trusts
this host  would refuse: sealed by a key this host does not trust
```

The lines explain; they decide nothing. The last line is still the decision a
start would make, made the way a start makes it. With `-explain` the exit
status is 1 when the host would refuse.

With `-fleet` it says the same for other hosts, before the release goes
anywhere: one line a host, `would run it`, `would refuse:` and why, or
`cannot tell:` and why. It goes by what each host has said of itself in the
fleet ledger (see [`host -facts`](#host)), so the machine it is run on needs
the ledger and nothing else: it does not have to trust the capsule's signer
itself. The exit status is 0 only if every host named would run it, so it can
stand in a pipeline before `publish`.

It is a forecast. The checks are a host's own, made with what that host
said, and the host's own check when it starts the capsule stays the only one
that counts. It does not reckon with what is in use on a host at the moment
(GPUs given to other programs, cores, runs already counted there), nor with
whether the devices, interfaces and volumes a capsule names are there. A
host that runs a capsule older than 0.24.0 has said nothing, and the answer
for it is `cannot tell`.

Nor does it know whether a host holds the data a capsule names.

With `-against` it says what a release changes in what a host decides by:
every field of the manifest that differs from the older release's, the limits
and the policy part by part, and a list (approvers, hosts, peers) as what was
added to it and what was removed.

| Option | Meaning |
|---|---|
| `-trust <pub>` | As for `verify`. Repeatable |
| `-explain` | Every check on a line of its own, and what would turn one that does not hold. With `-fleet`, the same under each host, from what that host said of itself |
| `-fleet tissue` | Every host of the tissue in the ledger |
| `-fleet <host file>` | The host this file is of (from `capsule host -export`). Repeatable, and may be mixed with `tissue` |
| `-max-age <duration>` | With `-fleet`: how old what a host said of itself may be, as in `2m` or `6h`. For a host whose word is older the answer is `cannot tell`, and the exit status is not 0. Without it any age is gone by, and an old one is printed beside the answer |
| `-against <older dir>` | An older release of the capsule, as a folder |
| `-json` | With `-explain` alone: `name`, `seal`, `checks[]` with `check`, `result` (`pass`, `fail`, `unknown`), `detail` and `turn`, then `verdict` (`run`, `refuse`) and `reason`. With `-fleet` or `-against`: the same as JSON: `hosts[]` with `host`, `label`, `verdict` (`run`, `refuse`, `unknown`), `reason`, `said`, `age` (seconds since `said`), `until`, `ends`, and with `-explain` `checks[]`; `changes[]` with `field`, `old`, `new`, `added`, `removed` |

### approve

```
capsule approve -key <file> [-days N] <dir>
```

Adds this key's approval of the sealed capsule to `capsule.approvals`. It
counts only if the key's id is listed in `policy.approvals.signers`.

A key that is not listed there is refused and nothing is recorded, and so is
any key when the capsule asks for no approvals. After an approval the command
prints how many of the required approvals the capsule now has.

| Option | Meaning |
|---|---|
| `-key <file>` | The approver's private key. Required |
| `-days N` | The approval lapses after N days. Default: never |

An approval covers one exact seal. Approving twice with one key counts once.

### permit

```
capsule permit -key <file> -host <host id> [-runs N] [-days N] <dir>
```

Lets one host run a sealed capsule a number of times, adding to
`capsule.permits`. Used when the manifest sets `policy.permits`.

| Option | Meaning |
|---|---|
| `-key <file>` | A private key whose id is listed in `policy.permits`. Required |
| `-host <id>` | The host's id, from `capsule host`. Required |
| `-runs N` | How many runs. Default 1 |
| `-days N` | The permit lapses after N days. Default: never |

Several permits for one host add up.

### render

```
capsule render [-o <dir>] [-rules <file.cue>]... <fleet.cue>
```

Turns a CUE fleet file (which sealed capsules run on which hosts) into one
folder per host, laid out as that host's filesystem, and prints the commands
to copy each into place and start it.

| Option | Meaning |
|---|---|
| `-o <dir>` | Output folder. Default `deploy` |
| `-rules <file.cue>` | Rules the fleet file must satisfy. Repeatable |

## Running

### run

```
capsule run [-trust <pub>]... [-publish [addr:]hostport:capsuleport]... [-instance <label>]
            [-secret NAME[=<file>]]... [-receipt <file>] [-listen <port>]
            [-advertise <ip>] [-peers <dir>]
            [-grants <dir>] <dir>
```

Checks the seal and the policy, then runs the capsule in its sandbox. It
stays in the foreground: its output is the capsule's output, and stopping it
(Ctrl-C, or `kill`) stops the capsule.

| Option | Meaning |
|---|---|
| `-trust <pub>` | Trust this public key file as well. Repeatable |
| `-publish [addr:]hostport:capsuleport` | Open a host port onto a port inside the capsule. The capsule port must be listed in the manifest's `publish`. Without `addr` it listens on all addresses. Repeatable |
| `-instance <label>` | Run as a separate instance with its own volumes and mesh identity. Needed to run two copies on one host |
| `-receipt <file>` | Write a host-signed receipt of this run, including a hash of what the capsule printed |
| `-secret NAME=<file>` | Hand the capsule what the file holds, for this run only, as `/run/secrets/NAME`. `-secret NAME` alone takes it from this command's environment variable of that name. The manifest must name it under `secrets`. Repeatable |
| `-listen <port>` | Mesh: the host UDP port for this instance's tunnel. Default: one is picked |
| `-advertise <ip>` | Mesh: this host's address, put on the card this instance issues for itself so peers know where to connect |
| `-peers <dir>` | Mesh: the folder of peer cards. Default `/etc/capsule/peers.d` |
| `-grants <dir>` | Cell: the folder of grants this host presents when its cells call others. Default `/etc/capsule/grants.d` |

A secret is written to memory inside the capsule, not to its environment and not to any file of the host, and the log has its name only. The file can be read by the capsule's user and cannot be changed, and it is gone when the run ends. All secrets of a run together may hold 32 KiB.

With `limits.time` in the manifest, a run that is not over when that time is up is ended with everything it started. `run` then exits with status 124, and the log's entry for the exit says `ended: time limit`.

With `-receipt`, what the capsule was given on its input is recorded as a digest too, where the input is a pipe or a file and not a terminal.

With a `scale` section in the manifest, `run` keeps a set of replicas going
instead of one capsule, and a published port is shared between them.

Without root, `run` works in a user namespace. For a user in the `capsule`
group the helper supplies the kernel's WireGuard, sized and encrypted
volumes, the encrypted store and ports below 1024. For any other user the
mesh and cells use a tunnel that runs inside capsule, which is slower, and
sized volumes are refused.

### mcp

```
capsule mcp [-trust <pub>]... [-secret NAME[=<file>]]... [-instance <label>]
            [-max-output <size>] <dir>
```

A tool server for an agent. It speaks the Model Context Protocol on its standard input and output and offers one tool, `run`, which runs the sealed capsule once with what the agent gives it as input, and returns what the capsule printed and its exit status. The program that starts it, an agent framework or a coding assistant, needs to know nothing of capsule.

| Option | Meaning |
|---|---|
| `-trust <pub>` | Trust this public key file as well. Repeatable |
| `-secret NAME[=<file>]` | Hand this secret to every call's run, as `run -secret` does. The manifest must name it |
| `-instance <label>` | Use the volumes of this instance, so that two servers for one capsule do not share a workspace |
| `-max-output <size>` | The most of what one call printed that is returned, for its output and its error output each. Default `64K`. The rest is dropped, and the answer says how much |

It is not a daemon: it is a child of the program that started it, listens on no socket, and ends when its input is closed. What it writes to its standard output is the protocol and nothing else; its own messages go to standard error.

Every call is a `capsule run` of its own. The seal, the trusted keys, the policy and revocation are checked on each call as on any run, the call is in the host's signed log with the digest of what the agent gave it, and the answer names that log entry. The capsule's command is sealed: what the agent sends is input to that command, and never something the host is asked to trust.

The capsule must have `limits.time`, so that a call ends; one that does not is ended at that limit and the agent is told. Calls run one at a time, in the order they come. A call the agent cancels is stopped. A run that fails, is refused or is ended is returned to the agent as an error of the tool, with its output.

What the capsule writes to its volumes is kept from one call to the next and from one session to the next, until `capsule volumes -rm <name>` removes it. Everything else it writes is gone when the call ends. Nothing of the server's own environment reaches the capsule: only the secrets named with `-secret`.

To use it, give the agent framework the command to start, such as `capsule mcp /var/lib/capsule/apps/tool`. It speaks the protocol's revisions 2024-11-05, 2025-03-26 and 2025-06-18.

[Tools for an agent](AGENT.md) takes a tool from a file to an agent that uses it, with a Python example.

### ps

```
capsule ps
```

Lists this user's running capsules: id, process count, memory in use, memory
limit and CPU limit. Use `sudo capsule ps` for capsules started with `sudo`.

### metrics

```
capsule metrics [-since 1h] [-json] [name...]
```

Shows how capsules have done over the last hour (or `-since 30m`, `6h`,
`2d`), from the telemetry their supervisors wrote, and what is out of the
ordinary. With no name, every capsule this user has telemetry for.

| Column | Meaning |
|---|---|
| `SAMPLES` | Measurements in the period |
| `CPU AVG`, `CPU MAX` | Cores in use |
| `MEM AVG`, `MEM MAX` | Memory in use |
| `GPU AVG`, `GPU MAX` | Share of GPU time its processes took, in percent of one GPU. Shown when a listed capsule was given a GPU |
| `GMEM AVG`, `GMEM MAX` | GPU memory its processes hold |
| `THROT` | Share of its CPU limit's periods in which it was held back |
| `OOM` | Times the kernel killed it for memory |
| `EXITS` | Times it ended |

Below the table come the notes. Some are wrong whatever came before: killed
for memory, held back by the CPU limit in a fifth of its periods or more, memory
within a tenth of its limit, three or more failed runs, memory climbing in a
straight line towards the limit (with the time left). The others compare the
period with everything kept from before it: CPU, memory, processes, time
spent waiting for a CPU, memory or a disk, and bytes read from and written
to disk each second, when far from the capsule's own usual.

"Usual" is worked out from the past cut into stretches as long as the period
asked for. A level is far from usual when it is six deviations or more from
the median of those stretches, where a deviation is how much the capsule
ordinarily moves from one stretch to the next. A level the capsule has been
at on three or more separate occasions is not noted, however far from the
median: that is how a job that runs every few minutes, or a busy hour every
day, stays quiet. A capsule needs 30 earlier measurements before it is
compared. With fewer than ten earlier stretches to go by, the median and the
deviation are those of all its earlier measurements instead. `-json` prints the figures and the notes, each with a code, for a
program to read.

| Code (`-json`) | Noted when |
|---|---|
| `oom` | The kernel killed it for memory |
| `throttled` | Held back by its CPU limit in a fifth of its periods or more |
| `near-limit` | Memory within a tenth of its limit |
| `failing` | Three or more runs ended with an error |
| `climbing` | Memory rising in a straight line towards the limit |
| `cpu-unusual`, `memory-unusual`, `processes-unusual` | Far from its usual, above or below |
| `cpu-pressure`, `memory-pressure`, `disk-pressure` | Waiting far more, or less, than usual |
| `writes-unusual`, `reads-unusual` | Disk bytes a second far from its usual |
| `gpu-unusual`, `gpu-memory-unusual` | GPU time or GPU memory far from its usual |

The host sets the pace in `/etc/capsule/telemetry` (for a user without
root, `~/.config/capsule/telemetry`):

```
every 10s     # how often a line is written, 1s to 10m
keep 7d       # how long lines are kept
off           # record nothing
```

Lines are in `/var/lib/capsule/telemetry/<name>/<day>.jsonl`, readable by
their owner only. Use `sudo capsule metrics` for capsules started with `sudo`.


### dashboard

```
capsule dashboard [-listen 127.0.0.1:7070]
```

Shows what `capsule metrics` knows as a page: every capsule with telemetry on
this host, whether it is running, what it uses now, and the notes on it. Pick
a capsule for charts of its CPU, memory against its limit, processes, time
spent waiting, disk and throttling over 15 minutes to 7 days, its starts and
exits, and the last entries about it in the host's record. The page reads
again every five seconds.

It prints an address to open. The page exists only while the command runs:
end it with Ctrl-C and nothing is left running. It records nothing of its
own and changes nothing; it reads the telemetry files that are there.

| Option | Meaning |
|---|---|
| `-listen <address>` | Where on this machine to serve it. Default `127.0.0.1:7070`. Only an address of this machine itself is accepted |

- **From another machine**, reach it through SSH: `ssh -L 7070:127.0.0.1:7070 <host>`, then open the printed address on your own machine. capsule has no login of its own for it.
- **The address carries a key made for that run.** The browser keeps it as a cookie and the address is tidied. Other users of the machine can reach the port but are refused without the key, so the page shows nobody what the telemetry files' permissions deny them. Treat the printed address like a password until the command is ended.
- **It shows the telemetry of whoever runs it**: as root, the host's; as a user, that user's capsules.
- **`#<name>/<seconds>` in the address** opens a capsule over a period, so a view can be bookmarked. The key still has to be given once per run.
- The figures can be shown as a table instead of charts, and every chart is reachable by keyboard (arrow keys move along it).

### kill

```
capsule kill <id>
```

Stops every process in a capsule at once. Its `run` then exits with 137.

### resize

```
capsule resize [-memory <size>] [-cpus <n>] [-pids <n>] <id>
```

Changes a running capsule's limits. The change lasts until it stops; the
manifest's values apply again at the next start.

| Option | Meaning |
|---|---|
| `-memory <size>` | New memory limit, such as `512M` or `2G` |
| `-cpus <n>` | New CPU limit in cores, such as `1.5` |
| `-pids <n>` | New limit on the number of processes |

### volumes

```
capsule volumes
capsule volumes -rm <name>
capsule volumes -snapshot <name>
capsule volumes -restore <name> <snapshot>
capsule volumes -grant <name> <host file>
```

With no option, lists the data capsules keep on this host and its size.
`<name>` is the capsule's name, or `name-label` for an instance started with
`-instance`.

| Option | Meaning |
|---|---|
| `-rm <name>` | Delete all of that capsule's volume data. Refused while it runs |
| `-snapshot <name>` | Copy its data to a dated snapshot and print the snapshot's name. Works while running for volumes with a `size` |
| `-restore <name> <snapshot>` | Replace its data with a snapshot. The capsule must be stopped |
| `-grant <name> <host file>` | Let another host open its encrypted volumes. The host file comes from `capsule host -export` on that host |

### log

```
capsule log [-all] [-host <id>] [-file <path>] [-hostfile <file>] [-ledger]
```

Prints this host's record of every run, exit and refusal, and checks that no
entry has been changed, removed or reordered.

Entries removed from the end leave a shorter chain that is still whole, so
this check cannot see them, and the output says so in a line that starts
`not checked`. `-ledger` does see them, as does a copy kept by a collector.

| Option | Meaning |
|---|---|
| `-all` | Also go through the files set aside by rotation, oldest first, and check the chain across them. Without it only the current file is read |
| `-host <id>` | Also require every entry to be signed by the host whose signing key id this is |
| `-file <path>` | Check a copy of a log instead of this host's own |
| `-hostfile <file>` | The host file (`capsule host -export`) of the host that wrote the log. Needed for a copy that does not begin with a file's first entry, which is the one that carries the host's key |
| `-ledger` | Also check the log against what its host published to the fleet ledger, and report how many other hosts co-signed it |

The log is kept in `log.jsonl` in the data folder. When it reaches 64 MB
(`CAPSULE_LOG_MAX` bytes, if set) it is renamed `log-<last entry>.jsonl` and a
new file carries on the same chain.

### receipt

```
capsule receipt -host <id> <file>
```

Checks a run receipt made by `run -receipt` on another host and prints what
it states: which capsule and seal ran, when it finished, its exit status and
the hash of its output.

| Option | Meaning |
|---|---|
| `-host <id>` | The signing key id of the host the receipt must come from (the `sign` line of `capsule host` there). Required |

### data

```
capsule data add [-trust <pub>] <dir>
capsule data ls [-json]
capsule data rm <seal or name>
```

A data capsule holds only files, a model for instance: its manifest is a
name and `"kind": "data"`. A host is given it once with `data add`, and
every capsule whose manifest names it under `data` gets the same files,
read-only.

`data add` checks the seal against the keys this host trusts, puts the files
in the host's store and reads them there against the seal, and keeps the
manifest, the seal and the approvals. The folder it was added from is not
needed afterwards. What is refused is in the host's log. Adding the same
capsule again brings approvals added since, and puts back files that were
damaged.

At every start of a capsule that names it, the data capsule is checked as
the program is: its signer still trusted, its seal not revoked, its own
policy, and its files in the store against the seal (by fs-verity where the
store has it, otherwise as a program's files are). The entry of the run in
the log names it, as `name seal`.

`data ls` lists what this host holds, newest first. `data rm` forgets one,
by its seal, or by its name when the host holds only one of that name; a
capsule that runs with it keeps it until it stops, and
[`capsule prune`](#prune) removes its files after that.

| Option | Meaning |
|---|---|
| `-trust <pub>` | For `add`: as for `verify`. Repeatable |
| `-json` | For `ls`: `name`, `seal`, `signer`, `rootfs`, `bytes`, `files`, `added` |

### prune

```
capsule prune
```

Deletes stored copies of root filesystems that no running capsule is using,
pooled files nothing links to any more, and the filesystems kept for single
capsules that are not running: the encrypted stores of encrypted capsules,
and the ones made for fs-verity. All are recreated when next needed.
Without root it also has the helper remove the ones it keeps for you; with
root, the ones it keeps for every user.

The files of a data capsule this host holds are kept: they have no folder to
be recreated from. They go once `capsule data rm` has forgotten it.

### guard

```
capsule guard
capsule guard on
capsule guard off
```

Whether the kernel holds this host's stored files under fs-verity, and
turning that on. Under fs-verity the kernel refuses any write to a stored
file, whoever asks, and checks every block it reads from the disk; a start
compares the digests the kernel names with the ones recorded when the copy
was read against its seal.

Without an argument it prints the state, `guarded:` or `not guarded:` with
the reason and what to do, whether the host requires it, and how many
stored capsules are under it.

`on` does what the store's filesystem needs:

| The store is on | `capsule guard on` |
|---|---|
| btrfs, ext4 with `verity` | Puts what is already stored under fs-verity. New copies are under it without being asked |
| ext4 without `verity` | As root: turns the feature on for the mounted filesystem with `tune2fs -O verity`, then the same. The feature cannot be taken off again, and kernels before 5.4 mount such a filesystem read-only. Without root: a filesystem per capsule, as below |
| XFS and others | Writes `image` to the settings file `guard`: from then on each capsule's files are kept in an ext4 filesystem of their own (`/var/lib/capsule/guarded/`), mounted while the capsule runs. Needs `mkfs.ext4`; without root, the helper |

`off` takes the `guard` setting away. A file already under fs-verity stays
under it until it is removed (`capsule prune`).

A line `verity` in the settings file `require` makes the host refuse a
capsule whose files the kernel does not hold.

### version

```
capsule version
```

## This host and the fleet

### doctor

```
capsule doctor [-json]
capsule doctor [-trust <pub>]... [-json] <dir>
```

Says whether this host is ready to run capsules. Each thing capsule needs of
a host is on a line of its own, marked `ok` or `NO`, and under a `NO` is what
to do about it and the page that says how. A second group lists what only
some capsules ask for (the helper, the mesh, volumes with a size, GPUs, a
fleet ledger), marked `--` where this host does not have it. It ends with
`ready` and status 0, or with `not ready` and status 1.

```
this host, for any capsule
  kernel           ok  6.8.0-163-generic
  cgroup v2        ok  mounted at /sys/fs/cgroup, with cpu, memory and pids
  seccomp          ok  the kernel filters system calls
  services         ok  systemd
  as               ok  an ordinary user, without root: in a user namespace
  user namespaces  NO  the host restricts user namespaces
                       to turn it: the AppArmor profile is missing: run the installer again
                       see: https://runcapsule.io/docs/install/#8-if-installation-goes-wrong
  own cgroup       ok  from this user's systemd session, with cpuset, cpu, io, memory, pids
  trusted keys     ok  1: iQRe+xBpm1u5NTPHTGFxhQAHyoEW3Mgbov3ORF6cP6E=
  host secret      ok  none yet: it is made the first time it is needed
  own rules        ok  none: it runs whatever a trusted key sealed

what only some capsules ask for
  helper             ok  answers this user: volumes with a size, and what /etc/capsule/latency allows
  mesh               ok  the wireguard module is there, and the kernel loads it when a tunnel is first made
  sized volumes      ok  mkfs.ext4 is installed (/usr/sbin/mkfs.ext4)
  encrypted volumes  ok  cryptsetup is installed (/usr/sbin/cryptsetup)
  gpus               --  this host has no NVIDIA driver loaded: a capsule that asks for gpus is refused
  ...

not ready: one thing stands in the way, marked NO above
```

With a capsule it says the same of the host, then goes through every check a
start makes of that capsule, as [`inspect -explain`](#inspect) does, and
through what the capsule asks for that a host may not have: its network, its
volumes, its limits and what it asks for under `latency`. It ends with
`ready: this host would run it`, or with `would refuse` and how many things
stand in the way.

It changes nothing: no host secret is made, no module is loaded and no file
is written. Two things can only be found out by trying them, whether this
user may make a user namespace and whether they are given a cgroup to manage,
and each is tried in a process that ends at once. Run it as the user who will
run the capsules: as root it says what root has, and of the host's other
users only what its settings allow.

| Option | Meaning |
|---|---|
| `-trust <pub>` | An extra trusted public key file, as for `run`. Repeatable |
| `-json` | The same as JSON: `ready`, and the lists `host` and `some`, or `host` and `capsule`. Each entry has `check`, `result` (`pass`, `fail`, `absent` or `unknown`), `detail`, and for what is not there `turn` and `see` |

### host

```
capsule host [-export | -secret | -gpus [-json] | -facts [-json]]
```

Prints this host's two ids: `id` (used in `policy.hosts` and for permits) and
`sign` (the key that signs its log, receipts and self-issued cards), and the
`level` of its keys. The first use creates the host's secret.

A host whose secret was made by 0.8.0 or later is level 5 (ML-KEM-1024 and
ML-DSA-87). An older host stays level 3 (ML-KEM-768 and ML-DSA-65) and keeps
its ids. Its level is part of its identity: to raise it, move its `host.key`
away and let a new secret be made, which makes it a new host. Capsules
encrypted for the old id, its encrypted volumes and its place in a tissue do
not follow.

| Option | Meaning |
|---|---|
| `-export` | Print the host file instead: the public keys someone needs to seal a capsule for this host or grant it a volume. Contains nothing secret |
| `-secret` | On a host of level 7 or 9: print the secret it shares with those who seal for it. **This one is secret.** Carry it by a way you trust and keep it readable by its owner only |
| `-for <name>` | With `-secret`: a secret that is that sealer's own. It can be withdrawn alone |
| `-gpus` | Print the graphics processors of this host instead: the driver's version, each GPU with its index, id and device file, whether a capsule can be held to a part of its memory and how much of it is promised, and what of the driver a capsule that asks for `gpus` is given. Starts nothing and makes no host secret. See [GPUs](GPU.md) |
| `-facts` | Print what this host says of itself in the fleet ledger instead: its capsule version and level, the machine's kernel, CPUs and memory, its GPUs, the ids of the keys it trusts, the seals it has revoked, what it requires (`outer`, `verity`) and its own rules (`policy.d`) |
| `-json` | With `-gpus`: the same as JSON, with every device file and library named. With `-facts`: what is published, without the signature |

A host with a ledger says these facts in it, signed with its own key, about
once a minute whenever it looks there anyway (`orders`, `tend`, `witness`),
under `hosts/<its id>`. Nothing in them is secret and nothing is about what
the host runs. They are what [`inspect -fleet`](#inspect) goes by, how a
[tissue](#tissue) knows which hosts have GPUs, and how whoever waits for an
order's answer can see whether the host is looking. Rules longer than 64 KB
together are not published: the host then says only that it has them. A
host's word is its own: whoever can write to the ledger can hide it or put
back an older one, but cannot make a host say anything.

A host whose settings folder has a file `facts` holding the word `off` says
nothing of itself. The fleet then cannot tell what it has: `inspect -fleet`
answers `cannot tell` for it, and a tissue gives it no cell that asks for
GPUs.

A host is level 7 if `CAPSULE_LEVEL=7` is set when its secret is first made
(for instance `CAPSULE_LEVEL=7 capsule host` on a new machine). It signs with
three signatures, and whoever wraps a key for it, to seal a capsule, grant a
volume or return an order's result, needs its shared secret: named with
`-shared`, or kept as `<name>.secret` in `shared.d/` of their settings folder.
A host of level 7 or 9 made by 0.15.0 or later has a secret of 512 bits and
shares one of 512 bits, and a key wrapped for it is wrapped 512 bits wide;
`capsule host` says so. Versions before 0.15.0 cannot seal for such a host.
A host made earlier keeps the 256-bit secret it has.

With `CAPSULE_LEVEL=9` the host is level 9: as level 7, and a key wrap for it
also takes a Classic McEliece exchange. Its host file then carries that key
(about 1.4 MB), and whoever wraps for it needs the host file too: given with
`-host`, or kept as `<name>.host` in `shared.d/`. The first command on such a
host takes a second or two, while the key is worked out; it is then kept in
`host.mceliece` beside the host's secret.

To withdraw a shared secret, put its name on a line of `shared.withdrawn` in
the host's settings folder (`-` for the unnamed one). Nothing sealed with it
opens on this host from then on.

### revoke

```
capsule revoke <dir>
capsule revoke -key <file> [-publish] <dir>
```

Stops one exact seal from running again. Without options, on this host only.

| Option | Meaning |
|---|---|
| `-key <file>` | Sign a revocation for every host, and print it. Save it into each host's `/etc/capsule/revoked.d/` as a `.json` file |
| `-publish` | With `-key`: put the revocation in the fleet ledger instead, where every host sees it at once |

### delegate

```
capsule delegate -key <file> -host <signing key id> <name>...
```

Prints a delegation letting a host issue its own mesh cards, and share its
load for fleet scaling, for the named capsules. Save it as
`/etc/capsule/delegation` on that host.

| Option | Meaning |
|---|---|
| `-key <file>` | A private key the other hosts trust. Required |
| `-host <id>` | The host's signing key id: the `sign` line of `capsule host`. Required |

### grant

```
capsule grant -key <file> -receptor <name> -of <cell> -to <cell> [-for <duration>]
```

Prints a grant letting one cell use a receptor that another offers with
`"grant": true`. Save it as a `.grant` file in `/etc/capsule/grants.d/` on
the host of the cell that calls. It is good from now for the given time,
counted in ticks, and then stops working by itself: new connections are
refused and ones it let in are closed.

| Option | Meaning |
|---|---|
| `-key <file>` | A private key the offering cell's host trusts. Required |
| `-receptor <name>` | The receptor's name. Required |
| `-of <cell>` | The cell that offers it. Required |
| `-to <cell>` | The cell that may use it. Required |
| `-for <duration>` | How long it lasts, such as `30m` or `24h`. Default `24h` |

### tick

```
capsule tick
```

Prints the current tick, and whether it came from the drand beacon (checked
by signature) or, when the beacon cannot be reached, from this host's clock.
In the second case it is never earlier than the last tick the beacon proved
on this host.

### card

```
capsule card -key <file> -name <name> -mesh-key <key> [-kem <key>] [-endpoint <ip:port>]
```

Prints one signed mesh card by hand, for hosts that have no delegation. Save
it in `/etc/capsule/peers.d/` as a `.card` file on each host that should know
the instance.

| Option | Meaning |
|---|---|
| `-key <file>` | A private key the hosts trust. Required |
| `-name <name>` | The capsule's name. Required |
| `-mesh-key <key>` | The instance's mesh key, from `capsule identity`. Required |
| `-kem <key>` | The instance's `kem` key, from `capsule identity`. Tunnels to it then also carry an ML-KEM secret (ML-KEM-1024 for an instance on a level 5 host), replaced hourly, so they resist quantum computers |
| `-endpoint <ip:port>` | Where the instance's tunnel listens. Leave out for a capsule that only makes connections |

### identity

```
capsule identity [-instance <label>] <name>
```

Prints the mesh key, address and kem key that a capsule of this name has on
this host.

| Option | Meaning |
|---|---|
| `-instance <label>` | For an instance started with `run -instance` |

### ledger init

```
capsule ledger init
```

Gives the store named in `/etc/capsule/ledger` its id, if it has none, and
records the id on this host in `/etc/capsule/ledger.id`. Run it once, on one
host, when a ledger is new. For a shared directory it is also the only
command that makes the directory.

Every other host records the id by itself the first time it uses the ledger.
From then on a host refuses a store that has no id or another one: a shared
directory that is not mounted, a bucket named wrongly, a server set up
afresh. Run on a host that has already used a ledger, `ledger init` does not
give an id to a store that lacks one; it says that this is not that ledger.
To move a fleet to a new ledger on purpose, remove `ledger.id` on each host
first.

### ledger check

```
capsule ledger [-writers N] [-rounds N] check
```

Tests whether the store named in `/etc/capsule/ledger` can be trusted with
fleet-wide run limits, by having several writers race to create the same
keys. It ends with a verdict, and removes what it wrote.

| Option | Meaning |
|---|---|
| `-writers N` | How many writers race for each key. Default 12 |
| `-rounds N` | How many keys to race for. Default 5 |

### publish

```
capsule publish -key <file> [-trust <pub>]... <dir>
```

Uploads a sealed capsule to the fleet's shared store and marks it as the
current release of its name.

A large capsule is sent without being read into memory. Its archive is made
beside the capsule, so that folder's disk needs room for a second copy while
it is sent. To an S3 store, a capsule over 256 MiB goes up in parts, and a
part that fails is sent again by itself.

| Option | Meaning |
|---|---|
| `-key <file>` | Signs the release. Hosts must trust this key to fetch it. Required |
| `-trust <pub>` | Trust this public key when checking the capsule before upload. Repeatable |

### fetch

```
capsule fetch [-o <dir>] [-trust <pub>]... <name>
```

Installs the current release of a capsule from the shared store, or replaces
an older one. It refuses a release not signed by a trusted key, one older
than this host has already fetched, and a capsule that does not match its
seal.

A download that breaks is taken up where it stopped, not from the start: the
same command asks the store for the rest, by itself for as long as each
attempt brings more, and again when it is next run. A download is given up
when nothing has arrived for two minutes, however long the whole takes.

| Option | Meaning |
|---|---|
| `-o <dir>` | Install here. Default `/var/lib/capsule/apps/<name>` |
| `-trust <pub>` | Trust this public key as well. Repeatable |

### witness

```
capsule witness
```

Publishes this host's log to the fleet ledger and co-signs the newest entry
of every other host. It reports, and exits with 1, if another host's
published record has been altered or removed since this host last saw it.
`capsule run` does the same after every run; use `witness` from a timer on
hosts that start capsules rarely.

### order

```
capsule order -key <file> -host <host file>... [-for 10m] [-wait 30s] [-o <file>] <action>
capsule order sign -key <file> <order file>
capsule order send [-wait 30s] <order file>
capsule order result [-wait 30s] <order file or id>
```

Signs an order and sends it through the fleet ledger to the hosts named.
Works on any machine that has the `ledger` setting, macOS included.

| Action | Does on each host |
|---|---|
| `fetch <name>` | Installs the current release |
| `run <name>` | Fetches if it can, then starts the capsule as a systemd service (without systemd, under a keeper process of capsule's) |
| `stop <name>` | Stops it |
| `resize <name> [memory=512M] [cpus=2] [pids=256]` | Changes a running capsule's limits |
| `revoke <seal id>` | Never runs that seal again |
| `ps` | Lists running capsules |
| `log [lines]` | The end of the host's signed record (default 20, at most 1000) |
| `metrics <name> [since=1h]` | How a capsule has done and what is unusual about it, as `capsule metrics` prints it |
| `exec <name> [instance=<label>] [timeout=30s] -- <command>...` | Runs a command inside a running capsule |

| Option | Meaning |
|---|---|
| `-key <file>` | The operator's private key. Required |
| `-host <host file>` | A host to carry it out, from `capsule host -export`. Repeatable |
| `-for <duration>` | How long the order stays good. Default 10m, at most 24h |
| `-wait <duration>` | Wait this long for the answers and print them |
| `-o <file>` | Write the order to a file instead of sending it, for others to `sign` |

A host that has not answered is listed as `no answer yet`. If the ledger
shows that the host has said nothing there, or has not looked for more than
three minutes, that is added, with where to look on the host: its timer is
then likely not running. A host says it is there whenever it looks for orders
(see [`host -facts`](#host)), from 0.24.0 on.

`result` exits with 1 if any host refused, failed or has not answered. The
answers can be read only on the machine that wrote the order.

### orders

```
capsule orders
```

On a host: looks once in the ledger for orders addressed to it, carries out
those signed by enough of the keys in `operators.d`, publishes a signed
answer to each, and exits. `capsule-orders.timer` runs it every 5 seconds;
on a host with OpenRC the service `capsule-orders` does.
`/etc/capsule/orders` sets how many operators must sign each action, one
`<action> <number>` or `<action> off` per line, `*` for the rest; `exec` is
off unless listed.

### tissue

```
capsule tissue -key <file> [-o <file>] <tissue.json>
capsule tissue sign -key <file> <signed file>
capsule tissue send <signed file>
capsule tissue status
```

Signs a tissue (which cells must be alive, how many, on which hosts) and
publishes it to the ledger. `-o` writes the signed file instead, for another
operator to `sign` before it is sent. `status` shows every host and every
slot: who holds it, at which term, on which release, and the beacon round of
the draw that decided it (`?` marks a draw made without the beacon). A slot
that nobody holds and no host can take is listed as `waiting`, with what
keeps each host from taking it.

A cell whose capsule asks for `gpus` goes only to a host that has said it has
them (see [`host -facts`](#host)): the right driver, enough GPUs, and, where
the capsule limits its GPU memory or wants GPUs to itself, enough left beside
the other cells the ledger shows on that host. No operator signs this for a
host, as `memory` and `cores` are signed. If no such host is alive the cell
waits, and is started when one is. Every host of the tissue needs 0.24.0 or
newer for this: an older one does not know the rule and may take such a cell,
fail to start it, and lose the slot again.

The file:

| Field | Meaning |
|---|---|
| `name` | The tissue's name |
| `lease` | Ticks a renewal lasts (default 10) |
| `budget` | `memory`, `cpus`: the most the whole tissue may commit |
| `cells.<name>` | `root`, `min`, `max`, `on`, `standby` (`warm`, `hot`), `takeover` (`fast`, `strict`), `step`, `detect`, `snapshot` |
| `hosts[]` | `file` (from `capsule host -export`), `labels`, `weight`, `memory`, `cpus`, `cores`, `nics`, `drain` |

### tend

```
capsule tend
```

On a host: one pass over the tissue. Says the host is alive, reads the
leases, and does this host's part: claims a slot it has won, renews the ones
it holds, keeps a standby ready, moves to a new release when it is its turn,
and stops what it no longer holds. `capsule-orders.timer` runs it every 5
seconds after `capsule orders`. It does nothing on a host with no operators,
no ledger or no tissue.

## Environment variables

| Variable | Effect |
|---|---|
| `CAPSULE_CONFIG` | Use this folder for settings instead of `/etc/capsule` (or `~/.config/capsule`) |
| `CAPSULE_DATA` | Use this folder for data instead of `/var/lib/capsule` (or `~/.local/share/capsule`) |
| `CAPSULE_RUN` | Use this folder for run state instead of `/run/capsule` |
| `CAPSULE_DRAND` | Comma-separated drand endpoints for `timelock` and ticks, instead of the public ones |
| `CAPSULE_CIPHER` | Who works capsule's own cipher (`seal -outer`). Not set: the Rust program `capsule-cipher` if it lies beside the capsule binary, is writable by its owner only and passes its own check; otherwise capsule's Go code. `off`: always the Go code. `require`: the program, or an error saying why it cannot be used. Both give the same bytes |
| `CAPSULE_LEVEL` | `5` (default), `7` or `9`: the level of a host whose secret is made while it is set, and of keys `keygen` makes (at `9`, level 7 keys). It changes nothing that exists |
| `CAPSULE_PSK_TICKS` | How many ticks a tunnel's post-quantum secret lasts before it is replaced. Default 1200 (an hour) |
| `CAPSULE_HELPER` | The helper's socket, instead of `/run/capsule-helper.sock`; `off` runs without it; `cgroup` takes a cgroup from it on a host without systemd and nothing else |
| `CAPSULE_LOG_MAX` | Size in bytes at which the log is set aside and a new file started. Default 64 MB |
| `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_SESSION_TOKEN` | Credentials for an `s3://` ledger |
| `VAULT_TOKEN` | Credentials for a `vault://` ledger |
| `ARTIFACTORY_TOKEN`, or `ARTIFACTORY_USER` and `ARTIFACTORY_PASSWORD` | Credentials for an `artifactory://` ledger |

Ledger credentials can instead go in `/etc/capsule/ledger.env` as
`NAME=value` lines; the environment wins if both are set.

## Files a command reads or writes in a capsule folder

| File | Written by | Read by |
|---|---|---|
| `capsule.json` | you, `init`, `build` | everything |
| `rootfs/` | you, `init`, `build` | `seal`, `run` |
| `capsule.seal` | `seal`, `build -key` | `run`, `verify`, `inspect`, `approve`, `permit`, `revoke`, `publish` |
| `rootfs.enc` | `seal` (when the policy has `hosts` or `timelock`) | `run` |
| `capsule.approvals` | `approve` | `run`, `inspect` |
| `capsule.permits` | `permit` | `run` |
