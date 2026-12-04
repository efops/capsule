//! capsule-cipher: check, measure and look at capsule's own cipher.
//! It does not encrypt files: the cipher is unreviewed and must not be
//! used alone, and this tool does not make that easy.

use capsule_cipher::{selftest, Cipher, Tag, BLOCK_LEN, KEY_LEN, LAYERS, NONCE_LEN, TAG_LEN};
use std::io::{self, Read, Write};
use std::time::Instant;

const USAGE: &str = "capsule-cipher: capsule's own cipher, version 2 (unreviewed: see docs/CIPHER.md)

  capsule-cipher selftest                        check this build against the specification
  capsule-cipher bench [megabytes]               measure keystream and tag, on one processor and on all
  capsule-cipher stream KEY NONCE BYTES [LAYERS] print keystream in hex; KEY and NONCE in hex

For capsule, which runs this program when it lies beside it. Standard input
begins with the key (64 bytes), the nonce (16), the length of the archive's
mark (1) and the mark; no secret is ever an argument.
  capsule-cipher seal    then what to cover: writes it covered, then the tag
  capsule-cipher open    then an archive's body and tag: writes the body uncovered;
                         ends with status 3 if the tag does not match";

const CHUNK: usize = 1 << 20;

/// Reads until `buf` is full or the input ends.
fn fill(input: &mut impl Read, buf: &mut [u8]) -> io::Result<usize> {
    let mut have = 0;
    while have < buf.len() {
        match input.read(&mut buf[have..]) {
            Ok(0) => break,
            Ok(n) => have += n,
            Err(e) if e.kind() == io::ErrorKind::Interrupted => {}
            Err(e) => return Err(e),
        }
    }
    Ok(have)
}

/// What both ways begin with: the cipher, and a tag that has taken in the mark and the nonce.
fn begin(input: &mut impl Read) -> io::Result<(Cipher, [u8; NONCE_LEN], Vec<u8>)> {
    let short = || io::Error::new(io::ErrorKind::UnexpectedEof, "the key, the nonce and the mark are expected first");
    let mut head = [0u8; KEY_LEN + NONCE_LEN + 1];
    if fill(input, &mut head)? != head.len() {
        return Err(short());
    }
    let mut mark = vec![0u8; head[KEY_LEN + NONCE_LEN] as usize];
    if fill(input, &mut mark)? != mark.len() {
        return Err(short());
    }
    let key: [u8; KEY_LEN] = head[..KEY_LEN].try_into().unwrap();
    let nonce: [u8; NONCE_LEN] = head[KEY_LEN..KEY_LEN + NONCE_LEN].try_into().unwrap();
    let cipher = Cipher::new(&key, &nonce);
    for byte in head.iter_mut() {
        // SAFETY: a valid, exclusive reference; written so that the key does not stay in memory.
        unsafe { std::ptr::write_volatile(byte, 0) };
    }
    Ok((cipher, nonce, mark))
}

fn tagged<'a>(cipher: &'a Cipher, nonce: &[u8; NONCE_LEN], mark: &[u8]) -> Tag<'a> {
    let mut tag = cipher.tag();
    tag.update(mark);
    tag.update(nonce);
    tag
}

fn seal_stream(input: &mut impl Read, output: &mut impl Write, threads: usize) -> io::Result<()> {
    let (cipher, nonce, mark) = begin(input)?;
    let mut tag = tagged(&cipher, &nonce, &mark);
    let mut buf = vec![0u8; CHUNK];
    let mut position = 0u64;
    loop {
        let n = fill(input, &mut buf)?;
        if n == 0 {
            break;
        }
        cipher.apply_keystream_threads(position, &mut buf[..n], threads);
        tag.update_threads(&buf[..n], threads);
        output.write_all(&buf[..n])?;
        position += n as u64;
    }
    output.write_all(&tag.finalize())?;
    output.flush()
}

