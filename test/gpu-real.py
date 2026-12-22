# An inference run for capsule's GPU test: a small convolutional network with fixed random
# weights classifies a fixed batch of images on the GPU. It says what it was given and what it was not.
import glob, os, socket, sys, time, warnings
import torch, torch.nn as nn

print("torch", torch.__version__, "| devices in the capsule:", " ".join(sorted(glob.glob("/dev/nvidia*"))) or "none")
with warnings.catch_warnings(record=True) as said:
    warnings.simplefilter("always")
    there = torch.cuda.is_available()
if not there:
    print("NO GPU: CUDA is not available in this capsule")
    for w in said:
        if "CUDA" in str(w.message): print("  the driver's reason:", str(w.message).split(". ")[0] + ".")
    sys.exit(3)
dev = torch.device("cuda:0")
print("gpu:", torch.cuda.get_device_name(0), "| visible GPUs:", torch.cuda.device_count())

torch.manual_seed(7)
def block(i, o): return nn.Sequential(nn.Conv2d(i, o, 3, padding=1), nn.BatchNorm2d(o), nn.ReLU(), nn.MaxPool2d(2))
net = nn.Sequential(block(3, 64), block(64, 128), block(128, 256), block(256, 512), nn.AdaptiveAvgPool2d(1), nn.Flatten(), nn.Linear(512, 1000)).to(dev).eval()
images = torch.randn(64, 3, 224, 224, generator=torch.Generator().manual_seed(11)).to(dev)
with torch.no_grad():
    net(images); torch.cuda.synchronize()
    start = time.time(); rounds = 20
    for _ in range(rounds): out = net(images)
    torch.cuda.synchronize(); took = time.time() - start
print("inference: %d images in %.2f s, %.0f images/s" % (rounds * 64, took, rounds * 64 / took))
print("answer for the first image: class %d; sum of the batch's answers: %d" % (out[0].argmax().item(), out.argmax(1).sum().item()))
print("GPU memory used by this program: %d MiB" % (torch.cuda.max_memory_allocated() // 2**20))
for i in range(1, torch.cuda.device_count()):
    with torch.no_grad(): other = net.to("cuda:%d" % i)(images.to("cuda:%d" % i))
    same = other.argmax(1).cpu().equal(out.argmax(1).cpu())
    print("also on GPU %d (%s): %s" % (i, torch.cuda.get_device_name(i), "the same answers" if same else "OTHER ANSWERS (not expected)"))

# What the capsule was not given.
try:
    socket.create_connection(("1.1.1.1", 443), timeout=3); print("network: REACHED the outside (not expected)")
except OSError as e: print("network: none, as sealed (%s)" % e.__class__.__name__)
try:
    open("/app/written", "w"); print("root filesystem: WRITABLE (not expected)")
except OSError as e: print("root filesystem: read-only, as sealed (%s)" % e.__class__.__name__)
print("DONE")
