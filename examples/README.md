# Example capsules

Five small applications, each built from a CUE file and its source code.

| Example | What it shows | Runtime |
|---|---|---|
| [`python-web`](python-web/) | A web service that keeps data in a volume | Python 3.12 |
| [`python-job`](python-job/) | A batch job that runs once, with a signed receipt | Python 3.12 |
| [`java-web`](java-web/) | A web service scaled to several replicas behind one port | Java 21 |
| [`gpu-llm`](gpu-llm/) | A language model answering over HTTP, computed on a GPU | Python 3.12, PyTorch |
| [`agent-tool`](agent-tool/) | A tool for an agent: it runs the programs it is sent, held to what was sealed | Python 3.12 |

All five work with or without root. `test/examples.sh` builds and runs all
but `gpu-llm`, which needs a host with an NVIDIA GPU; `demo/gpu.sh` runs it
there.

## Before you start

You need capsule installed (see [docs/INSTALL.md](../docs/INSTALL.md)), `curl`,
and a signing key the host trusts:

```sh
capsule keygen dev
sudo install -m 644 dev.pub /etc/capsule/trust.d/dev.pub
```

Without root, skip the second line and add `-trust dev.pub` to each
`capsule run` below.

The first build of each runtime downloads it into `examples/.cache`: Alpine
Linux (3 MB), Python (50 MB) or the Java JDK (200 MB). Later builds reuse it.

## How an example is put together

Each folder holds the application's source and a `capsule.cue`. The build
file names three things, laid one over the next:

```cue
rootfs: {
	from: "../.cache/alpine.tar.gz"                       // a base system
	add: [{from: "../.cache/python.tar.gz", to: "/opt"}]  // the language runtime
	files: "/app/app.py": source: "app.py"                // your code
}
```

`examples/build.sh` downloads what is needed and runs `capsule build`. The
sealed capsule lands in `examples/out/`.

To change an example, edit its source or `capsule.cue` and build again. A
capsule will not run with anything changed since it was sealed.

## python-web: a service that remembers

```sh
sh examples/build.sh python-web dev.key
sudo capsule run -publish 127.0.0.1:8000:8000 examples/out/pyweb
```

In another terminal:

```sh
curl http://127.0.0.1:8000/
# Hello from Python 3.12.16 in a capsule. Visit 1.
curl http://127.0.0.1:8000/
# Hello from Python 3.12.16 in a capsule. Visit 2.
```

Stop it with Ctrl-C and run it again: the count carries on, because it is
kept in a volume. `sudo capsule volumes` shows the data, and
`sudo capsule volumes -rm pyweb` resets it.

Things to try:

- `sudo capsule ps` while it runs, then `sudo capsule resize -memory 256M <id>`.
- Edit `examples/python-web/app.py`, build again, and run: the visits are still there.
- Edit a file under `examples/out/pyweb/rootfs/` and run without building: it is refused.

## python-job: run once, with a receipt

```sh
sh examples/build.sh python-job dev.key
sudo capsule run -receipt receipt.json examples/out/pyjob
# run 1 at 2026-11-23T11:43:07Z result 5c1a9b4e6f0d2a37
```

The job exits when it is done, and so does `capsule run`. Run it again and it
reports `run 2`: its reports accumulate in a volume.

`receipt.json` is this host's signed statement of which sealed capsule ran,
when, its exit status, and a hash of what it printed. Anyone can check it
with the host's signing key id:

```sh
sudo capsule host                  # the "sign" line is the id
capsule receipt -host <sign id> receipt.json
```

Things to try:

- Add `policy: max_runs: 3` to the `capsule` block in `capsule.cue`: the fourth run is refused.
- Add `policy: approvals: {required: 1, signers: ["<contents of dev.id>"]}`: it will not run until you `capsule approve -key dev.key examples/out/pyjob`.

## java-web: several replicas behind one port

```sh
sh examples/build.sh java-web dev.key
sudo capsule run -publish 127.0.0.1:8080:8080 examples/out/javaweb
```

Give it a few seconds: the JVM compiles the source file as it starts. Then:

```sh
curl http://127.0.0.1:8080/
# Hello from Java 21 in a capsule, replica 3f9c2a10.
curl http://127.0.0.1:8080/
# Hello from Java 21 in a capsule, replica b71e04d5.
```

The manifest's `scale` section keeps between two and four replicas running,
and the published port is shared between them. `sudo capsule ps` lists each
replica.

Things to try:

- `sudo capsule kill <id>` on one replica: requests keep being answered, and it is started again within seconds.
- Put load on it (`while true; do curl -s localhost:8080 >/dev/null; done` in a few terminals) and watch `capsule run` report replicas being added, then removed when you stop.

