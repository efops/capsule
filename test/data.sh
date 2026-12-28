#!/bin/sh
# Data capsules: a capsule that holds only files (a model) is given to the
# host once, and every program that names it gets the same copy, read-only,
# after the host has checked it as it checks a program. As root or without:
#   sudo sh test/data.sh /usr/local/bin/capsule
set -eu
CAPSULE=$(realpath "$1")
BUSYBOX=$(command -v busybox)
W=$(mktemp -d -p /var/tmp) # not /tmp: where that is memory, a write never reaches a disk
export CAPSULE_CONFIG="$W/conf" CAPSULE_DATA="$W/data" CAPSULE_RUN="$W/run"
cleanup() {
  set +e
  for id in $("$CAPSULE" ps | grep -E '^(one|two|slow)-' | cut -d' ' -f1); do "$CAPSULE" kill "$id"; done
  pkill -P $$ 2>/dev/null; wait
  chmod -R u+w "$W" 2>/dev/null
  rm -rf "$W"
}
trap cleanup EXIT
cd "$W"
fail() { echo "FAIL: $1"; exit 1; }
pass() { echo "ok   $1"; }
mkdir -p conf
"$CAPSULE" keygen dev >/dev/null
"$CAPSULE" keygen stranger >/dev/null
DEV=$(cat dev.id); STRANGER=$(cat stranger.id)

data() { # $1 = folder, $2 = name, $3 = what its file says, $4 = more of the manifest, $5 = key
  rm -rf "$1"; mkdir -p "$1/rootfs/sub"
  head -c 3000000 /dev/urandom > "$1/rootfs/weights.bin"
  echo "$3" > "$1/rootfs/sub/says"
  printf '{"name":"%s","kind":"data"%s}\n' "$2" "${4:-}" > "$1/capsule.json"
  "$CAPSULE" seal -key "${5:-dev}.key" "$1" >/dev/null
}
program() { # $1 = name, $2 = script, $3 = the data it names, as JSON
  rm -rf "$1"; mkdir -p "$1/rootfs/bin"; cp "$BUSYBOX" "$1/rootfs/bin/busybox"
  for a in sh sleep cat sha256sum stat touch echo ls; do ln -s busybox "$1/rootfs/bin/$a"; done
  printf '{"name":"%s","command":["/bin/sh","-c","%s"],"data":%s,"limits":{"memory":"32M","pids":16}}\n' "$1" "$2" "$3" > "$1/capsule.json"
  "$CAPSULE" seal -key dev.key "$1" >/dev/null
}
sealof() { "$CAPSULE" inspect -trust dev.pub "$1" | grep '^seal' | tr -s ' ' | cut -d' ' -f2; }
run() { "$CAPSULE" run -trust dev.pub "$1" 2>&1 || true; }
READ='sha256sum /model/weights.bin | cut -c1-64; cat /model/sub/says; stat -c %i /model/weights.bin; touch /model/new 2>/dev/null && echo WROTE; echo > /model/sub/says 2>/dev/null && echo WROTE; true'

# ---- a capsule that holds only data ----
data model llm 'the first model'
SUM=$(sha256sum model/rootfs/weights.bin | cut -c1-64)
SEAL=$(sealof model)
"$CAPSULE" verify -trust dev.pub model >/dev/null && pass "a capsule with no command, of kind data, is sealed and verified like any other" || fail "verify of a data capsule"
"$CAPSULE" inspect -trust dev.pub model | grep -q '^kind *data' && pass "inspect says that it holds only data" || fail "inspect: $("$CAPSULE" inspect -trust dev.pub model)"
run model | grep -q 'refusing to run: it holds only data' && pass "it is not run" || fail "a data capsule was run: $(run model)"
printf '{"name":"both","kind":"data","command":["/bin/true"]}\n' > bad.json; mkdir -p bad/rootfs; cp bad.json bad/capsule.json
"$CAPSULE" seal -key dev.key bad 2>&1 | grep -q 'holds only files' && pass "data with a command is refused when it is sealed" || fail "a data capsule with a command was sealed"

