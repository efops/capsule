package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"math/big"
	"math/bits"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func outer2StreamOf(key, nonce []byte, n int) []byte {
	out := make([]byte, n)
	(&outer2Stream{c: newOuter2Cipher(key, nonce)}).xor(out)
	return out
}

var (
	outer2TestKey   = bytes.Repeat([]byte{0x42}, outer2Key)
	outer2TestNonce = bytes.Repeat([]byte{0x17}, outer2Nonce)
)

// The same key and nonce give the same bytes on every machine.
func TestOuter2IsTheSameEverywhere(t *testing.T) {
	for _, known := range outer2Known {
		key, _ := hex.DecodeString(known.key)
		nonce, _ := hex.DecodeString(known.nonce)
		stream := outer2StreamOf(key, nonce, 4096)
		sum := sha256.Sum256(stream)
		if got := hex.EncodeToString(stream[:32]); got != known.first {
			t.Errorf("key %s: the stream begins %s, want %s", known.key[:8], got, known.first)
		}
		if got := hex.EncodeToString(sum[:]); got != known.sum {
			t.Errorf("key %s: the first 4096 bytes hash to %s, want %s", known.key[:8], got, known.sum)
		}
		c := newOuter2Cipher(key, nonce)
		h := outer2Hash{c: c}
		h.write(stream[:1000])
		tag := h.tag()
		if got := hex.EncodeToString(tag[:]); got != known.tag {
			t.Errorf("key %s: the tag of the first 1000 bytes is %s, want %s", known.key[:8], got, known.tag)
		}
	}
}

// The arithmetic modulo the prime, against arithmetic done the long way.
func TestOuter2Field(t *testing.T) {
	p := new(big.Int).SetUint64(outer2Prime)
	if !p.ProbablyPrime(64) {
		t.Fatal("2^64 - 59 is not a prime")
	}
	// The cube is a permutation of the field only if 3 shares nothing with p - 1.
	less := new(big.Int).Sub(p, big.NewInt(1))
	if new(big.Int).GCD(nil, nil, big.NewInt(3), less).Int64() != 1 {
		t.Fatal("3 divides p - 1: the cube would not be a permutation")
	}
	edges := []uint64{0, 1, 2, 58, 59, 60, 1 << 32, 1<<32 + 1, outer2Prime - 1, outer2Prime, outer2Prime + 1, 1<<64 - 1, 1 << 63}
	xof := outer2StreamOf(outer2TestKey, outer2TestNonce, 8*3000)
	for i := 0; i+8 <= len(xof); i += 8 {
		edges = append(edges, binary.LittleEndian.Uint64(xof[i:]))
	}
	big64 := func(v uint64) *big.Int { return new(big.Int).SetUint64(v) }
	for i, a := range edges {
		b := edges[(i*7+3)%len(edges)]
		want := new(big.Int).Mul(big64(a), big64(b))
		want.Mod(want, p)
		if got := fieldMul(a, b); got != want.Uint64() {
			t.Fatalf("%d x %d: got %d, want %s", a, b, got, want)
		}
		for _, c := range []uint64{0, 1, 8, 9} {
			whole := new(big.Int).Lsh(big64(c), 128)
			whole.Add(whole, new(big.Int).Lsh(big64(a), 64))
			whole.Add(whole, big64(b))
			whole.Mod(whole, p)
			if got := fieldReduce(c, a, b); got != whole.Uint64() {
				t.Fatalf("reduce(%d, %d, %d): got %d, want %s", c, a, b, got, whole)
			}
		}
	}
}

// outer2Undo runs one layer backwards. Nothing in capsule needs it; it is
// here to show that a layer loses nothing: what went in can be had back
// from what came out.
func outer2Undo(c *outer2Cipher, l int, y [outer2Units]uint64) [outer2Units]uint64 {
	p := new(big.Int).SetUint64(outer2Prime)
	var v, u, x [outer2Units]uint64
	if l%2 == 0 {
		for i := range y {
			t := y[i]
			t ^= t >> 29
			t ^= t >> 58
			t = bits.RotateLeft64(t, 32)
			// w x (2w + 1) = t, one bit at a time from the lowest.
			var w uint64
			for bit := 0; bit < 64; bit++ {
				if (w*(2*w+1)^t)>>bit&1 == 1 {
					w |= 1 << bit
				}
			}
			v[i] = w - c.bias[l][i]
		}
		for i := 0; i < outer2Units; i++ {
			u[i] = v[i]
			for j := 0; j < i; j++ {
				u[i] -= c.lower[l][i][j] * u[j]
			}
		}
		for i := outer2Units - 1; i >= 0; i-- {
			s := u[i]
			for j := i + 1; j < outer2Units; j++ {
				s -= c.upper[l][i][j] * x[j]
			}
			inv := c.upper[l][i][i] // Newton: each step doubles the bits that are right
			for k := 0; k < 6; k++ {
				inv *= 2 - c.upper[l][i][i]*inv
			}
			x[i] = s * inv
		}
		return x
	}
	root := new(big.Int).ModInverse(big.NewInt(3), new(big.Int).Sub(p, big.NewInt(1)))
	fsub := func(a, b uint64) uint64 {
		if a >= b {
			return a - b
		}
		return a + (outer2Prime - b)
	}
	for i := range y {
		w := new(big.Int).Exp(new(big.Int).SetUint64(y[i]), root, p).Uint64()
		v[i] = fsub(w, c.bias[l][i])
	}
	for i := 0; i < outer2Units; i++ {
		u[i] = v[i]
		for j := 0; j < i; j++ {
			u[i] = fsub(u[i], fieldMul(c.lower[l][i][j], u[j]))
		}
	}
	for i := outer2Units - 1; i >= 0; i-- {
		s := u[i]
		for j := i + 1; j < outer2Units; j++ {
			s = fsub(s, fieldMul(c.upper[l][i][j], x[j]))
		}
		inv := new(big.Int).ModInverse(new(big.Int).SetUint64(c.upper[l][i][i]), p).Uint64()
		x[i] = fieldMul(s, inv)
	}
	return x
}

