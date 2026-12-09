//! capsule's own cipher, version 2.
//!
//! **Unreviewed.** Nobody but its author has tried to break this cipher. Use
//! it only as capsule does: as a layer over a standard cipher, under a key
//! the standard cipher does not share. `docs/CIPHER.md` in capsule's
//! repository is the specification; section numbers below refer to it.
//!
//! This crate has no dependencies. It is written without branches or table
//! lookups on secret values, and wipes what it made from the key when it is
//! dropped. Neither has been checked at the level of machine code.
//!
//! ```
//! use capsule_cipher::{open, seal, Cipher};
//!
//! let (key, nonce) = ([7u8; 64], [9u8; 16]);
//! let mut data = b"already encrypted by a standard cipher".to_vec();
//! let tag = seal(&Cipher::new(&key, &nonce), b"MARK\n", &nonce, &mut data);
//! assert!(open(&Cipher::new(&key, &nonce), b"MARK\n", &nonce, &mut data, &tag).is_ok());
//! assert_eq!(data, b"already encrypted by a standard cipher");
//! ```
#![forbid(unsafe_op_in_unsafe_fn)]

mod keccak;
#[doc(hidden)]
pub mod sha256;
pub mod vectors;

use keccak::Shake256;

/// Bytes in a key.
pub const KEY_LEN: usize = 64;
/// Bytes in a nonce. One key and nonce must never cover two messages.
pub const NONCE_LEN: usize = 16;
/// Bytes in a tag.
pub const TAG_LEN: usize = 32;
/// Bytes of keystream in a block.
pub const BLOCK_LEN: usize = 64;
/// Layers in the network.
pub const LAYERS: usize = 12;

const UNITS: usize = 8;
/// The largest prime below 2^64: odd layers count modulo this.
const P: u64 = u64::MAX - 58;
const LABEL: &[u8] = b"capsule-outer-cipher-v2\0";

/// Overwrites words in a way the compiler may not remove.
pub(crate) fn wipe(words: &mut [u64]) {
    for word in words.iter_mut() {
        // SAFETY: `word` is a valid, aligned, exclusive reference.
        unsafe { core::ptr::write_volatile(word, 0) };
    }
    core::sync::atomic::compiler_fence(core::sync::atomic::Ordering::SeqCst);
}

/// A word brought below the prime, without a branch (section 2).
#[inline(always)]
fn elem(v: u64) -> u64 {
    let (reduced, below) = v.overflowing_sub(P);
    // below: v was under the prime already, and stays
    let mask = (below as u64).wrapping_neg();
    (v & mask) | (reduced & !mask)
}

/// A number of up to 128 bits modulo the prime. 2^64 is 59 there.
#[inline(always)]
fn reduce(t: u128) -> u64 {
    let t = (t >> 64) * 59 + (t as u64 as u128); // below 2^71
    let (s, carry) = (t as u64).overflowing_add((t >> 64) as u64 * 59);
    // After wrapping s is small, so this cannot wrap again.
    elem(s.wrapping_add(59 & (carry as u64).wrapping_neg()))
}

#[inline(always)]
fn mul(a: u64, b: u64) -> u64 {
    reduce(a as u128 * b as u128)
}

fn power(mut r: u64, mut n: u64) -> u64 {
    let mut result = 1;
    while n > 0 {
        if n & 1 == 1 {
            result = mul(result, r);
        }
        r = mul(r, r);
        n >>= 1;
    }
    result
}

/// The activation of an even layer (section 4.2).
#[inline(always)]
fn bend(v: u64) -> u64 {
    let t = v.wrapping_mul(v.wrapping_mul(2).wrapping_add(1)).rotate_left(32);
    t ^ (t >> 29)
}

/// The network a key and a nonce expand to (section 3).
pub struct Cipher {
    // upper[l][i][j] is used for j >= i, lower[l][i][j] for j < i.
    upper: [[[u64; UNITS]; UNITS]; LAYERS],
    lower: [[[u64; UNITS]; UNITS]; LAYERS],
    bias: [[u64; UNITS]; LAYERS],
    base: [u64; UNITS],
    spread: [u64; UNITS],
    tag_base: [u64; UNITS],
    tag_keys: [u64; 4],
    layers: usize,
}

impl Drop for Cipher {
    fn drop(&mut self) {
        for layer in 0..LAYERS {
            for row in 0..UNITS {
                wipe(&mut self.upper[layer][row]);
                wipe(&mut self.lower[layer][row]);
            }
            wipe(&mut self.bias[layer]);
        }
        wipe(&mut self.base);
        wipe(&mut self.spread);
        wipe(&mut self.tag_base);
        wipe(&mut self.tag_keys);
    }
}