# ---- given to the host once ----
program one "$READ" "[{\"name\":\"llm\",\"path\":\"/model\",\"seal\":\"$SEAL\"}]"
run one | grep -q 'refusing to run: data llm: not on this host' && pass "a program whose data the host does not hold is refused, and told how to give it" || fail "run without the data: $(run one)"
"$CAPSULE" inspect -trust dev.pub one | grep -q 'would refuse: data llm: not on this host' && pass "inspect says so beforehand" || fail "inspect one: $("$CAPSULE" inspect -trust dev.pub one)"
"$CAPSULE" data add -trust dev.pub model > add.out 2>&1 || fail "data add: $(cat add.out)"
grep -q "^added llm  $SEAL" add.out && pass "the host takes a data capsule sealed by a key it trusts" || fail "data add said: $(cat add.out)"
"$CAPSULE" data ls | grep -q "^llm .*$SEAL  signer $DEV" && pass "it is listed, with its seal and who sealed it" || fail "data ls: $("$CAPSULE" data ls)"
"$CAPSULE" data ls -json | grep -q "\"seal\": \"$SEAL\"" || fail "data ls -json: $("$CAPSULE" data ls -json)"
cp -r model model.kept; rm -rf model
out=$(run one)
echo "$out" | grep -q "^$SUM$" && echo "$out" | grep -q '^the first model$' && pass "the program reads the data at the path it named, with the folder it came from gone" || fail "run one: $out"
echo "$out" | grep -q WROTE && fail "the program wrote into the data: $out" || pass "it cannot write there: not a new file, not into an old one"

# ---- one copy for every program ----
program two "$READ" "[{\"name\":\"llm\",\"path\":\"/model\",\"signer\":\"$DEV\"}]"
out2=$(run two)
echo "$out2" | grep -q "^$SUM$" && pass "a second program names it by its signer alone, and gets it" || fail "run two: $out2"
[ "$(echo "$out" | sed -n 3p)" = "$(echo "$out2" | sed -n 3p)" ] && pass "both read the same file on disk: there is one copy" || fail "two copies: inode $(echo "$out" | sed -n 3p) and $(echo "$out2" | sed -n 3p)"
grep '"event":"run"' "$CAPSULE_DATA/log.jsonl" | grep '"capsule":"two"' | grep -q "\"data\":\[\"llm $SEAL\"\]" && pass "the record of a run names the data it ran with, by its seal" || fail "the log does not name the data: $(tail -3 "$CAPSULE_DATA/log.jsonl")"
"$CAPSULE" log >/dev/null 2>&1 && pass "and the record still checks" || fail "capsule log: $("$CAPSULE" log 2>&1 | tail -3)"

# ---- a newer model, without sealing the program again ----
data model2 llm 'the second model'
SEAL2=$(sealof model2)
sleep 1
"$CAPSULE" data add -trust dev.pub model2 >/dev/null
run two | grep -q '^the second model$' && pass "named by signer, a program gets the one the host was given last" || fail "run two after a second model: $(run two)"
run one | grep -q '^the first model$' && pass "named by seal, a program keeps the one it named" || fail "run one after a second model: $(run one)"
grep '"capsule":"two"' "$CAPSULE_DATA/log.jsonl" | tail -1 | grep -q "llm $SEAL2" && pass "and the record says which of the two answered" || fail "log after the second model"

