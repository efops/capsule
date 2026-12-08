# Attacks on capsule's own cipher

What has been tried against the cipher of [CIPHER.md](../CIPHER.md), how far
each attempt got, and the code to repeat it. Everything here was done by the
project itself. Nobody else has examined the cipher, and this page does not
change that: an author failing to break their own design says little.

| Layers | Best attack known | Blocks needed | Work |
|---|---|---|---|
| 1 | Everything that makes the keystream is recovered, without the key | 512, the challenge's; far fewer would do | 12 seconds on a laptop |
| 2 | None. What was tried is below | | |
| 3 to 12 | None | | |

The cipher has 12 layers. The [challenge](challenge/README.md) file for one
layer is solved; the others are open.

To repeat all of it:

    go run ./docs/cipher/attacks/layers-01 > answer.hex
    python3 docs/cipher/reference.py check docs/cipher/challenge/layers-01.txt < answer.hex
    go run ./docs/cipher/attacks/layers-01 -self
    python3 docs/cipher/attacks/observe.py

## One layer: broken

Code: [`attacks/layers-01/main.go`](attacks/layers-01/main.go).

With one layer the eight units never meet. The layer's matrix is applied to
`base + n * spread`, which is a line in the block number `n`, so what goes
into the bend of unit `i` is a line as well, and the unit's word of block
`n` is

    out(n) = bend(c + n*d) + b + n*s        (mod 2^64)

with four unknown words: `c` and `d` from the matrix, the bias and the
input, `b` and `s` the unit's own `base` and `spread`. The attack finds the
four for each unit. It does not find the key or the matrix, and does not
need them: the four words give every later block.

Inside the bend, `w = v * (2v + 1)` along the line is a quadratic in `n`
modulo 2^64. The bend then puts the low half of `w` into the high half of
its result, and the high half of `w`, XORed with the low half shifted by
three bits, into the low half. The steps:

1. **The slope, from the high halves.** The top 29 bits of a word are bits
   3 to 31 of `w` plus bits of the line `b + n*s`. A second difference over
   `n` removes the line and leaves the second difference of a quadratic,
   the constant `4d^2`, up to what the lower bits carry in. Its square
   roots modulo 2^30 are a handful of candidates for the low bits of `d`.
2. **The carries.** The low halves of the three coefficients of the
   quadratic decide what is carried into its high half at each block. For
   the first eight blocks there are few such patterns, and they are listed.
3. **The low halves, a bit at a time.** For one slope and one pattern, bit
   `j` of the low half of a word depends on the unknowns up to bit `j` and
   no further, so they are guessed from the lowest bit up, and a guess
   lives only while all eight blocks agree with it. Wrong slopes and wrong
   patterns die within a few bits.
4. **The rest.** The high halves of `c` and `d` follow the same way from
   the high half of `w`, then `b` and `s` from blocks 0 and 1, and the
   result is compared with all 512 known blocks.

Why it works: everything in one layer is arithmetic modulo 2^64, where bit
`j` of a sum or a product never depends on a higher bit, and the rotation
in the bend only moves that property from one half to the other. The second
difference removes the input that is added back at the end.

`-self` runs the attack on units drawn there, where the answer is known,
and compares.

## Two layers: not broken

The second layer works modulo the prime P = 2^64 - 59. Writing `y_j(n)` for
what unit `j` of the first layer makes of block `n`, word `i` of block `n`
is

    out_i(n) = (sum_j a_ij * y_j(n) + beta_i)^3 mod P  +  base_i + n*spread_i   (mod 2^64)

What is established, and where it stops:

- **The input added back at the end costs two unknowns per unit and no
  more.** A second difference over `n` removes it modulo 2^64, so the cubes
  are known up to a line modulo P and a carry of at most a few times 59.
  It does not hide the last layer the way a key addition would.
- **The first layer's output has a simple leading part.** As in the attack
  on one layer, `y_j(n) = 2^32 * Q_j(n) + r_j(n)`, where `Q_j` is a
  quadratic in `n` modulo 2^32 and `r_j` is below 2^35. Modulo P the sum
  inside the cube is therefore a quadratic in `n` plus `sum_j a_ij * e_j(n)`
  with every `e_j` below 2^36.
- **That is not small enough.** Eight terms of 36 bits, each multiplied by
  an unknown number of the field, cover the field many times over, so one
  word puts no condition on them. The method for hidden sums of small
  numbers (orthogonal lattices) needs the cube roots of all eight words of
  many blocks, and those need the 128 unknown bits of the line of every
  unit first. The cube is the lock: its inverse has a degree close to P.
- **If the 16 words of the first layer's lines were known, two layers
  would fall to linear algebra.** `y_j(n)` would be known, and the cube of
  a sum of nine unknowns is a sum of 220 unknown products, with 512 blocks
  to solve them from. This is an argument, not a program: the carries of
  the final addition would need the top bits of `base` and `spread`
  guessed. So the strength of two layers is the 1024 bits of those lines
  and nothing after them.
- **No way was found to learn part of the lines.** Every word depends on
  all eight units through the multiplication in the field, which sends
  every bit of `y_j` to every bit of the product. The bit-by-bit method
  that breaks one layer has nothing to hold on to.

None of this is a proof. Two layers are open, and a solution to
`layers-02.txt` would be the most useful thing anybody could send.

## Block numbers far apart: an observation

Checked by [`attacks/observe.py`](attacks/observe.py).

The block number enters the first layer as a multiple of each unit's slope,
and the first layer works modulo 2^64. Two blocks whose numbers differ by a
multiple of 2^(64-k) therefore reach the bend with only their top `k` bits
different, and leave it with only bits `32-k` to 31 and bits 0 to 2
different in each unit:

| Numbers apart by a multiple of | Bits of each unit that can differ after the first layer |
|---|---|
| 2^63 | 31 and 2 |
| 2^62 | 30, 31, 1 and 2 |
| 2^32 (256 GiB of keystream) | the low 32 |

With probability 1, for every key. After one layer the two states differ by
less than 2^32 in every unit.

At least one unit always has an odd slope, because the first matrix is
invertible modulo 2 and every `spread` is odd, so two block numbers never
give the first layer the same input and no block repeats another.

This is not an attack. The second layer multiplies the small differences by
unknown numbers of the field and cubes, and no relation between the two
blocks' keystream was found: the measurement below sees nothing from two
layers on. It is recorded because a small, certain difference after the
first layer is where a differential attack on few layers would start, and
because it says the first layer adds less against far-apart blocks than
the others do.

## Statistics

`observe.py` also counts, for 4000 blocks under one key, how often each bit
of a word, of the difference of neighbouring words and of their second
difference is set. Chance gives a furthest bit of about 3 standard
deviations.

| Layers | Furthest bit | |
|---|---|---|
| 1 | 134 standard deviations | told from random at once |
| 2 | 2.8 | nothing seen |
| 3 | 2.7 | nothing seen |
| 4 | 2.6 | nothing seen |
| 12 | 3.8 | nothing seen |

As section 9 of the specification says of its own measurements: these show
where a cipher is certainly too weak, never where it is strong enough.

## What follows for the design

The agreed rule was to change the design only if an attack reached a third
of the layers. The best attack reaches one of twelve, so version 2 stays
as it is.

What the work suggests for whoever looks next:

- Two layers, one modulo 2^64 and one modulo P, are the smallest thing
  that resists, and the resistance sits in one place: the multiplication in
  the field between the bend and the cube. Attacks on more layers would
  have to get through that first.
- The first layer is weaker than the others against block numbers far
  apart. A version 3, if there is ever a reason for one, could put the
  block number through the field before the first bend.
