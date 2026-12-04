package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"math/bits"
	"os"
	"path/filepath"
	"testing"
)

func outerStreamOf(key []byte, n int) []byte {
	out := make([]byte, n)
	(&outerStream{c: newOuterCipher(key)}).xor(out)
	return out
}

// The same key gives the same bytes on every machine: these were worked out
// once, and whole-number arithmetic leaves no room for another answer.
func TestOuterCipherIsTheSameEverywhere(t *testing.T) {
	for key, want := range outerKnown {
		raw, _ := hex.DecodeString(key)
		sum := sha256.Sum256(outerStreamOf(raw, 4096))
		if got := hex.EncodeToString(sum[:]); got != want {
			t.Errorf("key %s: the first 4096 bytes hash to %s, want %s", key[:8], got, want)
		}
	}
}

// Not a proof of anything: the least a keystream has to do. Its bits are
// balanced, a change of one bit of the key or one step of the counter
// changes about half of it, and no stretch of it comes back.
func TestOuterCipherLooksLikeNoise(t *testing.T) {
	key := bytes.Repeat([]byte{0x42}, 32)
	stream := outerStreamOf(key, 1<<20)
	ones := 0
	var counts [256]int
	for _, b := range stream {
		ones += bits.OnesCount8(b)
		counts[b]++
	}
	if share := float64(ones) / float64(8*len(stream)); share < 0.498 || share > 0.502 {
		t.Errorf("%.4f of the bits are ones", share)
	}
	// Chi-squared over byte values, 255 degrees of freedom: beyond 350 has a chance of about one in ten thousand.
	chi, want := 0.0, float64(len(stream))/256
	for _, n := range counts {
		chi += (float64(n) - want) * (float64(n) - want) / want
	}
	if chi > 350 {
		t.Errorf("byte values are uneven: chi-squared %.0f", chi)
	}
	// Each bit position of a block, over many blocks.
	var perBit [outerBlock * 8]int
	blocks := len(stream) / outerBlock
	for b := 0; b < blocks; b++ {
		for i := 0; i < outerBlock*8; i++ {
			perBit[i] += int(stream[b*outerBlock+i/8] >> (i % 8) & 1)
		}
	}
	for i, n := range perBit {
		if share := float64(n) / float64(blocks); share < 0.47 || share > 0.53 {
			t.Errorf("bit %d of a block is one %.3f of the time", i, share)
		}
	}
	differ := func(a, b []byte) float64 {
		d := 0
		for i := range a {
			d += bits.OnesCount8(a[i] ^ b[i])
		}
		return float64(d) / float64(8*len(a))
	}
	c := newOuterCipher(key)
	var one, next [outerBlock]byte
	low, high := 1.0, 0.0
	for n := uint64(0); n < 2000; n++ { // one block and the next
		c.block(n, &one)
		c.block(n+1, &next)
		d := differ(one[:], next[:])
		low, high = min(low, d), max(high, d)
	}
	if low < 0.35 || high > 0.65 {
		t.Errorf("neighbouring blocks differ in between %.2f and %.2f of their bits", low, high)
	}
	for bit := 0; bit < 256; bit++ { // one bit of the key
		other := append([]byte{}, key...)
		other[bit/8] ^= 1 << (bit % 8)
		if d := differ(stream[:4096], outerStreamOf(other, 4096)); d < 0.47 || d > 0.53 {
			t.Errorf("flipping bit %d of the key changes %.3f of the stream", bit, d)
		}
	}
	seen := map[[16]byte]bool{}
	for i := 0; i+16 <= len(stream); i += 16 {
		var k [16]byte
		copy(k[:], stream[i:])
		if seen[k] {
			t.Fatalf("sixteen bytes of the stream come twice (at %d)", i)
		}
		seen[k] = true
	}
	if bytes.Equal(stream[:64], make([]byte, 64)) || bytes.Contains(stream, key) {
		t.Fatal("the stream is empty, or carries its key")
	}
}

// The position decides the bytes, however the data is cut up on its way.
func TestOuterStreamByPosition(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	plain := make([]byte, 100_000)
	for i := range plain {
		plain[i] = byte(i * 31)
	}
	whole := append([]byte{}, plain...)
	(&outerStream{c: newOuterCipher(key)}).xor(whole)
	var out bytes.Buffer
	w := &outerWriter{s: outerStream{c: newOuterCipher(key)}, w: &out}
	given := append([]byte{}, plain...)
	for at, step := 0, 1; at < len(given); step = step*3%257 + 1 {
		end := min(at+step, len(given))
		if _, err := w.Write(given[at:end]); err != nil {
			t.Fatal(err)
		}
		at = end
	}
	if !bytes.Equal(out.Bytes(), whole) || !bytes.Equal(given, plain) {
		t.Fatal("the writer gives other bytes when fed in pieces, or changed what it was given")
	}
	back, err := io.ReadAll(&outerReader{s: outerStream{c: newOuterCipher(key)}, r: iotestOneByte{bytes.NewReader(whole)}})
	if err != nil || !bytes.Equal(back, plain) {
		t.Fatal("what was written does not read back")
	}
}