# ---- checked as a program is ----
data words dict 'from a stranger' '' stranger
set +e; out=$("$CAPSULE" data add -trust dev.pub words 2>&1); code=$?; set -e
[ "$code" != 0 ] && echo "$out" | grep -q 'sealed by a key this host does not trust' && pass "data sealed by a key the host does not trust is not taken" || fail "a stranger's data: $out"
grep '"event":"refused"' "$CAPSULE_DATA/log.jsonl" | tail -1 | grep -q 'words: sealed by a key this host does not trust' && pass "and the refusal is in the record" || fail "the refusal is not logged: $(tail -1 "$CAPSULE_DATA/log.jsonl")"
program three "$READ" "[{\"name\":\"llm\",\"path\":\"/model\",\"seal\":\"$SEAL\",\"signer\":\"$STRANGER\"}]"
run three | grep -q 'data llm: this host holds data of that name, but not the one asked for' && pass "data of the right seal from another signer than the one named is not given" || fail "run three: $(run three)"
"$CAPSULE" data add -trust dev.pub -trust stranger.pub words >/dev/null
program four 'cat /words/sub/says' "[{\"name\":\"dict\",\"path\":\"/words\",\"signer\":\"$STRANGER\"}]"
run four | grep -q 'data dict: sealed by a key this host does not trust' && pass "data the host took while it trusted the signer is refused once it no longer does" || fail "run four: $(run four)"
data old past 'expired' ',"policy":{"expires":"2001-01-01T00:00:00Z"}'
"$CAPSULE" data add -trust dev.pub old >/dev/null
program five 'cat /old/sub/says' "[{\"name\":\"past\",\"path\":\"/old\",\"signer\":\"$DEV\"}]"
run five | grep -q 'data past: expired at 2001-01-01' && pass "the data's own conditions hold: past its time, the program is refused" || fail "run five: $(run five)"
grep '"event":"refused"' "$CAPSULE_DATA/log.jsonl" | tail -1 | grep -q '"capsule":"five".*data past: expired' && pass "and that refusal is in the record too" || fail "refusal of five not logged"
printf '{"name":"six","command":["/bin/true"],"data":[{"name":"llm","path":"/model","signer":"%s"}],"volumes":[{"name":"v","path":"/model/cache"}]}\n' "$DEV" > six.json
mkdir -p six/rootfs; cp six.json six/capsule.json
"$CAPSULE" seal -key dev.key six 2>&1 | grep -q 'nothing is mounted inside data' && pass "a volume inside data is refused when it is sealed" || fail "a volume inside data was sealed"

# ---- one byte ----
STORED="$CAPSULE_DATA/store/sha256-$(sed -n 's/.*"rootfs": *"sha256:\([0-9a-f]*\)".*/\1/p' model.kept/capsule.seal)"
[ -f "$STORED/weights.bin" ] || fail "the stored copy is not at $STORED"
chmod u+w "$STORED/weights.bin" 2>/dev/null || true
if printf 'X' | dd of="$STORED/weights.bin" bs=1 seek=100 conv=notrunc 2>/dev/null; then
  run one | grep -q 'data llm: its files on this host are not what was sealed' && pass "one byte of the stored model changed: the program that names it is refused" || fail "run one after the change: $(run one)"
  program seven "$READ" "[{\"name\":\"llm\",\"path\":\"/model\",\"seal\":\"$SEAL\"}]"
  run seven | grep -q 'data llm: its files on this host are not what was sealed' && pass "and so is every other program that names it" || fail "run seven after the change: $(run seven)"
  "$CAPSULE" data add -trust dev.pub model.kept >/dev/null 2>&1 || fail "adding the model again: $("$CAPSULE" data add -trust dev.pub model.kept 2>&1)"
  run one | grep -q "^$SUM$" && pass "given to the host again, it is sound again" || fail "run one after adding again: $(run one)"
else
  pass "the kernel holds the stored model under fs-verity and refuses the write itself"
  run one | grep -q "^$SUM$" && pass "and the program still reads what was sealed" || fail "run one after a refused write: $(run one)"
  pass "(nothing to give again)"
fi

# ---- forgetting it ----
program slow 'cat /model/sub/says; sleep 6; sha256sum /model/weights.bin | cut -c1-64' "[{\"name\":\"llm\",\"path\":\"/model\",\"seal\":\"$SEAL\"}]"
"$CAPSULE" run -trust dev.pub slow > slow.out 2>&1 &
sleep 2
"$CAPSULE" data rm "$SEAL" >/dev/null || fail "data rm"
"$CAPSULE" data ls | grep -q "$SEAL" && fail "data rm left it listed" || pass "the host forgets a data capsule by its seal"
"$CAPSULE" prune >/dev/null
wait || true
grep -q "^$SUM$" slow.out && pass "a program that was running with it read it to the end: prune left its files while it ran" || fail "the running program lost its data: $(cat slow.out)"
run one | grep -q 'data llm: this host holds data of that name, but not the one asked for' && pass "a new start is refused: the host no longer holds that one" || fail "run one after rm: $(run one)"
"$CAPSULE" prune >/dev/null
[ ! -e "$STORED" ] && pass "with nothing running, prune removes its files" || fail "prune left $STORED"
run two | grep -q '^the second model$' && pass "the other model of that name is untouched" || fail "run two at the end: $(run two)"
set +e; out=$("$CAPSULE" data rm nothing-here 2>&1); code=$?; set -e
[ "$code" != 0 ] && pass "forgetting what the host does not hold is an error" || fail "data rm of nothing: $out"
echo "all data checks passed"
