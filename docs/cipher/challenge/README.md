# A challenge: break capsule's own cipher

capsule's own cipher ([specification](../../CIPHER.md)) has been attacked by
nobody but its author. These files are an invitation.

Each file holds keystream of the cipher under a key that was drawn at
random and then thrown away. Nobody has it, the author included.

| File | The cipher cut down to |
|---|---|
| `layers-01.txt` | its first layer |
| `layers-02.txt` | its first 2 layers |
| `layers-03.txt` | its first 3 layers |
| `layers-04.txt` | its first 4 layers |
| `layers-06.txt` | its first 6 layers |
| `layers-12.txt` | nothing: the whole cipher |

"Cut down" means that the network of section 4 runs only its first layers
before the input is added back; everything else is as specified.

A file has four lines:

    layers N       how many layers ran
    nonce  HEX     the nonce, 16 bytes
    known  HEX     blocks 0 to 511 of the keystream: 32768 bytes
    next   SHA256  of blocks 512 to 575: the 4096 bytes that follow

**To solve one, give the 4096 bytes that follow.** Their SHA-256 is in the
file, so anyone can check a solution and nobody has to be trusted:

    echo <8192 hex characters> | python3 docs/cipher/reference.py check docs/cipher/challenge/layers-02.txt

The first file is meant to fall: one layer is one matrix and one bend, and
working it out is a good way into the design. How far up the list an attack
gets is the measurement this cipher does not have yet. A solution to any
file, or any other observation (a bias, a distinguisher, a relation between
blocks, a flaw in the tag), is welcome as an
[issue](https://github.com/efops/capsule/issues). Solutions and the names of
those who found them, if they wish, will be listed here.

There is no prize beyond that. Nothing is protected by this cipher alone:
in capsule it is a layer over AES-256-GCM, and breaking it opens no capsule.

## Solved

| File | By | How |
|---|---|---|
| `layers-01.txt` | the project itself, December 2026 | [`attacks/layers-01`](../attacks/layers-01/main.go): everything that makes the keystream, from the known blocks, in seconds |

The others are open. [ATTACKS.md](../ATTACKS.md) says what was tried
against two layers and where it stopped.
