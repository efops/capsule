#!/bin/sh
# The tool server for an agent: `capsule mcp <dir>` speaks the Model Context
# Protocol on its standard input and output, and each call of its one tool is
# a run of the sealed capsule, checked and logged like any run.
#   sudo sh test/mcp.sh /usr/local/bin/capsule
#        sh test/mcp.sh /usr/local/bin/capsule
# Needs busybox-static. Takes about half a minute.
set -eu
CAPSULE=$(realpath "$1")
BUSYBOX=$(command -v busybox)
W=$(mktemp -d -p /var/tmp)
export CAPSULE_CONFIG="$W/conf" CAPSULE_DATA="$W/data" CAPSULE_RUN="$W/run"
cleanup() {
  set +e
  for id in $("$CAPSULE" ps 2>/dev/null | grep -E '^(tool|quick|plain)-' | cut -d' ' -f1); do "$CAPSULE" kill "$id" 2>/dev/null; done
  pkill -P $$ 2>/dev/null
  chmod -R u+rwx "$W" 2>/dev/null; rm -rf "$W"
}
trap cleanup EXIT
cd "$W"
fail() { echo "FAIL: $1"; exit 1; }
pass() { echo "ok   $1"; }
"$CAPSULE" keygen dev >/dev/null
"$CAPSULE" keygen stranger >/dev/null
make() { # $1 = folder, $2 = time limit
  "$CAPSULE" init -agent "$1" >/dev/null
  mkdir -p "$1/rootfs/bin"; cp "$BUSYBOX" "$1/rootfs/bin/busybox"
  for a in sh echo cat ls sleep grep head yes wc; do ln -sf busybox "$1/rootfs/bin/$a"; done
  sed -i "s/\"time\": \"10m\"/\"time\": \"$2\"/; s/\"name\": \"$1\",/\"name\": \"$1\",\n  \"secrets\": [\"API_TOKEN\"],/" "$1/capsule.json"
  "$CAPSULE" seal -key dev.key "$1" >/dev/null
}
make tool 30s
INIT='{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}
{"jsonrpc":"2.0","method":"notifications/initialized"}'
call() { printf '{"jsonrpc":"2.0","id":%s,"method":"tools/call","params":{"name":"run","arguments":{"input":"%s"}}}\n' "$1" "$2"; }
answer() { grep "\"id\":$1[,}]" "$2" || true; } # the line that answers request $1 in file $2
serve() { "$CAPSULE" mcp -trust dev.pub "$@" 2>> serve.err; }

# ---- what it will not serve ----
"$CAPSULE" init plain >/dev/null; mkdir -p plain/rootfs/bin; cp "$BUSYBOX" plain/rootfs/bin/busybox; ln -sf busybox plain/rootfs/bin/sh
"$CAPSULE" seal -key dev.key plain >/dev/null
echo "$INIT" | "$CAPSULE" mcp -trust dev.pub plain 2>&1 | grep -q 'has no limits.time' && pass "a capsule with no time limit is not served: a call must end" || fail "served a capsule without a time limit"
echo "$INIT" | "$CAPSULE" mcp -trust stranger.pub tool 2>&1 | grep -q 'refusing to serve' && pass "a capsule sealed by a key that is not trusted is not served" || fail "served a capsule it does not trust"
echo "$INIT" | "$CAPSULE" mcp -trust dev.pub -secret OTHER=/dev/null tool 2>&1 | grep -q 'does not name it under secrets' && pass "a secret the manifest does not name is refused before anything is served" || fail "served with an unnamed secret"

# ---- the protocol ----
{ echo "$INIT"; echo '{"jsonrpc":"2.0","id":1,"method":"ping"}'; echo '{"jsonrpc":"2.0","id":2,"method":"tools/list"}'
  echo 'not json'; echo '{"jsonrpc":"2.0","id":3,"method":"prompts/list"}'; } | serve tool > proto.out
answer 0 proto.out | grep -q '"protocolVersion":"2025-06-18"' && answer 0 proto.out | grep -q '"tools":{}' && pass "initialize is answered with the revision asked for and says that it has tools" || fail "initialize: $(cat proto.out)"
answer 1 proto.out | grep -q '"result":{}' && pass "ping is answered" || fail "ping: $(cat proto.out)"
answer 2 proto.out | grep -q '"name":"run"' && answer 2 proto.out | grep -q 'It has no network' && answer 2 proto.out | grep -q 'ended after 30s' \
  && pass "tools/list offers one tool, and says what the capsule may do: no network, what is kept, its time limit" || fail "tools/list: $(answer 2 proto.out)"
grep -q '"code":-32700' proto.out && answer 3 proto.out | grep -q '"code":-32601' && pass "what is not JSON, and a method it does not have, are answered with errors" || fail "errors: $(cat proto.out)"
[ "$(grep -c -v '^{"jsonrpc":"2.0"' proto.out || true)" = 0 ] && [ "$(wc -l < proto.out)" = 5 ] && pass "nothing but protocol messages is written to its output, one to a line" || fail "output: $(cat proto.out)"