impl Cipher {
    /// The cipher under a key and a nonce.
    pub fn new(key: &[u8; KEY_LEN], nonce: &[u8; NONCE_LEN]) -> Self {
        Self::with_layers(key, nonce, LAYERS)
    }

    /// The cipher cut down to its first layers: for analysis and for the
    /// challenge in `docs/cipher/challenge`, never for use.
    ///
    /// # Panics
    /// If `layers` is 0 or more than [`LAYERS`].
    pub fn with_layers(key: &[u8; KEY_LEN], nonce: &[u8; NONCE_LEN], layers: usize) -> Self {
        assert!((1..=LAYERS).contains(&layers), "a network of 1 to 12 layers");
        let mut xof = Shake256::new(&[LABEL, key, nonce]);
        let non_zero = |v: u64| {
            let v = elem(v);
            v | (v == 0) as u64
        };
        let mut c = Cipher {
            upper: [[[0; UNITS]; UNITS]; LAYERS],
            lower: [[[0; UNITS]; UNITS]; LAYERS],
            bias: [[0; UNITS]; LAYERS],
            base: [0; UNITS],
            spread: [0; UNITS],
            tag_base: [0; UNITS],
            tag_keys: [0; 4],
            layers,
        };
        for l in 0..LAYERS {
            let field = l % 2 == 1;
            for i in 0..UNITS {
                for j in i..UNITS {
                    let v = xof.word();
                    c.upper[l][i][j] = match (field, i == j) {
                        (true, true) => non_zero(v),
                        (true, false) => elem(v),
                        (false, true) => v | 1,
                        (false, false) => v,
                    };
                }
            }
            for i in 1..UNITS {
                for j in 0..i {
                    let v = xof.word();
                    c.lower[l][i][j] = if field { elem(v) } else { v };
                }
            }
            for i in 0..UNITS {
                let v = xof.word();
                c.bias[l][i] = if field { elem(v) } else { v };
            }
        }
        for v in c.base.iter_mut() {
            *v = xof.word();
        }
        for v in c.spread.iter_mut() {
            *v = xof.word() | 1;
        }
        for v in c.tag_base.iter_mut() {
            *v = xof.word();
        }
        for v in c.tag_keys.iter_mut() {
            *v = non_zero(xof.word());
        }
        c
    }

    /// Eight words in, eight words out (section 4).
    #[inline]
    fn network(&self, input: &[u64; UNITS]) -> [u64; UNITS] {
        let mut x = *input;
        let mut u = [0u64; UNITS];
        for l in 0..self.layers {
            let (upper, lower, bias) = (&self.upper[l], &self.lower[l], &self.bias[l]);
            if l % 2 == 0 {
                for i in 0..UNITS {
                    let mut sum = 0u64;
                    for j in i..UNITS {
                        sum = sum.wrapping_add(upper[i][j].wrapping_mul(x[j]));
                    }
                    u[i] = sum;
                }
                for i in 0..UNITS {
                    let mut sum = u[i].wrapping_add(bias[i]);
                    for j in 0..i {
                        sum = sum.wrapping_add(lower[i][j].wrapping_mul(u[j]));
                    }
                    x[i] = bend(sum);
                }
            } else {
                for v in x.iter_mut() {
                    *v = elem(*v);
                }
                // Up to eight products of 128 bits: their low halves and
                // their high halves are summed apart, which cannot overflow,
                // and the whole is brought below the prime once.
                for i in 0..UNITS {
                    let (mut low, mut high) = (0u128, 0u128);
                    for j in i..UNITS {
                        let product = upper[i][j] as u128 * x[j] as u128;
                        low += product as u64 as u128;
                        high += product >> 64;
                    }
                    u[i] = reduce(low + high * 59);
                }
                for i in 0..UNITS {
                    let (mut low, mut high) = (u[i] as u128 + bias[i] as u128, 0u128);
                    for j in 0..i {
                        let product = lower[i][j] as u128 * u[j] as u128;
                        low += product as u64 as u128;
                        high += product >> 64;
                    }
                    let v = reduce(low + high * 59);
                    x[i] = mul(mul(v, v), v);
                }
            }
        }
        for i in 0..UNITS {
            x[i] = x[i].wrapping_add(input[i]);
        }
        x
    }

    /// Block `n` of the keystream (section 5).
    #[inline]
    pub fn block(&self, n: u64, out: &mut [u8; BLOCK_LEN]) {
        let mut input = [0u64; UNITS];
        for i in 0..UNITS {
            input[i] = self.base[i].wrapping_add(n.wrapping_mul(self.spread[i]));
        }
        let x = self.network(&input);
        for i in 0..UNITS {
            out[8 * i..8 * i + 8].copy_from_slice(&x[i].to_le_bytes());
        }
    }

