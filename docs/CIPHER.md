# capsule's own cipher, version 2

This is the specification of the cipher `capsule seal -outer` lays over an
encrypted capsule. It is written so that the cipher can be implemented from
this page alone, and so that it can be attacked.

**Status: unreviewed.** Nobody but its author has tried to break this
cipher. A cipher in that state protects nothing by itself, however large its
key. In capsule it is used only as a layer over AES-256-GCM, under a key
that AES does not share, so that it can add a wall and never remove one. Do
not use it anywhere else. If you find a weakness, of any size, please open
an issue: that is what this document is for. There is a
[challenge](cipher/challenge/README.md) to start from.

- Implementation in Go, part of capsule: [`outer2.go`](../outer2.go)
- Implementation in Rust, a crate with no dependencies: [`cipher/`](../cipher/)
- Reference implementation, written from this page: [`cipher/reference.py`](cipher/reference.py)
- Tests and measurements: [`outer2_test.go`](../outer2_test.go)
- Attacks tried so far, with their code: [`cipher/ATTACKS.md`](cipher/ATTACKS.md)
- Version 1, still opened and no longer written: [`outer.go`](../outer.go)

## 1. What it is

A keystream generator with a tag. A key of 64 bytes and a nonce of 16 bytes
are expanded into the weights of a small network of whole numbers: 12 layers
of 8 units. Fed the number of a block, the network gives 64 bytes of
keystream, which are XORed onto the data. A tag of 32 bytes over everything
written says whether any of it was changed.

The layers alternate between two number systems:

- even layers (0, 2, ... 10) count modulo M = 2^64;
- odd layers (1, 3, ... 11) count modulo the prime P = 2^64 - 59 =
  18446744073709551557, the largest prime below 2^64.

That is the idea of the design. Arithmetic modulo 2^64 is cheap and
thoroughly non-linear over the prime field, but it has a structure of its
own: the low bits of a product never depend on the high bits of its factors.
Arithmetic modulo a prime has no bits at all, every number but zero can be
divided by, and it is simple to reason about, but taken alone it is a system
of polynomial equations of low degree. Each kind of layer is, to the
mathematics that describes the other, close to arbitrary. An attack has to
carry its pattern through both.

## 2. Notation

All numbers are unsigned whole numbers. A *word* is a number below 2^64.
Bytes become words, and words bytes, least significant byte first
(little-endian). `rotl(t, 32)` turns the 64 bits of a word left by 32
places. `t >> 29` shifts right, filling with zeros. `^` is XOR.

`elem(v)` brings a word into the prime field: `v` if `v < P`, otherwise
`v - P`. A number of the field is used as a word as it is.

## 3. From key and nonce to network

Read words from

    SHAKE-256( "capsule-outer-cipher-v2" || 0x00 || key || nonce )

(the label is 23 bytes of ASCII, then one zero byte; the key is 64 bytes,
the nonce 16), eight bytes a word, in this order:

For each layer `l` from 0 to 11:

1. The upper triangle `U[l]`: for `i` from 0 to 7, for `j` from `i` to 7,
   one word (36 words).
   - even layer: on the diagonal (`i = j`) the lowest bit is set (`w | 1`);
     other words as read.
   - odd layer: every word through `elem`; on the diagonal a result of 0
     becomes 1.
2. The lower triangle `L[l]`: for `i` from 1 to 7, for `j` from 0 to
   `i - 1`, one word (28 words). Odd layer: through `elem`. The diagonal of
   `L[l]` is 1 and is not read.
3. The biases `B[l]`: 8 words. Odd layer: through `elem`.

Then:

4. `base`: 8 words.
5. `spread`: 8 words, each with its lowest bit set.
6. `tagbase`: 8 words.
7. `tagkey`: 4 words, through `elem`, 0 becoming 1.

That is 12 x 72 + 28 = 892 words.

The matrix of a layer is the product `L[l] x U[l]`, which is never formed.
`L` has ones on its diagonal and `U` has a diagonal that can be divided by
(odd, modulo 2^64; not zero, modulo P), so the product can always be undone:
no two inputs of a layer give the same output.

## 4. The network

`N(x)` takes 8 words `x[0..7]` and gives 8 words.

    y = x
    for l = 0 .. 11:
        y = layer_l(y)
    N(x)[i] = (y[i] + x[i]) mod 2^64

