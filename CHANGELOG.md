# Changelog

## 0.25.0

*In candidate: 0.25.0 is not released yet, and no candidate of it has been made.*

The first hour. What a new user meets before anything runs: whether the host is ready, and why a capsule is refused.

### Added

- **`capsule doctor`: whether a host is ready, before anything is run** (#218). Each thing capsule needs of a host is on a line of its own: the kernel, cgroup v2, seccomp, user namespaces and what restricts them, a cgroup this user may manage, the keys the host trusts. Under one that is missing is what to do about it and the page that says how. A second group lists what only some capsules ask for: the helper, the mesh, volumes with a size, GPUs and their driver, the fleet ledger. `capsule doctor <dir>` says the same and then goes through one capsule: every check a start makes, as `inspect -explain` does, and what the capsule asks for that the host does not have. It ends with status 0 when the host is ready and 1 when it is not, `-json` gives it to a script, and both installers end by running it. It changes nothing: no host secret is made, no module is loaded, no file is written.
- **`capsule inspect -explain`: every check on a line of its own** (#220). A refusal names the first thing that is wrong, and a person who mends it meets the next. With `-explain`, `inspect` goes through every check a host makes, in the order a start makes them, and says under each one that does not hold what would turn it: whose approvals are missing and whose have lapsed, when a window opens, which key the host would have to trust. A capsule with three things wrong shows all three in one run. With `-fleet` the same is said under each host, from what that host said of itself in the ledger. `-json` gives it to a script. The lines explain and decide nothing: the decision is still the one a start makes.

## 0.24.0

A fleet that knows what its hosts have. A host says in the fleet ledger, signed with its own key, what a decision about it rests on: its capsule version, the keys it trusts, the seals it has revoked, its own rules and its GPUs. A tissue places a cell that asks for GPUs only on a host that has them (#121), and `capsule inspect -fleet` says before a release goes out which hosts would run it and why another would not (#174). An earlier statement about Debian is corrected: orders without root never needed `dbus-user-session` (#201).

New since the first candidate: a model sealed apart from the program that uses it, as a data capsule (#118); fetches and uploads of large capsules that go on where they broke (#119); a capsule that runs only while it is used (#122); and what the tools of an agent need: a time limit, secrets for one run, a tool server that runs each call in a sealed capsule, and a guide with an example and a recording (#175, #176, #177).

This release changes what the hosts of a fleet write to the ledger and how a tissue places cells, so it had candidates: 0.24.0-rc.1, and 0.24.0-rc.2 with everything planned for 0.24.0 and two security fixes. The second stood for less than a day, not the week a release that changes the runtime is meant to get: the release was brought forward so that the security fixes are in a release and not only in a candidate.

**After upgrading a fleet, run `capsule ledger init` once on one host.** Until then every host refuses the fleet's ledger: capsules marked `fleet` do not run, and the others run with a warning. See *Security* below.

**Upgrade every host of a tissue before giving it a cell that asks for GPUs:** placement by GPUs (#121) is a rule each host applies, and a host older than 0.24.0 does not know it. Such a host may take the cell, cannot start it, and loses the slot again. Tissues without GPU cells are placed as before.

### Added

- **A host says what it has, signed, in the fleet ledger** (#121, #174). About once a minute, whenever it looks at the ledger anyway (`orders`, `tend`, `witness`), a host writes under `hosts/<its id>`: its capsule version and level, the machine's kernel, CPUs and memory, its GPUs with the driver's version and the memory a capsule can be held to a part of, the ids of the keys it trusts, the seals it has revoked, what it requires (`outer`, `verity`) and its own rules (`policy.d`; rules longer than 64 KB together are named as left out). Nothing in it is secret and nothing is about what the host runs. `capsule host -facts` prints it, with `-json` as data. It is signed with the host's own key and read only against the key the host is known by, so whoever can write to the ledger can hide a host's word or put back an older one, and cannot make it say anything. A host without a ledger says it to nobody.
- **A tissue places a GPU cell on a host that has the GPUs** (#121). A cell whose capsule asks for `gpus` goes only to a host that has said it has them: enough GPUs, a driver new enough for `gpus.driver`, memory that can be limited for `gpus.memory`. For capsules that want a GPU to themselves or a part of its memory, the cells the ledger already shows on a host are laid out first, as the host would lay them out, and the cell gets what is left. A standby is chosen among the same hosts. When no such host is alive the cell waits and is started when one is; it is no longer handed to a host that refuses it. Nothing is signed for a host by an operator here, as `memory` and `cores` are: a host that names GPUs it has not wins a slot, cannot start the cell and loses the slot. `capsule tissue` warns when a tissue is published with a GPU cell and no host that has said it has the GPUs.
- **`capsule tissue status` says why a slot is waiting**: a slot that nobody holds and no host can take is listed with what keeps each host from taking it (silent, being drained, lacks a label, what it offers is taken up, has no GPU, has not said what GPUs it has).
- **Data capsules: a model sealed apart from the program** (#118). A capsule of `"kind": "data"` holds only files and has no command. It is sealed, verified, approved, revoked, published and fetched like any capsule, and never run. A host is given it once with `capsule data add <dir>`, which checks the seal and keeps the files in the host's store; a program names it in its manifest, `"data": [{"name": ..., "path": ..., "seal": ..., "signer": ...}]`, and finds the files read-only at that path. At every start the host checks the data capsule as it checks the program (a trusted signer, not revoked, its own `not_before`, `expires` and `approvals`, and the stored files against the seal), and a start whose data fails any of it is refused and logged. The files are on the host once for every program that names them. `seal` names one exact data capsule; `signer` alone means the one of that name the host was given last, so a newer model reaches a program without sealing the program again. The log entry of a run names the data it ran with, by seal: that is the record of which model answered. A host that starts a capsule for an order or a tissue fetches the data it names from the ledger. `capsule data ls` and `capsule data rm`; `capsule prune` keeps the files of data the host holds, and of data a running capsule still has. `capsule inspect` shows the data a capsule names and whether this host holds it, and describes a data capsule as one.
- **A capsule for an agent's tools** (#175). Three things a capsule lacked for running what an agent writes. **A time limit**: `"limits": {"time": "10m"}`, sealed with the rest; a run that is not over by then is ended with everything it started, `run` exits with status 124, and the log's exit entry says `ended: time limit 10m`. **Secrets for one run**: the manifest names them (`"secrets": ["API_TOKEN"]`) and `capsule run -secret API_TOKEN=<file>`, or `-secret API_TOKEN` for the command's own environment variable, hands one in as `/run/secrets/API_TOKEN`: in memory inside the capsule, readable by its user only, not in its environment, not in any file of the host, in the log by name only, and gone when the run ends. One the manifest does not name is refused. **What a run was given**: with `-receipt`, the digest of the capsule's input is recorded beside that of its output. And a starting point: `capsule init -agent <dir>` writes a manifest whose command is a shell that runs what it is given on its input in `/workspace`, a volume that is kept, with no network, limits set and a time limit of ten minutes. `inspect` shows the time limit and the secrets. `test/agent.sh` checks it, as root and without.
- **`capsule mcp`: a tool server that runs an agent's code in a sealed capsule** (#176). `capsule mcp <dir>` speaks the Model Context Protocol on its standard input and output and offers one tool, `run`: the agent gives it input, the sealed capsule is run once with that input, and the agent gets back what it printed, its exit status, the digests of input and output and the number of the entry in the host's signed log. An agent framework or a coding assistant starts it as it starts any tool server and needs to know nothing of capsule. It is a child of whatever started it, listens on nothing and ends when its input is closed. Each call is a `capsule run` of its own, so seal, trust, policy and revocation are checked every time. The capsule must have `limits.time`; a call past it is ended and the agent is told. `-max-output` (default 64K) limits what one call returns, `-secret` hands a secret the manifest names to each call, and nothing else of the server's environment reaches the capsule. The workspace is kept between calls and sessions until `capsule volumes -rm` removes it. Run with the official Python client of the protocol (`mcp` 2.4.1) on Ubuntu 26.04, and by `test/mcp.sh` as root and without.
- **A guide, an example and a recording for an agent's tool** (#177). [docs/AGENT.md](docs/AGENT.md) takes one tool from a file to an agent that uses it: the manifest, a call by hand, the tool server, what the code in it cannot do, a key for one run, what the log holds, and what capsule does not do here. `examples/agent-tool` is that tool, Python that runs the program it is sent, with `agent.py`, the agent's side in Python's standard library alone. `demo/agent.sh` runs all of it, and [the demo page](https://runcapsule.io/demo/#agent) has the recording: three programs run, the network, a file of the host and a write outside the workspace are refused, a loop is ended at ten seconds, the signed log shows each call, and a tool changed after sealing is refused. `test/examples.sh` checks the same answers.
- **A page on the site for each use** (#215): [AI workloads on GPUs](https://runcapsule.io/gpu-ai-workloads/), [machines with no network](https://runcapsule.io/air-gapped/), [knowing what runs](https://runcapsule.io/signed-deployments/) and [an agent's code](https://runcapsule.io/agent-tools/), in every language of the site. Each says what was run and on what, and ends with what is not claimed. The project page links to them.
- **`test/offline.sh`** (#215): what capsule does on a machine with no network, run as root in a network namespace with nothing in it. A capsule is sealed, carried as an archive and run; it is refused when changed on the way, by a host that does not trust the key, past its date, without its approvals and without its permit; one sealed for a host is unreadable on the way and opened by that host alone; a folder serves as the store; a revocation notice carried in stops a capsule; a receipt carried out verifies. It needs root, so the same without root is not checked.
- **A capsule that runs only while it is used** (#122). With `scale.min` 0 and the new `scale.idle`, nothing runs until a connection comes to the capsule's published port. That connection starts a replica and is held until the program answers, for up to five minutes; connections that arrive meanwhile wait for the same replica. When no connection has been open, and none has come or gone, for the `idle` time, every replica stops. Meanwhile the `capsule run` process holds the port, in about 4 MB. Where systemd holds it instead (a socket unit of the service's name), `capsule run` uses that socket and ends itself when the capsule goes idle, so nothing of capsule's runs until systemd starts it at the next connection. Measured on Debian 12: the first answer from nothing running came after about 0.3 s, also with a 4 GB model mounted, and after 11 s for a program that first reads those 4 GB. `test/idle.sh` checks it, as root and without. [docs/SCALING.md](docs/SCALING.md) has the settings, the socket unit and a table of what runs while nothing does.
- **Large capsules: a fetch that breaks goes on where it stopped** (#119). A download from the fleet's store (a folder, S3, Artifactory) keeps what it has and asks for the rest, by itself as long as each attempt brings more and again the next time `fetch` or an order asks for the same release. What is left of another release's download is removed. A download no longer has thirty minutes for the whole: it is given up when nothing has arrived for two minutes. To S3 a capsule over 256 MiB is sent in parts of 64 MiB (larger where there would be more than 9000), a failed part is sent again up to four times, and an upload that fails is withdrawn so that no parts are left to pay for. `publish` makes its archive beside the capsule and not in `/tmp`, which on many systems is memory, and neither `publish` nor the store reads a whole file into memory any more. The fetched archive is removed once its files are out, so a capsule is not on the disk twice while it is checked. Measured at 10 GB and 50 GB: see *What capsule itself costs* in the README.
- **`capsule inspect -fleet`: would this fleet run it?** (#174). `capsule inspect -fleet tissue <dir>`, or `-fleet <host file>` once for each host, prints a line for each host: `would run it`, `would refuse:` with the reason, or `cannot tell:`. The checks are a host's own (the signer's key, revocations on the host and in the ledger, the host's rules, the policy's window read on the host's clock, the host list, approvals, permits, fleet-wide runs, `-outer` where the host requires it, GPUs), each made with what that host said of itself, so the machine it is run on needs the ledger and nothing else. `-json` gives the same as data, and the exit status is 0 only if every host would run it, so it can stand in a pipeline before `publish`. It is a forecast and says so: the host's own check at the start stays the only one that counts, and what is in use on a host at the moment is not reckoned with.
- **`inspect -fleet -max-age <duration>`** (#216): how old what a host said of itself may be before a forecast stops going by it. A pipeline could read the printed age but not act on it; with `-max-age 2m`, a host whose word is older answers `cannot tell`, and the exit status is not 0. `-json` gives each host's `age` in seconds. Without the option, as before.
- **`capsule inspect -against <older dir>`: what a release changes** (#174). Every field of the manifest that differs from the older release's, the limits and the policy part by part, and a list (approvers, hosts, peers) as what was added and what was removed. With `-json` as data.
- **`capsule inspect` says when "would run it" ends** (#174): a line `until` with the first moment the host no longer would, and what ends then: the policy's window closing, an approval lapsing that the capsule cannot do without, or the last of the host's permits. With `-fleet` it is said for each host.
- **`test/placement.sh`** (#121, #174): one machine plays three hosts that share a ledger, one of them with two stand-in GPUs. It checks what a host says of itself, that the GPU cell runs on the host with the GPUs and waits when that host is gone, what `status` says of the waiting, that `inspect -fleet` says of each host what the host says of itself, and `inspect -against`.

### Security

Two faults reported privately by [@jansytzeh](https://github.com/jansytzeh). Both are in 0.23.0 and earlier; the fix is this version.

- **A store that is not the fleet's ledger is no longer taken for it** ([GHSA-mp64-qmpp-m42p](https://github.com/efops/capsule/security/advisories/GHSA-mp64-qmpp-m42p)). With a ledger in a shared folder, a host on which the folder was not mounted made a new, empty ledger in the same place and believed it: a capsule revoked for the whole fleet ran there, and so did one whose fleet-wide `max_runs` were used up. A ledger now has an id, given once by the new `capsule ledger init`; each host records it the first time it uses the ledger and refuses a store without an id or with another one. Nothing but `ledger init` makes a ledger's folder. This holds for every kind of store, so a bucket named wrongly or a server set up afresh is refused the same way.
- **A clock set back stays refused** ([GHSA-q45m-w33m-r522](https://github.com/efops/capsule/security/advisories/GHSA-q45m-w33m-r522)). A host whose clock is behind its own log refuses a capsule with `expires` or `not_before`. The refusal was itself written to the log with the wrong time, and the next attempt was measured against that entry, so the second attempt ran an expired capsule. The log now carries the latest time it has seen: an entry written by a clock that reads earlier holds that time in a new field, `latest`, signed with the rest, and the check goes by it.

**Run `capsule ledger init` once on one host after upgrading a fleet.** A ledger from before this version has no id, and until it has one every host refuses it: capsules marked `fleet` do not run, and the others run with a warning. The command gives the existing ledger its id and changes nothing else in it.

A log written from this version on is read by this version and later ones. An entry with `latest`, which is only written while a clock is behind, does not verify with an older capsule.

### Changed

- **Said when something is not checked.** `capsule seal -host` on a manifest without `policy.hosts` is now an error: it sealed as usual, and the capsule was neither encrypted nor held to that host. `capsule approve` refuses a key that is not one of the capsule's approvers, and any key when the capsule asks for no approvals: it printed `approved` and the approval never counted. After an approval it prints how many of the required ones the capsule has. `capsule seal` warns when the manifest sets no limit on memory or on the number of processes, and `inspect` says so. `capsule log` says that entries removed from the end are not something the chain can show, and the guide explains what does show it.
- **`capsule inspect` names the signer by its key id**, as `capsule keygen` prints it, in place of the whole public key.

- **A run started with a bare environment finds the user's systemd** (#176). A program that starts capsule may hand it an environment stripped to a few names, as agent frameworks do for their tool servers, and cron does. Without `XDG_RUNTIME_DIR`, `capsule run` without root failed with systemd's "Failed to connect to user scope bus", and `capsule ps` looked for run state under `/tmp`. Where the variable is missing and `/run/user/<uid>` is there and is the user's alone, capsule now uses it. Found by running the tool server under a real client.
- **`no answer yet` says more when the ledger shows why** (#201). A host says it is there whenever it looks for orders. `capsule order result` adds to `no answer yet` that the host has said nothing in the ledger, or when it last looked if that is more than three minutes ago, and where to look on the host: its timer is then likely not running.
- **The installer and the Debian package no longer bring `dbus-user-session`**, and the install guide no longer asks for it (#201): capsule does not use it. See *Fixed*.
- **A unit that could not be started without root says what to do** (#201). When the user's own systemd cannot be reached from where `capsule orders` was run, the answer to the order and the host's record now say so in plain words, and name the timer that is meant to run it, after systemd's own message.

### Fixed

- **A release that cannot start is held back on a host of level 7 or 9 too.** A tissue, and an order to start a capsule, took a program for up when its instance had been there for a moment. That moment counted from before the run's record was signed, which takes seconds with the keys of a level 9 host, so a release whose program could not start counted as up there: it replaced the working release on every slot and was not held back. The moment now counts from when the program itself is let go. Found by the level 7 and level 9 passes of the candidate's tests.
- **`capsule inspect` gives the answer `run` gives for a capsule with no runs left.** It said `this host would run it` for a capsule that had used its `max_runs` or its permits, or whose fleet-wide runs were taken, because it did not look at the count. It now does, and counts nothing by asking.

- **The scaler no longer names a "100% target" for a capsule scaled by GPU** (#197). With `scale.gpu` the load is given as a percent of the target, and the message said "load at 141% of the target …, above the 100% target", as if a target of 100% had been set. It now says "above it" and "well below it". With `scale.cpu` alone the message names the target that was set, as before.
- **Orders without root never needed `dbus-user-session`: the test did** (#201). 0.23.0 said that on Debian 12 an order without root got no answer without that package. That was wrong about capsule. `test/order.sh` stood in for the timer with `systemd-run --user --wait`, and waiting that way needs the user's D-Bus session; capsule starts its units without waiting and does not. On a Debian 12 cloud image without the package, orders and the tissue without root work from the installed timer, and the test now starts `capsule orders` as capsule does. One thing stays as it was, with the package or without: `capsule orders` run by hand from a login shell obeys every order but `exec`, which it refuses with the reason, because a process cannot be put into a capsule's cgroup from outside the user's systemd.
- **`test/mesh.sh` waits for both instances, not for two seconds** (#200). It started two instances, slept two seconds and counted how many twelve connections reached; on a slow start all twelve reached the first, which failed one run in the tests of 0.23.0. It now waits, with a limit, until both are running and both have answered, and counts after that. Nothing in capsule was at fault.

### Tested on

The files tested are the files of this release: the archives the Release workflow built and attested, taken from the draft.

Every suite, as root and without root, on Debian 12, Ubuntu 22.04, 24.04 and 26.04, Rocky Linux 9, Fedora 43, openSUSE Leap 15.6, Alpine 3.23 (OpenRC) and Arch Linux (x86-64): 46 runs of a suite on each. A second time with all keys and hosts at level 7 on Rocky Linux 9, and with every host at level 9 on Ubuntu 22.04. Of these 506 runs, four failed, and each passed when repeated. None was a fault of capsule; the tests are to be mended (#245).

- On Ubuntu 24.04, the Python web example did not answer within the 20 seconds its test allows, once without root. Measured over 30 starts there, the example answers after 6 seconds, and after 10 to 11 on a first start, so a busy machine can miss the limit. Run again eight times, the test passed eight times; in five more runs after a run as root, it failed once more, as root.
- On openSUSE Leap 15.6, an operator who waits for an answer with `order -wait 20s` got none in time, once without root. Run again six times, it passed six times.
- On Alpine 3.23, the build of an example could not look up api.github.com, once. Run again, it passed.
- On Ubuntu 26.04, the test that changes one byte of a stored model wrote an `X` over a random byte that already was one, which happens once in 256 runs, so nothing had changed and the model was rightly given. With a byte that is another one each time, 40 runs of 40 refused the model.

The three files of the release were checked against `SHA256SUMS` and with `gh attestation verify`. The arm64 archive was built and attested, and not run in these tests.

The GPU suites on real GPUs were not run for this release; what was run on real GPUs is said under 0.23.0.

### Known issues and limits

- **The tool server: what it is not** (#176). It offers one tool, and its calls run one at a time. It speaks the revisions of the protocol that open with a handshake (2024-11-05, 2025-03-26, 2025-06-18) and answers a newer client with 2025-06-18; the 2026-07-28 revision's way of naming the version in each request is not implemented. It was run with one real client, the protocol's official Python library, and with no agent product. capsule limits what the code an agent writes can do; it does not judge what the agent is asked to do, and what a call returns to the agent is whatever the capsule printed.
- **Secrets and the time limit: what they do not do** (#175). A secret is kept out of swap only where the kernel can promise that for memory of this kind (Linux 6.4 and later); on an older kernel it may be written to swap like the rest of the capsule's memory. A capsule that is handed a secret can read it, and one with `egress` can send it where its egress reaches: name secrets only in capsules whose programs you would give them to. Secrets are for `capsule run`; a capsule started by an order or as a tissue's cell is handed none. The time limit counts from the moment the program starts and ends the run whatever it is doing; it is not a limit on CPU time. A host older than 0.24.0 refuses a manifest that has `limits.time` or `secrets`, and does not verify a log that has the new entries.
- **Starting on the first connection: one host, and by connections only** (#122). `idle` cannot be combined with `fleet`, and a tissue does not take its cells to zero. Idleness is judged by connections to the published port: a capsule reached over the mesh, or one that works with no connection open, would be stopped under its work, so do not give it `idle`. capsule holds a waiting connection without reading it, so a caller that gives up is noticed only when the replica answers. The cold start was measured with a stand-in program and a 4 GB file, not with a real model on a GPU. A host older than 0.24.0 refuses a manifest that has `idle`.
- **Large capsules: what was and was not measured** (#119). The figures for 10 GB and 50 GB come from one virtual machine with a folder as the fleet's store, and 10 GB was also sent to and fetched from an S3-compatible server on that machine; nothing of that size was sent over a real network or to a cloud's own S3. Sending in parts and resuming were run against that S3-compatible server; for Artifactory, resuming is checked only against the stand-in the unit tests use. `publish` writes the capsule twice, as an archive beside it and then to the store, so it needs room for a second copy and takes about as long as two copies. A download is resumed only by the host that began it and only for the same release.
- **Placement by GPUs was not run on a fleet of machines with real GPUs** (#121). `test/placement.sh` plays three hosts on one machine, and the GPUs of one are stand-ins, as in `test/gpu.sh`. What a real host says of its real GPUs (`capsule host -facts`) rests on the same reading of the driver that `test/gpu-real.sh` checked for 0.23.0.
- **Placement knows the fleet's own cells only** (#121). It counts what the ledger shows on a host. A GPU that another program on the host keeps busy, or GPU memory held by a capsule started by hand, it does not see: the host then refuses the cell at the start and the slot goes to another host.
- **Every host of a tissue needs 0.24.0 for placement by GPUs** (#121): an older host does not know the rule, may take a GPU cell, cannot start it, and loses the slot again.
- **A data capsule is not encrypted** (#118): it cannot be sealed for particular hosts, so a model that must stay secret at rest still has to be sealed with its program. On a host with `require: verity`, data is taken only where the store's own filesystem has fs-verity; the filesystems capsule makes for single capsules where it has not are not made for data yet. The host's own rules (`policy.d`) are not applied to data capsules. A host older than 0.24.0 refuses a manifest that has `kind` or `data`, as it refuses any field it does not know, and does not accept a log whose entries name data.
- **`inspect -fleet` is a forecast** (#174). It goes by what each host last said of itself, up to a minute old or older if the host has stopped looking, and does not reckon with what is in use on a host at the moment or with whether the devices, interfaces and volumes a capsule names are there, or the data it names is held there. For a host older than 0.24.0, or one that has turned its facts off, the answer is `cannot tell`.
- **What a host says of itself can be read by whoever can read the ledger**: the ids of the keys it trusts, the seals it has revoked and the text of its own rules among it. None of it is secret by capsule's design, but a rule file may say more than its author meant to share; a file `facts` holding `off` in the settings folder keeps a host silent.
- **Whoever can write to the ledger can hide what a host said or put back an older statement**, though not forge one. A hidden host gets no GPU cell; an older statement can make a forecast wrong, and the host's own check at the start still decides.
- **`capsule orders` run by hand from a login shell refuses `exec` orders** without root (#201), with the reason; the installed timer does not have this limit.
- **A candidate does not install over a package**: it is installed by name with the installer, on a host that does not have capsule as a package.
- The known issues of 0.18.0 to 0.23.0 stand.

## 0.23.0

GPUs, and a site in nine languages. A capsule can compute on the host's NVIDIA GPUs when its manifest asks for them (#114): the request is sealed, a GPU can be a capsule's own (#116), the oldest driver can be named (#182), GPU use shows per capsule in `capsule metrics` and on the dashboard (#115), a capsule can be held to a part of a GPU's memory where the host's kernel keeps that (#191), and `scale` can follow the GPU (#120), with an example that serves a language model (#117). With `seal -outer`, a standard hash now sees an archive before capsule's own cipher does (#139). The project page and the documentation are in eight more languages (#143, #147), and the site has search, a choice of light or dark, a privacy page, a blog and pages of versions, contact and for companies.

This release changes how capsules run, so it had candidates: 0.23.0-rc.1, and 0.23.0-rc.2 when the limit on GPU memory (#191) and scaling by GPU (#120) were added. The second stood for one day, not the week a release that changes the runtime is meant to get.

**Upgrade hosts before sealing for them with `-outer`:** a capsule sealed with `-outer` by 0.23.0 does not open on an earlier release (#139). Without `-outer` nothing changes.

### Added

- **GPUs in the manifest** (#114). `"gpus": {"count": 1}`, `{"all": true}` or `{"ids": ["0", "GPU-..."]}` gives a capsule the host's NVIDIA graphics processors to compute on. It is given the device files of the GPUs it asked for and no others, and the host driver's own libraries, read-only, in `/usr/lib/capsule-gpu`, so one sealed capsule runs on hosts with different driver versions. The request is sealed: a release cannot take a GPU it was not signed for, and a host that cannot give what was sealed refuses and logs why. With root and without, with nothing of the maker's to install beside the driver. `capsule host -gpus` shows what a host has; `capsule inspect` says whether this host could run a release that asks. [docs/GPU.md](docs/GPU.md).
- **The oldest driver a GPU capsule works with** (#182): `"gpus": {"count": 1, "driver": "580"}`. The CUDA runtime is sealed in the capsule and the driver is the host's, and a runtime finds no GPU under a driver older than it was made for. A host with an older driver now refuses such a capsule before it starts, naming both versions, and `capsule inspect` says so beforehand.
- **A model served on a GPU, as an example, a guide section and a recording** (#117). `examples/gpu-llm` builds a capsule that holds a language model of 1.7 billion parameters, PyTorch and a small HTTP server, sealed with one GPU; `demo/gpu.sh` builds it, asks it questions, changes one byte of its weights and shows the refusal. [The guide](docs/GUIDE.md#a-model-on-a-gpu) walks through it, and [the demo page](https://runcapsule.io/demo/#gpu) has the recording, made without root on Red Hat Enterprise Linux 9.5 with an RTX 5090, and a chooser that shows what each kind of host answers to each kind of request.
- **A GPU of a capsule's own** (#116): `"gpus": {"count": 1, "own": true}`. The GPUs are given to no other capsule for as long as this one runs, as `latency.cores` does for processors. With `count`, a capsule is given the first GPUs it can have: one that wants its own passes over every GPU a capsule is using, and an ordinary one passes over those that are another's own; a capsule that names a GPU it cannot have is refused, with the reason, in the log. The mark is a lock the kernel keeps on the GPU's device file, so it is the same with root and without, and is gone when the capsule is. It is kept among capsules: a program on the host outside capsule can still open the GPU. A share of a GPU's time cannot be held for a capsule, and [docs/GPU.md](docs/GPU.md) says so as a limit; for its memory there is the limit below (#191).
- **GPU use for each capsule, in `capsule metrics` and on the dashboard** (#115). A capsule that was given GPUs has the share of GPU time its processes took and the GPU memory they hold written with its other figures: `capsule metrics` shows `GPU AVG`, `GPU MAX`, `GMEM AVG` and `GMEM MAX` (`gpus`, `gpu_avg`, `gpu_max`, `gpu_mem_avg` and `gpu_mem_max` with `-json`), the dashboard a column and two charts, and GPU time or memory far from the capsule's own usual is noted as `gpu-unusual` or `gpu-memory-unusual`. The figures are the driver's, asked of the host's `nvidia-smi` for the capsule's own processes, so two capsules on one GPU each show their own share; with root and without. `scale` can follow the GPU's time: see below (#120).
- **A limit on the GPU memory a capsule may take** (#191): `"gpus": {"count": 1, "memory": "8G"}`. The capsule can hold at most that much on each GPU it is given, so capsules can share a GPU and none can take the memory another counts on. The limit is kept by the kernel, as `limits.memory` is, through the cgroup controller for device memory that Linux has from 6.14 (`dmem`): a program that asks for more is told the GPU is out of memory, and goes on running. A host that cannot keep the limit, because its kernel is older, its driver does not take part (for NVIDIA it takes driver 620) or the controller was not handed down to the user, refuses the capsule with the reason; it is never run without. Without root, the capsule helper hands the controller down. capsule counts what each GPU has promised: with `count` a capsule goes to the GPUs with the most memory left, and one that does not fit is refused. `capsule host -gpus` says whether a host can limit GPU memory and how much is promised, and `capsule inspect` whether it would run the release now. GPU time cannot be limited, and unified memory (`cudaMallocManaged`) is not counted by NVIDIA's driver: [docs/GPU.md](docs/GPU.md#a-limit-on-gpu-memory) says what that leaves open. Tried on an NVIDIA L4 with Linux 7.0 and driver 620.70.10, with root and without.
- **`scale` can follow the GPU** (#120): `"scale": {"min": 1, "max": 4, "gpu": 70}`, for a capsule that asks for `gpus`. A replica is added while the capsule's replicas keep a GPU busier than that percent of the time, and removed when they are well below it; with `cpu` set too, the one nearer its target decides. The new replica goes to the GPU with the fewest replicas of the capsule, only where its GPU memory limit still fits, and never to a GPU that is itself busier than the target, where it would compute nothing more: on a host whose GPUs are all busy the count stays and the autoscaler says why. In a fleet such a host counts as full and the next replica goes to another. The measure is the driver's, read from the host's `nvidia-smi`, for the capsule's own processes. Scaling by the number of waiting connections, which #120 also named, is not in this. Checked with a stand-in for the driver; not yet under a real load on real GPUs. [docs/SCALING.md](docs/SCALING.md).
- **Pictures of what runs in a capsule, on the project page** (#187): a section that goes through four kinds of work, an agent, a model on a GPU, services that talk to each other and a job under conditions, each with a short text and an animated picture drawn with capsule's own field names and messages. It moves on by itself while it is in view, and stops for a reader who picks one, who asks for less motion or who has paused the animations; without scripts all four are shown. It shows what is there today, and says that a tool server for agents is not.
- **A capsule with a GPU in the dashboard demo** (#186): the recording behind [the demo page's dashboard](https://runcapsule.io/demo/#dashboard) has an eleventh capsule, `llm`, recorded on a host with an RTX 5090 while it answered questions with a language model, so the GPU column and the GPU and GPU memory charts can be seen there. `test/demo/dashboard-add.py` adds a capsule recorded elsewhere to the recording.
- **The project page, the documentation and the README in eight more languages** (#143, #147): Russian, Simplified Chinese, Turkish, French, Brazilian Portuguese, Spanish, German and Italian, at `runcapsule.io/ru/`, `/zh/`, `/tr/`, `/fr/`, `/pt/`, `/es/`, `/de/` and `/it/`, and in `docs/i18n/`. Translated are the project page, the guide, the installation page, the command reference, the pages on scaling and GPUs, the design reference, the cipher's description, the security policy, the three topic pages, the demo page, the accessibility statement and the "not found" page. Every page has the language menu, which leads to the same page in the other language, and the links of a translated page stay in its language. Nobody is sent to a language by their browser; there is a menu. All of it is made by `tools/site/i18n.py` and `tools/site/build.py` out of the English texts, one paragraph at a time. A text that changes in English is shown in English until it is translated again, and the tests say which those are, so a translation cannot go on saying what the English no longer says; a translation that changes a command, a link, a figure or a table is refused. The changelog, the page on releasing and capsule's own messages stay in English, and the pages say so.
- **A privacy page, and a site that loads nothing from other companies** (#149). [runcapsule.io/privacy/](https://runcapsule.io/privacy/), from [PRIVACY.md](PRIVACY.md), in every language and linked from every footer: the site sets no cookies and has no analytics, so it has no consent banner; two preferences are kept in the browser's own storage and sent nowhere; the host, GitHub Pages, sees a visitor's address as any web server does and the author sees none of it; capsule itself has no telemetry and no check for updates. To make the page true, the Product Hunt badge on the project page is now a link, and the design reference on the site leaves out the README's badges: opening a page used to send the visitor's address to Product Hunt, GitHub and shields.io. `python3 tools/site/build.py check`, which the tests run, fails if a page loads a picture, script, style or frame from another server.
- **Search on every page of the site** (#151): a lens in the header, or `/`, or Ctrl-K. It looks through every section of the documentation, the project page's questions and the changelog, in the page's language, and leads to the section that matched. A match in a heading counts for more than one in the text and a whole word for more than a part, accents are ignored, and a word that stands nowhere is replaced by the nearest that does (`timelok` finds `timelock`). The index is built with the site and searched in the browser: what is typed is sent nowhere, and nothing is loaded from another server.
- **Light or dark, by choice** (#152): a button in the header goes from the system's setting, which stays the default, to light, to dark. The choice is kept in the browser's storage and applied before the page is drawn.
- **Code that copies itself, and the next page** (#153): each block of code in the documentation has a button that copies it, and each documentation page ends with links to the page before and after it.
- **A page of versions** (#154): [runcapsule.io/versions/](https://runcapsule.io/versions/) lists every release, newest first, with the day it was tagged, its summary, the headlines of what it added, changed and fixed, and links to its full notes and its downloads. It is made from this changelog when the site is built, so it cannot fall behind it. The documentation stays that of the current version.
- **A contact page** (#156): [runcapsule.io/contact/](https://runcapsule.io/contact/), from [CONTACT.md](CONTACT.md), in every language and in every footer, says where each kind of question goes: issues, the private report form for vulnerabilities, Discussions, and corrections to translations. For business, licensing, the press and anything that should not be public it gives an address, info@runcapsule.io (#162), which the privacy page gives too. It has no form: the site collects nothing.
- **A page for companies** (#164): [runcapsule.io/companies/](https://runcapsule.io/companies/), from [COMPANIES.md](COMPANIES.md), in every language and in every footer. It says that using capsule inside a company needs no agreement, and what a company can ask its author for beyond that: a licence for a use the public one does not allow, paid support, and sponsorship of an audit, a distribution or a feature. It names no prices and has no form; it ends in the contact address. The contact page and the README's licence section lead to it.
- **The whole documentation in one file for language models** (#166): [runcapsule.io/llms-full.txt](https://runcapsule.io/llms-full.txt) is `llms.txt` followed by every documentation source as plain text, made when the site is built. `llms.txt` now also lists the blog, the versions page, the page for companies, contact and privacy, names the author and the contact address, and says what capsule is not to be confused with: systemd's capsules and the other programs of that name.
- **`test/gpu-real-scale.sh`** (#195): scaling by GPU under a real load, on a host with two NVIDIA GPUs or more. An inference service in PyTorch answers behind a published port, clients ask it as fast as it answers, and another capsule keeps one GPU busy. It checks that the service does not grow because of that capsule or onto its GPU, grows onto the GPU once it is free and answers more, adds no replica when every GPU is busy, goes back to one when the load stops, and fails no request meanwhile, with root and without.
- **`test/gpu-real.sh`** (#114): on a host with an NVIDIA GPU, it builds a root filesystem with PyTorch, seals it with `gpus`, and checks that the program computes on the GPU and on nothing it was not given, with root and without, and that every refusal holds on real hardware. On a host with several GPUs it also checks that a capsule gets the one it names, by index or by id, and that one asking for all computes on each. `test/gpu.sh` still checks capsule's own part on hosts without a GPU.
- **A site that moves and answers** (#170), in its own look: on the project page and the demo page a section rises into view as it is scrolled to; cards, buttons, menu links and the logo answer the pointer; a line at the top of every page shows how far it has been read. The project page shows the package managers as tabs (apt, dnf, zypper, apk, and now pacman and Nix), each with a button that copies its commands, in place of a folded list. None of it moves for someone who asks for less motion or has paused the animations, and the rising sections and the line need a browser that can tie an animation to the scroll: elsewhere the page is simply still.
- **A blog** (#155): [runcapsule.io/blog/](https://runcapsule.io/blog/), with an [Atom feed](https://runcapsule.io/blog/feed.xml), built from the Markdown files in `tools/site/blog`, in English. It opens with three articles: what a host checks before it runs anything, what fs-verity adds to a signature, and why the limits a capsule may grow to are signed. They are in the search like every other page.

### Changed

- **`capsule seal` prints the seal's id**, the one `capsule build`, `capsule inspect` and the log give a capsule. It used to print the digest of the root filesystem alone, so the same capsule had two names.
- **The site has a language toggle in its header** (#145, #147), in place of the row of languages above the project page: a button that shows the current language and opens the list. It works without scripts and closes with Escape or a click elsewhere.
- **With `seal -outer`, a standard hash now sees an archive before capsule's own cipher does** (#139). That cipher is the outer layer, so it came off before AES-GCM had checked anything: the code only its author has reviewed was the first to handle bytes nobody had vouched for. The seal now names the archive (`"archive"`, the SHA-512 of `rootfs.enc`) under the signature. A host hashes the whole archive and compares it with the seal before the cipher is given a byte, and hashes it again while opening it, so one exchanged in between is refused too; a changed archive is refused with `rootfs.enc is not the archive that was sealed`. The name cannot be taken out of a seal, nor put into one signed without it. A capsule's id does not change: it is still its files and its manifest, so approvals, revocations and run counts apply as before. Raised by a reader of the cipher's description.
- **The site no longer links to Buy me a coffee** (#166): the link is gone from the project page's footer and from the page for companies. The README and the repository's Sponsor button keep it.
- **The documentation says why capsule stays out of the application layer** (#172). The guide, the scaling page and the README listed autoscaling by CPU and memory, data by snapshot and the absence of HTTP routing as bare limits. They now give the reason, which is that capsule carries connections and never opens them, for speed and to keep code that reads input from strangers out of the runtime, and say what to do instead: a proxy as a capsule, a higher `min`, the database's own replication over the mesh.

### Fixed

- **A capsule with a small `pids` limit did not start on a host with many cores** (#183). capsule's first process in a capsule runs inside the capsule's limits, and it started a thread for every core of the host: on a host with 61 cores that alone went past `"pids": 16`, and the start failed with `failed to create new OS thread`. It now keeps to one core's worth, as does the process that joins a running capsule for an order.
- **`capsule inspect` no longer says a host would run a capsule it cannot give its GPUs** (#114). For a release asking for more GPUs than the host has, or on a host with no driver, it printed the reason beside `gpus` and then `this host  would run it`, while `run` refused. It now ends with `would refuse:` and the same words a run gives. Found on the first host with a real GPU.
- **On Alpine, a host moved from an archive install to the package keeps its helper after a restart** (#137). The one-line installer replaced the service script of `capsule` with the package's but left those of `capsule-helper` and `capsule-orders`, which went on naming the copy in `/usr/local/bin` that the installer had just removed: the helper ran until the host was next restarted and then did not start, so capsules without root lost their limits. The installer now replaces all three and starts the two services again. A host already in that state is put right by `mv /etc/init.d/capsule-helper.apk-new /etc/init.d/capsule-helper` (the same for `capsule-orders`) and `rc-service capsule-helper restart`, as root. The installer is served from the project page, so the fix is in use from the day it was merged; hosts that installed the package from the start were never affected.

### Tested on

The files tested are the files of this release: the archives the Release workflow built and attested, taken from the draft.

Every suite, as root and without root, on Debian 12, Ubuntu 22.04, 24.04 and 26.04, Rocky Linux 9, Fedora 43 and openSUSE Leap 15.6 (x86-64): 33 runs of a suite on each, `test/gpu.sh` now among them. A second time with all keys and hosts at level 7 on Rocky Linux 9, and with every host at level 9 on Ubuntu 22.04, which makes 56 runs on each of those two. On Alpine 3.23 (OpenRC): 33. On Arch Linux (btrfs), installed in `/usr/bin`: 31. Of these 341 runs, two failed, and each passed when repeated:

- On Debian 12, orders without root got no answer. The virtual machine was a fresh one made from Debian's cloud image, which has no `dbus-user-session`, so the user's own systemd could not be reached. With the package installed the suite passed. The install guide now names the package.
- On Ubuntu 26.04, the mesh suite run through the helper once found 12 connections on one of two instances. The test waits two seconds for both instances before it connects, and no longer. Run again nine times there, it passed nine times.

The virtual machines were new for this release, made from each distribution's cloud image, after the server that held the earlier ones was reinstalled.

The three files of the release were checked with `gh attestation verify`. After it was published, the one-line installer put the package of 0.23.0 from capsule's repositories on each of the nine systems.

The GPU suites on real GPUs (`test/gpu-real.sh`, `test/gpu-real-scale.sh`) were run with the files of 0.23.0-rc.2 on two NVIDIA L4, not with the files of the release: the machine was gone by then. The release differs from that candidate in documents and tests only.

### Known issues and limits

- **No real GPU on arm64 was tried.** On arm64, `test/gpu.sh` passes with root and without (Ubuntu 25.04 in a virtual machine), with a folder standing in for the driver: that is capsule's own part. `test/gpu-real.sh` passed in three rented virtual machines, all x86-64: Ubuntu 22.04 with an NVIDIA RTX 6000 Ada (driver 580.95.05), Ubuntu 22.04 with an RTX 5090 (driver 575.51.03), and Red Hat Enterprise Linux 9.5 with SELinux enforcing and two RTX 5090 (driver 620.70.10). A sealed capsule ran inference in PyTorch on the GPU with root, without root, and without the helper, with the same answers on every machine; on the host with two GPUs it got the one it named, or both.
- **The CUDA runtime sealed in a capsule must not be newer than the host's driver knows**: a program built for CUDA 13 finds no GPU on a host with driver 575 (CUDA 12.9), though capsule has given it the devices. `capsule inspect` cannot know this beforehand: what is in the root filesystem is the program's business. [docs/GPU.md](docs/GPU.md) says so, and `test/gpu-real.sh` takes the PyTorch built for the host's driver.
- **A share of a GPU's time cannot be held for a capsule**, and **a limit on its memory needs a recent host** (#116, #191): Linux 6.14 or newer and, for NVIDIA, driver 620 or newer. An older host refuses a capsule sealed with `gpus.memory`; it does not run it without the limit. The limit does not count unified memory (`cudaMallocManaged`), which gives way to other programs' GPU memory and then counts toward `limits.memory`. It was tried on NVIDIA only, on two rented machines of one kind (one L4 and two L4, Ubuntu 24.04 with Linux 7.0, driver 620.70.10). A whole GPU can be a capsule's own, and that holds among capsules: a program on the host outside capsule can still open it. Cards split with NVIDIA's MIG are not handed over part by part.
- **Scaling by GPU was run under a real load on one machine only** (#120, #195): two NVIDIA L4, where `test/gpu-real-scale.sh` passed with root and without. Everywhere else it was checked with a stand-in for the driver. On a host with one GPU it adds a replica only while that GPU has time and memory to spare. It reads the host's `nvidia-smi`; without it `scale.gpu` adds no replica.
- **A fleet does not place a release by which hosts have a GPU.** `capsule inspect` says what a host has, not what is in use: a release it would run may be refused while another capsule has the GPU to itself.
- **NVIDIA only, and not for root filesystems built on musl** (Alpine): the driver's libraries need the GNU C library.
- **A capsule sealed with `-outer` by 0.23.0 does not open on an earlier release** (#139): its seal names its archive and is signed under another heading, which an earlier release reports as `seal signature is invalid`. Upgrade the hosts before sealing for them with `-outer`; without `-outer` nothing changed. In the other direction nothing breaks: what 0.15.0 to 0.22.0 sealed with `-outer` goes on opening, but with capsule's own cipher the first to handle the archive, as then (the README said "AES-GCM first" where it meant which check refuses first; it now says exactly what happens, #140). Sealing such a capsule again gives it a seal that names its archive. A host cannot yet be told to refuse the ones that have none.
- **The pictures and the embedded dashboard follow a chosen light or dark only where the browser passes the choice on to them** (#152): current Chrome and Firefox do; elsewhere they stay as the system has them.
- **The search finds parts of words in every language but does not know grammar** (#151): in Russian or Turkish a word in another case or with another suffix is found only as far as its letters are the same. Chinese is matched by characters.
- **The privacy page is the author's own account, not a lawyer's** (#149). Whether the site needs a legal notice depends on where its publisher is established and is not settled.
- **The translations have not been reviewed by native speakers** (#143, #147), and each page says so and says that the English text is the one that counts. The words inside the pictures, the terminal recordings and the dashboard are in English in all of them, as are the commands and what capsule prints.
- **Arabic was taken out again** (#147). The project page was published in Arabic at `runcapsule.io/ar/` for a few days between releases; that address now answers "not found". No release contained it.
- **A candidate does not install over a package**, and **has not been through the test matrix**: the unit tests and a trial on a host are what it has had. The matrix runs on the release, which is a build of its own.
- The known issues of 0.18.0 to 0.22.0 stand.

## 0.22.0

How capsule is explained and released; capsules run as they do in 0.21.0. The page and the repository now say what capsule is for and how it scales, with a recorded demonstration (#101). Releases get candidates and the version number a written meaning (#102). Two faults outside the program are fixed: the installer on Alpine (#104) and the repositories' addresses in a browser (#107).

By the rule this release introduces it would need no candidate, since nothing in how capsules run changes. It had one all the same, 0.22.0-rc.1, so that the first candidate was cut on a release where nothing depends on it; it stood for two days, not the week a release that changes the runtime gets.

### Added

- **Scaling, written down and shown** (#101). [docs/SCALING.md](docs/SCALING.md) says how a capsule grows up (limits changed while it runs, memory raised before it runs out) and out (replicas by load behind one port, across hosts, a fleet with no control plane), what each way needs, what it costs, why the ceiling is part of the seal, and its limits. `sh demo/scale.sh` shows both on one machine without root, and [the recording of it](https://runcapsule.io/demo/#scale) is on the demo page. Nothing in the program changed: all of it was there and tested.
- **Why choose capsule, said plainly** (#101): the page and the README now open with the case in three parts (secure by construction, simple to run, scales both ways), for a large company and for a startup, with what capsule is not beside it.
- **Release candidates, and a written version policy** (#102). The Release workflow builds `0.22.0-rc.1` like a release, from the source the release will be built from, attests it and makes it a pre-release on GitHub: never the latest, with no packages and in no repository. The program reports `capsule 0.22.0-rc.1`. `CAPSULE_VERSION=0.22.0-rc.1` with the one-line installer installs it from its archive. [docs/RELEASING.md](docs/RELEASING.md) says what a release, a patch release and a candidate each promise, when a release gets a candidate, how a download is checked, and how releases and patch releases (from a `release/0.N` branch once main has moved on) are made. The README and the security policy carry the short form.
- **A promise about what is already sealed, held by a test** (#110). A capsule sealed by a release opens with every later 0.x release, unless a release's changelog says otherwise under a heading **Breaking**. `testdata/compat/0.21.0` holds capsules sealed by the released 0.21.0 package (signed; encrypted for a host; encrypted with capsule's own cipher over it), and the unit tests verify and open each of them on every pull request. [docs/RELEASING.md](docs/RELEASING.md) also says when releases come (about every two weeks, fixes when ready) and how a release is frozen around a public launch.

### Fixed

- **The one-line installer upgrades capsule on Alpine** (#104). Run on a host that already had the package, it left the old version in place and reported that one as installed, since `apk add` does not upgrade a package that is present. It now asks for the upgrade. `apk upgrade` always did the right thing.
- **The package repositories' addresses answer a browser, and crawlers leave their data alone** (#107). `runcapsule.io/apt/`, `/rpm/`, `/apk/` and `/arch/` each have a short page saying what the address is and the lines that use it; before, they answered "not found". `robots.txt` keeps crawlers from the keys, indexes and packages, which a search engine reported as pages it could not index.

### Tested on

The files tested are the files of this release: the archives the Release workflow built and attested, taken from the draft.

Every suite, as root and without root, on Debian 12, Ubuntu 22.04, 24.04 and 26.04, Rocky Linux 9, Fedora 43 and openSUSE Leap 15.6 (x86-64): 31 runs of a suite on each, none failed. A second time with all keys and hosts at level 7 on Rocky Linux 9, and with every host at level 9 on Ubuntu 22.04, which makes 54 runs on each of those two, none failed. On Alpine 3.23 (OpenRC): 31, none failed. On Arch Linux (btrfs), installed in `/usr/bin`: 29, none failed. No run had to be repeated.

The three files of the release were checked with `gh attestation verify`.

### Known issues and limits

- **A candidate does not install over a package.** It comes from its archive, and the installer stops where capsule is installed as a package: take the package off first (`... | sudo sh -s -- remove`, which keeps settings and data). Running the installer again without `CAPSULE_VERSION` goes back to the package.
- **A candidate has not been through the test matrix.** The unit tests and a trial on a host are what it has had. The matrix runs on the release, which is a build of its own.
- **The version policy is a statement of intent for 0.x**, kept by the maintainer: nothing checks that a patch release contains only fixes. The one part a tool holds is that sealed capsules keep opening, and that only from 0.21.0 on: there are no fixtures from earlier releases, and none yet for time locks, approvals or key levels 7 and 9.
- **Search engines forget slowly.** The addresses a search engine already reported as not found or not indexable leave its report when it next visits them, which can take weeks.
- The known issues of 0.18.0 to 0.21.0 stand.

## 0.21.0

How capsule is released and packaged; the program itself is the one 0.20.0 has. Releases are now built in CI, with a record of where each file came from (#98), and the Arch Linux package in capsule's repository is named `capsule` (#96).

### Added

- **Releases are built in CI and say where they came from** (#98). The Release workflow builds the archives for x86-64 and arm64 from a commit on main (`tools/release/build.sh`), makes a draft release of them, and records a build provenance attestation for each file; the Packages workflow does the same for the `.deb`, `.rpm`, `.apk` and Arch packages. The draft's files are what the test matrix runs on, and publishing the draft is the release, so what was tested is what is released, and none of it was built on anybody's own machine. `gh attestation verify <file> --repo efops/capsule` checks a download. The binaries are built with `-trimpath`, and the archives are packed with the commit's time and no owner, so the same source gives the same archive.

### Changed

- **On Arch Linux the package in capsule's repository is named `capsule`** (#96), as it is on every other distribution: `pacman -Sy capsule`. For its first two days the repository named it `runcapsule-bin`, a name chosen for the AUR, where `capsule-bin` is another program; in capsule's own repository nothing is in the way of the plain name. The packages of 0.20.0 were published again under it. `capsule` replaces `runcapsule-bin`: `pacman -Syu` asks and moves a host over, and so does the one-line installer, which also turns the helper on again where removing the old package turned it off. The recipe attached to each release for the AUR keeps the name `runcapsule-bin`.

### Tested on

The files tested are the files of this release: the archives the Release workflow built and attested, taken from the draft.

Every suite, as root and without root, on Debian 12, Ubuntu 22.04, 24.04 and 26.04, Rocky Linux 9, Fedora 43 and openSUSE Leap 15.6 (x86-64): 31 runs of a suite on each, none failed. A second time with all keys and hosts at level 7 on Rocky Linux 9, and with every host at level 9 on Ubuntu 22.04, which makes 54 runs on each of those two, none failed. On Alpine 3.23 (OpenRC): 31, none failed. On Arch Linux (btrfs), installed in `/usr/bin`: 29.

Two of the runs on Arch failed the first time and passed when run again: the smoke suite as root and without root, at its time-lock step, where the beacon had not yet published the round the test asked for, just after the machine had started. The smoke suite then passed four times out of four. Nothing in what it tests changed in this release.

The three files of the release were checked with `gh attestation verify`.

### Known issues and limits

- **An attestation says where a file was built, not that the source is good.** It ties a file to the workflow and the commit that made it. Like the package signatures it comes from the project's GitHub account, so it does not protect against that account being taken over.
- **Tags are not signed.** A release is tagged by GitHub when its draft is published.
- **What a release was tested on is written after its files exist**, since the files are what is tested: the list is in the release's notes and in this file from the next commit on, not in the `CHANGELOG.md` inside the archive.
- **A host moved from `runcapsule-bin` to `capsule` by `pacman -Syu` has the helper turned off** by the old package's removal: `sudo systemctl enable --now capsule-helper.socket` turns it on again. The one-line installer does that itself.
- The known issues of 0.18.0 to 0.20.0 stand.

## 0.20.0

Arch Linux from capsule's own repository (#87), and capsule's own cipher attacked and checked harder (#90, #91, #92). The cipher gives the same bytes as before; nothing about running capsules changes.

### Added

- **A pacman repository for Arch Linux** (#87): `https://runcapsule.io/arch/$arch`, beside the ones for apt, dnf, zypper and apk. Each release's package is built for x86_64 and aarch64 and attached to it, and the repository holds the packages and its list, each signed with the packages key. `curl -fsSL https://runcapsule.io/install.sh | sudo sh` uses it on Arch: it adds the key to pacman's keyring, the repository to `pacman.conf`, and installs `runcapsule-bin`; `remove` takes all three away again. The Packages workflow builds such a repository with a key made for the run and installs from it in an Arch container on every pull request that touches the packaging.

- **Attacks on capsule's own cipher, written down** (#90): [docs/cipher/ATTACKS.md](docs/cipher/ATTACKS.md) records what was tried against the cipher cut down to its first layers, with the code. One layer is broken: `go run ./docs/cipher/attacks/layers-01` recovers everything that makes the keystream from the 512 known blocks of the challenge in seconds, without the key, and the challenge's first file is marked solved. Two layers were not broken; the page says what was established and where it stopped. It also records that blocks whose numbers are a multiple of 2^32 apart differ by less than 2^32 per unit after the first layer. The cipher itself is unchanged, still unreviewed by anyone else, and still only a layer over AES-256-GCM. The tests workflow now runs the attack and the checks on every pull request.

- **capsule's own cipher, checked harder** (#92). The cipher is unchanged and gives the same bytes.
  - *In the machine code*: `tools/cipher/machinecode.py` compiles the Go and the Rust code for x86-64 and arm64, traces every conditional branch and every division to its line of source, and fails if one sits where secret words are worked on. Both pass, and the tests workflow runs it. The specification no longer says the machine code was never looked at.
  - *Against each other*: a test draws keys, nonces, lengths and numbers of layers and compares the keystream of the Go code, the Rust program and the Python reference, and the tag of the Go code and the reference. `CAPSULE_FUZZ=n` draws more.
  - *Around the prime*: a new test vector in the specification puts the words from P to 2^64 - 1, which almost never arise by chance, into a layer of the field. All three implementations check it.
  - *Timing*: `CAPSULE_TIMING=1 go test -run TestOuter2Timing -v` times the network under zeros, ones and words around the prime against random words. No difference on an arm64 laptop or an x86-64 virtual server.

### Changed

- **Expanding a key in Go no longer branches on a derived word.** A weight that came out as zero, which happens once in 2^64, was replaced by one with an `if`; it is now done with arithmetic, as the Rust code always did. Found by the check above.
- **The Arch Linux package is named `runcapsule-bin`** (#74). The AUR already has a `capsule-bin`, an unrelated program that also installs `/usr/bin/capsule`, so the recipe could not be published under the name 0.19.0 gave it. The file attached to a release is now `runcapsule-bin-aur.tar.gz`, and the package conflicts with that other one. Nothing else about it changes.

### Tested on

Every suite, as root and without root, on Debian 12, Ubuntu 22.04, 24.04 and 26.04, Rocky Linux 9, Fedora 43 and openSUSE Leap 15.6 (x86-64): 31 runs of a suite on each. A second time with all keys and hosts at level 7 on Rocky Linux 9, and with every host at level 9 on Ubuntu 22.04. On Alpine 3.23 (OpenRC): 15 as root and 16 without root. On Arch Linux (kernel 7.3, btrfs), installed in `/usr/bin`: 29.

Two of those runs failed the first time and passed three times out of three when run again by themselves: on Fedora 43 the order suite without root, where a `log` order had no answer within the wait, and on Arch the scale suite as root, where a caller reached the four replicas of the fleet unevenly. Both tests measure timing while four machines share one host; nothing in what they test changed in this release.

The pacman repository: the package installed with `pacman` from the live repository on the Arch machine, and from a repository made for the run in an Arch container by the Packages workflow. The cipher: its tests, the attack on the one-layer challenge and the machine-code check, by the tests workflow on every pull request; 300 drawn cases of the three implementations against each other on a laptop.

### Known issues and limits

- **The cipher is still unreviewed by anyone else.** What is in [docs/cipher/ATTACKS.md](docs/cipher/ATTACKS.md) is the project's own work on its own design. That two layers were not broken by their author is weak evidence. It remains a layer over AES-256-GCM.
- **The machine-code check sees branches and divisions, not the time of an instruction.** That multiplication takes the same time whatever it is given is the processor's promise. The Rust code was not timed.
- **Not in the AUR.** Registration of new accounts there is closed for now. On Arch, capsule installs from its own repository.
- The known issues of 0.18.0 and 0.19.0 stand.

## 0.19.0

More places to run: Arch Linux (#74), Nix and NixOS (#75), and hosts without systemd without root (#16).

### Added

- **A package for Arch Linux** (#74): `dist/aur/make.sh` writes the recipe of `capsule-bin`, which installs a release's own binaries after checking them against the release's SHA-256 list and puts everything where the `.deb` and the `.rpm` do. Each release now has it attached as `capsule-bin-aur.tar.gz` (`PKGBUILD`, `capsule.install`, `.SRCINFO`), after the Packages workflow has built, installed and removed it in an Arch container; the same runs on every pull request that touches packaging. `makepkg -si` in the unpacked folder installs it. [docs/INSTALL.md](docs/INSTALL.md) has the steps. Tried on an Arch machine (kernel 7.3, btrfs, so with every stored file under fs-verity): installed with `makepkg -si` from the recipe made for 0.18.0, then every suite but the one that needs older releases at hand, as root and without root, 29 of 29.
- **A flake for Nix, with a NixOS module and a binary cache** (#75): `nix run github:efops/capsule` runs capsule, built from source with `capsule-cipher` beside it, for x86-64 and arm64. What the flake builds is pushed to `capsule.cachix.org` from main and at every release, and the flake names that cache, so nothing has to be compiled. `capsule.nixosModules.default` sets a NixOS host up: `services.capsule.enable`, `users`, `trustedKeys`, `require`, `orders`. The flake's check starts a NixOS machine with the module on and runs the smoke, helper and guard suites on it, as root and without root; the Nix workflow runs it on every pull request that touches the program. The licence is named as what it is, not free software, and the flake allows its own packages so that nobody is asked to. [docs/INSTALL.md](docs/INSTALL.md) has the steps.
- **Without root on a host without systemd** (#16): on Alpine and other hosts with OpenRC, a member of the `capsule` group now runs capsules as on any other host, with limits, the mesh, cells, scaling, the latency profile, the encrypted store and the kernel guard. What systemd did there, capsule now does itself. The helper gives each run a cgroup of its own, delegated to that user, under `/sys/fs/cgroup/capsule-users/<uid>/`. The service `capsule-helper` listens on the helper's socket and starts the helper for each request, as `capsule-helper.socket` does; the installer and the apk package turn it on.
- **Orders and the tissue without systemd**: a `run` order, and a cell the tissue starts, is held by a keeper, one process of capsule's that starts it again two seconds after it fails, in place of a transient unit. `stop`, `resize`, `exec`, `log` and the rest work on it as before. The service `capsule-orders` looks for orders and tends the tissue every 5 seconds, in place of the timer; like the timer it is installed and not turned on. For the capsules a user runs without root there is one link per user, `capsule-orders.<user>`, which looks as that user: what `systemctl --user enable capsule-orders.timer` is elsewhere.
- **`CAPSULE_HELPER=cgroup`** takes a cgroup from the helper and nothing else: what `off` is on a host with systemd.

### Changed

- With no `XDG_RUNTIME_DIR` (no login session to make one), run state is kept in `/tmp/capsule-run-<uid>` as before, but capsule now makes that folder for the user alone and refuses to use one that someone else made or can write to. `capsule ps` and the supervisor also agree on it now: before, a capsule run without root on such a host was not listed.
- On hosts with OpenRC the installer has the `tun` module loaded at boot (`/etc/modules-load.d/capsule.conf`), which a capsule without root needs for its mesh tunnel.

### Tested on

Every suite, as root and without root, on Debian 12, Ubuntu 22.04, 24.04 and 26.04, Rocky Linux 9, Fedora 43 and openSUSE Leap 15.6 (x86-64): 31 runs of a suite on each, none failed. A second time with all keys and hosts at level 7 on Rocky Linux 9, and with every host at level 9 on Ubuntu 22.04.

On Alpine 3.23 (OpenRC, kernel 6.18), for the first time every suite as well: 15 as root, with the order, tissue and takeover suites that could not run there before, and 16 runs without root, with and without the helper. Beyond the suites, there: orders to a user's capsules through the per-user service (`run`, `exec`, `ps` and `stop`, each answered within 8 seconds), and the same from a user's crontab.

On Arch Linux (kernel 7.3, btrfs), installed in `/usr/bin` as the package installs it: 29 runs, none failed.

The flake is built and its NixOS test run by the Nix workflow on x86-64, and built on arm64; the packages are built and installed from their repositories in a container of each distribution by the Packages workflow.

Found this way and fixed before release: without a login session's folder, a capsule run without root was kept where `capsule ps` did not look; the helper, clearing a user's old cgroups, could remove one that another capsule of theirs was about to enter; and on Alpine the `tun` module a capsule without root needs for its mesh was not loaded.

### Notes

- On a host without systemd something has to wait where systemd waited: `capsule-helper` is a root process that stays, and so is `capsule-orders` once turned on. Neither keeps state, and the helper itself still runs only for a request.
- The known issues of 0.18.0 stand, but for the last: Alpine without root now works.

## 0.18.0

The kernel holds a capsule to its seal (#73), and a recording of a real application.

### Added

- **The kernel guards what was sealed** (#73): every file of the copy a host runs is put under [fs-verity](https://docs.kernel.org/filesystems/fsverity.html). The kernel then refuses to open the file for writing, to truncate it or to map it writable, whoever asks, root included, and checks every block it reads from the disk against the file's Merkle tree: a block changed underneath the filesystem is an I/O error, never data. capsule puts the files under it first and reads them against the seal after, so what was read is what is held. It happens unasked wherever the store's filesystem does fs-verity.
- **A start asks the kernel**: for a guarded copy a start compares the digests the kernel names for each file with the ones recorded when the copy was checked. No contents are read, no modification time is trusted, and the full reading once a day is no longer needed there. A copy stored by an earlier version is put under fs-verity the first time it is run.
- **`capsule guard`** says whether this host's store is under fs-verity, why not if not, and how many stored capsules are. **`capsule guard on`** turns it on: on ext4 without the `verity` feature, which is how most distributions make it, root turns the feature on for the mounted filesystem (`tune2fs -O verity`) and what is already stored is put under it; on a filesystem without fs-verity (XFS), each capsule's files are from then on kept in an ext4 filesystem of their own, mounted while the capsule runs. That works without root as well, through the helper.
- **A host can require it**: the line `verity` in `/etc/capsule/require`. Such a host refuses to run a capsule from files the kernel does not hold and says what is missing; where the filesystem has no fs-verity, the line alone gets each capsule its own filesystem.
- **Encrypted capsules too**: the encrypted store a host keeps an opened capsule in is now made with fs-verity as well as encryption, and the opened files are under both.
- `test/guard.sh`, as root and as a user in the `capsule` group, on every distribution.
- **A recording of a real application** (#70): 87 seconds of a terminal on a clean Ubuntu 24.04 host, on [the demo page](https://runcapsule.io/demo/#real) and in the README. capsule is installed with the one line; Prometheus 3.16.0 is built into a capsule from its release archive, sealed, run as a systemd service and queried; one line is changed and the host refuses it; the signed log shows both. `demo/prometheus/demo.sh` is what typed and ran it, and `demo/prometheus/prometheus.cue` is the capsule. The page has it as a video that does not start by itself, as an asciinema file and as text.

### Changed

- **The unit tests run on every pull request** (#77): a `Tests` workflow runs `gofmt`, `go vet`, the Go tests with `capsule-cipher` built beside them so the two are checked against each other, the Rust tests, and the builds for Linux on both architectures and for macOS. The README shows its state, and that of the Packages and Project page workflows, as badges.
- **The one line says less on Debian and Ubuntu** (#70): dpkg's progress lines and the report `needrestart` prints about the whole system after any install are no longer shown; what apt printed is shown in full if the install fails.

### Fixed

- **`capsule prune` left what the helper keeps**: the encrypted stores the helper makes for users without root were never removed by anything. A user's `capsule prune` now has the helper remove those of theirs that nothing is using, and root's removes them for every user.
- **`capsule inspect` said a capsule whose files had changed would run**: it printed `rootfs: changed since sealing` and, below it, `this host: would run it`. It now says `would refuse: rootfs was changed after sealing`, as a run does.
- **Alpine, moving from an archive to the package** (#68): apk kept the service script of the archive install, which starts `/usr/local/bin/capsule`, and put the package's beside it as `capsule.apk-new`; once the one line had removed the old copy, `rc-service capsule.<name> start` failed. The one line now puts the package's script in place. A host already moved is put right by running the one line again or by `mv /etc/init.d/capsule.apk-new /etc/init.d/capsule`. A fresh install was never affected. Found by the end-to-end suite after installing from the live repository.

### Tested on

Every suite, `test/guard.sh` among them, as root and without root, on Debian 12, Ubuntu 22.04, 24.04 and 26.04, Rocky Linux 9, Fedora 43 and openSUSE Leap 15.6 (x86-64), and on Alpine 3.23 as root the suites that do not need systemd; a second time with all keys and hosts at level 7 on Rocky Linux 9, and with every host at level 9 on Ubuntu 22.04.

The guard in each of the three ways a host can have it:

| How | Where |
|---|---|
| fs-verity on the store's own filesystem, unasked | Fedora 43 (btrfs, kernel 7.3) |
| The `verity` feature turned on for the mounted root filesystem by `capsule guard on` | Debian 12 (ext4 with 4096-byte blocks, kernel 6.1) and Alpine 3.23 (ext4 with 1024-byte blocks, kernel 6.18). Every other suite then ran on those hosts with all stored files under fs-verity |
| A filesystem per capsule, with root and through the helper | Rocky Linux 9 and openSUSE Leap 15.6 (XFS), Ubuntu 22.04, 24.04 and 26.04 (ext4 without the feature) |

Two faults were found this way and fixed before release: on ext4 with 1024-byte blocks the kernel refused a tree of 4096-byte blocks, so the feature was on and nothing could be guarded; and the test of an encrypted capsule had sealed one that was not encrypted.

One run in more than fifty of the guard suite failed and has not been explained: on Ubuntu 24.04, without root, a capsule was started from the ordinary store although `capsule guard on` had been given, which is what capsule does, with a warning, when the filesystem of its own cannot be made. The run's output was not kept. It did not happen again in thirty runs on that machine or in any on the others; the suite now prints the reason when it does. A host that requires `verity` would have refused the capsule instead of running it.

### Known issues

- **fs-verity holds a file's contents, not the folder it is in.** Whoever may write to the store (root, or the user whose store it is) can still remove a stored file and put another in its place. The next start sees that the digests differ, reads everything against the seal and imports the capsule again; a capsule already running has the other file until then. Root on a host can do as it likes with what the host runs, with or without fs-verity.
- **On ext4 the feature is for good.** `capsule guard on` as root runs `tune2fs -O verity` on the filesystem the store is on, often the root filesystem. It cannot be taken off again, and a kernel older than 5.4 then mounts that filesystem read-only. Nothing else about the filesystem changes.
- **A filesystem per capsule gives up sharing.** Where the store's filesystem has no fs-verity, each capsule's files are in an image of their own, so files that several capsules have in common are stored once per capsule, and an image is made a quarter larger than the capsule (it is sparse: it takes disk space only as it fills). The first start of a capsule also takes the second or so that making a filesystem takes.
- **An encrypted store made before 0.18.0 has no fs-verity.** It goes on working. On a host that requires `verity` the capsule is refused with the remedy: `capsule prune`, after which the next run makes the store again.
- **An encrypted capsule without root and without the helper is opened into memory**, where there is no fs-verity. A host that requires `verity` refuses it.
- **Other filesystems with fs-verity are not tried.** f2fs has it; capsule will use it if the kernel accepts the same request, and no suite has run there. XFS, NFS and tmpfs have none.
- **Alpine without root** is as before: no user session, so capsules run as root only, and so does the guard.
- The known issues of 0.17.0 stand.

## 0.17.0

Packages for apt, dnf, yum, zypper and apk, from signed repositories on runcapsule.io (#66), and the project page's new home. Nothing in the program itself changed.

### Added

- **Packages**: every release now has a `.deb`, an `.rpm` and an `.apk` for x86-64 and arm64, built from the release's own archives by `dist/package/build.sh` in the Packages workflow. They put `capsule` and `capsule-cipher` in `/usr/bin` and the units in `/usr/lib/systemd`, create the folders and the `capsule` group, turn on the helper's socket and, on AppArmor 4, load the profile: what `dist/install.sh` does, done by the package manager. What capsule's features use (`newuidmap`, WireGuard tools, cryptsetup, nftables) is recommended by the package and so installed with it. Removing the package keeps settings and data, and refuses while capsules run.
- **Signed repositories** at `runcapsule.io/apt`, `runcapsule.io/rpm` and `runcapsule.io/apk`, built into the page from the two latest releases (`tools/packages/repos.sh`). apt and apk check a signed index; dnf, yum and zypper check the index and each package's own signature. With one in place, capsule is upgraded with the rest of the system.
- **The one line uses them**: `curl -fsSL https://runcapsule.io/install.sh | sudo sh` now adds the repository and installs the package on Debian, Ubuntu, Fedora, the RHEL family, openSUSE and Alpine, and moves a host that had capsule from an archive over to it. Elsewhere, when the repository cannot be reached, or with `CAPSULE_METHOD=archive`, it installs from the archive as before. `remove` asks the package manager and takes the repository off as well. [docs/INSTALL.md](docs/INSTALL.md) has the same steps by hand.
- **Every pull request that touches packaging is tried**: the workflow signs its packages with keys made for that run, builds the repositories and installs from them in a container of each of the eight distributions.

Also since 0.16.0, around the program:

- **Installing in one line** (#58): `curl -fsSL https://runcapsule.io/install.sh | sudo sh` picks the latest release for the machine, checks it against the release's SHA-256 list, installs the packages capsule's features use on the distribution, and runs `dist/install.sh`. Run again, it upgrades; with `remove` or `remove --purge` it takes capsule off. Tried on all eight distributions the suites run on.
- **Why capsule**, on the project page and in the README: the same seven questions asked of an engine that runs images, of a cluster with a control plane, and of capsule, and when something else fits better.
- **A page that search engines and assistants can read**: questions and answers on the page and as structured data, a sitemap, and `llms.txt` with the facts to rely on and links to the documentation as plain text.
- **The project page is at [runcapsule.io](https://runcapsule.io)**, with `robots.txt` and `llms.txt` at its root. The old address forwards to it, and so does runcapsule.dev.
- **The documentation is on runcapsule.io** (#64): the guide, installing, the commands, the design reference, the cipher's specification and this changelog are built into pages from the same Markdown whenever the page is published (`tools/site/build.py`), with three pages on what sets capsule apart, a sitemap made from them, an error page, icons, and a notice to search engines when pages change.
- **Animated pictures** of the three checks, the walls around a key and a fleet without a scheduler (#51), a code of conduct (#53), and an accessibility statement with the fixes its audit found (#55).

### Changed

- The AppArmor profile attaches to `/usr/bin/capsule` as well as `/usr/local/bin/capsule`.

### Tested on

The packages, installed from the files on Debian 12, Ubuntu 22.04, 24.04 and 26.04, Rocky Linux 9, Fedora 43 and openSUSE Leap 15.6 (x86-64): the smoke, helper, order, outer and latency suites against `/usr/bin/capsule`, as root and without root, then removal, with settings and data left in place. On Alpine 3.23, as root: smoke, outer and the end-to-end suite, which starts a capsule from the package's own OpenRC script.

The repositories, signed with keys made for the run: installing with the one line and removing again in a container of each of those eight distributions, on every pull request that touches packaging. With the same repositories served on the machine: an archive install moved to the package, the smoke and helper suites after it, a second run, a pinned version and removal, on openSUSE Leap 15.6, Ubuntu 22.04 and 26.04 and Alpine 3.23.

Every suite of the program, as root and without root, on the seven systemd distributions, and on Alpine as root the suites that do not need systemd; a second time with all keys and hosts at level 7 on Rocky Linux 9, and with every host at level 9 on Ubuntu 22.04.

Two faults were found this way and fixed before release: the `.rpm` could not be installed on Fedora 43, where systemd owns a unit of the same name, and the AppArmor profile did not attach to `/usr/bin/capsule`. On four machines the program's suites failed at first because the package trials before them had removed capsule's units; they passed in full once capsule was installed again.

### Known issues and limits

- **There is no snap and no Flatpak.** Both run a program inside a confinement of their own, and capsule makes user namespaces, cgroups and mounts itself, installs systemd units and loads an AppArmor profile. A snap could only be published with "classic" confinement, which the store grants by hand to few projects, and would then be the same files with less of the system's checking. Nothing was published there.
- **Not in any distribution's own archive.** The repositories are capsule's. Being in Debian or Fedora itself means their review and their build of the source, which has not been asked for.
- **The first install trusts HTTPS.** The repository key is fetched from runcapsule.io the first time; later upgrades are checked against the key the host has. The packages are signed in the release workflow on GitHub with keys kept as the repository's secrets, so a takeover of the project's GitHub account is not something the signatures protect against.
- **capsule's `capsule@.service` takes the place of systemd's.** systemd 256 and later (Fedora 43, Ubuntu 26.04) ships a unit template of that name for a feature of its own, also called capsules. capsule's unit is in `/etc/systemd/system`, from a package as from an archive, and systemd uses that one; on a host with capsule installed, systemd's feature of the same name does not start. Renaming capsule's unit would break every `systemctl start capsule@<name>` in use, so it stays.
- **The two latest releases** are in the repositories; older packages remain attached to their releases.
- **A package cannot be installed beside an archive install** without the one line: installed by hand over a copy in `/usr/local/bin`, the package says so and the old copy keeps being used until `... | sudo sh -s -- remove-archive` takes it away.
- **arm64 packages are built and their contents are the tested arm64 binaries, but installing them was not tried on an arm64 host.**
- `runcapsule.dev` forwards to the page over HTTP only as far as could be tested.
- The limits of 0.16.0 stand.

## 0.16.0

capsule's own cipher in Rust (#49), about twice as fast, used when it is installed.

### Added

- **A second implementation of the cipher, in Rust**: the crate [`cipher/`](cipher/), with no dependencies at all (SHAKE-256 for the key schedule is in it too), written without branches or table lookups on secret values, and wiping what it made from a key when it is done with it. It was written from the specification and gave the specification's bytes on its first run.
- **`capsule-cipher`**, the program built from it. When it lies beside the capsule binary, capsule hands the cipher to it for `seal -outer`, for opening such a capsule, and for a tissue's snapshots; when it does not, capsule does the same work in Go, as before. The archives are the same byte for byte, and what either sealed the other opens.
- **It is about twice as fast.** Keystream on a four-core x86-64 server: 259 MB/s against 117 for the Go code on the same four cores (66 against 30 on one). On an eight-core arm64 laptop: 434 against 190 (71 against 40). Sealing a 600 MB capsule on that server takes 2.6 s without `-outer`, 10.7 s with it in Go, and 6.3 s with it in Rust.
- **capsule only trusts a program it has reason to.** It looks beside its own binary and nowhere else: not in `PATH`, not where a variable points. The file must be writable by its owner only and belong to root or to the owner of the capsule binary, and before it is given a key it has to pass its own check against the specification's test vectors. The key reaches it through a pipe, never as an argument.
- **`CAPSULE_CIPHER`**: `off` keeps to the Go code, `require` refuses to go on without the program and says why it cannot be used. Anything else is an error.
- `make cipher` and `make cipher-linux` build it; `dist/install.sh` installs it when it lies beside the binary it is given; the release archives carry it.

### Changed

- The specification, the README and the demo page now name four implementations that agree on every byte: Go, Rust, Python and JavaScript.

### Tested on

Every suite, as root and without root, on Debian 12, Ubuntu 22.04, 24.04 and 26.04, Rocky Linux 9, Fedora 43 and openSUSE Leap 15.6 (x86-64), with `capsule-cipher` installed beside capsule, so that everything that seals or opens under the outer cipher went through the Rust program. On Alpine 3.23, as root: the suites that do not need systemd.

Every suite was run a second time with all keys and hosts at level 7 on Rocky Linux 9, and with every host at level 9 on Ubuntu 22.04.

The cipher suite ran both ways on every one of them: sealed by the program and opened by the Go code, sealed by the Go code and opened by the program, with the program missing, and with a program that others can write.

Unit tests on macOS (arm64): `go test`, with the program built, and `cargo test`. The program's own check against the specification on Ubuntu 24.04 (x86-64), built as a static binary on macOS.

The connection to the test host dropped twice while files were being copied. The binaries and scripts on the machines concerned were compared with those built, by SHA-256, before their results were taken.

### Known issues and limits

- **The cipher is still unreviewed**, in either language. It remains a layer over AES-256-GCM. A second implementation shows that the specification can be followed and that the first one follows it; it says nothing about the cipher's strength.
- **Twice, not four times.** The cipher multiplies 64-bit numbers into 128-bit products, which no common vector instruction set does, so neither implementation is vectorised. The gain is what a better compiler makes of the same arithmetic.
- **Sealing with `-outer` is still slower than without**: 6.3 s against 2.6 s for 600 MB on four cores.
- **Constant time is by construction, not by proof**, in Rust as in Go: neither has been checked at the level of machine code.
- **Building `capsule-cipher` needs Rust**; capsule itself still needs only Go, and works without it.
- The limits of 0.15.0 stand.

## 0.15.0

Version 2 of capsule's own cipher (#47): two number systems, a 512-bit key, a nonce, a tag, a specification and a challenge. It is still only a layer over AES-256-GCM.

### Added

- **The cipher counts in two number systems.** Its twelve layers alternate between arithmetic modulo 2^64 and arithmetic modulo the prime 2^64 - 59. Each has a weakness the other does not share: modulo 2^64 the low bits of a product never depend on the high ones; modulo a prime everything is a polynomial. A pattern has to survive both.
- **A key of 512 bits.** Searching for it takes 2^512 tries, and about 2^256 steps of Grover's algorithm on a quantum computer. The content key of a capsule sealed with `-outer`, and the part of it wrapped for each host, are 64 bytes instead of 32.
- **Hosts of level 7 and 9 are 512 bits wide all the way.** A host made at those levels from this version on has a secret of 512 bits instead of 256. The secret it shares with those who seal for it (`capsule host -secret`) has 512 bits, the key that wraps a capsule's content key for it has 512 bits, and because AES has no key that long the wrap is made with SHAKE-256 and HMAC-SHA-512. With `seal -outer` the content key is as wide. On that path there is nothing left that can be searched for in fewer than 2^256 steps of Grover's algorithm, even by someone who has broken every public-key scheme in it. `capsule host` says `its secret and what it shares have 512 bits`.
- **A nonce for each archive**, 16 bytes, so that one key never gives one keystream twice. The same capsule sealed again is another archive from its first byte to its last.
- **A tag of its own**, 32 bytes at the end of the archive, over its mark, its nonce and everything under the cipher: four polynomial hashes over the prime field, put through the network. A changed, shortened or lengthened archive is refused with `the tag of capsule's own cipher does not match`. AES-GCM underneath still checks every chunk, and first.
- **Twelve layers instead of six**, and tests that ask how few would do: with the cipher cut down to 2 layers, every output bit already changes half the time when one bit of the counter does, and differences of order 12 are noise.
- **A specification**, [docs/CIPHER.md](docs/CIPHER.md), from which the cipher can be implemented and attacked, with test vectors; **a reference implementation** in Python written from it, [docs/cipher/reference.py](docs/cipher/reference.py); and **a challenge**, [docs/cipher/challenge](docs/cipher/challenge/README.md): keystream of the whole cipher and of versions cut down to 1, 2, 3, 4 and 6 layers, under keys that were thrown away, with the hash of what follows so that a solution proves itself.
- The demo page computes version 2 in the browser, with the nonce and the tag, shows which rows of the network count in which number system, and checks itself against the specification's test vectors.

### Changed

- **`capsule seal -outer` and `capsule build -outer` write version 2.** The archive is marked `CAPSULE-ENC-3` and is 48 bytes longer than without the cipher. A host that requires the outer cipher (`require`: `outer`) lays version 2 over the snapshots a tissue moves, under a 64-byte key.
- **Capsules sealed with version 1 (0.12.0 to 0.14.1) still open**, and satisfy a host that requires the outer cipher. Version 1 is no longer written.
- **The cipher runs on all processors.** A block of its keystream depends on its number alone, and the tag's hash over a stretch can be worked out apart and joined on, so long stretches are shared out: about 185 MB/s on an eight-core laptop and 110 on a four-core virtual server, where version 1 gave 177 and 129 on one core. One core gives 30 to 50 MB/s, since there are twice the layers and arithmetic modulo a prime costs more. The bytes are the same however many processors there are, and a test holds it to that.
- **Hosts made before 0.15.0 keep the secret they have**, at every level, and everything sealed for them or by them goes on working in both directions. To have a 512-bit host, make a new one (`CAPSULE_LEVEL=7` or `9` on a machine without a host secret).

### Fixed

- **Version 1's layers lost state.** Its 8 x 8 weights were all made odd, on the reasoning that multiplying by an odd number loses nothing. That holds for one number and not for a matrix: a matrix of odd numbers is singular modulo 2, and each layer threw away 7 of its 512 bits. Nothing is known to follow from it, and under it was AES either way, but it was a flaw in the design, found while writing the specification. In version 2 a layer's matrix is the product of a lower and an upper triangle, which can always be undone, and a test runs every layer backwards to show it.

### Tested on

Every suite, as root and without root, on Debian 12, Ubuntu 22.04, 24.04 and 26.04, Rocky Linux 9, Fedora 43 and openSUSE Leap 15.6 (x86-64). On Alpine 3.23, as root: the suites that do not need systemd.

Every suite was run a second time with all keys and hosts at level 7 on Rocky Linux 9, and with every host at level 9 on Ubuntu 22.04. Hosts made in those passes have 512-bit secrets, so the mesh, cells, tissues, the helper and the scale suite all ran on wide hosts.

The cipher suite and the level suite ran against two earlier binaries as well: 0.7.0, which knows no outer cipher, and 0.14.1, which wrote version 1 and made 256-bit hosts. What 0.14.1 sealed opens; a host it made is the same host under this version; each refuses what it cannot know.

Unit tests on macOS (arm64) and on Ubuntu 24.04 (x86-64): the cipher's known answers, the Python reference and the demo page's JavaScript agree on both.

On Ubuntu 24.04 the level suite failed without root at first, at a step of the test and not of capsule: AppArmor there does not let a binary start capsules without root from a home folder, and the 0.14.1 binary used for comparison lies in one. The suite now says so and goes on. On Debian 12 and Ubuntu 26.04 the first run was not valid (the connection to the test host dropped while the build was being copied) and was done again in full.

### Known issues and limits

- **The cipher is still unreviewed.** Nobody but its author has tried to break version 2 either. More layers, a wider key and a specification do not change that; only attempts by others can, which is what the specification and the challenge are for. It remains a layer over AES-256-GCM and must not be used alone.
- **Where 512 bits do not reach.** A level 5 host has no shared secret, so a key wrapped for it rests on X25519 and ML-KEM-1024: the strongest public-key encryption there is a standard for, and nothing wider exists to put there. A host of level 7 or 9 made before 0.15.0 keeps 256-bit secrets. Without `-outer` the archive is AES-256-GCM alone, a 256-bit key. And the archive's 512 bits rest on capsule's own cipher: should it fall, what is left is AES-256.
- **A capsule that is only time-locked** has no host part: its content key comes from 32 bytes that become public at its time, as before.
- **The tag is checked last**, after the whole archive has been read, and today it is redundant with AES-GCM, which refuses a changed chunk at once.
- **Statistics are not proof.** The tests measure avalanche and low-order differences; they cannot see an attack that solves for the weights.
- **Hosts older than 0.15.0 refuse a capsule sealed with `-outer` by this version** (`rootfs.enc is not an encrypted rootfs`). Seal without `-outer`, or update the host.
- **Versions before 0.15.0 cannot seal for a host with a 512-bit secret** (`not a secret from capsule host -secret`), and cannot run on one (`not a host secret`). Update the sealer; do not downgrade such a host.
- **Not constant-time by proof.** The Go code has no table lookups and no branches on secret values; it has not been checked at the level of machine code. The Python reference is not constant-time at all and is for checking only.
- The limits of 0.13.0 that were not about version 1 of the cipher stand: the classical half of the key levels, and no cipher of capsule's own on dm-crypt volumes.

## 0.14.1

### Fixed

- **The licence named its licensor wrongly.** It is Afgan Isazade. Nothing else in the licence, and nothing in the program, has changed. The files of release 0.14.0 carry the earlier spelling; the licensor and the terms are the same.

## 0.14.0

The licence changes (#44). Nothing in the program does.

### Changed

- **capsule is now under the Functional Source License 1.1, with Apache 2.0 as its future licence (FSL-1.1-ALv2).** You may use it, change it and pass it on for any purpose except offering it, or something that substitutes for it or does substantially the same, to others as a commercial product or service. Using it inside your own organisation, for teaching, for research, and in services you provide to someone who uses it, are all allowed in so many words.
- **Each version becomes Apache 2.0 two years after its release.**
- **Versions up to 0.13.0 remain under Apache 2.0**, for whoever has them. A licence already given is not taken back.
- The README, the project page and the wiki no longer call capsule open source: by the Open Source Initiative's definition this licence is not one. It is source-available.
- The Classic McEliece code in `internal/mceliece/` stays under CIRCL's BSD licence.

### Tested on

Unit tests on macOS (arm64); the smoke suite as root and without root on Ubuntu 24.04, to see that the build is the same program under a new number.

### Known issues and limits

- **The licence has not been reviewed by a lawyer for this project.** It is the published FSL 1.1 text, unchanged but for the year and the licensor's name.
- **Code under Apache 2.0 can still be forked from 0.13.0.** What the new licence reserves is everything from 0.14.0 on.

## 0.13.0

Fewer limits (#40), two faults found while making the demos, and the demos (#39).

### Tested on

Every suite, as root and without root, on Debian 12, Ubuntu 22.04, 24.04 and 26.04, Rocky Linux 9, Fedora 43 and openSUSE Leap 15.6 (x86-64). On Alpine 3.23, as root: the suites that do not need systemd.

Every suite was run a second time with all keys and hosts at level 7 on Rocky Linux 9, and with every host at level 9 on Ubuntu 22.04.

On the first four of those (Ubuntu 24.04, Rocky Linux 9, Fedora 43, Alpine) `test/smoke.sh` as root and `test/helper.sh` failed at first, and rightly: they showed that a second start reuses the host's copy by taking the archive away, and a capsule without its archive is now refused. They now spoil the wrapped key in the seal instead, so that a second opening could not succeed. With that both passed on all four, at level 7 too, and on the other four from the start.

The demos in `demo/` were run on Ubuntu 24.04, as root and without root.

### Fixed

- **An encrypted capsule this host had already opened ran although its archive had been changed since.** What ran was the copy the host kept, which is what was sealed, so nothing unsealed ever ran. But a plain capsule whose folder no longer matches its seal has always been refused, and an encrypted one was not. The store now remembers the archive a copy came from. Another archive is opened beside the copy and compared with the seal; a capsule whose archive is not what was sealed, or is missing, is refused.
- **"Held back" could pass 100%.** It was taken from the time the kernel counts as throttled, which is added up over every core that waited, so a capsule with several threads could be held back "198% of the time". It is now the share of the CPU limit's periods in which the capsule used its allowance up, which is what the figure was meant to say. `capsule metrics` and the dashboard read older telemetry as at most 100%. The note now reads "held back by its CPU limit in N% of its periods".
- `test/outer.sh` changed an archive by writing one fixed byte, which one time in 256 changes nothing. It now turns the byte into its opposite.

### Added

- **A host can require capsule's own cipher**: a line `outer` in the settings file `require`. Such a host refuses an encrypted capsule sealed without `-outer` and says why, and lays the cipher over the snapshots its tissue moves. A word the host does not know in that file is an error.
- **A running capsule follows the mesh secret.** A host can be given one, another, or none without its capsules starting again; their tunnels are made anew within seconds.
- **The first secret of a tunnel chain no longer lasts an epoch.** As soon as the other end has taken it up and published a one-time key, the maker makes the next secret, with that key behind it.
- **Demos in the browser**, on the project page under `demo/`: the dashboard itself answering from telemetry recorded on a farm of ten capsules; what each key level still holds when a kind of mathematics falls; and capsule's own cipher, computed in the page and checked there against the known answers of `outer_test.go`.
- **The cipher demo explains the cipher**: how one key becomes two, where AES comes first, how the key becomes a network and the network a keystream, with a diagram; why adding it is safe and what is not claimed for it. Any unit of the network can be picked to see its arithmetic with the numbers themselves.
- **A gate to try, on the project page itself**: a capsule to edit and seal and a host to set, with the three checks in capsule's order and its own messages. The hashing is real; signatures are stood in for by the key's name, and the page says so.
- **Demos on a host**, in `demo/`: `first.sh`, `encrypted.sh` and `dashboard.sh`. Each works in a temporary folder with settings of its own and removes it when it ends. The README shows recordings of their own output.
- `test/demo/dashboard.py` makes the dashboard demo from `dashboard.html` and a recording, so it cannot drift from the page capsule serves; `test/demo/cast.py` draws a recording from what a script printed.

### Known issues and limits

- **The first run after upgrading opens each encrypted capsule once more**, beside the copy the host holds, since nothing was remembered of its archive before. If the encrypted store has no room for that, the run is refused with a message that says to run `capsule prune`.
- **A chain's first secret still stands alone for a moment**: until the other end has taken it up. Between hosts that share a cards folder by some slow means, that is as long as the means takes.
- **A changed mesh secret cuts the tunnels of running capsules** until every host of the mesh has it. Give it to all of them close together.
- **`require` knows one word.** It does not yet let a host demand a level, or a named shared secret.
- **capsule's own cipher is still not used for encrypted volumes.** Those are encrypted by the kernel (dm-crypt), where a cipher that lives in capsule cannot run.
- **The classical half is unchanged**: X25519 and Ed25519. A stronger curve would mean a new key level and new ids for every host and key, and adds nothing against a quantum computer; it is left until there is another reason for a new level.
- **Telemetry written before 0.13.0 keeps its old "held back" figures**, read as at most 100%. Compared with a capsule's own past across the upgrade, the figure can look different for a day or two.

## 0.12.0

capsule's own cipher, as one more layer. Everything capsule encrypts with is a published standard, and stays so. This adds a cipher of capsule's own design in the one place where an untried cipher can do no harm: over the standard one.

### Tested on

Every suite, as root and without root, on Debian 12, Ubuntu 22.04, 24.04 and 26.04, Rocky Linux 9, Fedora 43 and openSUSE Leap 15.6 (x86-64), `test/outer.sh` among them, given the 0.7.0 binary as the older version. On Alpine 3.23, as root: the suites that do not need systemd, `test/outer.sh` among them.

Every suite was run a second time with all keys and hosts at level 7 on Fedora 43, and with every host at level 9 on Ubuntu 26.04. All passed.

The cipher's known answers were worked out on arm64 (macOS) and are the same on x86-64 (Linux).

### Added

- **`capsule seal -outer`** (and `capsule build -outer`). An encrypted capsule's root filesystem is encrypted with AES-256-GCM as always, and the result is encrypted again with capsule's cipher, under a key of its own. The archive is the same size and says `CAPSULE-ENC-2` at its start.
- **The cipher is a neural network in whole numbers**: six fully connected layers of eight units modulo 2^64, whose weights and biases are the key (432 numbers drawn from 32 key bytes with SHAKE-256), with the activation `mix(v·(2v+1))` and a residual connection, evaluated on a counter to give a keystream. Nothing is trained and no model is shipped. About 180 MB/s on one core.
- **It is a layer and nothing more**, and the tests hold it to that: with the layer taken off using its key, what is left is the archive AES made, which only the AES key opens; the two keys come from the content key by HKDF under different names, and neither is the content key; any change to the archive is still caught by AES-GCM's check.
- `test/outer.sh`; `TestOuterLayerTakesNothingAway`, `TestOuterCipherLooksLikeNoise`, `TestOuterStreamByPosition`, `TestOuterCipherIsTheSameEverywhere` (known answers, the same on arm64 and amd64).

### Known issues and limits

- **Nobody has tried to break this cipher but its author.** Its tests show that it behaves as a keystream must: balanced bits, half the output changed by one bit of key, no repeats. That is the least a cipher has to do and says nothing of its strength. Treat it as adding nothing you can count on, and taking nothing away.
- **It protects only against a break of AES-256**, since what it covers is AES ciphertext. Whoever cannot break AES gains nothing from breaking it, and whoever can still has it to break.
- **It is used for the root filesystem of an encrypted capsule only.** Not for key wraps, tunnels, encrypted volumes or a tissue's snapshots.
- **Hosts older than 0.12.0 refuse a capsule sealed with `-outer`.**
- **It is asked for at each seal.** A host cannot yet demand it of what it runs.
- **The keystream is by position under a key used once.** A content key is made new at every seal, which is what makes that safe; the cipher has no nonce of its own.

## 0.11.0

Fewer limits in the encryption (#35). 0.9.0 listed what its third wall did not cover; three of those are gone.

### Tested on

Every suite, as root and without root, on Debian 12, Ubuntu 22.04, 24.04 and 26.04, Rocky Linux 9, Fedora 43 and openSUSE Leap 15.6 (x86-64), with `test/levels.sh` given the 0.7.0 binary. On Alpine 3.23, as root: the suites that do not need systemd.

Every suite was run a second time with all keys and hosts at level 7 on Rocky Linux 9, and with every host at level 9 on Debian 12 and Ubuntu 24.04. All passed.

One check of `test/cell.sh` failed on Ubuntu 22.04 and 24.04, with the unprivileged helper only: no tunnel secret continued from the one before. The test was at fault. A caller that leaves just as a secret changes never takes that one up, so the secret after it begins a new chain, as designed. The test now allows one more change and says when it needed it. With that it passed eight times of eight on those two, needing the extra change once.

### Added

- **Level 9: Classic McEliece in key wraps.** Level 7 had no second kind of public-key encryption. A key wrap for a level 9 host takes four exchanges, and each must hold: X25519 (curves), ML-KEM-1024 (lattices), Classic McEliece 6688128 (codes) and the shared secret (no public-key scheme at all).
  - `CAPSULE_LEVEL=9` when a host's secret is first made.
  - The megabyte of public key travels only in the host file. The host's key carries its hash, so the id names it and a host file with another key under that id is refused. A seal grows by 300 bytes; orders, cards and the ledger do not grow.
  - The host works the key out once (a second or two) and keeps it in `host.mceliece`.
- **The Classic McEliece implementation**, carried in `internal/mceliece/`: the one written for Cloudflare's CIRCL (pull request 378), which CIRCL did not merge, under CIRCL's BSD licence. It is checked against the ten known answers of the reference implementation, and against the hash PQClean publishes for its own implementation in C, with which it shares no code.
- **A shared secret for each sealer.** `capsule host -secret -for <name>` gives one that is that sealer's own. A name on a line of `shared.withdrawn` withdraws it: nothing sealed with it opens on that host any more, and nobody else has to change theirs. The unnamed secret can be withdrawn too, as `-`.
- **A mesh secret: a third wall for tunnels.** The same 32 bytes in `mesh.secret` on every host of a mesh go into every tunnel secret, beside WireGuard's exchange and the ML-KEM chain. A host that has one makes no tunnel without it; a peer that lacks it or holds another cannot complete a handshake.
- `test/levels.sh` covers level 9 and named secrets; `test/mesh.sh` the mesh secret, on real tunnels; `TestLevelNine`, `TestNamedSharedSecrets` and `TestMeshSecretIsAThirdWall` take each apart.

### Unchanged

- Levels 3, 5 and 7, their keys, hosts and ids, and every seal made for them. A seal made by 0.9.0 or 0.10.0 for a level 7 host opens as before.

### Known issues and limits

- **The Classic McEliece code has not been reviewed for constant time.** It is a translation of the reference implementation, which is written to run in constant time; nobody has checked that the translation kept that. It is therefore one of four exchanges and never the only one.
- **A level 9 host file is 1.4 MB**, and whoever wraps a key for the host needs it, not only its small key: a sealer, a host returning an order's result to a level 9 operator, a tissue placing an encrypted cell there. They find it in `shared.d/`, as `<name>.host`.
- **A named secret follows from the host's own secret and its name.** Withdrawing it is done on the host; a withdrawn name cannot be used again, so the sealer gets a secret under another name.
- **A capsule takes the mesh secret it finds when it starts.** Giving a mesh one, or another, means starting its capsules again; until then old and new ends cannot reach each other.
- **The mesh secret is one secret for the whole mesh**, kept in a file on every host. Whoever obtains it has passed that wall and still faces the other two.
- **The first secret of a tunnel chain still stands alone** for one epoch at most, as in 0.9.0.
- **The classical half is unchanged**: X25519 and Ed25519.
- **0.10.0 and older do not know level 9, named secrets or the mesh secret.** They refuse a level 9 host's secret; they cannot open a seal made with a named secret; and they cannot complete a handshake with a host that has a mesh secret.

## 0.10.0

A dashboard (#33): what `capsule metrics` knows, as a page with charts, for as long as a command runs. capsule still has no daemon and collects nothing new.

### Tested on

Every suite, as root and without root, on Debian 12, Ubuntu 22.04, 24.04 and 26.04, Rocky Linux 9, Fedora 43 and openSUSE Leap 15.6 (x86-64), the dashboard suite among them. On Alpine 3.23, as root: the suites that do not need systemd, the dashboard suite among them. The page was driven in Chrome on macOS (`test/dashboard.mjs`, 20 checks) against recorded and live telemetry.

### Added

- **`capsule dashboard`** prints an address and serves one page there until it is ended.
  - **The host at a glance**: how many capsules are running, which are worth a look, cores and memory in use now.
  - **Every capsule with telemetry**: running or stopped, cores over the period as a small line, memory against its limit, processes, runs ended, and the notes of `capsule metrics`, each as a shape and words.
  - **One capsule**: charts of CPU, memory with its limit, processes, time spent waiting (for a CPU, memory, a disk), bytes read and written, and time held back by its CPU limit; where runs began and ended; its starts and exits; the last entries about it in the host's signed record.
  - **Periods** from 15 minutes to 7 days. The page reads again every five seconds. The pointer, or the arrow keys, mark one moment on all six charts at once. The figures can be read as a table instead.
  - Light and dark, by the system's setting. `#<name>/<seconds>` in the address opens a view directly.
- **It is not a service.** It reads the telemetry files that are there, keeps in memory what it has read, and is gone when the command ends.
- **It reads for whoever started it, and nobody else.**
  - It listens on the machine itself only; another address is refused. From elsewhere: `ssh -L 7070:127.0.0.1:7070 <host>`.
  - The address carries a key made for that run. The browser keeps it as a cookie the page's scripts cannot read, and the address is tidied. Without it nothing is answered, so another user of the machine cannot read through the port what the files' permissions deny them.
  - A request that names the machine as anything but itself is refused, which is what a page elsewhere would need to reach it through a browser.
  - It answers reads only, and the page loads nothing from outside itself.
- `test/dashboard.sh`, on a host with a capsule running; `test/dashboard.mjs`, which drives the page in a real browser; unit tests for who is answered and for the figures.

### Known issues and limits

- **One host.** The dashboard shows the host it runs on. There is no view across hosts yet; `capsule order ... metrics` returns a host's figures as text.
- **It shows the telemetry of whoever runs it**: as root, the host's capsules; as a user, that user's own.
- **"Running" is judged from telemetry**: a capsule whose last measurement is older than three intervals is shown as stopped. With telemetry turned off there is nothing to show.
- **A capsule with several instances is shown as their sum**, not instance by instance.
- **The printed address is a password until the command ends.** It appears on the terminal and, once, in the browser's history before it is tidied.
- **The host's record is shown, not checked.** `capsule log` checks its chain.
- **Charts hold 360 steps.** Over seven days a step is 28 minutes: a spike shorter than that shows in memory, processes and waiting (the highest in the step) but is averaged in CPU and disk.
- **The page in a browser is tested with Chrome only.**

## 0.9.0

A third wall, and tunnel secrets that form an endless chain (#31). Both of capsule's post-quantum schemes, ML-KEM and ML-DSA, rest on lattices. This release adds protection that does not. capsule invents no cipher for it: every part is a published standard, and the composition is tested here.

### Tested on

Every suite, as root and without root, on Debian 12, Ubuntu 22.04, 24.04 and 26.04, Rocky Linux 9, Fedora 43 and openSUSE Leap 15.6 (x86-64), with `test/levels.sh` given the 0.7.0 binary. On Alpine 3.23, as root: the suites that do not need systemd.

On Debian 12, Ubuntu 24.04 and Rocky Linux 9 every suite was run a second time with all keys and hosts at level 7. All passed but one run of one suite: see the known issues.

### Added

- **Level 7, for whoever asks for it.** Level 5 with a third part that shares no mathematics with the other two.
  - **Signatures carry a third signature, SLH-DSA-SHA2-256f** (FIPS 205), beside Ed25519 and ML-DSA-87. It needs only a hash function to hold. All three must verify; a level 7 signature with its third part cut off is refused, though what is left is a whole level 5 signature.
  - **A key wrap for a level 7 host mixes in a secret the sealer and the host share**, beside X25519 and ML-KEM-1024. No public-key scheme is involved in that part. Sealing for such a host without the secret is refused; a wrap made with another secret does not open even with both of the host's private keys.
  - `capsule keygen -level 7`; `CAPSULE_LEVEL=7` when a host's secret is first made; `capsule host -secret`; `capsule seal -shared` and `capsule build -shared`, or the secret kept in `shared.d/` of the settings folder. A host seals for itself with no file.
- **Tunnel secrets form a chain, at every level.** The ML-KEM secret mixed into each WireGuard tunnel was made afresh each hour. Now each is the hash of the one before and two new secrets, one of them exchanged with a one-time ML-KEM-1024 key that exists for that step only. Both ends then destroy the previous key and the one-time key.
  - Reading a tunnel's traffic takes breaking every exchange since its chain began.
  - What is taken from a host later, its secret included, opens nothing sent before under a chained secret.
  - An end that cannot follow says so and is given a new chain at once. Ends from before 0.9.0 go on as they did, and tunnels between the two kinds work.
- `test/levels.sh` covers level 7; `test/cell.sh` covers the chain; `TestTunnelSecretsFormAChain` and `TestLevelSeven` take both apart step by step.

### Changed

Every suite was run with all keys and hosts at level 7, to find what 50 KB signatures do not fit through. What that found:

- **A grant signed with a level 7 key did not fit in the one datagram a cell presents it in.** Such a grant now travels deflated (57 KB; a datagram holds 65). Smaller grants travel as before.
- **An order whose answer cannot be wrapped for its sender is not carried out**, and the host's record says why. Before, it was carried out and nobody was told. This is what a level 7 operator meets on a host that does not hold the operator's shared secret.
- **A `log` order's answer keeps the newest lines when it is too long**, not the oldest, and an answer holds 256 KB (before: 64), room for a few entries of a level 7 host's record.

### Unchanged

- Levels 3 and 5, their keys, hosts and ids. Nothing has to be made again. Level 5 remains what `keygen` and a new host give.

### Known issues and limits

- **One unexplained failure.** With all hosts at level 7, `test/tissue.sh` without root failed once on Ubuntu 24.04 while three other VMs were busy on the same machine: a cell was started and stopped again at once, repeatedly. The same suite at level 7 passed on Debian 12 and Rocky Linux 9, and then twelve times in a row on that Ubuntu, six of them under deliberate load. It could not be made to happen again and its cause is not known.
- **Level 7 has no second kind of public-key encryption.** A code-based scheme (Classic McEliece, HQC) was the plan. There is no implementation in Go under a licence capsule can ship: the maintained one is AGPL. The shared secret is the wall that does not need one, at the price that it has to be carried to whoever seals.
- **One shared secret per host**, for all who seal for it, and it follows from the host's own secret: it cannot be changed without making the host anew. Whoever obtains it has passed that wall and still faces the other two.
- **Whoever wraps a key for a level 7 host needs its secret**, not only sealers: a host returning an order's result to a level 7 operator, a host granting it a volume, a tissue placing an encrypted cell on it. They find it in `shared.d/`.
- **Level 7 signatures are about 50 KB** (73 KB as written in a file). Everything a level 7 key signs grows by that: a seal, each log entry of a level 7 host, each card and receipt.
- **A host is level 7 from its first use or not at all**, like levels 3 and 5: the level is part of its identity.
- **0.8.0 and older do not know level 7**: they refuse what a level 7 key signed and the secret of a level 7 host. Replace capsule everywhere first.
- **Tunnels have two walls, not three.** WireGuard's own exchange and the ML-KEM chain; there is no shared secret in a tunnel.
- **The first secret of a chain stands alone**, for one epoch at most (an hour): there is no one-time key behind it yet. It is as strong as every secret was in 0.8.0.
- **A chain can be made to begin again.** Whoever can write to the cards folder can claim an end lost its place. The new chain's first secret then stands alone, which is what every secret did before 0.9.0, so nothing is lost against 0.8.0; the gain of the chain is.
- **A chain begins again when an end loses what it kept**: its data folder was cleared, or a whole epoch passed while it was not running.
- **The chain's protection of the past needs the past destroyed.** Each end overwrites the file it keeps; on storage that keeps old versions (snapshots, some flash) an old key may outlive that.
- **A host's level 7 does not change what its capsules' tunnels use** beyond level 5: ML-KEM-1024.

## 0.8.0

Post-quantum keys at the highest level (#29). capsule's signatures and key wraps were already hybrid, a classical scheme with a post-quantum one; the post-quantum half is now the strongest of the levels the standards define.

### Tested on

Every suite, as root and without root, on Debian 12, Ubuntu 22.04, 24.04 and 26.04, Rocky Linux 9, Fedora 43 and openSUSE Leap 15.6 (x86-64), with `test/levels.sh` given the 0.7.0 binary: a key, a host and an encrypted capsule it made are carried over. On Alpine 3.23, as root: the suites that do not need systemd.

### Measured again

The notes of `capsule metrics` are unchanged from 0.7.0. Its figures came from data the constants were chosen on, so four new farms were recorded with 0.7.0 (eight hours, ten capsules each, other seeds) and measured the same way with nothing adjusted: 58 faults over 128 capsule-hours.

| | 0.7.0's own data | New data |
|---|---|---|
| Faults noted | 43 of 56 | 53 of 58 |
| False alarms per capsule per hour | 0.11 | 0.10 |
| ... on capsules that run a job every few minutes | 0.47 | 0.43 |
| Storms of disk writes, noted | 1 of 6 (bytes were not recorded) | 7 of 7 |
| Programs that stopped, noted | 6 of 13 | 2 of 7 |
| Median time to a note | 15 s | 38 s |

The rate of false alarms held. Disk storms are noted now that bytes are recorded. A program that stops is still the weak spot.

### Changed

- **`capsule keygen` makes level 5 keys**: Ed25519 with ML-DSA-87 (before: ML-DSA-65). A public key is 2,624 bytes and a signature 4,691.
- **A new host's keys are level 5.** The key capsules are encrypted for is X25519 with ML-KEM-1024 (before: ML-KEM-768); the key that signs its log, receipts and cards is Ed25519 with ML-DSA-87; the keys of its mesh instances are ML-KEM-1024, so the secret mixed into each WireGuard tunnel is exchanged at that level.
- **Level 5 key wraps derive their key with HKDF-SHA-512.**
- **`capsule host` prints the level** of the host's keys.

### Unchanged, on purpose

- **Keys and hosts from before keep their level, their ids and everything made with them.** A signing key file from before 0.8.0 is read as the level 3 key it is. A host whose secret is from before 0.8.0 stays level 3. Sealed and encrypted capsules, approvals, cards, logs, volumes and tissues carry on with no step to take.
- **A key's level is told by its length, and nothing is verified or opened at another level than the key's own.** A signature of one level under a key of the other is refused; there is no setting to negotiate a level down.
- Hosts of both levels share tunnels: the secret is made for the receiving instance's key.

### Added

- `test/levels.sh`: both levels, every pairing of key and host, and, given an older binary, a key, a host and an encrypted capsule made by it carried over to this version.
- Unit tests hold the ids 0.7.0 gave for a fixed seed, so a level 3 key cannot change unnoticed.

### Known issues and limits

- **Replace capsule on every host before making new keys.** 0.7.0 and older do not know level 5: they refuse a seal, approval, card or order signed with a new key, the log and receipts of a new host, and the card of a mesh instance on a new host. They also refuse to read a new host's secret, rather than misread it.
- **An older host is not raised in place.** Its level is part of its identity. To raise it, move its `host.key` away and let a new one be made: that is a new host with new ids. Capsules encrypted for the old id must be sealed again for the new one, and its encrypted volumes and its place in a tissue do not follow.
- **An older signing key is not raised either**: make a new key and put it where the old one was trusted.
- **The classical half is unchanged**: X25519 and Ed25519, about as strong as level 1 against an ordinary computer. It is the safeguard against a flaw in the newer schemes, not the protection against a quantum computer.
- **Key ids are SHA-256**, as before.
- **Time locks are still not post-quantum**: they rest on the drand network's own cryptography.
- **Bigger keys and signatures**: whatever carries a signature and its key (a seal, an approval, a card, a log entry) grows by about 2.6 KB over 0.7.0.
- ML-DSA comes from `github.com/cloudflare/circl`, as before; Go's standard library has ML-KEM but no ML-DSA yet.

## 0.7.0

Telemetry that knows a rhythm (#27). The notes of `capsule metrics` were measured against incidents at known times, and what the measurement showed was fixed.

### Measured

Four farms (`test/farm.sh`) of ten capsules each ran for eight hours, with a fault injected every five to fifteen minutes. Every ten seconds of the last 40% of each farm, the test asks what `capsule metrics -since 1m` would have said. That is 56 faults over 128 capsule-hours.

| | 0.6.0 | 0.7.0 |
|---|---|---|
| Faults noted | 43 of 56 | 43 of 56 |
| False alarms per capsule per hour | 2.16 | 0.11 |
| ... on capsules that run a job every few minutes | 10.7 | 0.47 |
| Programs that stopped, noted | 3 of 13 | 6 of 13 |
| Median time to a note | 14 s | 15 s |

### Tested on

Every suite, as root and without root, on Debian 12, Ubuntu 22.04, 24.04 and 26.04, Rocky Linux 9, Fedora 43 and openSUSE Leap 15.6 (x86-64). On Alpine 3.23, as root: the suites that do not need systemd, now with the telemetry suite among them.

### Changed

- **A program with a rhythm is no longer called unusual each time it runs.** A level the capsule has been at on three or more separate occasions is its usual too, however far from its median. This is what a job every few minutes, or a busy hour every day, needs.
- **A sudden fall is no longer hidden by a slow curve.** The past is cut into stretches as long as the period asked for, and a deviation is now how much the capsule ordinarily moves from one stretch to the next. A program whose load wanders through the day and then stops is noted; before, the spread of the whole day hid it. With fewer than ten earlier stretches, the comparison is the one 0.6.0 made.

### Added

- **Disk use is compared**: bytes read and written per second, with the notes `writes-unusual` and `reads-unusual`.
- **`TestNotesAgainstAFarm`**, the measurement above, in the repository: `CAPSULE_FARMS=<folders> go test -run NotesAgainstAFarm -v`. A change to the notes can now be judged by the same yardstick.
- The codes of all notes are listed in `docs/CLI.md`.

### Fixed

- **Disk reads and writes were never recorded.** capsule did not turn on the `io` controller for its cgroups, so there was nothing to read and `rb` and `wb` were always absent. They are recorded now, as root and without root.

### Known issues and limits

- **What keeps coming back becomes usual.** A fault that returns to the same level on three separate occasions is no longer noted as unusual from the fourth on. Kills for memory, throttling, failed runs and memory near its limit are noted regardless.
- **The figures above are from programs written to behave like programs** (`test/loadgen`), not from real ones, and the three constants were chosen with the same data in view, so 0.11 is on the favourable side. Across the settings tried it stayed between 0.09 and 0.20.
- **7 of 13 stopped programs are still missed.** A program that idles most of the time looks the same stopped; capsule sees its cgroup, not what it is doing.
- **Disk storms were not measured again.** The farms were recorded before disk bytes were, so the table says nothing about `writes-unusual`; it is covered by `test/telemetry.sh` and the unit tests only.
- **Disk bytes are those that reach a disk.** Writes to memory (`/tmp`, `/dev/shm`) and reads served from the page cache do not count. Without root, they need the `io` controller delegated to the user, which the installer has set up since 0.5.0; where it is not, disk figures are silently absent.
- **Telemetry written by 0.6.0 has no disk figures**, so disk use has no past to be compared with until new lines have been written.
- Limits carried over from 0.6.0 still apply: per capsule only, no network figures, not in `capsule tissue status`.

## 0.6.0

Telemetry (#20): capsule now records what each capsule does over time and says when it departs from its own past. It is the first step towards an assistant that watches a fleet; this release is the part that needs no model.

### Added

- **Telemetry.** Each capsule's supervisor writes a line every ten seconds: cores in use, throttling, memory, kills for memory, processes, pressure (time spent waiting for a CPU, memory or a disk) and disk bytes, with a line at start and at exit. No collector, no daemon: plain files under the data folder, readable by their owner only, kept a week.
- **`capsule metrics`** sums a period up per capsule and notes what is out of the ordinary. Kills for memory, heavy throttling, memory near its limit, repeated failures and a steady climb towards the memory limit (with the time left) are noted whatever came before. CPU, memory, processes and pressure are compared with the capsule's own past by median, so only a departure from its usual is reported. `-json` gives the figures and a code for each note.
- **A `metrics` order** returns the same from a host.
- **`/etc/capsule/telemetry`** sets the interval (`every`, 1s to 10m) and how long lines are kept (`keep`), or turns recording `off`.
- `test/telemetry.sh`.

### Known issues and limits

- **A comparison, not a diagnosis.** The notes say what changed, not why. Nothing here is learned: the threshold (six robust standard deviations) and the 30 earlier measurements a comparison needs are fixed.
- **Per capsule only.** The host itself (its load, its disks, its ledger) is not recorded, and nothing compares one host with another.
- **No network figures**, and nothing from inside the program: capsule sees the capsule's cgroup, not what the program is doing.
- **Not yet in `capsule tissue status`.** Each host's telemetry is read on that host or by an order.
- **A capsule that lives under a second** may leave only its start and exit lines.
- Each running capsule's supervisor wakes once per interval to read a handful of small files. The cost was not measured separately.
- Limits carried over from 0.5.0 still apply.

## 0.5.0

Linux distributions other than Ubuntu (#15). Until now capsule had only ever been run on Ubuntu.

### Tested on

Every suite, as root and without root, on x86-64 virtual machines:

| Distribution | Kernel | systemd | Security module |
|---|---|---|---|
| Debian 12 | 6.1 | 252 | AppArmor |
| Ubuntu 22.04 | 5.15 | 249 | AppArmor |
| Ubuntu 24.04 | 6.8 | 255 | AppArmor |
| Ubuntu 26.04 | 7.0 | 259 | AppArmor |
| Rocky Linux 9.9 | 5.14 | 252 | SELinux, enforcing |
| Fedora 43 | 6.17 | 258 | SELinux, enforcing |
| openSUSE Leap 15.6 | 6.4 | 254 | AppArmor |

Also on Ubuntu 25.04 on arm64, as before. On Alpine 3.23 (kernel 6.18, OpenRC, musl), as root: the smoke, mesh, cell, scale, latency, end-to-end and guide suites.

### Added

- **Encryption on the RHEL family.** Its kernels list ext4 encryption and then refuse the key, so encrypted volumes and the encrypted store failed there. Capsule now tries ext4's own encryption on a scrap filesystem and, where it does not work, encrypts the whole volume with dm-crypt (AES-256-XTS, through `cryptsetup`, the key passed over a pipe). An image carries a header that says which way it was made.
- **An OpenRC service script** (`dist/openrc/capsule`), installed on hosts with OpenRC, reading the same `/etc/capsule/apps/<name>.env` as the systemd unit.
- The install guide lists the supported distributions and the packages each needs.

### Fixed

- **`sudo capsule` was "command not found" on Rocky and openSUSE**, where sudo does not look in `/usr/local/bin`. The installer adds a link in `/usr/bin` on such hosts.
- **Without root on openSUSE, capsules got no CPU or memory limits and no dedicated cores**: its own systemd settings, read after capsule's, took the controllers away again. The setting is now named to be read last (`90-capsule.conf`).
- **`mkfs.ext4` and `cryptsetup` were not found** where root's PATH has no `sbin` (Debian after `su`).
- The helper may now use the kernel's crypto socket, which `cryptsetup` needs.
- Test scripts assumed Debian's name for `::1`, GNU `sed`, a busybox with every command built in, and systemd for the service tests.

### Known issues and limits

- **Alpine and other hosts without systemd: as root only.** Running without root, the helper, `run` orders and the tissue rely on systemd and do not work there (#16).
- **Debian needs `dbus-user-session`** for orders obeyed without root from a user's own shell; the installed timer does not need it.
- **The tests need Debian's build of busybox.** Fedora's package fails its own signature check, openSUSE's cannot look up names, and the RHEL family's lacks commands. Capsule itself needs no busybox.
- **Not tested:** arm64 on distributions other than Ubuntu, RHEL itself (Rocky stands in for it), Arch, and anything older than the kernels listed.
- A volume encrypted on one kind of kernel opens on the other only if that kernel supports the way it was made: an ext4-encrypted volume moved to a RHEL-family host will not open there.
- Limits carried over from 0.4.0 still apply.

## 0.4.0

The latency profile on real hardware (#9): measured, run with a kernel-bypass stack, and no longer root only.

### Added

- **The latency profile without root.** A member of the `capsule` group gets dedicated cores, locked memory, real-time priority, huge pages and a network interface through the helper, each only if the operator's `/etc/capsule/latency` has a line for it (`cores`, `memory_lock`, `realtime`, `hugepages`, `nic <name>`). The helper keeps one account of dedicated cores for the whole host, root's capsules included, so no two capsules ever share one.
- **`latency.realtime`**: the program may give its threads `SCHED_FIFO` or `SCHED_RR` priority. Without it a program in a capsule could not, having no privileges.
- **`/dev/shm` in every capsule**, counted against its memory limit. Programs that use POSIX shared memory failed without it.
- **A read-only `/sys` for capsules with a `latency` section.** `libnuma` and DPDK read the machine's layout there.
- `test/bench-latency.sh` measures the profile against the bare host with `oslat` and `cyclictest`; `test/dpdk.sh` runs DPDK's `testpmd` in a capsule on a real card. `test/latency.sh` now also runs without root.
- The installer hands users the `cpu` and `cpuset` controllers (`user@.service.d/10-capsule.conf`).

### Measured

One Xeon E3-1245 v5 (4 cores, 8 threads, Ubuntu 22.04, kernel 5.15), cores 2 and 3 with their siblings isolated at boot, every other core loaded by `stress-ng` in an ordinary capsule, 120 seconds per line, microseconds:

| Where the program ran | Instrument | Min | Average | Worst |
|---|---|---|---|---|
| Host, isolated core | `oslat` | 1 | 1.000 | 23 |
| Capsule, latency profile | `oslat` | 1 | 1.000 | 20 |
| Host, shared core | `oslat` | 1 | 1.001 | 11686 |
| Capsule, shared cores | `oslat` | 1 | 1.000 | 8001 |
| Host, isolated core | `cyclictest` | 2 | 2 | 20 |
| Capsule, latency profile | `cyclictest` | 2 | 2 | 14 |
| Host, shared core | `cyclictest` | 3 | 7 | 1930 |
| Capsule, shared cores | `cyclictest` | 3 | 7 | 2376 |

- A capsule with the profile behaves like the program run directly on the host.
- A real network port (Intel I350) was handed to a capsule, addressed, routed and returned, as root and without root.
- DPDK's `testpmd` took the same port through `vfio-pci` inside a capsule, brought the link up and received packets, as root and without root. It needed `cores`, `memory_lock`, `hugepages` and two `devices`, and a writable `/var/run`.

### Fixed

- **Dedicated cores were not applied on kernels before 6.4.** There the first process of a capsule started on every core, whatever its cgroup said, and the program inherited that. The same held for the fence that keeps ordinary capsules off reserved cores, and for commands run by an `exec` order. Found on Ubuntu 22.04; no test machine until now had such a kernel.
- **The installer failed on Ubuntu 22.04**, whose AppArmor cannot read the profile and does not need it.
- **CPU limits did not work without root on Ubuntu 22.04**, where systemd gives users only the memory and process controllers. The installer's new setting corrects that.
- `test/latency.sh` assumed a four-core machine.

### Known issues and limits

- **No latency across a wire.** Everything above was measured inside one machine. Round trips between two machines through a handed-over card or DPDK need a second machine on the same private network (#9 stays open for this).
- **One machine, one card.** The numbers are from a 2015 processor and the DPDK run from one Intel card; other hardware may ask for more. OpenOnload has not been tried.
- **An IOMMU group leaves the host whole.** Giving a card to DPDK takes every device of its group from the kernel. On the test machine that was both network ports.
- **`/sys` is not given to a capsule that shares the host's network when run without root**; the kernel refuses it.
- **Limits lifted through the helper apply to a process of the caller's, not only to a capsule.** A user the operator has allowed `memory_lock` or `realtime` can have either for any program they run.
- A user's session gets `cpuset` only from their next login after installing.
- Limits carried over from 0.3.1 still apply, except that the latency profile is no longer unbenchmarked or root only.

## 0.3.1

### Added

- `/run/capsule/heard`: how many other instances of its cell a supervisor hears. A standby can only notice its holder going silent once it has heard it, and this shows when that is so.
- `test/fleet.sh`: a tissue on three separate machines, driven over SSH (#11).

### Tested on real machines

Three 2-CPU servers (Ubuntu 26.04, kernel 7.0, x86-64) on a private network, with the ledger first in a folder shared over NFS and then in an S3-compatible object store.

- Every single-host suite passes on that kernel and release, a newer pair than the project had been run on. The latency suite was not run: it needs four cores.
- The object store passes `capsule ledger check`: create-once held in every race.
- One order was answered by all three machines in 9 to 11 seconds, each picking it up on its own timer.
- A tissue placed two instances on two machines in 7 to 12 seconds.
- A caller on the third machine reached both instances through WireGuard tunnels between the machines.
- One machine was rebooted. With the ledger in the object store the standby was running its instance 20 to 26 seconds later, in four runs. The rebooted machine did not start a third copy.
- A hot standby on another machine took over after 102 to 117 ms of silence, with `detect` at 100 ms.
- A drained machine's cell restarted on another machine with the same data 12 to 22 seconds later.

### Found

- **A ledger on NFS needs `noac,lookupcache=none`.** With default caching the hosts did not see each other's orders for up to a minute. `capsule ledger check` cannot detect this, as it runs on one host.
- **NFS can stall a takeover by its lease time.** In one run with the ledger on NFS, the surviving machines' reads hung for about 90 seconds after the third was rebooted, and the takeover took 112 seconds. That is NFS version 4 holding the dead client's state. It did not happen with the object store.
- **Tunnels form more slowly when cards are shared over NFS**, because a change made by another host is seen by polling every 2 seconds. A caller that starts and connects at once may at first see only some of the instances.
- **A standby that has not yet heard its holder does not take over.** One run froze the holder before the two had heard each other, and nothing happened. That is intended, but it was invisible; `/run/capsule/heard` now shows it.

### Known issues and limits

- Cards for the mesh still need a folder the hosts share; they do not travel through the ledger.
- Everything listed under 0.3.0 still applies.

## 0.3.0

### Added

- **Takeover in milliseconds** (#4). A cell with a hot standby and `detect` (for example `"50ms"`) has its instances watch each other directly over the mesh. The standby promotes itself the moment the holder falls silent, with no ledger and no timer on the path. Measured with `detect` at 100 ms: 99 to 118 ms on the arm64 test machine, 260 to 297 ms on the emulated x86-64 one.
- **Roles** (#4). A program in a tissue reads `/run/capsule/role`: `holder`, `standby`, or `holder promoted`.
- **Strict takeover is enforced by the supervisor** (#4). A strict cell's own supervisor stops it when its lease runs out unrenewed, even if nothing else on the host is running.
- **Data follows its cell** (#6). `snapshot` on a cell with volumes ships encrypted copies of them, and a host taking the cell over restores the latest first.
- **Draining a host**: `"drain": true` hands over everything a host holds, with a last snapshot of any data, before it is taken out of the tissue.
- **Devices for the latency profile** (#5): `latency.devices` gives a capsule device files of the host, which with huge pages and locked memory is what a kernel-bypass network stack asks for.
- `/etc/capsule/advertise`: a host's address for the mesh, set once for every capsule it runs.

### Known issues and limits

- **Millisecond takeover needs the mesh.** The instances reach each other through their tunnels, so the cell must use `network: mesh` or `cell`, and the hosts must share their cards. A warm standby still waits for a lease to lapse.
- **A promoted standby and a slow holder can overlap.** If the holder was only stalled and comes back within its lease, both believed they were the holder for that moment. The tissue then makes the standby a standby again. Use `takeover: strict` where that must never happen.
- **A crash loses up to one snapshot interval.** Snapshots are periodic copies, not replication. A drain loses nothing.
- **Live snapshots need a sized volume.** A plain volume is copied only when its cell is stopped, which a drain does; a cell on plain volumes that crashes stays pinned to its host.
- **Encrypted volumes** come back on another host only if that host can open them (`recovery.d`, or `capsule volumes -grant`).
- **Taking a host out without draining it** leaves its cells with data unable to move, and its last leases are simply ignored.
- **The latency profile is still unbenchmarked**, needs root, and no kernel-bypass stack has been run in a capsule (#9).
- **Tested against a shared-directory ledger, on one machine playing several hosts.**
- Everything listed under 0.2.0 that is not named above still applies.

## 0.2.0

### Added

- **The tissue: orchestration without a scheduler** (#2, #3, #4, #7). An operator signs which cells must be alive; hosts keep it true between them, with no control plane and no leader.
  - Cells are grown because something needs them, read from the sealed manifests, and stopped when nothing does.
  - A vacant slot goes to a host by a draw from the drand beacon: unpredictable beforehand, the same for every host, and checkable afterwards.
  - Slots are held by leases with terms. A lapsed lease is taken over; the old holder stands down when it sees the higher term.
  - Warm and hot standbys; per cell, fast or strict takeover.
  - New releases roll out a few instances at a time in an order the beacon picks. A release that does not stay up is put back and held back on every host.
  - Signed limits: a maximum per cell, a budget for the tissue, and what each host offers. Placement load is computed from leases and sealed limits, never self-reported.
  - `capsule tissue`, `capsule tissue status`, `capsule tend`.
- **Latency profile** (#5): `latency` in the manifest gives a capsule dedicated cores with no CPU quota, memory from their NUMA node, the right to lock memory, huge pages, and a host network interface of its own.
- `capsule publish` now also keeps a signed history of releases, which is what lets a tissue skip a release that failed.

### Changed

- `capsule-orders.service` also runs `capsule tend`.
- A capsule started by an order or a tissue counts as up only if it stays up, not if it is seen for an instant.

### Fixed

- A mesh capsule failed to start ("installing firewall: numerical result out of range") if a peer it connects out to had no instance yet.
- Restarting a capsule's unit could fail with "already loaded" when systemd had not yet cleared the stopped unit.
- The scale test left one supervisor running after the suite.

### Known issues and limits

- **Not instant.** Hosts act on a 5-second timer. Placement takes a few seconds; taking over from a dead host takes one lease plus a pass (about 35 seconds by default, 12 to 15 with `"lease": 4`). Millisecond failure detection between a holder and its standby is not built (#4 stays open).
- **Cells with volumes do not move.** They only come back on the host that has their data. Shipping snapshots to a standby is not built (#6 stays open).
- **Hot standbys are not told their role.** Both copies run identically; the program must cope with that.
- **Latency profile is unbenchmarked.** It is tested for being applied, on virtual machines. Kernel-bypass stacks (DPDK, OpenOnload) are not supported, and the profile needs root (#5 stays open).
- **Strict takeover depends on the host's timer.** The stop happens on the next pass after the lease can no longer be renewed, not inside the capsule's supervisor.
- **Capsules published with 0.1.0 must be published again** before a tissue can plan with them.
- **Tested against a shared-directory ledger only.** The tissue was not exercised on S3, Vault or Artifactory, or between separate machines.
- Everything listed under 0.1.0 still applies.

## 0.1.0

First release: sealed capsules, the kernel sandbox, hybrid post-quantum signatures and key wraps, policy, the mesh and cells, the fleet ledger, scaling, signed orders in place of SSH, and the helper for running without root.

### Known limits

- Orders give no interactive terminal and do not maintain the host's own operating system.
- Orders were exercised against a shared-directory ledger only.
- Root on a host can read a running capsule's memory.
