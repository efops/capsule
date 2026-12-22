# An inference service for capsule's test of scaling by GPU: every request classifies four
# batches of 64 images on the GPU this replica was given, and says which replica and which
# GPU answered.
import glob, threading, uuid, warnings
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
warnings.simplefilter("ignore")
import torch, torch.nn as nn

me = uuid.uuid4().hex[:6]
gpu = ",".join(d.rsplit("/", 1)[1] for d in sorted(glob.glob("/dev/nvidia[0-9]*")))
dev = torch.device("cuda:0")
torch.manual_seed(7)
def block(i, o): return nn.Sequential(nn.Conv2d(i, o, 3, padding=1), nn.BatchNorm2d(o), nn.ReLU(), nn.MaxPool2d(2))
net = nn.Sequential(block(3, 64), block(64, 128), block(128, 256), block(256, 512), nn.AdaptiveAvgPool2d(1), nn.Flatten(), nn.Linear(512, 1000)).to(dev).eval()
images = torch.randn(64, 3, 224, 224, generator=torch.Generator().manual_seed(11)).to(dev)
one = threading.Lock()
with torch.no_grad(): net(images); torch.cuda.synchronize()

class Answer(BaseHTTPRequestHandler):
    def do_GET(self):
        with one, torch.no_grad():
            for _ in range(4): out = net(images)
            answer = out.argmax(1).sum().item()
        body = ("%s %s %d\n" % (me, gpu, answer)).encode()
        self.send_response(200); self.send_header("Content-Length", str(len(body))); self.send_header("Connection", "close")
        self.end_headers(); self.wfile.write(body)
    def log_message(self, *a): pass

print("replica %s ready on %s" % (me, gpu), flush=True)
ThreadingHTTPServer(("0.0.0.0", 8080), Answer).serve_forever()
