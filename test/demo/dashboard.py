#!/usr/bin/env python3
"""Makes the page's dashboard demo: the dashboard itself, answering from a recording.

    python3 test/demo/dashboard.py <capsule binary> <farm directory> <the moment to stop at, in its seconds>

Telemetry recorded on a farm of capsules is moved in time so that it ends
now, `capsule dashboard` is started over it, and every answer the page can
ask for is kept in site/demo/telemetry.json. site/demo/dashboard.html is
dashboard.html with one script before its own, which answers the page's
questions from that file and moves its times to whenever it is opened.
"""
import datetime, glob, http.client, json, os, re, subprocess, sys, tempfile, time, urllib.parse

binary, farm, stop = os.path.abspath(sys.argv[1]), sys.argv[2], int(sys.argv[3])
root = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
periods = [900, 3600, 21600, 86400, 604800]

work = tempfile.mkdtemp()
now = int(time.time())
shift = now - stop
names = sorted(os.listdir(os.path.join(farm, "data/telemetry")))
for name in names:
    days = {}
    for file in sorted(glob.glob(os.path.join(farm, "data/telemetry", name, "*.jsonl"))):
        for line in open(file):
            s = json.loads(line)
            if s["t"] > stop:
                continue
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
p = subprocess.Popen([binary, "dashboard", "-listen", "127.0.0.1:7391"], env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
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
    answers = {}
    for since in periods:
        url = f"/api/overview?since={since}"
        answers[url] = ask(url)
        for name in names:
            url = f"/api/capsule?name={name}&since={since}"
            answers[url] = ask(url)
finally:
    p.terminate()

def trim(v):  # six figures say all a chart can show
    if isinstance(v, float):
        return float(f"{v:.5g}")
    if isinstance(v, list):
        return [trim(x) for x in v]
    if isinstance(v, dict):
        return {k: trim(x) for k, x in v.items()}
    return v

out = os.path.join(root, "site/demo")
os.makedirs(out, exist_ok=True)
json.dump({"at": int(time.time()), "answers": trim(answers)}, open(os.path.join(out, "telemetry.json"), "w"), separators=(",", ":"))

page = open(os.path.join(root, "dashboard.html")).read()
shim = open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "dashboard-shim.js")).read()
at = page.index("<script>")
open(os.path.join(out, "dashboard.html"), "w").write(page[:at] + "<script>\n" + shim + "</script>\n" + page[at:])
print(len(answers), "answers,", os.path.getsize(os.path.join(out, "telemetry.json")), "bytes")
