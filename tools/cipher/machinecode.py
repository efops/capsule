#!/usr/bin/env python3
"""Looks at the machine code of capsule's own cipher for what would make its
timing depend on secrets: a conditional branch or a division where secret
words are worked on.

    tools/cipher/machinecode.py [rust target ...]

The Go code is compiled for linux/amd64 and linux/arm64 and taken apart
with `go tool objdump`. The Rust code is compiled to assembly with line
numbers, for the targets given (the host's if none). In both, every
conditional branch and every division is traced to its line of source. In
the parts that do arithmetic on secrets a branch is allowed only on a line
that steers by something public: a loop over units or layers, or whether a
layer is even. Anything else fails, and is printed.

What this cannot see: instructions whose own time depends on their
operands. The code uses multiplication, addition, shifts and rotations
only; on the processors capsule runs on those take the same time whatever
they are given, but that is the processor's promise, not this check's.
"""
import os
import re
import subprocess
import sys
import tempfile

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

# Where secrets are worked on: (file, the line that opens the part).
GO_PARTS = [
    ("outer2.go", r"^func fieldElement\("), ("outer2.go", r"^func fieldReduce\("),
    ("outer2.go", r"^func fieldMul\("), ("outer2.go", r"^func limb7\("),
    ("outer2.go", r"^func \(h \*outer2Hash\) limb\("), ("outer2.go", r"^\tnonZero := func"),
    ("outer2.go", r"^func \(c \*outer2Cipher\) network\("), ("outer2.go", r"^func \(c \*outer2Cipher\) block\("),
    ("outer.go", r"^func outerActivation\("),
]
RUST_PARTS = [
    ("lib.rs", r"^fn elem\("), ("lib.rs", r"^fn reduce\("), ("lib.rs", r"^fn mul\("), ("lib.rs", r"^fn bend\("),
    ("lib.rs", r"^fn limb7\("), ("lib.rs", r"^fn absorb\("), ("lib.rs", r"^        let non_zero = "),
    ("lib.rs", r"^    fn network\(&self, input"), ("lib.rs", r"^    pub fn block\("),
]
# Lines in those parts that may branch: they steer by a count or by the layer's number.
PUBLIC = re.compile(r"^(for |func |fn |pub fn |if l ?% ?2 == 0 \{|if self\.0\.layers == LAYERS \{|upper, lower, bias := |let \(upper, lower, bias\) = )")


def parts(folder, wanted):
    """The lines of each part: from its opening line to the brace that closes it."""
    lines, inside = {}, {}
    for name in {f for f, _ in wanted}:
        lines[name] = open(os.path.join(ROOT, folder, name)).read().split("\n")
    for name, opening in wanted:
        text = lines[name]
        starts = [i for i, line in enumerate(text) if re.search(opening, line)]
        if not starts:
            sys.exit(f"machinecode: {name}: nothing opens with {opening!r}: the source has changed, and so must this list")
        for start in starts:
            indent = re.match(r"\s*", text[start]).group()
            end = next(i for i in range(start + 1, len(text)) if re.fullmatch(re.escape(indent) + r"\}[;)]*", text[i]))
            for i in range(start, end + 1):
                inside[(name, i + 1)] = text[i].strip()
    return inside


def judge(what, found, inside, seen_parts):
    """found: (file, line, instruction). Returns the number of faults."""
    faults, counted = 0, 0
    for name, line, instruction in found:
        text = inside.get((name, line))
        if text is None:
            continue
        counted += 1
        if instruction.startswith("division") or not PUBLIC.match(text):
            faults += 1
            print(f"  FAULT {what}: {name}:{line}: {instruction}: {text}")
    print(f"  {what}: {seen_parts} instructions in the secret parts, {counted} branches there, all on public lines"
          if not faults else f"  {what}: {faults} faults")
    return faults


