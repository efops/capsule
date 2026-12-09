#!/usr/bin/env python3
"""capsule's own cipher, version 2: the reference implementation.

Written from docs/CIPHER.md and from nothing else, in the plainest way
there is, so that it can be read beside the specification. It is slow and
it is not constant-time: use it to check another implementation, never to
protect anything.

    reference.py                  check the test vectors of the specification
    reference.py stream KEY NONCE BYTES [LAYERS]
                                  print that many bytes of keystream, in hex
    reference.py tag KEY NONCE DATA
                                  print the tag over DATA (hex), in hex
    reference.py check FILE       check one file of the challenge against a
                                  claimed continuation: see docs/cipher/challenge
"""
import hashlib
import sys

LAYERS, UNITS = 12, 8
M = 1 << 64            # even layers count modulo this
P = (1 << 64) - 59     # odd layers count modulo this prime


def expand(key, nonce):
    """The key and the nonce become the network: section 3."""
    assert len(key) == 64 and len(nonce) == 16
    need = 8 * (LAYERS * (36 + 28 + 8) + 8 + 8 + 8 + 4)
    raw = hashlib.shake_256(b"capsule-outer-cipher-v2\x00" + key + nonce).digest(need)
    words = (int.from_bytes(raw[i:i + 8], "little") for i in range(0, need, 8))
    elem = lambda v: v - P if v >= P else v
    nonzero = lambda v: elem(v) or 1
    c = {"upper": [], "lower": [], "bias": []}
    for l in range(LAYERS):
        field = l % 2 == 1
        upper = [[0] * UNITS for _ in range(UNITS)]
        lower = [[0] * UNITS for _ in range(UNITS)]
        for i in range(UNITS):
            for j in range(i, UNITS):
                v = next(words)
                if field:
                    v = nonzero(v) if i == j else elem(v)
                elif i == j:
                    v |= 1
                upper[i][j] = v
        for i in range(1, UNITS):
            for j in range(i):
                v = next(words)
                lower[i][j] = elem(v) if field else v
        bias = [elem(v) if field else v for v in (next(words) for _ in range(UNITS))]
        c["upper"].append(upper), c["lower"].append(lower), c["bias"].append(bias)
    c["base"] = [next(words) for _ in range(UNITS)]
    c["spread"] = [next(words) | 1 for _ in range(UNITS)]
    c["tag_base"] = [next(words) for _ in range(UNITS)]
    c["tag_keys"] = [nonzero(next(words)) for _ in range(4)]
    return c


def bend(v):
    """The activation of an even layer: section 4.2."""
    t = v * (2 * v + 1) % M
    t = (t << 32 | t >> 32) % M
    return t ^ t >> 29


def network(c, x0, layers=LAYERS):
    """Eight numbers in, eight numbers out: section 4."""
    x = list(x0)
    for l in range(layers):
        upper, lower, bias = c["upper"][l], c["lower"][l], c["bias"][l]
        mod = P if l % 2 == 1 else M
        x = [v % mod for v in x]
        u = [sum(upper[i][j] * x[j] for j in range(i, UNITS)) % mod for i in range(UNITS)]
        v = [(u[i] + bias[i] + sum(lower[i][j] * u[j] for j in range(i))) % mod for i in range(UNITS)]
        x = [pow(s, 3, P) for s in v] if l % 2 == 1 else [bend(s) for s in v]
    return [(x[i] + x0[i]) % M for i in range(UNITS)]


def block(c, n, layers=LAYERS):
    """Block n of the keystream, 64 bytes: section 5."""
    x0 = [(c["base"][i] + n * c["spread"][i]) % M for i in range(UNITS)]
    return b"".join(v.to_bytes(8, "little") for v in network(c, x0, layers))


