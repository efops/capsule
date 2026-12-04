use capsule_cipher::{open, seal, selftest, Changed, Cipher, BLOCK_LEN, KEY_LEN, NONCE_LEN, TAG_LEN};

const KEY: [u8; KEY_LEN] = [0x42; KEY_LEN];
const NONCE: [u8; NONCE_LEN] = [0x17; NONCE_LEN];

fn stream(cipher: &Cipher, n: usize) -> Vec<u8> {
    let mut out = vec![0u8; n];
    cipher.apply_keystream(0, &mut out);
    out
}

#[test]
fn the_specification() {
    selftest().unwrap();
}

/// The position decides the bytes, however the data is cut up and however
/// many processors share it.
#[test]
fn by_position_on_any_number_of_processors() {
    let cipher = Cipher::new(&KEY, &NONCE);
    let whole = stream(&cipher, 300_001);
    for cuts in [vec![1usize, 63, 64, 65, 1000], vec![4096, 7, 100_000], vec![300_001]] {
        let mut pieces = vec![0u8; whole.len()];
        let (mut at, mut i) = (0, 0);
        while at < pieces.len() {
            let end = (at + cuts[i % cuts.len()]).min(pieces.len());
            cipher.apply_keystream(at as u64, &mut pieces[at..end]);
            (at, i) = (end, i + 1);
        }
        assert_eq!(pieces, whole, "cut up as {cuts:?}");
    }
    for threads in [1, 2, 3, 8, 33] {
        for from in [0usize, 1, 64, 4097] {
            let mut shared = vec![0u8; whole.len() - from];
            cipher.apply_keystream_threads(from as u64, &mut shared, threads);
            assert_eq!(shared, whole[from..], "{threads} processors from byte {from}");
        }
    }
    let mut single = [0u8; BLOCK_LEN];
    cipher.block(3, &mut single);
    assert_eq!(single, whole[3 * BLOCK_LEN..4 * BLOCK_LEN]);
}

#[test]
fn the_tag_however_it_is_fed() {
    let cipher = Cipher::new(&KEY, &NONCE);
    let data = stream(&cipher, 200_003);
    let mut one = cipher.tag();
    one.update(&data);
    let want = one.finalize();
    for cuts in [vec![1usize], vec![3, 7, 8, 6, 70_000], vec![6, 4096, 4097]] {
        for threads in [1, 2, 5, 16] {
            let mut tag = cipher.tag();
            let (mut at, mut i) = (0, 0);
            while at < data.len() {
                let end = (at + cuts[i % cuts.len()]).min(data.len());
                tag.update_threads(&data[at..end], threads);
                (at, i) = (end, i + 1);
            }
            assert_eq!(tag.finalize(), want, "cut up as {cuts:?} on {threads} processors");
        }
    }
    // Every length around a limb of seven bytes gives a tag of its own.
    let mut seen = std::collections::HashSet::new();
    for length in 0..40 {
        let mut tag = cipher.tag();
        tag.update(&data[..length]);
        assert!(seen.insert(tag.finalize()));
    }
    // And so does the same length with zeros where the end would be.
    let mut padded = cipher.tag();
    padded.update(&[1, 2, 3, 0]);
    let mut short = cipher.tag();
    short.update(&[1, 2, 3]);
    assert_ne!(padded.finalize(), short.finalize());
}

#[test]
fn sealing_and_opening() {
    let plain: Vec<u8> = (0..100_000u32).map(|i| (i * 31) as u8).collect();
    let mark = b"CAPSULE-ENC-3\n";
    let mut body = plain.clone();
    let tag = seal(&Cipher::new(&KEY, &NONCE), mark, &NONCE, &mut body);
    assert_eq!(tag.len(), TAG_LEN);
    assert!(body != plain && !body.windows(32).any(|w| w == &plain[..32]));

    let mut back = body.clone();
    open(&Cipher::new(&KEY, &NONCE), mark, &NONCE, &mut back, &tag).unwrap();
    assert_eq!(back, plain);

    // Anything changed, anywhere: refused, and nothing is taken off.
    let refused = |mark: &[u8], nonce: &[u8; NONCE_LEN], body: &[u8], tag: &[u8; TAG_LEN], key: &[u8; KEY_LEN]| {
        let mut copy = body.to_vec();
        let result = open(&Cipher::new(key, nonce), mark, nonce, &mut copy, tag);
        assert_eq!(result, Err(Changed));
        assert_eq!(copy, body, "a refused body was changed");
    };
    for at in (0..body.len()).step_by(997) {
        let mut changed = body.clone();
        changed[at] ^= 0x10;
        refused(mark, &NONCE, &changed, &tag, &KEY);
    }
    for at in 0..TAG_LEN {
        let mut changed = tag;
        changed[at] ^= 1;
        refused(mark, &NONCE, &body, &changed, &KEY);
    }
    refused(b"CAPSULE-ENC-2\n", &NONCE, &body, &tag, &KEY);
    refused(mark, &NONCE, &body[..body.len() - 1], &tag, &KEY);
    let mut longer = body.clone();
    longer.push(0);
    refused(mark, &NONCE, &longer, &tag, &KEY);
    let mut swapped = body.clone();
    swapped.copy_within(7..14, 0);
    swapped[7..14].copy_from_slice(&body[..7]);
    refused(mark, &NONCE, &swapped, &tag, &KEY);
    let mut other_key = KEY;
    other_key[63] ^= 1;
    refused(mark, &NONCE, &body, &tag, &other_key);
    let mut other_nonce = NONCE;
    other_nonce[0] ^= 1;
    refused(mark, &other_nonce, &body, &tag, &KEY);

    // Another nonce under the same key: another stream altogether.
    let mut again = plain.clone();
    seal(&Cipher::new(&KEY, &other_nonce), mark, &other_nonce, &mut again);
    let differing: u32 = body.iter().zip(&again).map(|(a, b)| (a ^ b).count_ones()).sum();
    let share = differing as f64 / (8 * body.len()) as f64;
    assert!((0.49..0.51).contains(&share), "{share} of the bits differ under another nonce");
}

/// The challenge files in docs/cipher/challenge begin with what this
/// implementation would have to begin with: they parse, and their sizes are right.
#[test]
fn the_challenge_files() {
    let dir = concat!(env!("CARGO_MANIFEST_DIR"), "/../docs/cipher/challenge");
    let mut found = 0;
    for entry in std::fs::read_dir(dir).unwrap() {
        let path = entry.unwrap().path();
        if path.extension().is_some_and(|e| e == "txt") {
            let text = std::fs::read_to_string(&path).unwrap();
            let field = |name: &str| text.lines().find_map(|l| l.strip_prefix(name)).unwrap().trim().to_string();
            assert_eq!(field("known ").len(), 2 * 512 * BLOCK_LEN);
            assert_eq!(field("nonce ").len(), 2 * NONCE_LEN);
            assert_eq!(field("next ").len(), 64);
            assert!((1..=12).contains(&field("layers ").parse::<usize>().unwrap()));
            found += 1;
        }
    }
    assert_eq!(found, 6);
}
