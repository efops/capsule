#!/usr/bin/env python3
"""Turns what a demo printed into a picture of a terminal in which it happens again.

    sh demo/first.sh 2>&1 | python3 test/demo/cast.py "demo/first.sh" > demo/first.svg

The lines are the demo's own, in its order. Each step (a heading, its
commands and what they printed) appears a moment after the one before, and
the whole starts again after a pause. Where motion is not wanted, all of it
is shown at once.
"""
import html, re, sys

title = sys.argv[1]
wide, size, lead, pad, bar = 96, 13, 19, 18, 34
lines = [re.sub(r"\x1b\[[0-9;]*m", "", l.rstrip("\n")) for l in sys.stdin]
while lines and not lines[0].strip():
    lines.pop(0)
while lines and not lines[-1].strip():
    lines.pop()

# A step begins at each command; a heading belongs to the command after it.
steps, at = [], 0.6
times = []
for i, line in enumerate(lines):
    if line.startswith("# "):
        at += 1.4
    elif line.startswith("$ "):
        at += 0.9 if i and not lines[i - 1].startswith("# ") else 0.5
    times.append(at + (0.35 if not line.startswith(("# ", "$ ")) and line else 0))
total = at + 6.0

height = bar + pad * 2 + lead * len(lines)
width = pad * 2 + int(wide * size * 0.602)
out = [f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {width} {height}" width="{width}" role="img" aria-label="{html.escape(title)}: a recording of what it prints">',
       "<style>",
       f"text{{font:{size}px ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;fill:#f5f0e8;white-space:pre}}",
       ".h{font-weight:700}.d{fill:#a8a29e}.no{fill:#fb923c}.t{fill:#a8a29e;font-size:12px}"]
for i, t in enumerate(times):
    a = 100 * t / total
    out.append(f"@keyframes s{i}{{0%,{a:.2f}%{{opacity:0}}{a + 0.8:.2f}%,98%{{opacity:1}}100%{{opacity:0}}}}")
    out.append(f"#l{i}{{animation:s{i} {total:.1f}s linear infinite}}")
out += ["@media (prefers-reduced-motion:reduce){text{animation:none!important}}", "</style>",
        f'<rect width="{width}" height="{height}" rx="12" fill="#1c1917"/>',
        '<circle cx="20" cy="17" r="5" fill="#44403c"/><circle cx="36" cy="17" r="5" fill="#44403c"/><circle cx="52" cy="17" r="5" fill="#44403c"/>',
        f'<text class="t" x="{width / 2}" y="21" text-anchor="middle">{html.escape(title)}</text>']
for i, line in enumerate(lines):
    if len(line) > wide:
        line = line[:wide - 1] + "…"
    y = bar + pad + lead * i + size
    if line.startswith("# "):
        body, cls = html.escape(line), ' class="h"'
    elif line.startswith("$ "):
        body, cls = '<tspan class="d">$</tspan>' + html.escape(line[1:]), ""
    else:
        body, cls = html.escape(line), ' class="no"' if "refusing" in line else ""
    if body:
        out.append(f'<text id="l{i}" x="{pad}" y="{y}" xml:space="preserve"{cls}>{body}</text>')
out.append("</svg>")
print("\n".join(out))