def stream(c, length, layers=LAYERS):
    return b"".join(block(c, n, layers) for n in range((length + 63) // 64))[:length]


def tag(c, data):
    """The tag over data, 32 bytes: section 6."""
    sums = [0, 0, 0, 0]
    for at in range(0, len(data), 7):
        piece = data[at:at + 7]
        limb = int.from_bytes(piece, "little") | 1 << (8 * len(piece))
        sums = [(s + limb) * r % P for s, r in zip(sums, c["tag_keys"])]
    x0 = list(c["tag_base"])
    for k in range(4):
        x0[k] = (x0[k] + sums[k]) % M
    x0[4] = (x0[4] + len(data)) % M
    return b"".join(v.to_bytes(8, "little") for v in network(c, x0)[:4])


VECTORS = [  # key, nonce, the first 32 bytes, SHA-256 of the first 4096, the tag over the first 1000
    ("00" * 64, "00" * 16,
     "e2bccd794e71580d10f2706b7a7225a525a1fad3388d70d44d60b2cd94e16802",
     "9e96d1e00fd97e393c7c3f96952a351b8fc926dc0d56008452dc2ebcfbf358c9",
     "3d0634275d1f1effb90ddb26a9c8e99ed5b84b5fedb5f21070afc0590ff4180e"),
    ("ff" * 64, "ff" * 16,
     "eab03e0a324314f7ebea56b47ab4edc066be40f6fd332f94a8c5ddc91c1c76d7",
     "7b3991c4b6f72bb4c2507b2d7fcf97703233a222bac80bdda8241531ce32c950",
     "ed692fc5ed5cee4eb211424f70ed4a49e7f295b00b069961c80edd3bd4fb6fa2"),
    (b"capsule's own cipher, version two, with a key of sixty-four byte".hex(), b"a nonce, 16 long".hex(),
     "ea61f18ea9f61ef02787eb5d3b4d30c06f60ff7760eb0d7b392955ad5b0aacf1",
     "9aa10661a39052443d31fde7059f3e5daae7ba334691d3954ecccaa986f7129a",
     "8f8a7ae2e355517536b4fe548de31eb692b2f47ac195a23c63025db193749f5d"),
]


# The words from P to 2^64 - 1 almost never reach a layer of the field by
# chance, so one vector puts them there: the network of the first vector
# with its first layer replaced by the identity and these biases, given
# eight zeros. What leaves that layer is P, P+1, 2^64-1, 0, 1, P-1, P+29, 58.
EDGE_BIAS = [0x74e4183b4a8d6f78, 0xa0eb5e5c4a8d6f78, 0x6e89fbb54a8d6f78, 0x0000000000000000,
             0x0000000100000000, 0x48dcd21a4a8d6f78, 0x71b709f84a8d6f78, 0x0000003a00000000]
EDGE_OUT = [0x6815837b22137910, 0xcbca70042f3f01c5, 0x941938508f5387d7, 0x1048ceb741ad4fc4,
            0x781ac6a21287a97f, 0xe0a672ae05051d9c, 0x01d5f9ca6f3d9edb, 0x7ad306d03fa72e62]


def edge():
    c = expand(bytes(64), bytes(16))
    c["upper"][0] = [[int(i == j) for j in range(UNITS)] for i in range(UNITS)]
    c["lower"][0] = [[0] * UNITS for _ in range(UNITS)]
    c["bias"][0] = list(EDGE_BIAS)
    reach = [bend(b) for b in EDGE_BIAS]
    return reach == [P, P + 1, M - 1, 0, 1, P - 1, P + 29, 58] and network(c, [0] * UNITS) == EDGE_OUT


def main(args):
    if not args:
        print("ok    around the prime" if edge() else "WRONG around the prime")
        if not edge():
            return 1
        for key, nonce, first, digest, mark in VECTORS:
            c = expand(bytes.fromhex(key), bytes.fromhex(nonce))
            s = stream(c, 4096)
            good = s[:32].hex() == first and hashlib.sha256(s).hexdigest() == digest and tag(c, s[:1000]).hex() == mark
            print(("ok    " if good else "WRONG ") + key[:16] + "...")
            if not good:
                return 1
        return 0
    if args[0] == "stream" and len(args) in (4, 5):
        c = expand(bytes.fromhex(args[1]), bytes.fromhex(args[2]))
        print(stream(c, int(args[3]), int(args[4]) if len(args) == 5 else LAYERS).hex())
        return 0
    if args[0] == "tag" and len(args) == 4:
        c = expand(bytes.fromhex(args[1]), bytes.fromhex(args[2]))
        print(tag(c, bytes.fromhex(args[3])).hex())
        return 0
    if args[0] == "check" and len(args) == 2:
        # A challenge file: "layers N", "known HEX" (the first blocks) and
        # "next SHA256" (of the 4096 bytes after them). The answer is read
        # from standard input, in hex.
        fields = dict(line.split(None, 1) for line in open(args[1]) if line.strip() and not line.startswith("#"))
        answer = bytes.fromhex(sys.stdin.read().strip())
        solved = len(answer) == 4096 and hashlib.sha256(answer).hexdigest() == fields["next"].strip()
        print("solved: these are the next 4096 bytes" if solved else "not the next 4096 bytes")
        return 0 if solved else 1
    print(__doc__)
    return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
