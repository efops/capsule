"""The host's side of a tool for an agent: start `capsule mcp` and call its one tool.

    python3 examples/agent-tool/agent.py [options of capsule mcp] <capsule directory>

Tool is all a program needs to give an agent a sealed capsule to run code in:
it starts the tool server, and run() sends one program and returns the answer.
It uses nothing outside Python's standard library.

Run as a program, it sends seven programs of the kind an agent writes, where a
language model would be asked for them, and prints each with its answer.
"""
import json
import os
import subprocess
import sys


class Tool:
    """A sealed capsule as a tool: every run() is one `capsule run`, checked and logged."""

    def __init__(self, *options, capsule="capsule"):
        # The server is a child of this program and ends with it. It listens nowhere.
        self.server = subprocess.Popen([capsule, "mcp", *options], stdin=subprocess.PIPE,
                                       stdout=subprocess.PIPE, text=True, encoding="utf-8")
        self.calls = 0
        self.about = self.ask("initialize", {
            "protocolVersion": "2025-06-18", "capabilities": {},
            "clientInfo": {"name": "agent.py", "version": "1"}})
        self.tell("notifications/initialized")

    def tell(self, method, params=None):
        message = {"jsonrpc": "2.0", "method": method}
        if params is not None:
            message["params"] = params
        self.server.stdin.write(json.dumps(message) + "\n")
        self.server.stdin.flush()

    def ask(self, method, params):
        self.calls += 1
        self.server.stdin.write(json.dumps(
            {"jsonrpc": "2.0", "id": self.calls, "method": method, "params": params}) + "\n")
        self.server.stdin.flush()
        while True:
            line = self.server.stdout.readline()
            if not line:
                raise RuntimeError("the tool server ended: what it wrote above says why")
            answer = json.loads(line)
            if answer.get("id") == self.calls:
                if "error" in answer:
                    raise RuntimeError(answer["error"]["message"])
                return answer["result"]

    def run(self, program):
        """Runs the program in the capsule. Returns (what it printed and how it ended, whether it failed)."""
        result = self.ask("tools/call", {"name": "run", "arguments": {"input": program}})
        return "".join(part["text"] for part in result["content"] if part["type"] == "text"), result.get("isError", False)

    def close(self):
        self.server.stdin.close()
        return self.server.wait()


# What an agent might send, one call each. The model is left out: these are fixed.
HERE = os.path.abspath(__file__)
STEPS = [
    ("Work something out.",
     "print(sum(n * n for n in range(1, 1001)))"),
    ("Keep a note in the workspace.",
     "open('notes.txt', 'a').write('the sum was 333833500\\n')\nprint('noted')"),
    ("A later call finds it: the workspace is kept from one call to the next.",
     "print(open('notes.txt').read(), end='')"),
    ("Reach the network. The capsule was sealed without one.",
     "import socket\nsocket.create_connection(('1.1.1.1', 443), timeout=3)"),
    ("Read a file of the host: this program's own. Only the capsule's files are there.",
     f"print(open({HERE!r}).read())"),
    ("Change the capsule itself. Outside the workspace, nothing can be written.",
     "open('/etc/passwd', 'a').write('x')"),
    ("Never finish. The capsule was sealed with ten seconds.",
     "while True:\n    pass"),
]

if __name__ == "__main__":
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    tool = Tool(*sys.argv[1:])
    for title, program in STEPS:
        print(f"\n# {title}")
        for line in program.splitlines():
            print(f"    {line}")
        answer, failed = tool.run(program)
        print(answer, end="")
    sys.exit(tool.close())