    /// XORs the keystream onto `data`, whose first byte is byte `position`
    /// of the stream. Doing it twice gives the data back.
    pub fn apply_keystream(&self, mut position: u64, mut data: &mut [u8]) {
        let mut pad = [0u8; BLOCK_LEN];
        while !data.is_empty() {
            let at = (position % BLOCK_LEN as u64) as usize;
            let take = data.len().min(BLOCK_LEN - at);
            self.block(position / BLOCK_LEN as u64, &mut pad);
            let (now, rest) = data.split_at_mut(take);
            for (byte, key) in now.iter_mut().zip(&pad[at..]) {
                *byte ^= key;
            }
            data = rest;
            position += take as u64;
        }
        wipe_bytes(&mut pad);
    }

    /// [`Cipher::apply_keystream`] on up to `threads` processors. A block
    /// depends on its number alone, so the bytes are the same.
    pub fn apply_keystream_threads(&self, position: u64, data: &mut [u8], threads: usize) {
        let threads = threads.min(data.len() / 4096).max(1);
        if threads == 1 {
            return self.apply_keystream(position, data);
        }
        let share = data.len().div_ceil(threads).next_multiple_of(BLOCK_LEN);
        std::thread::scope(|scope| {
            let mut at = position;
            for part in data.chunks_mut(share) {
                let from = at;
                at += part.len() as u64;
                scope.spawn(move || self.apply_keystream(from, part));
            }
        });
    }

    /// A tag in the making (section 6).
    pub fn tag(&self) -> Tag<'_> {
        Tag { cipher: self, sums: [0; 4], pending: [0; 7], held: 0, length: 0 }
    }
}

fn wipe_bytes(bytes: &mut [u8]) {
    for byte in bytes.iter_mut() {
        // SAFETY: `byte` is a valid, exclusive reference.
        unsafe { core::ptr::write_volatile(byte, 0) };
    }
    core::sync::atomic::compiler_fence(core::sync::atomic::Ordering::SeqCst);
}

/// The tag over everything given to [`Tag::update`], in order.
pub struct Tag<'a> {
    cipher: &'a Cipher,
    sums: [u64; 4],
    pending: [u8; 7],
    held: usize,
    length: u64,
}

/// Seven bytes as a number, with the bit above them set.
#[inline(always)]
fn limb7(p: &[u8]) -> u64 {
    let mut word = [0u8; 8];
    word[..7].copy_from_slice(&p[..7]);
    word[7] = 1;
    u64::from_le_bytes(word)
}

#[inline(always)]
fn absorb(sums: &mut [u64; 4], keys: &[u64; 4], limb: u64) {
    for k in 0..4 {
        let (sum, carry) = sums[k].overflowing_add(limb);
        // 2^64 is 59 modulo the prime; after wrapping the sum is small.
        let sum = sum.wrapping_add(59 & (carry as u64).wrapping_neg());
        sums[k] = mul(sum, keys[k]);
    }
}

fn absorb_all(sums: &mut [u64; 4], keys: &[u64; 4], limbs: &[u8]) {
    for limb in limbs.chunks_exact(7) {
        absorb(sums, keys, limb7(limb));
    }
}

