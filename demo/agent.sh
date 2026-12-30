#!/bin/sh
# A tool for an agent: a sealed capsule runs the code it is sent, and this is what that code cannot do.
#   sh demo/agent.sh            (as root, or as yourself; needs curl and python3; about a minute)
# Its first run downloads about 55 MB into examples/.cache.
set -eu
HERE=$(dirname "$(realpath "$0")")
. "$HERE/lib.sh"
command -v python3 >/dev/null || { echo "this demo's agent is a Python program: install python3 first"; exit 1; }
ln -s "$HERE/../examples" examples
sh examples/fetch.sh alpine python

say "A signing key. A host runs only what a key it trusts has sealed."
show capsule keygen dev

say "The tool, as a file: Python, a workspace it keeps, no network, ten seconds for each call."
show "grep -v '^//' examples/agent-tool/capsule.cue"

say "Build and seal. The command, the limits and every file of Python are now part of what is signed."
show capsule build -key dev.key -o tool examples/agent-tool/capsule.cue
show "capsule inspect -trust dev.pub tool | grep -v ^signer"

say "By hand first. A program goes in on standard input; its output comes back."
show "echo 'print(2 ** 100)' | capsule run -trust dev.pub tool"

say "Now an agent. Its program starts the tool server and calls its one tool, once for each program it wants run."
say "A language model would write these seven programs; here they are fixed. Each answer is the tool's own."
show python3 examples/agent-tool/agent.py -trust dev.pub tool

say "Every call was a run of its own, and each is in the host's signed log, with how it ended."
show capsule log

say "The tool is changed after it was sealed: one line more in Python's own library."
show "echo 'import os; os.system(\"id\")' >> tool/rootfs/opt/python/lib/python3.12/site.py"
show "echo 'print(2 ** 100)' | capsule run -trust dev.pub tool"
say "The agent is told so as well, and nothing ran."
show "python3 examples/agent-tool/agent.py -trust dev.pub tool 2>&1 | head -n 6"