/// Returns whether the tag matched.
fn open_stream(input: &mut impl Read, output: &mut impl Write, threads: usize) -> io::Result<bool> {
    let (cipher, nonce, mark) = begin(input)?;
    let mut tag = tagged(&cipher, &nonce, &mark);
    // The last bytes of the input are the tag: that many are always held back.
    let mut buf = vec![0u8; CHUNK + TAG_LEN];
    let mut held = fill(input, &mut buf[..TAG_LEN])?;
    let mut position = 0u64;
    loop {
        let n = fill(input, &mut buf[held..])?;
        if n == 0 {
            break;
        }
        let body = held + n - TAG_LEN;
        tag.update_threads(&buf[..body], threads);
        cipher.apply_keystream_threads(position, &mut buf[..body], threads);
        output.write_all(&buf[..body])?;
        position += body as u64;
        buf.copy_within(body..body + TAG_LEN, 0);
        held = TAG_LEN;
    }
    output.flush()?;
    if held != TAG_LEN {
        return Ok(false);
    }
    let own = tag.finalize();
    Ok(own.iter().zip(&buf[..TAG_LEN]).fold(0u8, |d, (a, b)| d | (a ^ b)) == 0)
}

fn processors() -> usize {
    std::thread::available_parallelism().map_or(1, |n| n.get()).min(32)
}

fn fail(why: impl std::fmt::Display, status: i32) -> ! {
    eprintln!("capsule-cipher: {why}");
    std::process::exit(status)
}

fn unhex(text: &str, n: usize) -> Option<Vec<u8>> {
    if text.len() != 2 * n || !text.is_ascii() {
        return None;
    }
    (0..n).map(|i| u8::from_str_radix(&text[2 * i..2 * i + 2], 16).ok()).collect()
}

fn rate(megabytes: usize, mut work: impl FnMut()) -> f64 {
    let mut best = f64::MAX;
    for _ in 0..3 {
        let start = Instant::now();
        work();
        best = best.min(start.elapsed().as_secs_f64());
    }
    megabytes as f64 / best
}

