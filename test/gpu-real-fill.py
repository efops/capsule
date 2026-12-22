# For capsule's GPU test: takes GPU memory, a quarter of a gigabyte at a time, until the GPU
# gives no more or forty have been taken, says how far it came, and holds it for a while.
import glob, sys, time, warnings
warnings.simplefilter("ignore")
import torch

print("devices in the capsule:", " ".join(sorted(glob.glob("/dev/nvidia[0-9]*"))))
held = []
try:
    while len(held) < 40:
        held.append(torch.empty(256 << 20, dtype=torch.uint8, device="cuda"))
    print("held %d MiB and was not stopped" % (len(held) * 256))
except RuntimeError:
    print("stopped after %d MiB" % (len(held) * 256))
sys.stdout.flush()
time.sleep(int(sys.argv[1]) if len(sys.argv) > 1 else 0)
