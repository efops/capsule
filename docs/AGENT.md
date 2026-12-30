# Tools for an agent

An agent is a program that lets a language model decide what to do next. It
is most useful when it can run code, and that is where it is most dangerous:
the code is written by a model, out of text that anyone may have put in
front of it.

A capsule gives that code a place to run that was decided beforehand. What
is in it, what it may reach and how long it may take are sealed with a
signature, the host checks them on every run, and every run is in the host's
signed log.

This page takes one tool from a file to an agent that uses it, then says
what the code in it cannot do, what is recorded, and what capsule does not
do for you.

## At a glance

| | |
|---|---|
| A manifest to start from | `capsule init -agent <dir>` |
| A working tool, with Python in it | [`examples/agent-tool`](../examples/README.md#agent-tool-a-tool-for-an-agent) |
| Run one program by hand | `echo 'print(2 ** 100)' \| capsule run <dir>` |
| Give the tool to an agent | `capsule mcp <dir>`, as the command of a tool server |
| End a call that does not finish | `"limits": {"time": "10s"}` |
| Keep files from one call to the next | A volume, such as `/workspace` |
| Hand it a key, for one run | `"secrets": ["API_KEY"]` and `-secret API_KEY=<file>` |
| Its network | None, unless the manifest asks for one |
| See what ran | `capsule log` |
| See it run | [A recording](https://runcapsule.io/demo/#agent), or `sh demo/agent.sh` |
| With root, without root | Both |

## The tool

A tool is a capsule whose command reads what it is to do on its standard
input. This one is Python: it runs the program it is given, in a folder it
keeps.

```cue
capsule: {
	name: "tool"
	command: ["/bin/sh", "-c", "cd /workspace && exec /opt/python/bin/python3 -"]
	env: {
		PYTHONDONTWRITEBYTECODE: "1" // the root filesystem is read-only
		PYTHONUNBUFFERED:        "1"
		HOME:                    "/workspace"
	}
	volumes: [{name: "workspace", path: "/workspace"}] // the one place it can write that is kept
	limits: {memory: "256M", cpus: 1, pids: 64, time: "10s"}
}
rootfs: {
	from: "../.cache/alpine.tar.gz"
	add: [{from: "../.cache/python.tar.gz", to: "/opt"}]
}
```

Build and seal it. The first build downloads Alpine Linux and Python, about
55 MB, into `examples/.cache`:

```sh
capsule keygen dev
sh examples/build.sh agent-tool dev.key
capsule inspect -trust dev.pub examples/out/tool
```

`inspect` shows what was signed: the command, `network none`, the limits
with `time 10s`, and whether this host would run it. The agent can change
none of it. What it sends is input to the sealed command, and never
something the host is asked to trust.

To start from an empty tool instead, `capsule init -agent <dir>` writes a
manifest of this kind whose command is a shell, and you put the programs the
agent may use in its `rootfs/`.

## One call by hand

```sh
echo 'print(2 ** 100)' | capsule run -trust dev.pub examples/out/tool
# 1267650600228229401496703205376
```

A program goes in, its output comes back, and the run is over. This is all
an agent's call is. The examples here pass `-trust dev.pub` so that they
work without root; on a host where the key is in `/etc/capsule/trust.d`,
leave it out.

## From an agent

An agent does not start programs by hand: it is given tools, and the common
way to give it one is a tool server that speaks the Model Context Protocol.
`capsule mcp <dir>` is such a server for one sealed capsule. It offers one
tool, `run`, and every call of it is a `capsule run` of its own.

It is not a daemon. The agent's program starts it as a child, talks to it on
its standard input and output, and it ends when that program does. It
listens on no socket.

[`examples/agent-tool/agent.py`](../examples/agent-tool/agent.py) is the
agent's side: a class of under fifty lines of Python, with nothing outside
the standard library. With that folder on Python's path:

```python
from agent import Tool

tool = Tool("-trust", "dev.pub", "examples/out/tool")
answer, failed = tool.run("print(sum(n * n for n in range(1, 1001)))")
print(answer)
tool.close()
```

```
333833500
--- capsule ---
exit status 0
input sha256:3ef560c28f929482b2baae9b7938e3dfe9cf9fd8609c9ff95f1e924bfd14b97a
output sha256:012809f3c6dd9469434a27f69049f79a7051a64d287283a21c7a2eda8560ea8f
log entry 3 of host I7iKTo6xBDeCKfpW/gepUfVNUyPsDmSHPFrkzI1yFBw=
```

The answer is what the program printed, how it ended, and where the host's
log has it. `failed` is true when the program failed, was ended or was
refused; the answer then carries the reason, so that the model can read it
and try something else.

Run as a program, `agent.py` sends seven programs of the kind an agent
writes, where a language model would be asked for them, and prints each
with its answer:

```sh
python3 examples/agent-tool/agent.py -trust dev.pub examples/out/tool
```

An agent framework or a coding assistant that takes tool servers needs only
the command to start. Many read it from a file of this shape:

```json
{"mcpServers": {"python": {"command": "capsule", "args": ["mcp", "/var/lib/capsule/apps/tool"]}}}
```

Such programs often start a tool server with an empty environment. capsule
expects that: without root it finds the user's own systemd by itself, and
nothing of the server's environment is passed on to the capsule in any case.

## What the code cannot do

These are the seven programs `agent.py` sends, and what came back, on
Ubuntu 26.04 without root. [The recording](https://runcapsule.io/demo/#agent)
shows the same.

| The program | What it got |
|---|---|
| Adds up a thousand squares | `333833500`, exit status 0 |
| Writes `notes.txt` in its workspace | Done |
| In a later call, reads `notes.txt` | What the earlier call wrote: the workspace is kept |
| Opens a connection to `1.1.1.1` | `OSError: [Errno 101] Network unreachable` |
| Opens a file of the host | `FileNotFoundError`: only the capsule's files are there |
| Appends to `/etc/passwd` | `OSError: [Errno 30] Read-only file system` |
| Loops for ever | Ended after ten seconds, exit status 124, `ended: time limit 10s` |

And what holds each of them:

- **The network.** A capsule has none unless its manifest asks, and the manifest is sealed. A tool that must reach one service is better given a cell with that one need than a network: see [the guide](GUIDE.md#cells-named-openings-instead-of-ports).
- **The host's files.** The capsule sees its own root filesystem and its volumes. Nothing of the host is there to be read, and the environment of the program that started the run is not passed on.
- **The tool itself.** The root filesystem is read-only while it runs, and it is sealed: if a file of it is changed on the host afterwards, the next call is refused, and the agent is told so.
- **Time, memory and processes.** `limits.time` ends a call with everything it started. `limits.memory`, `cpus` and `pids` are kept by the kernel, as for any capsule.
- **What it keeps.** `/tmp` is memory and is gone when the call ends. A volume is kept, and is the tool's own: `capsule volumes -rm <name>` removes it. Give it a `size` if what the agent writes must not fill the host's disk; a sized volume needs root or the helper.

## A key for one run

A tool that calls a service needs a key, and a key does not belong in a
sealed folder or in a manifest. The manifest names it, and the run hands it
over:

```json
"secrets": ["API_KEY"]
```

```sh
capsule mcp -secret API_KEY=/etc/keys/service.key /var/lib/capsule/apps/tool
```

The capsule finds it as the file `/run/secrets/API_KEY`, in memory, readable
by the capsule's program only, for that run. The host's log has the name and
never the value. A secret that the manifest does not name is refused.

Whatever the code can read it can also send, if it has a network. A tool
that is handed a key and a network should be one whose programs you chose,
and not one that runs whatever the model writes.

## What is recorded

Every call is two entries in the host's log, signed by the host and chained
to the ones before, so that none can be removed or changed unnoticed:

```
  14  2026-12-30T00:26:19Z  run      tool             tool-d430d51c
  15  2026-12-30T00:26:29Z  exit     tool             tool-d430d51c status=124 ended: time limit 10s
16 entries, chain intact, head sha256:642f210dbf99ba7a0dbf26734689f85f6777beaf79d25a705d13206fd662cbe2
```

The entry for the exit holds the digest of what the agent sent and of what
the capsule printed. The log does not hold the text itself: if you need to
show later what was sent, keep it, and the digest proves it is the same. A
call that was refused is in the log too, with the reason.

## Limits

- **capsule limits what the code can do, and not what the model decides.** Text that misleads the model still misleads it. What changes is how far the result can reach.
- **The isolation is the kernel's**: its namespaces, system call filter and control groups, on the kernel the host itself runs. It is not a virtual machine, and a flaw in the kernel is a way out. For code you would not run on that kernel at all, put the host in a virtual machine of its own.
- **The workspace is the agent's.** What one call writes there the next can read and run. Two agents that should not trust each other get a workspace each, with `-instance`.
- **One call at a time for each server**, with text in and text out. Output beyond `-max-output` is dropped and the answer says how much. Nothing is passed on while a call still runs.
- **The tool server speaks over standard input and output only**, in the protocol's revisions 2024-11-05, 2025-03-26 and 2025-06-18. It was tried with the protocol's own Python client library; other agent programs have not been tried yet.
- **Each call starts a capsule**, which took about 0.3 seconds for this tool on the virtual machine it was tried on. A tool that must answer faster than that is a service, and a service is a capsule that stays up.
- **capsule has one author and has had no independent review.**

## How it is tested

- `test/agent.sh`, as root and without root: the time limit ends a run with what it started and is in the log, a secret reaches one run as a file and is nowhere else, and the digest of the input is recorded.
- `test/mcp.sh`, as root and without root: the tool server's handshake, its one tool, calls with their output, status and log entry, the workspace kept between calls, a call ended at its time limit and the next one running, output over the limit dropped and counted, secrets, a start with an empty environment, and its end when its input is closed.
- `test/examples.sh` builds the tool on this page and runs `agent.py` against it: the seven answers in the table above are checked, with root and without.
- `demo/agent.sh` runs all of it in order and is what the recording shows.