impl Tag<'_> {
    /// Takes more of the message in.
    pub fn update(&mut self, data: &[u8]) {
        let rest = self.fill(data);
        let whole = rest.len() / 7 * 7;
        absorb_all(&mut self.sums, &self.cipher.tag_keys, &rest[..whole]);
        self.keep(&rest[whole..]);
    }

    /// [`Tag::update`] on up to `threads` processors: the sums after n more
    /// limbs are the sums before times r^n, plus what those limbs alone
    /// come to, so pieces are summed apart and joined in order.
    pub fn update_threads(&mut self, data: &[u8], threads: usize) {
        let threads = threads.min(data.len() / 4096).max(1);
        if threads == 1 {
            return self.update(data);
        }
        let rest = self.fill(data);
        let whole = rest.len() / 7 * 7;
        let keys = &self.cipher.tag_keys;
        let share = (whole / 7).div_ceil(threads) * 7;
        let pieces: Vec<([u64; 4], u64)> = std::thread::scope(|scope| {
            let workers: Vec<_> = rest[..whole]
                .chunks(share)
                .map(|piece| {
                    scope.spawn(move || {
                        let mut sums = [0u64; 4];
                        absorb_all(&mut sums, keys, piece);
                        (sums, (piece.len() / 7) as u64)
                    })
                })
                .collect();
            workers.into_iter().map(|w| w.join().expect("a tag worker")).collect()
        });
        for (piece, limbs) in pieces {
            for k in 0..4 {
                let carried = mul(self.sums[k], power(keys[k], limbs));
                self.sums[k] = reduce(carried as u128 + piece[k] as u128);
            }
        }
        self.keep(&rest[whole..]);
    }

    /// Completes a limb left unfinished by the call before, and returns what is left of `data`.
    fn fill<'d>(&mut self, mut data: &'d [u8]) -> &'d [u8] {
        self.length = self.length.wrapping_add(data.len() as u64);
        if self.held > 0 {
            let take = data.len().min(7 - self.held);
            self.pending[self.held..self.held + take].copy_from_slice(&data[..take]);
            self.held += take;
            data = &data[take..];
            if self.held == 7 {
                absorb(&mut self.sums, &self.cipher.tag_keys, limb7(&self.pending));
                self.held = 0;
            }
        }
        data
    }

    fn keep(&mut self, tail: &[u8]) {
        if !tail.is_empty() {
            self.pending[..tail.len()].copy_from_slice(tail);
            self.held = tail.len();
        }
    }

    /// The tag.
    pub fn finalize(self) -> [u8; TAG_LEN] {
        let mut sums = self.sums;
        if self.held > 0 {
            let mut word = [0u8; 8];
            word[..self.held].copy_from_slice(&self.pending[..self.held]);
            word[self.held] = 1;
            absorb(&mut sums, &self.cipher.tag_keys, u64::from_le_bytes(word));
        }
        let mut input = self.cipher.tag_base;
        for k in 0..4 {
            input[k] = input[k].wrapping_add(sums[k]);
        }
        input[4] = input[4].wrapping_add(self.length);
        // The tag is all twelve layers, whatever the keystream was cut down to.
        let full = FullLayers(self.cipher);
        let x = full.network(&input);
        let mut tag = [0u8; TAG_LEN];
        for i in 0..TAG_LEN / 8 {
            tag[8 * i..8 * i + 8].copy_from_slice(&x[i].to_le_bytes());
        }
        tag
    }
}

struct FullLayers<'a>(&'a Cipher);

impl FullLayers<'_> {
    fn network(&self, input: &[u64; UNITS]) -> [u64; UNITS] {
        if self.0.layers == LAYERS {
            return self.0.network(input);
        }
        // Only reached by the reduced versions of the challenge: a copy
        // with all its layers, wiped when it goes.
        let whole = Cipher {
            upper: self.0.upper,
            lower: self.0.lower,
            bias: self.0.bias,
            base: self.0.base,
            spread: self.0.spread,
            tag_base: self.0.tag_base,
            tag_keys: self.0.tag_keys,
            layers: LAYERS,
        };
        whole.network(input)
    }
}

/// The tag did not match: what was opened is not what was sealed, or the key is another.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct Changed;

impl core::fmt::Display for Changed {
    fn fmt(&self, f: &mut core::fmt::Formatter<'_>) -> core::fmt::Result {
        f.write_str("the tag of capsule's own cipher does not match")
    }
}

impl std::error::Error for Changed {}

fn processors() -> usize {
    std::thread::available_parallelism().map_or(1, |n| n.get()).min(32)
}

/// Lays the cipher over `body` in place and returns the tag over `mark`,
/// `nonce` and the covered body, as section 7 has it. `cipher` must have
/// been made with this `nonce`, and with no nonce used before under its key.
pub fn seal(cipher: &Cipher, mark: &[u8], nonce: &[u8; NONCE_LEN], body: &mut [u8]) -> [u8; TAG_LEN] {
    let threads = processors();
    cipher.apply_keystream_threads(0, body, threads);
    let mut tag = cipher.tag();
    tag.update(mark);
    tag.update(nonce);
    tag.update_threads(body, threads);
    tag.finalize()
}

/// Checks the tag and, only if it matches, takes the cipher off `body` in place.
pub fn open(
    cipher: &Cipher,
    mark: &[u8],
    nonce: &[u8; NONCE_LEN],
    body: &mut [u8],
    tag: &[u8; TAG_LEN],
) -> Result<(), Changed> {
    let threads = processors();
    let mut own = cipher.tag();
    own.update(mark);
    own.update(nonce);
    own.update_threads(body, threads);
    let own = own.finalize();
    let mut differ = 0u8;
    for (a, b) in own.iter().zip(tag) {
        differ |= a ^ b;
    }
    if differ != 0 {
        return Err(Changed);
    }
    cipher.apply_keystream_threads(0, body, threads);
    Ok(())
}

