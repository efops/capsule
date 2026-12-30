#!/bin/sh
# A capsule for the tools of an agent: it runs what it is given on its input,
# in a workspace that is kept, with no network; a run is ended at its sealed
# time limit; a secret is handed to one run and is gone after it; and the
# host's signed log says what each run was given and how it ended.
#   sudo sh test/agent.sh /usr/local/bin/capsule
#        sh test/agent.sh /usr/local/bin/capsule
# Needs busybox-static. Takes about half a minute.
set -eu
CAPSULE=$(realpath "$1")
BUSYBOX=$(command -v busybox)
W=$(mktemp -d -p /var/tmp)
export CAPSULE_CONFIG="$W/conf" CAPSULE_DATA="$W/data" CAPSULE_RUN="$W/run"
cleanup() {
  set +e
  for id in $("$CAPSULE" ps 2>/dev/null | grep -E '^(tool|quick)-' | cut -d' ' -f1); do "$CAPSULE" kill "$id" 2>/dev/null; done
  pkill -P $$ 2>/dev/null
  chmod -R u+rwx "$W" 2>/dev/null; rm -rf "$W"
}
trap cleanup EXIT
cd "$W"
fail() { echo "FAIL: $1"; exit 1; }
pass() { echo "ok   $1"; }
"$CAPSULE" keygen dev >/dev/null
SIGN=$("$CAPSULE" host | grep ^sign | tr -s ' ' | cut -d' ' -f2)
tools() { # $1 = folder: the programs the agent may use
  mkdir -p "$1/rootfs/bin"; cp "$BUSYBOX" "$1/rootfs/bin/busybox"
  for a in sh echo cat ls pwd touch sleep stat env grep id wc; do ln -sf busybox "$1/rootfs/bin/$a"; done
}
seal() { "$CAPSULE" seal -key dev.key "$1" 2>&1; }
run() { "$CAPSULE" run -trust dev.pub "$@" 2>&1; }

# ---- the starting point ----
"$CAPSULE" init -agent tool > init.out || fail "init -agent: $(cat init.out)"
grep -q '"time": "10m"' tool/capsule.json && grep -q '"path": "/workspace"' tool/capsule.json && ! grep -q '"network"' tool/capsule.json \
  && pass "init -agent writes a manifest with a workspace, a time limit and no network" || fail "init -agent wrote: $(cat tool/capsule.json)"
tools tool
seal tool >/dev/null
"$CAPSULE" inspect -trust dev.pub tool | grep -q 'limits .*time 10m' && pass "inspect shows the time limit" || fail "inspect: $("$CAPSULE" inspect -trust dev.pub tool)"

