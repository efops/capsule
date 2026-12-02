# Classic McEliece, as capsule carries it

This folder is the Go implementation of Classic McEliece written for
Cloudflare's CIRCL (github.com/cloudflare/circl, pull request 378, commit
7dfc396). CIRCL did not merge it, and no Go module under a licence capsule
can ship offers the scheme, so the code lives here, unchanged in what it
computes. It is under CIRCL's licence, in LICENSE beside this file.

What was changed to make it stand outside CIRCL:

- import paths;
- SHAKE-256 comes from Go's `crypto/sha3`, not CIRCL's internal copy;
- the test generator of the NIST submission (`nist/`) is a copy of CIRCL's;
- only one parameter set is kept, mceliece6688128 (level 5; a public key of
  1,044,992 bytes, a ciphertext of 208).

What stands behind it:

- `TestKnownAnswers`: the ten known answers of the NIST submission, by the
  hash of the file the reference implementation in C writes.
- `TestKnownAnswerOfAnotherImplementation`: the first of them again, in the
  form PQClean writes it, against the hash PQClean publishes for its own C
  implementation. That project and this code share no line.
- The tests of the parts (control bits, sorting, field arithmetic) that came
  with the code.

What does not stand behind it: a review by cryptographers of whether it runs
in constant time. The code is a translation of the reference implementation,
which is written to; nobody has checked that the translation kept it.
capsule therefore uses it only as one wall among several, never alone.
