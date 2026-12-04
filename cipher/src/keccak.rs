//! SHAKE-256 (FIPS 202), as much of it as the key schedule needs: absorb
//! once, then squeeze words.

const RC: [u64; 24] = [
    0x0000000000000001, 0x0000000000008082, 0x800000000000808a, 0x8000000080008000,
    0x000000000000808b, 0x0000000080000001, 0x8000000080008081, 0x8000000000008009,
    0x000000000000008a, 0x0000000000000088, 0x0000000080008009, 0x000000008000000a,
    0x000000008000808b, 0x800000000000008b, 0x8000000000008089, 0x8000000000008003,
    0x8000000000008002, 0x8000000000000080, 0x000000000000800a, 0x800000008000000a,
    0x8000000080008081, 0x8000000000008080, 0x0000000080000001, 0x8000000080008008,
];
const ROT: [u32; 25] = [
    0, 1, 62, 28, 27, 36, 44, 6, 55, 20, 3, 10, 43, 25, 39, 41, 45, 15, 21, 8, 18, 2, 61, 56, 14,
];
const RATE: usize = 136;

fn permute(s: &mut [u64; 25]) {
    for rc in RC {
        let mut c = [0u64; 5];
        for x in 0..5 {
            c[x] = s[x] ^ s[x + 5] ^ s[x + 10] ^ s[x + 15] ^ s[x + 20];
        }
        for x in 0..5 {
            let d = c[(x + 4) % 5] ^ c[(x + 1) % 5].rotate_left(1);
            for y in (0..25).step_by(5) {
                s[x + y] ^= d;
            }
        }
        let mut b = [0u64; 25];
        for x in 0..5 {
            for y in 0..5 {
                b[y + 5 * ((2 * x + 3 * y) % 5)] = s[x + 5 * y].rotate_left(ROT[x + 5 * y]);
            }
        }
        for y in (0..25).step_by(5) {
            for x in 0..5 {
                s[x + y] = b[x + y] ^ (!b[(x + 1) % 5 + y] & b[(x + 2) % 5 + y]);
            }
        }
        s[0] ^= rc;
    }
}

/// SHAKE-256 over the parts given, ready to give words.
pub(crate) struct Shake256 {
    state: [u64; 25],
    lane: usize,
}

impl Shake256 {
    pub(crate) fn new(parts: &[&[u8]]) -> Self {
        let mut state = [0u64; 25];
        let mut at = 0;
        for part in parts {
            for &byte in *part {
                state[at / 8] ^= (byte as u64) << (8 * (at % 8));
                at += 1;
                if at == RATE {
                    permute(&mut state);
                    at = 0;
                }
            }
        }
        state[at / 8] ^= 0x1f << (8 * (at % 8));
        state[(RATE - 1) / 8] ^= 0x80 << (8 * ((RATE - 1) % 8));
        permute(&mut state);
        Shake256 { state, lane: 0 }
    }

    /// The next eight bytes, as a number, least significant byte first.
    pub(crate) fn word(&mut self) -> u64 {
        if self.lane == RATE / 8 {
            permute(&mut self.state);
            self.lane = 0;
        }
        self.lane += 1;
        self.state[self.lane - 1]
    }
}

impl Drop for Shake256 {
    fn drop(&mut self) {
        crate::wipe(&mut self.state);
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    // SHAKE256(""), first 32 bytes: 46b9dd2b0ba88d13233b3feb743eeb24 3fcd52ea62b81b82b50c27646ed5762f
    #[test]
    fn empty_input() {
        let mut xof = Shake256::new(&[]);
        let mut out = Vec::new();
        for _ in 0..4 {
            out.extend_from_slice(&xof.word().to_le_bytes());
        }
        let hex: String = out.iter().map(|b| format!("{b:02x}")).collect();
        assert_eq!(hex, "46b9dd2b0ba88d13233b3feb743eeb243fcd52ea62b81b82b50c27646ed5762f");
    }

    // Longer than one block of the sponge, and squeezed past one block too.
    #[test]
    fn long_input_and_output() {
        let input = [0xa3u8; 200];
        let mut whole = Shake256::new(&[&input]);
        let mut parts = Shake256::new(&[&input[..7], &input[7..136], &input[136..]]);
        for _ in 0..40 {
            assert_eq!(whole.word(), parts.word());
        }
        // NIST's SHAKE256 sample for 1600 bits of 0xa3 begins cd8a920ed141aa04...
        let mut first = Shake256::new(&[&input]);
        assert_eq!(first.word().to_le_bytes(), [0xcd, 0x8a, 0x92, 0x0e, 0xd1, 0x41, 0xaa, 0x04]);
    }
}