// outer2Layer runs layer l alone, without the addition at the end.
func outer2Layer(c *outer2Cipher, l int, x [outer2Units]uint64) [outer2Units]uint64 {
	one := *c
	one.upper[0], one.lower[0], one.bias[0] = c.upper[l], c.lower[l], c.bias[l]
	one.layers = 1
	if l%2 == 1 {
		// Layer 0 of a network is of the other kind: run two, the first of them doing nothing.
		one.upper[1], one.lower[1], one.bias[1] = c.upper[l], c.lower[l], c.bias[l]
		one.layers = 2
		return outer2FieldOnly(&one, x)
	}
	y := one.network(&x)
	for i := range y {
		y[i] -= x[i]
	}
	return y
}

// outer2FieldOnly runs layer 1 of c over x, by the long way: the same sums
// with math/big. It doubles as a second implementation of a field layer.
func outer2FieldOnly(c *outer2Cipher, x [outer2Units]uint64) [outer2Units]uint64 {
	p := new(big.Int).SetUint64(outer2Prime)
	b := func(v uint64) *big.Int { return new(big.Int).SetUint64(v) }
	var u, y [outer2Units]uint64
	for i := 0; i < outer2Units; i++ {
		sum := new(big.Int)
		for j := i; j < outer2Units; j++ {
			sum.Add(sum, new(big.Int).Mul(b(c.upper[1][i][j]), b(x[j])))
		}
		u[i] = sum.Mod(sum, p).Uint64()
	}
	for i := 0; i < outer2Units; i++ {
		sum := b(u[i])
		sum.Add(sum, b(c.bias[1][i]))
		for j := 0; j < i; j++ {
			sum.Add(sum, new(big.Int).Mul(b(c.lower[1][i][j]), b(u[j])))
		}
		sum.Mod(sum, p)
		y[i] = sum.Exp(sum, big.NewInt(3), p).Uint64()
	}
	return y
}

// Every layer is a permutation: run forwards and then backwards, a state
// comes back as it was. And the field layers, computed with whole 128-bit
// sums and one reduction, agree with the same layer computed with math/big.
func TestOuter2LayersLoseNothing(t *testing.T) {
	c := newOuter2Cipher(outer2TestKey, outer2TestNonce)
	words := outer2StreamOf(bytes.Repeat([]byte{3}, outer2Key), outer2TestNonce, 64*200)
	for l := 0; l < outer2Layers; l++ {
		for s := 0; s < 200; s++ {
			var x [outer2Units]uint64
			for i := range x {
				x[i] = binary.LittleEndian.Uint64(words[64*s+8*i:])
				if l%2 == 1 {
					x[i] = fieldElement(x[i])
				}
			}
			y := outer2Layer(c, l, x)
			if back := outer2Undo(c, l, y); back != x {
				t.Fatalf("layer %d does not come back: %x became %x", l, x, back)
			}
		}
	}
	// A whole network with field layers against the long way, layer by layer.
	two := *c
	two.layers = 2
	for s := 0; s < 200; s++ {
		var x [outer2Units]uint64
		for i := range x {
			x[i] = binary.LittleEndian.Uint64(words[64*s+8*i:])
		}
		fast := two.network(&x)
		ring := *c
		ring.layers = 1
		mid := ring.network(&x)
		for i := range mid {
			mid[i] = fieldElement(mid[i] - x[i])
		}
		slow := outer2FieldOnly(c, mid)
		for i := range slow {
			slow[i] += x[i]
		}
		if fast != slow {
			t.Fatalf("the field layer differs from the same sums done with math/big")
		}
	}
}

func differing(a, b []byte) float64 {
	d := 0
	for i := range a {
		d += bits.OnesCount8(a[i] ^ b[i])
	}
	return float64(d) / float64(8*len(a))
}