// Version 1 is no longer written by capsule; the tests still write it, to
// show that what was sealed with it goes on opening.
type outerWriter struct {
	s   outerStream
	w   io.Writer
	buf []byte
}

func (o *outerWriter) Write(p []byte) (int, error) {
	o.buf = append(o.buf[:0], p...) // the caller's bytes are not ours to change
	o.s.xor(o.buf)
	if _, err := o.w.Write(o.buf); err != nil {
		return 0, err
	}
	return len(p), nil
}

func encryptTreeOuter1(root string, out io.Writer, key []byte) error {
	aesKey, outerKey := outerKeys(key)
	if _, err := io.WriteString(out, encMagicOuter); err != nil {
		return err
	}
	var inner bytes.Buffer
	if err := encryptTree(root, &inner, aesKey); err != nil {
		return err
	}
	_, err := (&outerWriter{s: outerStream{c: newOuterCipher(outerKey)}, w: out}).Write(inner.Bytes()[len(encMagic):])
	return err
}

type iotestOneByte struct{ r io.Reader }

func (o iotestOneByte) Read(p []byte) (int, error) { return o.r.Read(p[:min(1, len(p))]) }

// The outer cipher is a layer and nothing else: under it is the stream AES
// made, under a key that the outer key says nothing about.
func TestOuterLayerTakesNothingAway(t *testing.T) {
	root := t.TempDir()
	must(t, os.WriteFile(filepath.Join(root, "file"), bytes.Repeat([]byte("capsule "), 40_000), 0o644))
	key := bytes.Repeat([]byte{9}, 32)
	var plainOnly, layered bytes.Buffer
	must(t, encryptTree(root, &plainOnly, key))
	must(t, encryptTreeOuter1(root, &layered, key))
	if !bytes.HasPrefix(layered.Bytes(), []byte(encMagicOuter)) || layered.Len() != plainOnly.Len() {
		t.Fatal("the layered archive is not marked as one, or is another size")
	}
	open := func(data []byte, key []byte) error {
		dst := filepath.Join(t.TempDir(), "out")
		if err := decryptTree(bytes.NewReader(data), key, dst); err != nil {
			return err
		}
		got, err := os.ReadFile(filepath.Join(dst, "file"))
		if err != nil || len(got) != 320_000 {
			t.Fatal("the file did not come back whole")
		}
		return nil
	}
	must(t, open(layered.Bytes(), key))
	must(t, open(plainOnly.Bytes(), key))
	if open(layered.Bytes(), bytes.Repeat([]byte{8}, 32)) == nil {
		t.Fatal("opened with another key")
	}
	for _, at := range []int{len(encMagicOuter), layered.Len() / 2, layered.Len() - 1} {
		changed := append([]byte{}, layered.Bytes()...)
		changed[at] ^= 1
		if open(changed, key) == nil {
			t.Fatalf("a change at byte %d went unnoticed", at)
		}
	}
	// Take the outer layer off with its key, as someone who broke it could:
	// what is left is an archive only the AES key opens, and the AES key is not the content key.
	aesKey, outerKey := outerKeys(key)
	if bytes.Equal(aesKey, outerKey) || bytes.Equal(aesKey, key) || bytes.Equal(outerKey, key) {
		t.Fatal("the two keys are not each their own")
	}
	body := append([]byte{}, layered.Bytes()[len(encMagicOuter):]...)
	(&outerStream{c: newOuterCipher(outerKey)}).xor(body)
	stripped := append([]byte(encMagic), body...)
	must(t, open(stripped, aesKey))
	if open(stripped, outerKey) == nil || open(stripped, key) == nil {
		t.Fatal("with the outer layer off, something other than the AES key opened the archive")
	}
	// The layered bytes say nothing of the inner ones without the outer key: no stretch is left standing.
	inner := append([]byte(encMagic), body...)
	same := 0
	for i := len(encMagicOuter); i < layered.Len(); i++ {
		if layered.Bytes()[i] == inner[i] {
			same++
		}
	}
	if share := float64(same) / float64(layered.Len()); share > 0.01 {
		t.Fatalf("%.3f of the bytes passed through the outer cipher unchanged", share)
	}
}

func BenchmarkOuterCipher(b *testing.B) {
	s := &outerStream{c: newOuterCipher(bytes.Repeat([]byte{1}, 32))}
	buf := make([]byte, 1<<20)
	b.SetBytes(int64(len(buf)))
	for i := 0; i < b.N; i++ {
		s.xor(buf)
	}
}

// Worked out on arm64; checked on amd64.
var outerKnown = map[string]string{
	"0000000000000000000000000000000000000000000000000000000000000000": "1f252a97afd9bf83d1e90e60e64a7383da4a0ac53949b5dff8759c517c478eed",
	"ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff": "389acfa1b6569608c3404e325f5a2b6e4e5fe9b10ff4317c40f1d7abcf5b8cf4",
	"63617073756c652773206f776e206369706865722c206b65792074687265652e": "da767d48b76e4cd285a0fba971217935fd50ed93a0c0a7dbadde4c804aeae860",
}