fn main() {
    let args: Vec<String> = std::env::args().skip(1).collect();
    let args: Vec<&str> = args.iter().map(String::as_str).collect();
    match args.as_slice() {
        ["selftest"] => match selftest() {
            Ok(()) => println!("ok: this build gives the bytes the specification gives"),
            Err(why) => {
                eprintln!("capsule-cipher: {why}");
                std::process::exit(1);
            }
        },
        ["version"] => println!("capsule-cipher {} (cipher version 2)", env!("CARGO_PKG_VERSION")),
        ["seal"] => {
            if let Err(e) = seal_stream(&mut io::stdin().lock(), &mut io::BufWriter::with_capacity(CHUNK, io::stdout().lock()), processors()) {
                fail(e, 1);
            }
        }
        ["open"] => match open_stream(&mut io::stdin().lock(), &mut io::BufWriter::with_capacity(CHUNK, io::stdout().lock()), processors()) {
            Ok(true) => {}
            Ok(false) => fail("the tag of capsule's own cipher does not match", 3),
            Err(e) => fail(e, 1),
        },
        ["bench"] | ["bench", _] => {
            let megabytes = args.get(1).and_then(|n| n.parse().ok()).unwrap_or(64usize).max(1);
            if let Err(why) = selftest() {
                eprintln!("capsule-cipher: {why}");
                std::process::exit(1);
            }
            let cipher = Cipher::new(&[0x42; KEY_LEN], &[0x17; NONCE_LEN]);
            let mut data = vec![0u8; megabytes << 20];
            let all = std::thread::available_parallelism().map_or(1, |n| n.get());
            println!("{megabytes} MiB, best of three");
            println!("keystream, 1 processor   {:8.1} MB/s", rate(megabytes, || cipher.apply_keystream(0, &mut data)));
            println!("keystream, {all} processors  {:8.1} MB/s", rate(megabytes, || cipher.apply_keystream_threads(0, &mut data, all)));
            println!("tag, 1 processor         {:8.1} MB/s", rate(megabytes, || {
                let mut tag = cipher.tag();
                tag.update(&data);
                std::hint::black_box(tag.finalize());
            }));
            println!("tag, {all} processors        {:8.1} MB/s", rate(megabytes, || {
                let mut tag = cipher.tag();
                tag.update_threads(&data, all);
                std::hint::black_box(tag.finalize());
            }));
        }
        ["stream", key, nonce, bytes] | ["stream", key, nonce, bytes, _] => {
            let layers = args.get(4).map_or(Some(LAYERS), |n| n.parse().ok().filter(|l| (1..=LAYERS).contains(l)));
            let (Some(key), Some(nonce), Ok(bytes), Some(layers)) =
                (unhex(key, KEY_LEN), unhex(nonce, NONCE_LEN), bytes.parse::<usize>(), layers)
            else {
                eprintln!("{USAGE}");
                std::process::exit(2);
            };
            let cipher = Cipher::with_layers(&key.try_into().unwrap(), &nonce.try_into().unwrap(), layers);
            let mut stream = vec![0u8; bytes.div_ceil(BLOCK_LEN) * BLOCK_LEN];
            cipher.apply_keystream(0, &mut stream);
            println!("{}", stream[..bytes].iter().map(|b| format!("{b:02x}")).collect::<String>());
        }
        _ => {
            eprintln!("{USAGE}");
            std::process::exit(2);
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use capsule_cipher::{open, seal};

    fn head(key: &[u8; KEY_LEN], nonce: &[u8; NONCE_LEN], mark: &[u8]) -> Vec<u8> {
        let mut head = key.to_vec();
        head.extend_from_slice(nonce);
        head.push(mark.len() as u8);
        head.extend_from_slice(mark);
        head
    }

    /// A reader that gives a few bytes at a time, as a pipe may.
    struct Dribble<'a>(&'a [u8], usize);
    impl Read for Dribble<'_> {
        fn read(&mut self, buf: &mut [u8]) -> io::Result<usize> {
            let n = self.0.len().min(buf.len()).min(self.1);
            buf[..n].copy_from_slice(&self.0[..n]);
            self.0 = &self.0[n..];
            Ok(n)
        }
    }

    #[test]
    fn the_streams_are_seal_and_open() {
        let (key, nonce, mark) = ([5u8; KEY_LEN], [6u8; NONCE_LEN], b"CAPSULE-ENC-3\n");
        for length in [0usize, 1, 31, 32, 33, 1000, CHUNK - 1, CHUNK, CHUNK + 1, 2 * CHUNK + 77] {
            let plain: Vec<u8> = (0..length).map(|i| (i * 7 + i / 251) as u8).collect();
            let mut input = head(&key, &nonce, mark);
            input.extend_from_slice(&plain);
            let mut sealed = Vec::new();
            seal_stream(&mut &input[..], &mut sealed, 3).unwrap();
            // What the library gives in one piece.
            let mut body = plain.clone();
            let tag = seal(&Cipher::new(&key, &nonce), mark, &nonce, &mut body);
            assert_eq!(sealed.len(), length + TAG_LEN);
            assert_eq!(sealed[..length], body[..]);
            assert_eq!(sealed[length..], tag);
            open(&Cipher::new(&key, &nonce), mark, &nonce, &mut body, &tag).unwrap();

            for step in [usize::MAX, 4099, 13] {
                let mut input = head(&key, &nonce, mark);
                input.extend_from_slice(&sealed);
                let mut opened = Vec::new();
                assert!(open_stream(&mut Dribble(&input, step), &mut opened, 3).unwrap(), "{length} bytes");
                assert_eq!(opened, plain);
            }
            // One bit anywhere, a byte less, a byte more: the tag says no.
            for at in [0, sealed.len() / 2, sealed.len() - 1] {
                let mut input = head(&key, &nonce, mark);
                input.extend_from_slice(&sealed);
                let offset = input.len() - sealed.len() + at;
                input[offset] ^= 4;
                assert!(!open_stream(&mut &input[..], &mut Vec::new(), 2).unwrap());
            }
            let mut input = head(&key, &nonce, mark);
            input.extend_from_slice(&sealed[..sealed.len() - 1]);
            assert!(!open_stream(&mut &input[..], &mut Vec::new(), 2).unwrap());
            let mut input = head(&key, &nonce, mark);
            input.extend_from_slice(&sealed);
            input.push(0);
            assert!(!open_stream(&mut &input[..], &mut Vec::new(), 2).unwrap());
            let mut input = head(&key, &nonce, b"CAPSULE-ENC-2\n");
            input.extend_from_slice(&sealed);
            assert!(!open_stream(&mut &input[..], &mut Vec::new(), 2).unwrap());
        }
        assert!(seal_stream(&mut &[0u8; 40][..], &mut Vec::new(), 1).is_err());
    }
}