# ---- a call is a run of the sealed capsule ----
{ echo "$INIT"; call 1 'echo hello from a call; echo kept > /workspace/note'; call 2 'cat /workspace/note; cat /tmp/x 2>/dev/null; grep -c : /proc/net/dev'
  call 3 'echo to-stderr >&2; exit 5'; call 4 'cat /etc/hostname-of-the-host 2>&1; ls / | head -3'; } | serve tool > calls.out
answer 1 calls.out | grep -q 'hello from a call\\n--- capsule ---\\nexit status 0' && answer 1 calls.out | grep -q '"isError":false' && pass "a call runs what it was given and returns what it printed and its exit status" || fail "call 1: $(answer 1 calls.out)"
answer 1 calls.out | grep -q 'input sha256:[0-9a-f]\{64\}' && answer 1 calls.out | grep -q 'log entry [0-9]* of host' && pass "with the digest of what it was given and the entry of the host's log" || fail "call 1: $(answer 1 calls.out)"
answer 2 calls.out | grep -q '"text":"kept\\n1\\n' && pass "the workspace is kept from one call to the next, and the capsule has no network" || fail "call 2: $(answer 2 calls.out)"
answer 3 calls.out | grep -q 'to-stderr' && answer 3 calls.out | grep -q 'exit status 5' && answer 3 calls.out | grep -q '"isError":true' && pass "a run that fails is returned as the tool's error, with its error output and status" || fail "call 3: $(answer 3 calls.out)"
[ "$("$CAPSULE" log | grep -c 'exit .*tool')" = 4 ] && "$CAPSULE" log | grep -q 'chain intact' && pass "each call is a run in the host's signed log" || fail "log: $("$CAPSULE" log | tail -6)"
want="sha256:$(printf 'echo to-stderr >&2; exit 5' | sha256sum | cut -d' ' -f1)"
grep -q "\"input\":\"$want\"" "$W/data/log.jsonl" && pass "and the log has the digest of exactly what the agent gave it" || fail "the log has no input $want"

# ---- limits on a call ----
make quick 3s
{ echo "$INIT"; call 1 'echo started; sleep 100'; call 2 'echo after'; } | serve quick > quick.out
answer 1 quick.out | grep -q 'ended: time limit 3s' && answer 1 quick.out | grep -q 'exit status 124' && answer 1 quick.out | grep -q '"isError":true' && pass "a call that does not end is ended at the capsule's time limit, and the agent is told" || fail "time limit: $(answer 1 quick.out)"
answer 2 quick.out | grep -q 'after' && pass "and the next call runs" || fail "after the time limit: $(answer 2 quick.out)"
{ echo "$INIT"; call 1 'yes 0123456789abcdef | head -c 300000'; } | serve -max-output 2K tool > big.out
answer 1 big.out | grep -q 'output cut here: 297952 bytes more were not kept' && [ "$(wc -c < big.out)" -lt 6000 ] && answer 1 big.out | grep -q 'exit status 0' \
  && pass "output beyond -max-output is dropped and counted, and the run is not stopped for it" || fail "output limit: $(head -c 600 big.out)"

# ---- a secret for the calls; nothing of the server's own ----
printf 'tok-123' > token
{ echo "$INIT"; call 1 'cat /run/secrets/API_TOKEN; echo; echo home=$HOME marker=$MARKER'; } | MARKER=from-the-host serve -secret API_TOKEN=token tool > secret.out
answer 1 secret.out | grep -q '"text":"tok-123\\nhome=/ marker=\\n' && pass "a secret given to the server is handed to each call's run; the server's own environment is not" || fail "secret: $(answer 1 secret.out)"

# ---- started as a framework starts it: with an environment stripped to a few names ----
{ echo "$INIT"; call 1 'echo from a bare environment'; } | env -i PATH="$PATH" HOME="$HOME" CAPSULE_CONFIG="$CAPSULE_CONFIG" CAPSULE_DATA="$CAPSULE_DATA" CAPSULE_RUN="$CAPSULE_RUN" \
  "$CAPSULE" mcp -trust dev.pub tool > bare.out 2>> serve.err
answer 1 bare.out | grep -q 'from a bare environment' && answer 1 bare.out | grep -q 'exit status 0' && pass "started with a bare environment, as agent frameworks start their tool servers, its calls still run" || fail "bare environment: $(answer 1 bare.out)"

# ---- it ends with whoever started it ----
mkfifo in.fifo
serve tool < in.fifo > life.out & SERVER=$!
exec 9> in.fifo
echo "$INIT" >&9; call 1 'echo alive' >&9
for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20; do grep -q alive life.out 2>/dev/null && break; sleep 0.5; done
grep -q alive life.out && kill -0 $SERVER 2>/dev/null && pass "it stays for as long as its input is open, and answers as calls come" || fail "the server did not answer while its input was open: $(cat life.out serve.err)"
exec 9>&-
for _ in 1 2 3 4 5 6 7 8 9 10; do kill -0 $SERVER 2>/dev/null || break; sleep 0.5; done
! kill -0 $SERVER 2>/dev/null && pass "and ends when its input is closed" || fail "the server outlived its input"
[ "$("$CAPSULE" ps | grep -c -E '^(tool|quick)-' || true)" = 0 ] && pass "nothing is left running" || fail "still running: $("$CAPSULE" ps)"
echo "all checks passed"
