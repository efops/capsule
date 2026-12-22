# Another tenant for capsule's test of scaling by GPU: keeps the GPU it was given busy
# until it is stopped.
import glob, warnings
warnings.simplefilter("ignore")
import torch

print("busy on", " ".join(sorted(glob.glob("/dev/nvidia[0-9]*"))), flush=True)
a = torch.randn(4096, 4096, device="cuda")
while True:
    for _ in range(50): b = a @ a
    torch.cuda.synchronize()
