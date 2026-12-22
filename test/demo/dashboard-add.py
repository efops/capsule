#!/usr/bin/env python3
"""Adds one capsule, recorded on another host, to the dashboard demo's recording.

    python3 test/demo/dashboard-add.py <capsule binary> <the capsule's telemetry folder> <site/demo/telemetry.json> [seconds to leave off the end]

The recording was made on a host without a GPU (see dashboard.py). This takes
the telemetry of one capsule from a host that has one, moves it in time so
that it ends now, asks `capsule dashboard` about it, moves the answers to the
recording's own time and puts them among the others. Leaving off the end
leaves out the moment the capsule was stopped, so that it is shown as it
was while it ran, like the others.
"""
import datetime, glob, http.client, json, os, re, subprocess, sys, tempfile, time, urllib.parse

binary, folder, target = os.path.abspath(sys.argv[1]), sys.argv[2].rstrip("/"), sys.argv[3]
name = os.path.basename(folder)
periods = [900, 3600, 21600, 86400, 604800]
recording = json.load(open(target))

samples = [json.loads(line) for file in sorted(glob.glob(os.path.join(folder, "*.jsonl"))) for line in open(file)]
last = max(s["t"] for s in samples) - (int(sys.argv[4]) if len(sys.argv) > 4 else 0)
samples = [s for s in samples if s["t"] <= last]
shift = int(time.time()) - max(s["t"] for s in samples)
work = tempfile.mkdtemp()
days = {}
for s in samples:
    s["t"] += shift
    day = datetime.datetime.fromtimestamp(s["t"], datetime.timezone.utc).strftime("%Y%m%d")
    days.setdefault(day, []).append(json.dumps(s, separators=(",", ":")))
os.makedirs(os.path.join(work, "data/telemetry", name), mode=0o700)
for day, lines in days.items():
    with open(os.path.join(work, "data/telemetry", name, day + ".jsonl"), "w") as f:
        f.write("\n".join(lines) + "\n")
    os.chmod(f.name, 0o600)

env = dict(os.environ, CAPSULE_DATA=os.path.join(work, "data"), CAPSULE_CONFIG=os.path.join(work, "conf"), CAPSULE_RUN=os.path.join(work, "run"))
os.makedirs(env["CAPSULE_CONFIG"]); open(os.path.join(env["CAPSULE_CONFIG"], "telemetry"), "w").write("every 1s\n")
p = subprocess.Popen([binary, "dashboard", "-listen", "127.0.0.1:7392"], env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
address = None
for line in p.stdout:
    m = re.search(r"http://\S+", line)
    if m:
        address = urllib.parse.urlsplit(m.group(0)); break
try:
    conn = http.client.HTTPConnection(address.netloc)
    conn.request("GET", address.path + "?" + address.query); r = conn.getresponse(); r.read()
    cookie = r.getheader("Set-Cookie").split(";")[0]
    def ask(url):
        conn.request("GET", url, headers={"Cookie": cookie}); r = conn.getresponse(); body = r.read()
        assert r.status == 200, (url, r.status, body[:200])
        return json.loads(body)
    at = int(time.time())
    fresh = {url: ask(url) for since in periods for url in (f"/api/overview?since={since}", f"/api/capsule?name={name}&since={since}")}
finally:
    p.terminate()

times = {"now", "since", "last", "from", "t"}
def move(v, by, key=None):  # as the page's own shim moves them
    if isinstance(v, bool):
        return v
    if isinstance(v, (int, float)):
        return v + by if key in times else v
    if isinstance(v, list):
        return [move(x, by) for x in v] if key == "events" else v
    if isinstance(v, dict):
        return {k: move(x, by, k) for k, x in v.items()}
    return v
def trim(v):
    if isinstance(v, float):
        return float(f"{v:.5g}")
    if isinstance(v, list):
        return [trim(x) for x in v]
    if isinstance(v, dict):
        return {k: trim(x) for k, x in v.items()}
    return v

by = recording["at"] - at
for since in periods:
    mine = [c for c in fresh[f"/api/overview?since={since}"]["capsules"] if c["name"] == name]
    assert len(mine) == 1, (since, len(mine))
    overview = recording["answers"][f"/api/overview?since={since}"]
    overview["capsules"] = sorted([c for c in overview["capsules"] if c["name"] != name] + [trim(move(mine[0], by))], key=lambda c: c["name"])
    recording["answers"][f"/api/capsule?name={name}&since={since}"] = trim(move(fresh[f"/api/capsule?name={name}&since={since}"], by))
json.dump(recording, open(target, "w"), separators=(",", ":"))
print(name, "added:", len(samples), "samples;", len(recording["answers"]), "answers,", os.path.getsize(target), "bytes")
