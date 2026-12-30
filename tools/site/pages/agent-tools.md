---
title: A sealed place for an agent's code
description: How capsule gives an agent a signed capsule to run code in, with no network, a time limit and a signed log of every call, and what that does not protect against.
---

# A sealed place for an agent's code

An agent writes code and wants to run it. The code comes from a language
model, out of text that anyone may have put in front of it, so it should
run somewhere that was decided before the agent started.

capsule makes that place a signed folder. **What the code may reach and how
long it may take are sealed, and the agent can change none of it.** Each
call is a run of its own, checked by the host and written into its signed
log.

This comes with capsule 0.24.0, which is not released yet.

```json
{"mcpServers": {"python": {"command": "capsule", "args": ["mcp", "/var/lib/capsule/apps/tool"]}}}
```

## What a call is

`capsule mcp <dir>` is a tool server for one sealed capsule. It speaks the
Model Context Protocol on its standard input and output and offers one
tool, `run`. It is a child of the agent's program, listens on no socket,
and ends with it.

| The agent's program | What it got |
|---|---|
| Adds up a thousand squares | The sum, exit status 0 |
| Writes a file in its workspace, reads it in a later call | The file is there: the workspace is kept |
| Opens a connection to the internet | `Network unreachable` |
| Opens a file of the host | `FileNotFoundError` |
| Writes outside its workspace | `Read-only file system` |
| Loops for ever | Ended after ten seconds |

[The recording](/demo/#agent) shows these on Ubuntu 26.04, without root,
with the log afterwards. A key the tool needs is handed to one run as a
file in memory, and is in no sealed folder and in no log.

## What is not claimed

- capsule limits what the code can do, and not what the model decides.
- The isolation is the kernel's, on the kernel the host itself runs. It is not a virtual machine.
- No language model took part in the recording: its seven programs are fixed.
- The tool server was tried with the protocol's own Python client library; other agent programs have not been tried.
- capsule has one author and has had no independent review.

## Next

- [Tools for an agent](/docs/agent/): from a file to an agent that uses it, with a Python example.
- [Watch the recording](/demo/#agent).
- [A runtime without a daemon](/daemonless-runtime/): why nothing has to stay running.