// outer2Reduced is the cipher cut down to its first layers.
func outer2Reduced(layers int) *outer2Cipher {
	c := newOuter2Cipher(outer2TestKey, outer2TestNonce)
	c.layers = layers
	return c
}

// How many layers does each property need? The cipher has twelve; these
// tests find the least number at which a property holds, and fail if that
// is not far below twelve. They are statistics, not proof: they show where
// the cipher is certainly too weak, never where it is strong enough.
//
// Avalanche: one bit of the counter changes, and every bit of the block
// should change half the time.
func outer2Avalanche(c *outer2Cipher) (worst float64) {
	const samples = 4096
	var flips [64][outer2Block * 8]int
	var a, b [outer2Block]byte
	for s := uint64(0); s < samples; s++ {
		n := s * 0x9e3779b97f4a7c15
		c.block(n, &a)
		for bit := 0; bit < 64; bit++ {
			c.block(n^1<<bit, &b)
			for i := 0; i < outer2Block; i++ {
				d := a[i] ^ b[i]
				for k := 0; k < 8; k++ {
					flips[bit][8*i+k] += int(d >> k & 1)
				}
			}
		}
	}
	for bit := range flips {
		for _, n := range flips[bit] {
			if off := float64(n)/samples - 0.5; off < 0 {
				worst = max(worst, -off)
			} else {
				worst = max(worst, off)
			}
		}
	}
	return worst
}

// Higher-order differences: over all 2^k values of k bits of the counter,
// the blocks XORed together. For a function of low degree in those bits
// this comes to zero or to something lopsided; for a good one it is noise.
// The same is asked with the blocks added modulo 2^64, the other arithmetic
// in the cipher. Returned: how far from half the share of one-bits is,
// at worst, over a number of such cubes.
func outer2Cubes(c *outer2Cipher, k int) (worst float64, zeroes int) {
	var block [outer2Block]byte
	for cube := uint64(0); cube < 24; cube++ {
		shift := (cube * 5) % uint64(64-k)
		fixed := (cube + 1) * 0xd1342543de82ef95 &^ ((1<<k - 1) << shift)
		var xor, sum [outer2Units]uint64
		for v := uint64(0); v < 1<<k; v++ {
			c.block(fixed|v<<shift, &block)
			for i := 0; i < outer2Units; i++ {
				w := binary.LittleEndian.Uint64(block[8*i:])
				xor[i] ^= w
				sum[i] += w
			}
		}
		for _, words := range [][outer2Units]uint64{xor, sum} {
			ones := 0
			for _, w := range words {
				ones += bits.OnesCount64(w)
				if w == 0 {
					zeroes++
				}
			}
			off := float64(ones)/float64(64*outer2Units) - 0.5
			worst = max(worst, max(off, -off))
		}
	}
	return worst, zeroes
}

func TestOuter2LayersNeeded(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	// 4096 samples: a fair coin strays from half by more than 0.045 about
	// once in a hundred million tries, and there are 32768 coins here.
	avalanche := 0
	for layers := 1; layers <= outer2Layers; layers++ {
		worst := outer2Avalanche(outer2Reduced(layers))
		t.Logf("avalanche with %2d layers: the worst bit is %.3f away from half", layers, worst)
		if worst > 0.045 {
			avalanche = layers
		}
	}
	avalanche++
	// 512 bits a cube: more than 0.11 from half is about one in two million.
	cubes := 0
	for layers := 1; layers <= outer2Layers; layers++ {
		worst, zeroes := outer2Cubes(outer2Reduced(layers), 12)
		t.Logf("differences of order 12 with %2d layers: %.3f away from half at worst, %d words came to zero", layers, worst, zeroes)
		if worst > 0.11 || zeroes > 0 {
			cubes = layers
		}
	}
	cubes++
	t.Logf("avalanche is complete from %d layers on, differences of order 12 are noise from %d layers on; the cipher has %d", avalanche, cubes, outer2Layers)
	if 3*avalanche > outer2Layers || 3*cubes > outer2Layers {
		t.Errorf("the cipher has less than three times the layers its statistics need")
	}
}

// Each kind of layer alone is weaker than the two together: with only the
// layers modulo 2^64 the lowest bit of a unit is a matter of lowest bits
// for longer. This is the reason for the second number system, measured.
func TestOuter2LowBitsAreNotAlone(t *testing.T) {
	c := newOuter2Cipher(outer2TestKey, outer2TestNonce)
	var a, b [outer2Block]byte
	// The top bit of the counter changes: after one layer modulo 2^64 the
	// low halves of the units have not heard of it (only the rotation
	// carries it down, by 32 bits); after one more layer, modulo the prime, all have.
	low := func(layers int) float64 {
		c.layers = layers
		flips, total := 0, 0
		for n := uint64(0); n < 512; n++ {
			c.block(n, &a)
			c.block(n|1<<63, &b)
			for i := 0; i < outer2Units; i++ {
				x := binary.LittleEndian.Uint32(a[8*i:]) - uint32(c.base[i]+n*c.spread[i])
				y := binary.LittleEndian.Uint32(b[8*i:]) - uint32(c.base[i]+(n|1<<63)*c.spread[i])
				flips += bits.OnesCount32(x ^ y)
				total += 32
			}
		}
		return float64(flips) / float64(total)
	}
	one, two := low(1), low(2)
	t.Logf("the top bit of the counter changes this share of the low halves of the units: %.3f after one layer, %.3f after two", one, two)
	if two < 0.49 || two > 0.51 {
		t.Errorf("after a layer of each kind the low bits change %.3f of the time", two)
	}
}