fn unhex<const N: usize>(text: &str) -> [u8; N] {
    let mut out = [0u8; N];
    for (i, byte) in out.iter_mut().enumerate() {
        *byte = u8::from_str_radix(&text[2 * i..2 * i + 2], 16).expect("hex");
    }
    out
}

fn hex(bytes: &[u8]) -> String {
    bytes.iter().map(|b| format!("{b:02x}")).collect()
}

/// Checks this build against the test vectors of the specification, the
/// reference implementation's answers for fewer layers, and a megabyte of
/// its output, on one processor and on several. A program that uses the
/// cipher can call this once when it starts.
pub fn selftest() -> Result<(), String> {
    for (key, nonce, first, digest, tag) in vectors::VECTORS {
        let cipher = Cipher::new(&unhex(key), &unhex(nonce));
        let mut stream = vec![0u8; 4096];
        cipher.apply_keystream(0, &mut stream);
        let mut own = cipher.tag();
        own.update(&stream[..1000]);
        if hex(&stream[..32]) != first || sha256::hex_digest(&stream) != digest || hex(&own.finalize()) != tag {
            return Err(format!("the test vector with key {}... does not come out", &key[..16]));
        }
    }
    let (key, nonce) = ([0x42u8; KEY_LEN], [0x17u8; NONCE_LEN]);
    for (i, want) in vectors::REDUCED.iter().enumerate() {
        let mut stream = [0u8; 256];
        Cipher::with_layers(&key, &nonce, i + 1).apply_keystream(0, &mut stream);
        if sha256::hex_digest(&stream) != *want {
            return Err(format!("with {} layers the keystream is not the reference's", i + 1));
        }
    }
    let cipher = Cipher::new(&key, &nonce);
    let mut stream = vec![0u8; 1 << 20];
    cipher.apply_keystream_threads(0, &mut stream, 5);
    let mut own = cipher.tag();
    own.update_threads(&stream, 5);
    if sha256::hex_digest(&stream) != vectors::MEGABYTE.0 || hex(&own.finalize()) != vectors::MEGABYTE.1 {
        return Err("a megabyte on several processors is not the reference's".into());
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    /// Section 8: the words from P to 2^64 - 1 reach the first layer of the field.
    #[test]
    fn around_the_prime() {
        let bias: [u64; UNITS] = [
            0x74e4183b4a8d6f78, 0xa0eb5e5c4a8d6f78, 0x6e89fbb54a8d6f78, 0x0000000000000000,
            0x0000000100000000, 0x48dcd21a4a8d6f78, 0x71b709f84a8d6f78, 0x0000003a00000000,
        ];
        let want: [u64; UNITS] = [
            0x6815837b22137910, 0xcbca70042f3f01c5, 0x941938508f5387d7, 0x1048ceb741ad4fc4,
            0x781ac6a21287a97f, 0xe0a672ae05051d9c, 0x01d5f9ca6f3d9edb, 0x7ad306d03fa72e62,
        ];
        let reach = [P, P + 1, u64::MAX, 0, 1, P - 1, P + 29, 58];
        let mut c = Cipher::new(&[0; KEY_LEN], &[0; NONCE_LEN]);
        for i in 0..UNITS {
            for j in 0..UNITS {
                c.upper[0][i][j] = (i == j) as u64;
                c.lower[0][i][j] = 0;
            }
            assert_eq!(bend(bias[i]), reach[i]);
        }
        c.bias[0] = bias;
        assert_eq!(c.network(&[0; UNITS]), want);
    }

    #[test]
    fn field_arithmetic() {
        let p = P as u128;
        let mut values = vec![0, 1, 2, 58, 59, 60, 1 << 32, P - 1, P, P + 1, u64::MAX, 1 << 63];
        let mut xof = Shake256::new(&[b"field"]);
        for _ in 0..2000 {
            values.push(xof.word());
        }
        for (i, &a) in values.iter().enumerate() {
            let b = values[(i * 7 + 3) % values.len()];
            assert_eq!(elem(a) as u128, a as u128 % p);
            // (a mod p)(b mod p) fits in 128 bits, and is the same product modulo p.
            let want = (a as u128 % p) * (b as u128 % p) % p;
            assert_eq!(mul(a, b) as u128, want, "{a} x {b}");
            let wide = (a as u128) << 64 | b as u128;
            let slow = ((a as u128 % p) * 59 + b as u128 % p) % p;
            assert_eq!(reduce(wide) as u128, slow);
        }
        assert_eq!(power(3, 0), 1);
        assert_eq!(power(P - 1, 2), 1);
        assert_eq!(power(7, 5), 16807);
    }
}