Two details worth knowing for Java:

- A capsule cannot see the host's memory limit files, so the JVM is told its heap size with `-Xmx`. Keep it comfortably below `limits.memory`.
- Each JVM thread counts towards `limits.pids`, so that limit is set higher than for the Python examples.

## gpu-llm: a model on a GPU

This one needs a host with an NVIDIA GPU on which `nvidia-smi` works, and
25 GB of disk. The first build downloads about 10 GB: an Ubuntu base system
(the driver's libraries need the GNU C library, so not Alpine), Python,
PyTorch with its CUDA runtime, and the model, SmolLM2 1.7B Instruct (Apache
2.0), at a fixed revision.

```sh
capsule host -gpus
sh examples/build.sh gpu-llm dev.key
sudo capsule run -publish 127.0.0.1:8080:8080 examples/out/llm
# model loaded on NVIDIA GeForce RTX 5090 in 26 s; listening on 8080
```

In another terminal:

```sh
curl http://127.0.0.1:8080/
# 1711376384 parameters on NVIDIA GeForce RTX 5090, 3264 MiB of its memory in use. POST a question to /ask.
curl -d 'Why should software be signed? One sentence.' http://127.0.0.1:8080/ask
# Software should be signed to ensure its authenticity, integrity, and to protect users from potential security threats and malicious software.
#
# [24 tokens in 0.71 s: 34 tokens a second on NVIDIA GeForce RTX 5090]
```

The model's weights are files of the capsule, so they are sealed with it,
and the capsule has no network to fetch others. The driver is the host's:
the capsule is given its libraries, read-only, and the device file of one
GPU.

Things to try:

- Change one byte of `examples/out/llm/rootfs/model/model.safetensors` and run: it is refused.
- `gpus: {count: 1, driver: "580"}` in `capsule.cue`: a host with an older driver refuses it before it starts.
- Another model: `MODEL=<owner/name> MODEL_REV=<commit> sh examples/fetch.sh model`, then build again.

Two details worth knowing for GPUs:

- The PyTorch that `fetch.sh` installs is the one built for this host's driver. A capsule built on a host with a newer driver may find no GPU on an older one; [docs/GPU.md](../docs/GPU.md) says why.
- The speed is that of plain `transformers` code, written to be read. A serving engine made for the purpose is several times faster on the same GPU.

## agent-tool: a tool for an agent

```sh
sh examples/build.sh agent-tool dev.key
echo 'print(2 ** 100)' | sudo capsule run examples/out/tool
# 1267650600228229401496703205376
```

The capsule's command is Python reading a program on its standard input. It
has no network, a workspace it keeps, and ten seconds for each run.

[`agent.py`](agent-tool/agent.py) is the other side: it starts
`capsule mcp`, the tool server, and sends it seven programs of the kind an
agent writes. It needs `python3` on the host and nothing else:

```sh
python3 examples/agent-tool/agent.py -trust dev.pub examples/out/tool
```

The first three run, and the third finds the file the second wrote. The
next three are refused by what was sealed: the network, a file of the host,
a write outside the workspace. The last never finishes and is ended after
ten seconds. `capsule log` then shows every call.

[docs/AGENT.md](../docs/AGENT.md) goes through it step by step and says
what capsule does not do here; `demo/agent.sh` runs all of it.

Things to try:

- Use `Tool` from `agent.py` in your own agent: `tool.run(program)` returns what the program printed and how it ended.
- Add a package to the tool: put it under `rootfs: add` in `capsule.cue` and build again. The agent cannot install one itself, since the tool is read-only.
- Change `time: "10s"` in `capsule.cue`. Without `limits.time` the tool server refuses to serve the capsule.

## Running an example as a service

```sh
sudo cp -a examples/out/pyweb /var/lib/capsule/apps/pyweb
echo 'CAPSULE_ARGS=-publish 127.0.0.1:8000:8000' | sudo tee /etc/capsule/apps/pyweb.env
sudo systemctl enable --now capsule@pyweb
```

## Using your own application

Copy the closest example and change three things in `capsule.cue`: the
`name`, the `command`, and the `files` (or an `add` entry pointing at a folder
of your code, such as `{from: "build/", to: "/app"}`).

Runtimes must be built for Alpine Linux, which uses the musl C library:
ordinary Linux downloads of Python, Node or Java are built for glibc and will
not start. The two used here are the "musl" builds of
[python-build-standalone](https://github.com/astral-sh/python-build-standalone)
and the "alpine-linux" builds of [Eclipse Temurin](https://adoptium.net).
Alternatively, start from a different base: any Linux root filesystem works
as `from`, including one exported from a Debian or Ubuntu system.
