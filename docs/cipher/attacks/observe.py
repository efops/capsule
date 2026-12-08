#!/usr/bin/env python3
"""Observations on capsule's own cipher that are not attacks: each claim of
docs/cipher/ATTACKS.md that is not a solved challenge is checked here.

    python3 docs/cipher/attacks/observe.py

Keys are drawn from a fixed seed, so the numbers printed are the same on
every run.
"""
import os
import random
import sys

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
import reference as ref  # noqa: E402

M = ref.M
rnd = random.Random(2)


def draw():
    return ref.expand(rnd.randbytes(64), rnd.randbytes(16))


def first_layer(c, n):
    """What the first layer makes of block n, before anything else."""
    x0 = [(c["base"][i] + n * c["spread"][i]) % M for i in range(8)]
    out = ref.network(c, x0, 1)
    return [(out[i] - x0[i]) % M for i in range(8)]


def words(c, n, layers):
    return [int.from_bytes(ref.block(c, n, layers)[8 * i:8 * i + 8], "little") for i in range(8)]


def far_counters():
    """Two blocks whose numbers differ by a multiple of 2^(64-k) leave the
    first layer differing only in bits 32-k to 31 and 0 to 2 of each unit."""
    worst = {}
    for k in (1, 2, 8, 16, 32):
        mask = 0
        for _ in range(200):
            c = draw()
            n = rnd.randrange(M)
            other = (n + rnd.randrange(1, 1 << k) * (1 << (64 - k))) % M
            for a, b in zip(first_layer(c, n), first_layer(c, other)):
                mask |= a ^ b
        allowed = ((1 << 32) - (1 << (32 - k))) | 7
        worst[k] = mask
        print(f"  numbers 2^{64 - k:<2} apart: bits that ever differed {mask:016x}, allowed {allowed:016x}",
              "ok" if mask & ~allowed == 0 else "WRONG")
        if mask & ~allowed:
            return False
    return True


def never_the_same():
    """At least one unit of the first layer has an odd slope, so no two
    block numbers give the first layer the same input."""
    for _ in range(300):
        c = draw()
        a, b = first_layer(c, 0), first_layer(c, 1 << 63)
        if a == b:
            print("  WRONG: blocks 0 and 2^63 leave the first layer alike")
            return False
    print("  300 keys: blocks 0 and 2^63 never leave the first layer alike  ok")
    return True


def balance(layers, blocks=4000):
    """The largest deviation, in standard deviations, of any one bit of the
    words, of their differences and of their second differences from being
    set half the time. 192 bits are looked at, so about 3 is what chance gives."""
    c = draw()
    out = [words(c, n, layers) for n in range(blocks + 2)]
    worst = 0.0
    for order in (0, 1, 2):
        ones = [0] * 64
        total = 0
        for n in range(blocks):
            for i in range(8):
                v = out[n][i]
                if order >= 1:
                    v = (out[n + 1][i] - out[n][i]) % M
                if order == 2:
                    v = (out[n + 2][i] - 2 * out[n + 1][i] + out[n][i]) % M
                total += 1
                for bit in range(64):
                    ones[bit] += v >> bit & 1
        for bit in range(64):
            worst = max(worst, abs(ones[bit] - total / 2) / (total / 4) ** 0.5)
    return worst


def main():
    good = True
    print("counter differences through the first layer")
    good &= far_counters()
    good &= never_the_same()
    print("bits of the keystream and of its differences over the counter")
    for layers in (1, 2, 3, 4, 12):
        worst = balance(layers)
        verdict = "told from random" if worst > 6 else "nothing seen"
        print(f"  {layers:2} layers: furthest bit {worst:6.1f} standard deviations  {verdict}")
        if (layers == 1) != (worst > 6):
            good = False
    return 0 if good else 1


if __name__ == "__main__":
    sys.exit(main())