def go(arch):
    inside = parts("", GO_PARTS)
    with tempfile.TemporaryDirectory() as tmp:
        binary = os.path.join(tmp, "capsule")
        env = dict(os.environ, GOOS="linux", GOARCH=arch, CGO_ENABLED="0")
        subprocess.run(["go", "build", "-o", binary, "."], cwd=ROOT, env=env, check=True)
        text = subprocess.run(["go", "tool", "objdump", "-s", r"main\..*([oO]uter|field|limb7)", binary],
                              cwd=ROOT, capture_output=True, text=True, check=True).stdout
    found, seen = [], 0
    for line in text.split("\n"):
        m = re.match(r"\s+(\S+\.go):(\d+)\s+0x[0-9a-f]+\s+[0-9a-f]+\s+(\S+)(.*)", line)
        if not m:
            continue
        name, number, op = m.group(1), int(m.group(2)), m.group(3)
        if (name, number) in inside:
            seen += 1
        if arch == "amd64":
            branch = re.fullmatch(r"J[A-Z]+", op) and op != "JMP"
        else:
            branch = re.fullmatch(r"B(EQ|NE|CS|HS|CC|LO|MI|PL|VS|VC|HI|LS|GE|LT|GT|LE)|CBN?ZW?|TBN?Z", op)
        if branch:
            found.append((name, number, "branch " + op))
        elif re.fullmatch(r"I?DIV[BWLQ]?|[US]DIVW?", op):
            found.append((name, number, "division " + op))
    if seen < 100:
        sys.exit(f"machinecode: go/{arch}: only {seen} instructions found in the secret parts: the check is not looking at the code")
    return judge(f"Go, linux/{arch}", found, inside, seen)


def rust(target):
    inside = parts("cipher/src", RUST_PARTS)
    with tempfile.TemporaryDirectory() as tmp:
        cmd = ["cargo", "rustc", "-q", "--release", "--lib", "--manifest-path", os.path.join(ROOT, "cipher", "Cargo.toml")]
        if target:
            cmd += ["--target", target]
        subprocess.run(cmd + ["--", "--emit", "asm", "-C", "debuginfo=1"], env=dict(os.environ, CARGO_TARGET_DIR=tmp), check=True)
        found, seen, files, at = [], 0, {}, None
        for folder, _, names in os.walk(tmp):
            for asm in (n for n in names if n.endswith(".s") and "capsule_cipher" in n):
                for line in open(os.path.join(folder, asm)):
                    s = line.strip()
                    m = re.match(r'\.file\s+(\d+)\s+(?:"[^"]*"\s+)?"([^"]*)"', s)
                    if m:
                        files[int(m.group(1))] = os.path.basename(m.group(2))
                        continue
                    m = re.match(r"\.loc\s+(\d+)\s+(\d+)", s)
                    if m:
                        at = (files.get(int(m.group(1)), "?"), int(m.group(2)))
                        continue
                    if not s or s[0] in ".#/" or s.endswith(":") or at is None:
                        continue
                    op = s.split()[0]
                    if at in inside:
                        seen += 1
                    if (re.fullmatch(r"j[a-z]+", op) and op != "jmp") or re.fullmatch(r"b\.[a-z]+|cbn?z|tbn?z", op):
                        found.append((at[0], at[1], "branch " + op))
                    elif re.fullmatch(r"i?div[bwlq]?|[us]div", op):
                        found.append((at[0], at[1], "division " + op))
    if seen < 100:
        sys.exit(f"machinecode: rust/{target}: only {seen} instructions found in the secret parts: the check is not looking at the code")
    return judge(f"Rust, {target or 'this machine'}", found, inside, seen)


def main():
    faults = go("amd64") + go("arm64")
    for target in sys.argv[1:] or [""]:
        faults += rust(target)
    print("ok: no branch and no division on a secret" if not faults else "NOT ok")
    return 1 if faults else 0


if __name__ == "__main__":
    sys.exit(main())