# ---- it runs what it is given, in its workspace ----
out=$(echo 'echo hello from the agent; pwd' | run tool)
[ "$out" = "hello from the agent
/workspace" ] && pass "what it is given on its input is run, in /workspace" || fail "got: $out"
echo 'echo kept > /workspace/note; echo gone > /tmp/note' | run tool >/dev/null
out=$(echo 'cat /workspace/note; cat /tmp/note 2>/dev/null || echo no-tmp' | run tool)
[ "$out" = "kept
no-tmp" ] && pass "the workspace is kept between runs, and nothing else is" || fail "got: $out"
out=$(echo 'touch /etc/x 2>/dev/null && echo WROTE; touch /bin/x 2>/dev/null && echo WROTE; echo done' | run tool)
[ "$out" = done ] && pass "it cannot write outside the workspace and /tmp" || fail "got: $out"
out=$(echo 'grep -c : /proc/net/dev' | run tool)
[ "$out" = 1 ] && pass "it has no network: only its own loopback" || fail "interfaces: $out"
echo 'exit 7' | run tool >/dev/null && code=0 || code=$?
[ "$code" = 7 ] && pass "the exit status of what it ran is the run's" || fail "exit status $code, want 7"

# ---- a run is ended at its time limit ----
"$CAPSULE" init -agent quick >/dev/null; tools quick
sed -i 's/"time": "10m"/"time": "3s"/' quick/capsule.json
seal quick >/dev/null
t0=$(date +%s)
echo 'echo started; sleep 100 & sleep 100; echo NOT-REACHED' | run quick > quick.out && code=0 || code=$?
t1=$(date +%s)
[ "$code" = 124 ] && [ $((t1 - t0)) -ge 3 ] && [ $((t1 - t0)) -le 8 ] && grep -qx started quick.out && ! grep -q NOT-REACHED quick.out \
  && pass "a run that is not over after its 3s is ended, with status 124 ($((t1 - t0))s)" || fail "status $code after $((t1 - t0))s: $(cat quick.out)"
grep -q 'ended: its time limit of 3s is up' quick.out && pass "and it says why" || fail "no word of the time limit: $(cat quick.out)"
[ "$("$CAPSULE" ps | grep -c '^quick-' || true)" = 0 ] && pass "nothing it started outlives it" || fail "still running: $("$CAPSULE" ps)"
"$CAPSULE" log | grep 'exit .*quick' | tail -1 | grep -q 'status=124 ended: time limit 3s' && pass "the signed log records that the time limit ended it" || fail "log: $("$CAPSULE" log | tail -3)"
echo 'echo quick enough' | run quick > quick2.out && code=0 || code=$?
[ "$code" = 0 ] && ! grep -q ended quick2.out && pass "a run that is over in time is left alone" || fail "status $code: $(cat quick2.out)"

# ---- what the manifest may say ----
bad() { rm -rf bad; mkdir -p bad/rootfs; printf '{"name":"bad","command":["/bin/sh"]%s}\n' "$1" > bad/capsule.json; seal bad; }
bad ',"limits":{"time":"soon"}' | grep -q 'time must be a duration' && pass "a time limit that is not a duration is refused when it is sealed" || fail "sealed a bad time limit"
bad ',"limits":{"time":"10m"},"scale":{"min":1,"max":1}' | grep -q 'do not go together' && pass "a time limit on a scaled capsule is refused" || fail "sealed time with scale"
bad ',"secrets":["1TOKEN"]' | grep -q 'is not a name' && pass "a secret's name that is no name is refused" || fail "sealed a bad secret name"

# ---- a secret for one run ----
sed -i 's/"name": "tool",/"name": "tool",\n  "secrets": ["API_TOKEN"],/' tool/capsule.json
seal tool >/dev/null
"$CAPSULE" inspect -trust dev.pub tool | grep -q '^secrets *API_TOKEN' && pass "inspect names the secrets it may be handed" || fail "inspect: $("$CAPSULE" inspect -trust dev.pub tool)"
SECRET="s3cr3t-$(head -c 12 /dev/urandom | od -An -tx1 | tr -d ' \n')"
printf '%s' "$SECRET" > token; chmod 600 token
out=$(echo 'cat /run/secrets/API_TOKEN; echo; stat -c %a /run/secrets/API_TOKEN; env | grep -c API_TOKEN; (echo x > /run/secrets/API_TOKEN) 2>/dev/null && echo WROTE; touch /run/secrets/new 2>/dev/null && echo WROTE; echo end' | run -secret API_TOKEN=token tool)
[ "$out" = "$SECRET
400
0
end" ] && pass "run -secret hands it in as a file only its user can read, not in the environment, and it cannot be changed" || fail "got: $out"
out=$(echo 'ls /run/secrets 2>/dev/null | wc -l' | run tool)
[ "$out" = 0 ] && pass "the next run, handed nothing, finds nothing" || fail "the next run sees: $out"
out=$(echo 'cat /run/secrets/API_TOKEN' | API_TOKEN="$SECRET" run -secret API_TOKEN tool)
[ "$out" = "$SECRET" ] && pass "run -secret NAME takes it from the environment of the command" || fail "got: $out"
"$CAPSULE" log | grep 'run .*tool' | grep -q 'secrets: API_TOKEN' && pass "the log names the secret a run was handed" || fail "log: $("$CAPSULE" log | tail -4)"
! grep -rqs "$SECRET" "$W/data" "$W/run" "$W/conf" && pass "what it holds is nowhere in the log, the store or the run's files" || fail "the secret was written to: $(grep -rls "$SECRET" "$W/data" "$W/run" "$W/conf")"
echo 'echo ran' | run -secret OTHER=token tool | grep -q 'the manifest does not name it under secrets' && pass "a secret the manifest does not name is refused, and nothing runs" || fail "an unnamed secret was handed in"
echo 'echo ran' | run -secret API_TOKEN=nosuchfile tool | grep -q 'secret API_TOKEN' && pass "a secret whose file is not there stops the run" || fail "ran without its secret's file"

# ---- the record of a run ----
printf 'echo counted\n' > script
"$CAPSULE" run -trust dev.pub -receipt receipt.json tool < script > receipt.out 2>&1 || fail "run -receipt: $(cat receipt.out)"
want="sha256:$(sha256sum script | cut -d' ' -f1)"
"$CAPSULE" receipt -host "$SIGN" receipt.json > shown.out 2>&1 || fail "receipt: $(cat shown.out)"
grep -q "input    $want" shown.out && pass "a receipt carries the digest of what the run was given" || fail "receipt shows: $(cat shown.out), want input $want"
grep -q "output   sha256:$(printf 'counted\n' | sha256sum | cut -d' ' -f1)" shown.out && grep -q 'status   0' shown.out && pass "with the digest of what it printed and its exit status" || fail "receipt shows: $(cat shown.out)"
"$CAPSULE" log | grep -q 'chain intact' && pass "and the log's chain is intact" || fail "log: $("$CAPSULE" log | tail -2)"
echo "all checks passed"