// The least a keystream has to do, over a megabyte of the full cipher.
func TestOuter2LooksLikeNoise(t *testing.T) {
	stream := outer2StreamOf(outer2TestKey, outer2TestNonce, 1<<20)
	ones := 0
	var counts [256]int
	for _, b := range stream {
		ones += bits.OnesCount8(b)
		counts[b]++
	}
	if share := float64(ones) / float64(8*len(stream)); share < 0.498 || share > 0.502 {
		t.Errorf("%.4f of the bits are ones", share)
	}
	chi, want := 0.0, float64(len(stream))/256
	for _, n := range counts {
		chi += (float64(n) - want) * (float64(n) - want) / want
	}
	if chi > 350 {
		t.Errorf("byte values are uneven: chi-squared %.0f", chi)
	}
	var perBit [outer2Block * 8]int
	blocks := len(stream) / outer2Block
	for b := 0; b < blocks; b++ {
		for i := 0; i < outer2Block*8; i++ {
			perBit[i] += int(stream[b*outer2Block+i/8] >> (i % 8) & 1)
		}
	}
	for i, n := range perBit {
		if share := float64(n) / float64(blocks); share < 0.47 || share > 0.53 {
			t.Errorf("bit %d of a block is one %.3f of the time", i, share)
		}
	}
	// One bit of the key, one bit of the nonce: another stream altogether.
	for bit := 0; bit < 8*outer2Key; bit += 3 {
		other := append([]byte{}, outer2TestKey...)
		other[bit/8] ^= 1 << (bit % 8)
		if d := differing(stream[:4096], outer2StreamOf(other, outer2TestNonce, 4096)); d < 0.47 || d > 0.53 {
			t.Errorf("flipping bit %d of the key changes %.3f of the stream", bit, d)
		}
	}
	for bit := 0; bit < 8*outer2Nonce; bit++ {
		other := append([]byte{}, outer2TestNonce...)
		other[bit/8] ^= 1 << (bit % 8)
		if d := differing(stream[:4096], outer2StreamOf(outer2TestKey, other, 4096)); d < 0.47 || d > 0.53 {
			t.Errorf("flipping bit %d of the nonce changes %.3f of the stream", bit, d)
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
	if bytes.Contains(stream, outer2TestKey[:16]) {
		t.Fatal("the stream carries its key")
	}
}

func outer2Sealed(t *testing.T, plain []byte, step int) []byte {
	t.Helper()
	var out bytes.Buffer
	out.WriteString(encMagicOuter2)
	w, err := newOuter2Writer(&out, outer2TestKey, outer2TestNonce, encMagicOuter2)
	must(t, err)
	for at := 0; at < len(plain); at += step {
		if _, err := w.Write(plain[at:min(at+step, len(plain))]); err != nil {
			t.Fatal(err)
		}
	}
	must(t, w.Close())
	return out.Bytes()
}

func outer2Opened(sealed []byte, key []byte, r func(io.Reader) io.Reader) ([]byte, error) {
	var in io.Reader = bytes.NewReader(sealed[len(encMagicOuter2):])
	if r != nil {
		in = r(in)
	}
	o, err := newOuter2Reader(in, key, string(sealed[:len(encMagicOuter2)]))
	if err != nil {
		return nil, err
	}
	plain, err := io.ReadAll(o)
	if err != nil {
		return nil, err
	}
	return plain, o.finish()
}

// The cipher with its tag, without AES under it: what was written reads
// back however it is cut up, and nothing about the archive can be changed,
// added, dropped or moved without the tag saying so.
func TestOuter2Tag(t *testing.T) {
	plain := make([]byte, 20_011)
	for i := range plain {
		plain[i] = byte(i * 31)
	}
	sealed := outer2Sealed(t, plain, 977)
	if !bytes.Equal(sealed, outer2Sealed(t, plain, 1)) || len(sealed) != len(encMagicOuter2)+outer2Nonce+len(plain)+outer2Tag {
		t.Fatal("the archive depends on how it was written, or is not the size it should be")
	}
	if bytes.Contains(sealed, plain[:32]) {
		t.Fatal("the archive carries what it should hide")
	}
	for _, r := range []func(io.Reader) io.Reader{nil, func(r io.Reader) io.Reader { return iotestOneByte{r} }} {
		back, err := outer2Opened(sealed, outer2TestKey, r)
		if err != nil || !bytes.Equal(back, plain) {
			t.Fatalf("what was written does not read back: %v", err)
		}
	}
	for length := 0; length < 40; length++ { // every length around a limb of seven bytes
		short := outer2Sealed(t, plain[:length], 5)
		if back, err := outer2Opened(short, outer2TestKey, nil); err != nil || !bytes.Equal(back, plain[:length]) {
			t.Fatalf("%d bytes do not read back: %v", length, err)
		}
	}
	refused := func(what string, changed []byte) {
		t.Helper()
		if _, err := outer2Opened(changed, outer2TestKey, nil); err == nil {
			t.Errorf("%s went unnoticed", what)
		}
	}
	for at := 0; at < len(sealed); at += 1 + at/40 {
		changed := append([]byte{}, sealed...)
		changed[at] ^= 0x10
		if at < len(encMagicOuter2) {
			// The mark is not read back from the bytes here: give it as it was changed.
			if _, err := outer2Opened(changed, outer2TestKey, nil); err == nil {
				t.Errorf("a changed mark went unnoticed")
			}
			continue
		}
		refused("a changed byte", changed)
	}
	body := len(encMagicOuter2) + outer2Nonce
	for _, cut := range []int{1, 6, 7, 8, 32, 33, 100} {
		refused("a shortened archive", sealed[:len(sealed)-cut])
		grown := append(append([]byte{}, sealed[:len(sealed)-outer2Tag]...), make([]byte, cut)...)
		refused("a lengthened archive", append(grown, sealed[len(sealed)-outer2Tag:]...))
	}
	swapped := append([]byte{}, sealed...)
	copy(swapped[body:], sealed[body+7:body+14])
	copy(swapped[body+7:], sealed[body:body+7])
	refused("two limbs changing places", swapped)
	other := append([]byte{}, outer2TestKey...)
	other[63] ^= 1
	if _, err := outer2Opened(sealed, other, nil); err == nil {
		t.Error("another key passed the tag")
	}
	// The same key under another nonce: another stream, another tag.
	var again bytes.Buffer
	again.WriteString(encMagicOuter2)
	w, err := newOuter2Writer(&again, outer2TestKey, bytes.Repeat([]byte{0x18}, outer2Nonce), encMagicOuter2)
	must(t, err)
	w.Write(plain)
	must(t, w.Close())
	if d := differing(sealed[body:], again.Bytes()[body:]); d < 0.49 || d > 0.51 {
		t.Errorf("under another nonce %.3f of the archive is different", d)
	}
}

// The archive as capsule writes it: version 2 over AES, a nonce of its own
// each time, and version 1 archives still opening.
func TestOuter2Archive(t *testing.T) {
	root := t.TempDir()
	must(t, os.WriteFile(filepath.Join(root, "file"), bytes.Repeat([]byte("capsule "), 40_000), 0o644))
	key := bytes.Repeat([]byte{9}, outer2Key)
	var plainOnly, first, second, old bytes.Buffer
	must(t, encryptTree(root, &plainOnly, key[:32]))
	must(t, encryptTreeUnder(root, &first, key, true))
	must(t, encryptTreeUnder(root, &second, key, true))
	must(t, encryptTreeOuter1(root, &old, key[:32]))
	if !bytes.HasPrefix(first.Bytes(), []byte(encMagicOuter2)) || first.Len() != plainOnly.Len()+outer2Nonce+outer2Tag {
		t.Fatal("the archive is not marked as version 2, or is not the size it should be")
	}
	if d := differing(first.Bytes()[len(encMagicOuter2):], second.Bytes()[len(encMagicOuter2):]); d < 0.49 || d > 0.51 {
		t.Fatalf("sealed twice under one key, %.3f of the archive is different", d)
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
	must(t, open(first.Bytes(), key))
	must(t, open(second.Bytes(), key))
	must(t, open(old.Bytes(), key[:32]))
	must(t, open(plainOnly.Bytes(), key[:32]))
	wrong := append([]byte{}, key...)
	wrong[40] ^= 1 // in the half a 256-bit key does not have
	if open(first.Bytes(), wrong) == nil || open(first.Bytes(), key[:32]) == nil {
		t.Fatal("opened with another key")
	}
	for _, at := range []int{0, len(encMagicOuter2), len(encMagicOuter2) + outer2Nonce, first.Len() / 2, first.Len() - outer2Tag - 1, first.Len() - 1} {
		changed := append([]byte{}, first.Bytes()...)
		changed[at] ^= 1
		if open(changed, key) == nil {
			t.Fatalf("a change at byte %d went unnoticed", at)
		}
	}
	if open(first.Bytes()[:first.Len()-1], key) == nil || open(append(first.Bytes(), 0), key) == nil {
		t.Fatal("a shorter or longer archive opened")
	}
	// With the outer layer taken off by someone who has its key, what is
	// left opens only with the AES key, and neither key is the other.
	aesKey, outerKey := outer2Keys(key)
	if len(outerKey) != outer2Key || bytes.Contains(outerKey, aesKey) || bytes.Contains(key, aesKey) || bytes.Equal(outerKey, key) {
		t.Fatal("the two keys are not each their own")
	}
	body, err := outer2Opened(first.Bytes(), outerKey, nil)
	must(t, err)
	stripped := append([]byte(encMagic), body...)
	must(t, open(stripped, aesKey))
	if open(stripped, outerKey[:32]) == nil || open(stripped, key[:32]) == nil {
		t.Fatal("with the outer layer off, something other than the AES key opened the archive")
	}
	// The content key of a version 2 archive is its own, and wide.
	part := bytes.Repeat([]byte{5}, outer2Key)
	wide := sealingKey(part, nil, true)
	if len(wide) != 64 || bytes.Contains(wide, contentKey(part, nil)) || bytes.Equal(wide, sealingKey(nil, part, true)) || !bytes.Equal(sealingKey(part, nil, false), contentKey(part, nil)) {
		t.Fatal("the wide content key is not what it should be")
	}
}

func BenchmarkOuter2Cipher(b *testing.B) {
	s := &outer2Stream{c: newOuter2Cipher(outer2TestKey, outer2TestNonce)}
	buf := make([]byte, 1<<20)
	b.SetBytes(int64(len(buf)))
	for i := 0; i < b.N; i++ {
		s.xor(buf)
	}
}

func BenchmarkOuter2Tag(b *testing.B) {
	h := &outer2Hash{c: newOuter2Cipher(outer2TestKey, outer2TestNonce)}
	buf := make([]byte, 1<<20)
	b.SetBytes(int64(len(buf)))
	for i := 0; i < b.N; i++ {
		h.write(buf)
	}
}

// Worked out on arm64; checked on amd64.
var outer2Known = []struct{ key, nonce, first, sum, tag string }{
	{"00000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000",
		"00000000000000000000000000000000",
		"e2bccd794e71580d10f2706b7a7225a525a1fad3388d70d44d60b2cd94e16802",
		"9e96d1e00fd97e393c7c3f96952a351b8fc926dc0d56008452dc2ebcfbf358c9",
		"3d0634275d1f1effb90ddb26a9c8e99ed5b84b5fedb5f21070afc0590ff4180e"},
	{"ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff",
		"ffffffffffffffffffffffffffffffff",
		"eab03e0a324314f7ebea56b47ab4edc066be40f6fd332f94a8c5ddc91c1c76d7",
		"7b3991c4b6f72bb4c2507b2d7fcf97703233a222bac80bdda8241531ce32c950",
		"ed692fc5ed5cee4eb211424f70ed4a49e7f295b00b069961c80edd3bd4fb6fa2"},
	{"63617073756c652773206f776e206369706865722c2076657273696f6e2074776f2c20776974682061206b6579206f662073697874792d666f75722062797465",
		"61206e6f6e63652c203136206c6f6e67",
		"ea61f18ea9f61ef02787eb5d3b4d30c06f60ff7760eb0d7b392955ad5b0aacf1",
		"9aa10661a39052443d31fde7059f3e5daae7ba334691d3954ecccaa986f7129a",
		"8f8a7ae2e355517536b4fe548de31eb692b2f47ac195a23c63025db193749f5d"},
}

// The cipher cut down to its first layers, as the public challenge uses it
// (docs/cipher/challenge): the answers come from the reference
// implementation in Python, which shares no code with this one.
func TestOuter2ReducedAgreesWithTheReference(t *testing.T) {
	for i, want := range outer2ReducedKnown {
		c := outer2Reduced(i + 1)
		stream := make([]byte, 256)
		(&outer2Stream{c: c}).xor(stream)
		sum := sha256.Sum256(stream)
		if got := hex.EncodeToString(sum[:]); got != want {
			t.Errorf("with %d layers the first 256 bytes hash to %s, want %s", i+1, got, want)
		}
	}
}

// The challenge files are what their README says they are.
func TestOuter2ChallengeFiles(t *testing.T) {
	files, _ := filepath.Glob("docs/cipher/challenge/layers-*.txt")
	if len(files) != 6 {
		t.Fatalf("%d challenge files", len(files))
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		must(t, err)
		fields := map[string]string{}
		for _, line := range bytes.Split(raw, []byte("\n")) {
			if name, value, ok := bytes.Cut(line, []byte(" ")); ok && name[0] != '#' {
				fields[string(name)] = string(value)
			}
		}
		known, _ := hex.DecodeString(fields["known"])
		nonce, _ := hex.DecodeString(fields["nonce"])
		next, _ := hex.DecodeString(fields["next"])
		if len(known) != 512*outer2Block || len(nonce) != outer2Nonce || len(next) != sha256.Size || fields["layers"] == "" {
			t.Errorf("%s is not a whole challenge", file)
		}
	}
}

var outer2ReducedKnown = []string{
	"49f099c25c8432603b15f650aa7cb1d7ef38c25e6f7805a327e34697d6e69564",
	"533cd51e75f6f4098ffeeb37cddf1a9df2613cb77a5c16c0ad2cace4155591d6",
	"55626f4fc87df1f62dab101a795dc0468785931984862b8c27834dc05334c47d",
	"ab677826cf95332e30ad8a8f4c53d490b6a0aa713e8a92d6e3df9e845152c10e",
	"8bdba673d99e908f32d52d36bcda3ca7315fd662720948aad5d072be88ea4891",
	"f492a8919c05ddd145261036ed771847594a2bc7039e35afccbe54d98d703b94",
	"3b13baeb01e99db58d4a3e81ab3f117f18262c6df710c7223c8dbffd34833c63",
	"29a3ed87ffa9bdbbeaa4fd92b68214a5c028e869042a7ddef06e1762e743efd3",
	"5d96bffb09add24a003d588a2e85a16e29fd4a764d5109490d0ff90ad81b1a72",
	"41db7e30798d1337faec903ef1dc54e496a01cb4fc1d0cf9ea5021241866e79b",
	"6b467e030db49e75731a440067899b8f8290335d7c03925ee8fd21bef6b97874",
	"703b29a98fc868c77c3b5ec6785fdc3abacd66b4a8de8c356a603929b0565f64",
}

// Long stretches are shared out among the processors. What comes of it is,
// byte for byte, what one processor gives going through in small steps:
// the keystream from any position, and the tag over any cutting-up.
func TestOuter2ManyProcessorsGiveTheSame(t *testing.T) {
	plain := outer2StreamOf(bytes.Repeat([]byte{9}, outer2Key), outer2TestNonce, 700_001)
	slow := append([]byte{}, plain...)
	step := &outer2Stream{c: newOuter2Cipher(outer2TestKey, outer2TestNonce)}
	for at := 0; at < len(slow); at += 1000 { // under the size at which work is shared out
		step.xorSerial(slow[at:min(at+1000, len(slow))])
	}
	for _, cuts := range [][]int{{len(plain)}, {1, 9000, 64<<10 + 20, 300_000}, {63, 64, 65, 8 << 10, 8<<10 + 1, 123_457}} {
		fast := append([]byte{}, plain...)
		s := &outer2Stream{c: newOuter2Cipher(outer2TestKey, outer2TestNonce)}
		at := 0
		for i := 0; at < len(fast); i++ {
			end := min(at+cuts[i%len(cuts)], len(fast))
			s.xor(fast[at:end])
			at = end
		}
		if !bytes.Equal(fast, slow) {
			t.Fatalf("cut up as %v, the keystream is not the one a single processor gives", cuts)
		}
	}
	c := newOuter2Cipher(outer2TestKey, outer2TestNonce)
	one := outer2Hash{c: c}
	for at := 0; at < len(plain); at += 1000 {
		one.write(plain[at:min(at+1000, len(plain))])
	}
	want := one.tag()
	for _, cuts := range [][]int{{len(plain)}, {3, 70_000, 5, 200_000}, {8 << 10, 8<<10 + 1, 8<<10 + 6, 65_552, 4}} {
		h := outer2Hash{c: c}
		at := 0
		for i := 0; at < len(plain); i++ {
			end := min(at+cuts[i%len(cuts)], len(plain))
			h.write(plain[at:end])
			at = end
		}
		if h.tag() != want {
			t.Fatalf("cut up as %v, the tag is not the one a single processor gives", cuts)
		}
	}
	// And the reference implementation's tag over a megabyte, which no single call of it shares out.
	big := outer2StreamOf(outer2TestKey, outer2TestNonce, 1<<20)
	h := outer2Hash{c: c}
	h.write(big)
	sum := sha256.Sum256(big)
	tag := h.tag()
	if hex.EncodeToString(sum[:]) != outer2Megabyte[0] || hex.EncodeToString(tag[:]) != outer2Megabyte[1] {
		t.Fatalf("a megabyte of keystream hashes to %x with the tag %x; the reference implementation says otherwise", sum, tag)
	}
}

// From docs/cipher/reference.py: SHA-256 of the first megabyte under the test key, and the tag over it.
var outer2Megabyte = [2]string{"973e3793c9199866e93e75fec5bb98bf766ea82bf69768c40162c8634ae2ecd6", "b46e99257f79404e2abede2dd01a3e060c5ea594ad7322c9c3332017f6cdc1fa"}

// useCipherProgram makes this test run with the Rust program standing in
// for the Go code, as it does when it lies beside the capsule binary. The
// program is built by `make cipher`; without it the test is skipped.
func useCipherProgram(t *testing.T) {
	t.Helper()
	path, err := filepath.Abs("cipher/target/release/capsule-cipher")
	must(t, err)
	if _, err := os.Stat(path); err != nil {
		t.Skip("cipher/target/release/capsule-cipher is not built")
	}
	cipherHelperOnce.Do(func() {})
	cipherHelperPath = path
	t.Cleanup(func() { cipherHelperPath, cipherHelperWhy = "", errors.New("it is not beside the capsule binary") })
}

// The Rust program and the Go code are one cipher: what either seals the
// other opens, byte for byte the same archive under the same nonce, and
// either refuses what the other would.
func TestOuter2TheProgramAndTheCodeAgree(t *testing.T) {
	useCipherProgram(t)
	root := t.TempDir()
	must(t, os.WriteFile(filepath.Join(root, "file"), bytes.Repeat([]byte("capsule "), 400_000), 0o644))
	key := bytes.Repeat([]byte{9}, outer2Key)
	seal := func(mode string) []byte {
		t.Setenv("CAPSULE_CIPHER", mode)
		f, err := os.Create(filepath.Join(t.TempDir(), "rootfs.enc")) // a file, as capsule writes to
		must(t, err)
		defer f.Close()
		must(t, encryptTreeUnder(root, f, key, true))
		raw, err := os.ReadFile(f.Name())
		must(t, err)
		return raw
	}
	open := func(mode string, data []byte) error {
		t.Setenv("CAPSULE_CIPHER", mode)
		dst := filepath.Join(t.TempDir(), "out")
		if err := decryptTree(bytes.NewReader(data), key, dst); err != nil {
			return err
		}
		if got, err := os.ReadFile(filepath.Join(dst, "file")); err != nil || len(got) != 3_200_000 {
			t.Fatal("the file did not come back whole")
		}
		return nil
	}
	byProgram, byCode := seal("require"), seal("off")
	if len(byProgram) != len(byCode) || !bytes.HasPrefix(byProgram, []byte(encMagicOuter2)) {
		t.Fatalf("the program wrote %d bytes, the code %d", len(byProgram), len(byCode))
	}
	for _, mode := range []string{"require", "off", ""} {
		must(t, open(mode, byProgram))
		must(t, open(mode, byCode))
	}
	// Under the nonce the code drew, the program's layer is the code's, to the byte.
	aesKey, outerKey := outer2Keys(key)
	_ = aesKey
	head := len(encMagicOuter2) + outer2Nonce
	body, err := outer2Opened(byCode, outerKey, nil)
	must(t, err)
	t.Setenv("CAPSULE_CIPHER", "require")
	var again bytes.Buffer
	again.WriteString(encMagicOuter2)
	w, err := newOuterLayerWriter(&again, outerKey, byCode[len(encMagicOuter2):head], encMagicOuter2)
	must(t, err)
	_, err = w.Write(body)
	must(t, err)
	must(t, w.Close())
	if !bytes.Equal(again.Bytes(), byCode) {
		t.Fatal("under one key and nonce the program and the code write different archives")
	}
	for _, mode := range []string{"require", "off"} {
		for _, at := range []int{0, head - 1, head, len(byProgram) / 2, len(byProgram) - outer2Tag - 1, len(byProgram) - 1} {
			changed := append([]byte{}, byProgram...)
			changed[at] ^= 1
			if open(mode, changed) == nil {
				t.Fatalf("%q: a change at byte %d went unnoticed", mode, at)
			}
		}
		if open(mode, byProgram[:len(byProgram)-1]) == nil || open(mode, append(append([]byte{}, byProgram...), 0)) == nil || open(mode, byProgram[:head+5]) == nil {
			t.Fatalf("%q: a shorter or longer archive opened", mode)
		}
		// Only the tag changed, where AES never looks: each says which check failed.
		changed := append([]byte{}, byProgram...)
		changed[len(changed)-1] ^= 1
		if err := open(mode, changed); err == nil || !strings.Contains(err.Error(), "tag of capsule's own cipher does not match") {
			t.Fatalf("%q: a changed tag gave: %v", mode, err)
		}
	}
	t.Setenv("CAPSULE_CIPHER", "sometimes")
	if err := decryptTree(bytes.NewReader(byCode), key, filepath.Join(t.TempDir(), "out")); err == nil {
		t.Fatal("a mistyped CAPSULE_CIPHER was accepted")
	}
}

// Without the program beside it, capsule does the work itself; asked to
// require the program, it says that there is none.
func TestOuter2WithoutTheProgram(t *testing.T) {
	root := t.TempDir()
	must(t, os.WriteFile(filepath.Join(root, "file"), []byte("capsule"), 0o644))
	var out bytes.Buffer
	t.Setenv("CAPSULE_CIPHER", "")
	must(t, encryptTreeUnder(root, &out, bytes.Repeat([]byte{9}, outer2Key), true))
	t.Setenv("CAPSULE_CIPHER", "require")
	err := encryptTreeUnder(root, &out, bytes.Repeat([]byte{9}, outer2Key), true)
	if err == nil || !strings.Contains(err.Error(), "CAPSULE_CIPHER=require") {
		t.Fatalf("required and missing, the program gave: %v", err)
	}
}
