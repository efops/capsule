#!/bin/sh
# A language model served from a sealed capsule, on one of the host's GPUs.
#   sh demo/gpu.sh            (as root, or as yourself; needs an NVIDIA GPU, curl,
#                              and 25 GB of disk: the first run downloads about 10 GB)
set -eu
EX=$(realpath "$(dirname "$(realpath "$0")")/../examples") # before lib.sh moves to a folder of its own
. "$(dirname "$0")/lib.sh"
PORT=18088
capsule host -gpus >/dev/null 2>&1 || { echo "this demo needs a host where capsule finds an NVIDIA GPU: capsule host -gpus"; exit 1; }
first() { capsule ps | grep "^$1-" | head -n 1 | cut -d' ' -f1; }

say "What this host has. The driver is the host's; capsule needs nothing else of the maker's."
show capsule host -gpus

say "A signing key. A host runs only what a key it trusts has sealed."
show capsule keygen dev

say "The capsule, as a file: a program, a model's weights, and one GPU."
show "grep -v '^//' $EX/gpu-llm/capsule.cue"

say "What it is built from: a base system, Python, PyTorch with its CUDA runtime, the model."
show sh "$EX/fetch.sh" glibc python-gnu gpu-site model
show "du -sh $EX/.cache/gpu-site $EX/.cache/model | sed 's|$EX/.cache/||'"

say "Build and seal. The GPU and every byte of the model are now part of what is signed."
show capsule build -force -key dev.key -o llm "$EX/gpu-llm/capsule.cue"
show "capsule inspect -trust dev.pub llm | grep -v ^signer"

say "Run it. Its port is published on this machine only."
show "capsule run -trust dev.pub -publish 127.0.0.1:$PORT:8080 llm > llm.out 2>&1 &"
for _ in $(seq 150); do grep -q -e "listening" -e "refus" -e "rror" llm.out 2>/dev/null && break; sleep 2; done
show cat llm.out

say "Ask it."
show "curl -s http://127.0.0.1:$PORT/"
show "curl -s -d 'In two sentences: what is a GPU good for?' http://127.0.0.1:$PORT/ask"
show "curl -s -d 'Why should software be signed? One sentence.' http://127.0.0.1:$PORT/ask"

say "The host's own view: one program on the GPU, and it is the capsule's."
show "nvidia-smi --query-compute-apps=pid,used_memory --format=csv"
show capsule ps

say "Stop it. Then one byte of the model's 3.4 GB is changed, as a bad copy or an intruder would."
show capsule kill "$(first llm)"
wait 2>/dev/null || true
show "printf X | dd of=llm/rootfs/model/model.safetensors bs=1 seek=123456789 conv=notrunc 2>/dev/null"
show capsule run -trust dev.pub llm

say "A capsule cannot take more than it was sealed with. This one asks for one GPU more than the host has."
HAVE=$(capsule host -gpus | grep -c '^gpu ')
rootfs greedy
printf '{"name":"greedy","command":["/bin/sh","-c","true"],"gpus":{"count":%s}}\n' "$((HAVE + 1))" > greedy/capsule.json
show cat greedy/capsule.json
show capsule seal -key dev.key greedy
show "capsule inspect -trust dev.pub greedy | grep -v ^signer"
show capsule run -trust dev.pub greedy

say "Every run and every refusal is in the host's signed log."
show capsule log
