"""A language model served from a capsule, on the GPU the capsule was sealed with.

The model's files are in /model, inside the seal: the host checks them like
every other file before the program starts, and the capsule has no way out
to fetch anything else. A question is sent as the body of a POST to /ask and
the answer comes back as text, followed by one line saying how fast it went.
"""
import threading, time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import torch
from transformers import AutoModelForCausalLM, AutoTokenizer
from transformers.utils import logging

logging.disable_progress_bar()  # the capsule's output is a log, not a screen

if not torch.cuda.is_available():
    raise SystemExit("no GPU in this capsule: was it sealed with gpus?")
GPU = torch.cuda.get_device_name(0)
started = time.time()
tokenizer = AutoTokenizer.from_pretrained("/model")
model = AutoModelForCausalLM.from_pretrained("/model", dtype=torch.float16).to("cuda").eval()
NAME = model.config.name_or_path if model.config.name_or_path != "/model" else "the model in /model"
one_at_a_time = threading.Lock()


def answer(question, most=200):
    chat = tokenizer.apply_chat_template([{"role": "user", "content": question}], add_generation_prompt=True, return_tensors="pt", return_dict=True).to("cuda")
    with one_at_a_time, torch.no_grad():
        start = time.time()
        out = model.generate(**chat, max_new_tokens=most, do_sample=False)
        torch.cuda.synchronize()
        took = time.time() - start
    new = out[0][chat["input_ids"].shape[1]:]
    return tokenizer.decode(new, skip_special_tokens=True).strip(), len(new), took


class Handler(BaseHTTPRequestHandler):
    def reply(self, code, text):
        body = text.encode()
        self.send_response(code)
        self.send_header("Content-Type", "text/plain; charset=utf-8")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        self.reply(200, "%d parameters on %s, %d MiB of its memory in use. POST a question to /ask.\n"
                   % (sum(p.numel() for p in model.parameters()), GPU, torch.cuda.memory_allocated() // 2**20))

    def do_POST(self):
        question = self.rfile.read(int(self.headers.get("Content-Length") or 0)).decode("utf-8", "replace").strip()
        if self.path != "/ask" or not question or len(question) > 4000:
            return self.reply(400, "POST a question of up to 4000 characters to /ask\n")
        text, tokens, took = answer(question)
        self.reply(200, "%s\n\n[%d tokens in %.2f s: %.0f tokens a second on %s]\n" % (text, tokens, took, tokens / took, GPU))

    def log_message(self, *args):  # keep the capsule's output quiet
        pass


if __name__ == "__main__":
    answer("Say hello.", most=8)  # the first run is slow: do it before anyone waits
    print("model loaded on %s in %.0f s; listening on 8080" % (GPU, time.time() - started), flush=True)
    ThreadingHTTPServer(("0.0.0.0", 8080), Handler).serve_forever()