The addition of the input at the end is what makes `N` impossible to run
backwards, with or without the key: every layer is a permutation, the whole
is not.

### 4.1 A layer

With `m = M` for an even layer and `m = P` for an odd one:

    odd layer only:  x[i] = elem(x[i])                          for all i
    u[i] = ( sum over j >= i of U[i][j] * x[j] ) mod m
    v[i] = ( u[i] + B[i] + sum over j < i of L[i][j] * u[j] ) mod m
    layer(x)[i] = a(v[i])

### 4.2 The activation of an even layer

    t = v * (2 * v + 1) mod 2^64
    t = rotl(t, 32)
    a(v) = t ^ (t >> 29)

`v * (2v + 1)` is a permutation of the words (the quadratic of RC6). The
rotation brings its high half, where the mixing of a product ends up, down
to where the next multiplication will spread it again; the shift folds it
once more. All three steps can be undone.

### 4.3 The activation of an odd layer

    a(v) = v^3 mod P

A permutation of the field, because 3 does not divide P - 1.

## 5. The keystream

Block `n` (from 0) of the keystream is the 64 bytes of

    N(x),  x[i] = (base[i] + n * spread[i]) mod 2^64

`N(x)[0]` first, each word least significant byte first. Byte `k` of the
data is XORed with byte `k mod 64` of block `k / 64`. One key and nonce may
cover at most 2^64 blocks.

## 6. The tag

Over a string of bytes `D` (in capsule: the mark of the archive, the nonce,
and everything the keystream was laid over, as written):

1. Cut `D` into pieces of 7 bytes; the last may be shorter. A piece of `k`
   bytes is the number its bytes spell, plus 2^(8k). (An empty `D` has no
   pieces.)
2. For each of the four `tagkey[c]`, starting from `h[c] = 0`, for every
   piece `p` in order: `h[c] = ((h[c] + p) * tagkey[c]) mod P`.
3. `x = tagbase`, then `x[c] = (x[c] + h[c]) mod 2^64` for `c` from 0 to 3,
   and `x[4] = (x[4] + length of D in bytes) mod 2^64`.
4. The tag is the first 4 words of `N(x)`: 32 bytes.

Steps 1 and 2 are four polynomial hashes over the field, each in a secret
point: two different strings of `n` pieces agree in one of them for at most
`n` of the P possible points. Step 3 and 4 put what they came to through the
network, so that a tag says nothing useful about the points.

## 7. In an archive

A capsule's `rootfs.enc` with this cipher over it is:

    "CAPSULE-ENC-3\n"            14 bytes, in the clear
    nonce                         16 bytes, random, in the clear
    body                          the AES-256-GCM chunk stream, XORed with the keystream
    tag                           32 bytes, over the three above

The archive has a content key of 64 bytes. From it

    AES key   = HKDF-SHA-512(content key, info = "capsule-enc3-aes-v1",   32 bytes)
    outer key = HKDF-SHA-512(content key, info = "capsule-enc3-outer-v1", 64 bytes)

(no salt). The body, with the keystream taken off, is exactly the stream an
archive without this cipher holds after its mark `CAPSULE-ENC-1\n`, under
the AES key.

