# Clients for capsule's test of scaling by GPU: as many at once as the file given second
# says, each asking again as soon as it is answered, every request on a connection of its
# own. Every second it writes to the file given third how many requests were answered and
# how many failed, and after the bar which replica on which GPU answered how many.
#   python3 gpu-real-load.py <url> <file with the number of clients> <file to write>
import collections, os, sys, threading, time, urllib.request

url, want, stats = sys.argv[1], sys.argv[2], sys.argv[3]
lock = threading.Lock(); by = collections.Counter(); failed = [0]

def clients():
    try: return int(open(want).read().strip())
    except (OSError, ValueError): return 0

def client(i):
    while True:
        if i >= clients(): time.sleep(0.2); continue
        try:
            r = urllib.request.urlopen(url, timeout=30).read().decode().split()
            with lock: by[r[0] + "@" + r[1]] += 1
        except Exception:
            with lock: failed[0] += 1
            time.sleep(0.2)

for i in range(16): threading.Thread(target=client, args=(i,), daemon=True).start()
while True:
    time.sleep(1)
    with lock: line = "answered %d failed %d | %s" % (sum(by.values()), failed[0], " ".join("%s=%d" % kv for kv in sorted(by.items())))
    with open(stats + ".tmp", "w") as f: f.write(line + "\n")
    os.replace(stats + ".tmp", stats)
