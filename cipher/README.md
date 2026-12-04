# capsule-cipher

capsule's own cipher, version 2, in Rust. The specification is
[`docs/CIPHER.md`](../docs/CIPHER.md).

**Unreviewed.** Nobody but its author has tried to break this cipher. It is
a layer over a standard cipher, under a key the standard cipher does not
share, and must not be used alone. Finding a weakness in it is welcome: see
the [challenge](../docs/cipher/challenge/README.md).

## What is here

- A library with **no dependencies**: the cipher, its tag, and SHAKE-256 for
  the key schedule, about 600 lines to read in one sitting.
- Written without branches or table lookups on secret values; what was made
  from a key is wiped when it is dropped. Neither has been checked at the
  level of machine code.
- A program, `capsule-cipher`, which capsule runs for the cipher when it
  lies beside the capsule binary. Without it capsule does the same work in
  Go and gives the same bytes.

```sh
cargo test --release                      # the specification's test vectors, and more
cargo run --release -- selftest           # the same check, as capsule runs it before trusting the program
cargo run --release -- bench              # keystream and tag, on one processor and on all
```

From capsule's folder, `make cipher` builds it for this machine and
`make cipher-linux` builds static binaries for Linux on x86-64 and arm64.

## The library

```rust
use capsule_cipher::{open, seal, Cipher};

let (key, nonce) = ([7u8; 64], [9u8; 16]);         // a nonce never used before under this key
let mut data = b"already encrypted by a standard cipher".to_vec();
let tag = seal(&Cipher::new(&key, &nonce), b"MARK\n", &nonce, &mut data);
open(&Cipher::new(&key, &nonce), b"MARK\n", &nonce, &mut data, &tag).expect("unchanged");
```

`Cipher::apply_keystream` and `Cipher::tag` are the two halves, for data
that comes in pieces; both have a form that shares the work out among
processors and gives the same bytes.

## The program

```
capsule-cipher selftest      check this build against the specification
capsule-cipher bench [MiB]   measure
capsule-cipher stream KEY NONCE BYTES [LAYERS]
capsule-cipher seal | open   what capsule calls: key, nonce and mark first on standard input, then the data
```

It has no way to encrypt a file from the command line with a key you type,
on purpose.

## How it is checked

- The three test vectors of the specification: keystream and tag.
- The reference implementation's keystream for the cipher cut down to each
  number of layers from 1 to 12, and a megabyte of the whole cipher with
  its tag.
- capsule's Go tests seal with this program and open with the Go code, and
  the other way round, and compare an archive made by each under one key and
  nonce byte for byte (`TestOuter2TheProgramAndTheCodeAgree`).

## Speed

| Keystream | Go, one core | Go, all cores | Rust, one core | Rust, all cores |
|---|---|---|---|---|
| Eight-core laptop (arm64) | 40 MB/s | 190 MB/s | 71 MB/s | 434 MB/s |
| Four-core virtual server (x86-64) | 30 MB/s | 117 MB/s | 66 MB/s | 259 MB/s |

## Licence

As capsule: the Functional Source License 1.1 with Apache 2.0 as its future
licence. See [`LICENSE`](../LICENSE).
