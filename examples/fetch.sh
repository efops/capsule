#!/bin/sh
# Download what the examples are built from, for this machine's architecture,
# into examples/.cache:   sh examples/fetch.sh [alpine] [python] [java] [glibc] [python-gnu] [gpu-site] [model]
#   alpine  a 3 MB Alpine Linux root filesystem (the base of every example)
#   python  a self-contained CPython 3.12 (about 25 MB)
#   java    the Eclipse Temurin 21 JDK for Alpine (about 200 MB)
#   glibc   an Ubuntu 22.04 base root filesystem (30 MB): what a GPU program is built on
#   python-gnu  the same CPython 3.12, built against the GNU C library
#   gpu-site    PyTorch with its CUDA runtime, and transformers (about 6 GB), put in
#               by pip; the PyTorch is the one built for this host's NVIDIA driver
#   model   a language model, SmolLM2 1.7B Instruct (Apache 2.0, 3.4 GB), at a
#           fixed revision; MODEL=<owner/name> MODEL_REV=<commit> take another
# Files already there are kept. Needs curl.
set -eu
CACHE=$(dirname "$(realpath "$0")")/.cache
mkdir -p "$CACHE"
case $(uname -m) in
  aarch64 | arm64) ARCH=aarch64; JAVA_ARCH=aarch64 ;;
  *) ARCH=x86_64; JAVA_ARCH=x64 ;;
esac
case $ARCH in aarch64) DEB_ARCH=arm64 ;; *) DEB_ARCH=amd64 ;; esac
MODEL=${MODEL:-HuggingFaceTB/SmolLM2-1.7B-Instruct}
MODEL_REV=${MODEL_REV:-31b70e2e869a7173562077fd711b654946d38674}
python_build() { # $1 = musl or gnu: the newest CPython 3.12 built against that C library
  curl -fsSL https://api.github.com/repos/astral-sh/python-build-standalone/releases/latest |
    grep -o "https://[^\"]*cpython-3\.12[^\"]*-$ARCH-unknown-linux-$1-install_only\.tar\.gz" | head -1
}
get() { # $1 = file name in the cache, $2 = URL
  [ -s "$CACHE/$1" ] && return 0
  echo "downloading $1"
  curl -fsSL --retry 3 -o "$CACHE/$1.part" "$2" && mv "$CACHE/$1.part" "$CACHE/$1"
}
for what in "${@:-alpine}"; do
  case $what in
    alpine)
      get alpine.tar.gz "https://dl-cdn.alpinelinux.org/alpine/v3.20/releases/$ARCH/alpine-minirootfs-3.20.3-$ARCH.tar.gz" ;;
    python)
      url=$(python_build musl) # musl is what Alpine uses
      [ -n "$url" ] || { echo "could not find a Python build for $ARCH"; exit 1; }
      get python.tar.gz "$url" ;;
    java)
      get jdk.tar.gz "https://api.adoptium.net/v3/binary/latest/21/ga/alpine-linux/$JAVA_ARCH/jdk/hotspot/normal/eclipse" ;;
    glibc)
      get glibc.tar.gz "https://cdimage.ubuntu.com/ubuntu-base/releases/22.04/release/ubuntu-base-22.04-base-$DEB_ARCH.tar.gz" ;;
    python-gnu)
      url=$(python_build gnu)
      [ -n "$url" ] || { echo "could not find a Python build for $ARCH"; exit 1; }
      get python-gnu.tar.gz "$url" ;;
    gpu-site)
      [ -d "$CACHE/gpu-site/torch" ] && [ -d "$CACHE/gpu-site/transformers" ] && continue
      [ -s "$CACHE/python-gnu.tar.gz" ] || { echo "gpu-site needs python-gnu first"; exit 1; }
      # The CUDA runtime comes with PyTorch and goes into the capsule; the driver
      # is the host's. A runtime newer than the driver knows finds no GPU, so
      # take the PyTorch built for the newest CUDA this host's driver has.
      DRIVER=$(cut -d. -f1 /sys/module/nvidia/version 2>/dev/null || echo 0)
      if [ "$DRIVER" -ge 580 ] || [ "$DRIVER" = 0 ]; then TORCH="torch"
      elif [ "$DRIVER" -ge 570 ]; then TORCH="torch --index-url https://download.pytorch.org/whl/cu128"
      else TORCH="torch --index-url https://download.pytorch.org/whl/cu126"; fi
      echo "installing PyTorch and transformers into gpu-site (about 6 GB)"
      rm -rf "$CACHE/py" "$CACHE/gpu-site.part"; mkdir "$CACHE/py"
      tar -xzf "$CACHE/python-gnu.tar.gz" -C "$CACHE/py"
      # shellcheck disable=SC2086
      "$CACHE/py/python/bin/python3" -m pip install -q --no-cache-dir --disable-pip-version-check --root-user-action=ignore --target "$CACHE/gpu-site.part" $TORCH
      "$CACHE/py/python/bin/python3" -m pip install -q --no-cache-dir --disable-pip-version-check --root-user-action=ignore --target "$CACHE/gpu-site.part" transformers
      rm -rf "$CACHE/py" "$CACHE/gpu-site.part/bin"; mv "$CACHE/gpu-site.part" "$CACHE/gpu-site" ;;
    model)
      [ -s "$CACHE/model/model.safetensors" ] && [ "$(cat "$CACHE/model/.from" 2>/dev/null)" = "$MODEL@$MODEL_REV" ] && continue
      echo "downloading $MODEL at $MODEL_REV"
      rm -rf "$CACHE/model"; mkdir "$CACHE/model"
      for f in config.json generation_config.json tokenizer.json tokenizer_config.json special_tokens_map.json vocab.json merges.txt model.safetensors; do
        curl -fsSL --retry 3 -o "$CACHE/model/$f" "https://huggingface.co/$MODEL/resolve/$MODEL_REV/$f" || { [ "$f" = model.safetensors ] || [ "$f" = config.json ] || [ "$f" = tokenizer.json ] && { echo "could not download $f"; exit 1; }; rm -f "$CACHE/model/$f"; }
      done
      echo "$MODEL@$MODEL_REV" > "$CACHE/model/.from" ;;
    *) echo "unknown: $what (want alpine, python, java, glibc, python-gnu, gpu-site or model)"; exit 1 ;;
  esac
done
