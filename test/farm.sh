#!/bin/sh
# A telemetry farm: ten capsules behaving like ordinary programs, with
# incidents injected at known times, recorded once a second. What it leaves
# is data to teach and to test a detector with:
#
#   sh test/farm.sh /usr/local/bin/capsule bin/loadgen-linux-amd64 <hours> <dir> [seed]
#
#   <dir>/data/telemetry/<name>/*.jsonl   what each capsule did
#   <dir>/labels.jsonl                    when each incident was, on which capsule, of what kind
#
# The first twenty minutes are left clean. After that one incident at a time,
# two to four minutes long, five to fifteen minutes apart. Run as root or without.
set -eu
CAPSULE=$(realpath "$1"); LOADGEN=$(realpath "$2"); HOURS=$3; DIR=$4; SEED=${5:-1}
mkdir -p "$DIR/conf"; DIR=$(realpath "$DIR"); cd "$DIR"
export CAPSULE_CONFIG="$DIR/conf" CAPSULE_DATA="$DIR/data" CAPSULE_RUN="$DIR/run"
printf 'every 1s\nkeep 60d\n' > conf/telemetry
[ -f dev.key ] || "$CAPSULE" keygen dev >/dev/null
START=$(date +%s); END=$((START + HOURS * 3600))
NAMES="web1 web2 batch1 batch2 cache1 cache2 db1 db2 idle1 idle2"

# The whole plan is drawn now, from the seed, and written down before anything runs.
awk -v seed="$SEED" -v start="$START" -v end="$END" 'BEGIN {
  srand(seed); n = split("web1 web2 batch1 batch2 cache1 cache2 db1 db2 idle1 idle2", names, " ")
  k = split("leak spin threads disk hang crash", kinds, " ")
  for (t = start + 1200; ; ) {
    len = 120 + int(rand() * 121)
    if (t + len > end - 60) break
    printf "{\"start\":%d,\"end\":%d,\"kind\":\"%s\",\"capsule\":\"%s\"}\n", t, t + len, kinds[1 + int(rand() * k)], names[1 + int(rand() * n)]
    t += len + 300 + int(rand() * 601)
  }
}' > labels.jsonl
echo "$START $END" > window
echo "farm: $(wc -l < labels.jsonl) incidents over $HOURS hour(s), until $(date -d @"$END" 2>/dev/null || date -r "$END")"

i=0
for name in $NAMES; do
  i=$((i + 1))
  profile=$(echo "$name" | tr -d 0-9)
  plan=$(grep "\"capsule\":\"$name\"" labels.jsonl | sed 's/{"start":\([0-9]*\),"end":\([0-9]*\),"kind":"\([a-z]*\)".*/\1 \2 \3/' | while read -r s e k; do printf '%s:%s:%s,' "$s" "$((e - s))" "$k"; done)
  rm -rf "$name"; mkdir -p "$name/rootfs/bin"; cp "$LOADGEN" "$name/rootfs/bin/loadgen"
  cat > "$name/capsule.json" <<JSON
{"name":"$name",
 "command":["/bin/loadgen","-profile","$profile","-seed","$((SEED * 100 + i))","-scratch","/data","-incidents","$plan"],
 "limits":{"memory":"400M","cpus":1.5,"pids":1024},
 "volumes":[{"name":"data","path":"/data"}]}
JSON
  "$CAPSULE" seal -key dev.key "$name" >/dev/null
  # Restarted whenever it ends, as a service would be, until the farm's time is up.
  # `|| true`: a capsule that ends with an error is the point of some incidents, not a reason to stop.
  ( while [ "$(date +%s)" -lt "$END" ]; do "$CAPSULE" run -trust "$DIR/dev.pub" "$name" >> "$name.log" 2>&1 || true; sleep 1; done ) &
done
while [ "$(date +%s)" -lt "$END" ]; do sleep 20; done
for id in $("$CAPSULE" ps | grep -E '^(web|batch|cache|db|idle)[12]-' | cut -d' ' -f1); do "$CAPSULE" kill "$id"; done
wait
echo "farm: done; $(cat data/telemetry/*/*.jsonl | wc -l) lines of telemetry"