On opening, this layer comes off before AES-GCM has checked anything, so
since 0.23.0 a standard hash stands in front of it: the seal of such an
archive carries `"archive": "sha512:<hex>"`, the SHA-512 of the whole file,
and signs it (the signed message is then `capsule-seal-v2`, a newline, the
hash of the files, a newline, the hash of the manifest, a newline, the
archive's hash, a newline). The whole archive is hashed and compared with
that before this cipher reads any of it, and hashed once more while it is
opened. Then the keystream is taken off, which reads the nonce, does not
depend on the data and reads no structure out of the body; AES-GCM checks
each chunk as it is read, and this cipher's tag is checked once the last
chunk has been; nothing of the capsule runs before all have passed, and
before the unpacked files have been compared with the signed seal.

An archive sealed by 0.15.0 to 0.22.0 has no such hash in its seal. It
opens as it did then: this cipher's code is the first to handle its bytes.

## 8. Test vectors

For each: the first 32 bytes of the keystream, the SHA-256 of its first
4096 bytes, and the tag over its first 1000 bytes (taken as `D`).

    key    00 x 64
    nonce  00 x 16
    first  e2bccd794e71580d10f2706b7a7225a525a1fad3388d70d44d60b2cd94e16802
    sha256 9e96d1e00fd97e393c7c3f96952a351b8fc926dc0d56008452dc2ebcfbf358c9
    tag    3d0634275d1f1effb90ddb26a9c8e99ed5b84b5fedb5f21070afc0590ff4180e

    key    ff x 64
    nonce  ff x 16
    first  eab03e0a324314f7ebea56b47ab4edc066be40f6fd332f94a8c5ddc91c1c76d7
    sha256 7b3991c4b6f72bb4c2507b2d7fcf97703233a222bac80bdda8241531ce32c950
    tag    ed692fc5ed5cee4eb211424f70ed4a49e7f295b00b069961c80edd3bd4fb6fa2

    key    "capsule's own cipher, version two, with a key of sixty-four byte"  (64 bytes of ASCII)
    nonce  "a nonce, 16 long"
    first  ea61f18ea9f61ef02787eb5d3b4d30c06f60ff7760eb0d7b392955ad5b0aacf1
    sha256 9aa10661a39052443d31fde7059f3e5daae7ba334691d3954ecccaa986f7129a
    tag    8f8a7ae2e355517536b4fe548de31eb692b2f47ac195a23c63025db193749f5d

One more, for the words from P to 2^64 - 1, which almost never reach a
layer of the field by chance. Take the network of the first vector and
replace its first layer: `U` and `L` the identity, and the biases below.
Given eight zeros, what leaves that layer is P, P+1, 2^64-1, 0, 1, P-1,
P+29 and 58, and `N` of eight zeros is the last line.

    bias   74e4183b4a8d6f78 a0eb5e5c4a8d6f78 6e89fbb54a8d6f78 0000000000000000
           0000000100000000 48dcd21a4a8d6f78 71b709f84a8d6f78 0000003a00000000
    N(0)   6815837b22137910 cbca70042f3f01c5 941938508f5387d7 1048ceb741ad4fc4
           781ac6a21287a97f e0a672ae05051d9c 01d5f9ca6f3d9edb 7ad306d03fa72e62

`python3 docs/cipher/reference.py` checks all of these, and so does
`capsule-cipher selftest` for the first three; the tests of the Go and the
Rust code check the last. The Go implementation, the Rust implementation,
the Python reference and the JavaScript on the
[demo page](https://runcapsule.io/demo/#cipher) share no code and
give the same bytes.

## 9. What is aimed at, and what is known

Nothing here is proven, and none of it has been examined by anyone else.

**Aim.** Without the key, the keystream of any number of nonces cannot be
told from random bytes, and no tag can be made for bytes that were not
written, with less work than searching for the key.

**Searching for the key.** The key has 512 bits. Trying keys one by one
takes 2^512 evaluations. A quantum computer running Grover's algorithm
needs about 2^256 evaluations, one after another, each a run of the whole
cipher in superposition. For comparison: a 256-bit key, as AES-256 has,
leaves 2^128 such steps, which is already far beyond anything that can be
built or waited for. The wider key is margin, not a necessity.

**The way the key travels.** In capsule the content key reaches a host
wrapped under that host's keys, and whoever has the seal as well as the
archive attacks whichever is weaker. For a host of level 7 or 9 made by
0.15.0 or later that way is as wide as the key: the host's own secret has
512 bits, the secret it shares with those who seal for it has 512 bits, the
wrapping key has 512 bits, and the wrap is made with SHAKE-256 and
HMAC-SHA-512, which unlike AES are not capped at 256. An attacker who has
broken every public-key scheme involved still has to search for the shared
secret: about 2^256 steps of Grover's algorithm. For a level 5 host there is
no shared secret and the wrap rests on X25519 and ML-KEM-1024; a host of
level 7 or 9 made before 0.15.0 has 256-bit secrets. A capsule that is only
time-locked has a content key that becomes public at its time.

**The 512 bits of the archive rest on this cipher.** Under it is
AES-256-GCM with a 256-bit key. If this cipher falls, the archive is as
strong as AES-256: about 2^128 steps of Grover's algorithm.

**The tag.** Two archives of `n` pieces agree in all four hashes with a
chance of at most (n / P)^4: about 2^-123 for 64 GiB. The tag is 256 bits.
Today it is redundant: the seal's hash of the archive refuses any change first,
and AES-GCM underneath refuses every changed chunk (see section 7).
It is there so that the layer is whole in itself.

**What was measured.** With the cipher cut down to its first layers
(`TestOuter2LayersNeeded`): from 2 layers on, every bit of a block changes
half the time when any one bit of the counter does, and differences of
order 12 over the counter, by XOR and by addition, are noise. The cipher has
12 layers, six times that. These are statistics. They show where a cipher
is certainly too weak, never where it is strong enough, and they say
nothing about attacks that solve for the weights.

**What was attacked.** [ATTACKS.md](cipher/ATTACKS.md) has the attempts and
their code. Cut down to one layer the cipher is broken: 512 known blocks
give every later block in seconds, without the key. Cut down to two layers
it is not broken by anything tried so far. Blocks whose numbers are a
multiple of 2^32 apart leave the first layer differing by less than 2^32 in
every unit, with certainty; nothing is known to follow from that.

**Known imperfections.**

- `elem` maps the 59 words from P to 2^64 - 1 onto 0 to 58, and a number of
  the field is never one of those 59 words. Between an even and an odd
  layer two states collide with a chance of about 2^-58 per unit, and the
  output of the last layer, before the input is added, never takes 59 of
  2^64 values per unit. The addition of the input hides the second.
- A product `L x U` is not a uniformly random invertible matrix: matrices
  that need rows exchanged before they can be factored are never drawn.
- The cube has degree 3 in the field. Six odd layers alone would be a
  system of low degree; the design leans on the even layers between them
  being far from polynomial there. Whether that is enough is the open
  question.
- The network has 892 secret words, far more than its key: they are a
  function of 512 bits through SHAKE-256, and the design's answer to "why
  can the weights not be solved for" rests on nothing better than the
  absence of a known way.
- Version 1 had one more: its 8 x 8 weights were all made odd, which makes
  a matrix that is singular modulo 2 and loses 7 bits of state in every
  layer. That is the reason for the triangles here.

**Side channels.** Neither implementation uses a table lookup or a branch
on a secret value, and both multiply with the processor's own instruction.
This is checked in the machine code: `tools/cipher/machinecode.py` compiles
the Go code for x86-64 and arm64 and the Rust code likewise, traces every
conditional branch and every division to its line of source, and fails if
one sits where secret words are worked on, other than on a loop over units
or layers. The tests workflow runs it. What it cannot see is an instruction
whose own time depends on its operands: the code uses multiplication,
addition, shifts and rotations only, which take the same time whatever they
are given on the processors capsule runs on, and that is the processor's
promise. `CAPSULE_TIMING=1 go test -run TestOuter2Timing -v` measures it on
the machine at hand, for the Go code: the network under weights and inputs
of zeros, of ones and of words around the prime against random ones. On an
arm64 laptop and on an x86-64 virtual server the four differed by less than
one part in a hundred, as two sets of random words do from each other. The
Rust code was not timed this way.

**Speed.** A block of the keystream depends on its number alone, and the
tag's hash over a stretch can be worked out apart and joined on, so both
implementations share long stretches out among all processors. The bytes
are the same however many processors there are, and tests hold both to
that.

| Keystream | Go, one core | Go, all cores | Rust, one core | Rust, all cores |
|---|---|---|---|---|
| Eight-core laptop (arm64) | 40 MB/s | 190 MB/s | 71 MB/s | 434 MB/s |
| Four-core virtual server (x86-64) | 30 MB/s | 117 MB/s | 66 MB/s | 259 MB/s |

The arithmetic is 64-bit multiplication with 128-bit products, which no
common vector instruction set offers, so neither implementation is
vectorised; the Rust one is faster because its compiler makes more of the
same scalar code.

## 10. Changes from version 1

| | Version 1 (`CAPSULE-ENC-2`) | Version 2 (`CAPSULE-ENC-3`) |
|---|---|---|
| Number systems | modulo 2^64 | modulo 2^64 and modulo 2^64 - 59, alternating |
| Layers | 6 | 12 |
| Layer matrix | 64 odd words, singular modulo 2 | lower x upper triangle, always invertible |
| Key | 256 bits | 512 bits |
| Nonce | none | 128 bits, one per archive |
| Tag | none (AES-GCM's only) | 256 bits, its own |
| Specification, reference, challenge | none | this page |
