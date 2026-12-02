package main

import (
	"crypto/hkdf"
	"crypto/sha3"
	"crypto/sha512"
	"encoding/binary"
	"io"
	"math/bits"
)

// capsule's own cipher. It is an outer layer: what it encrypts has already
// been encrypted with AES-256-GCM, under another key. Nobody but its author
// has tried to break it, and a cipher in that state protects nothing by
// itself. As a layer over a standard one it cannot take anything away: its
// input is ciphertext, its key is separate, and what comes out when it is
// removed is exactly what there was without it. If it is weak, an encrypted
// capsule is as safe as it was; if it is not, there is one more wall, of a
// kind that shares no design with the others.
//
// The design is a small neural network evaluated in whole numbers.
//
//   - It has six fully connected layers of eight units. A unit holds a number
//     modulo 2^64.
//   - Its weights and biases are the key: 6 x (8 x 8 + 8) numbers, drawn out
//     of the 32 bytes given with SHAKE-256. Nothing is trained and there is
//     no model to ship: another key is another network.
//   - A layer multiplies its input by its weight matrix, adds its biases,
//     and passes each sum through the activation
//     a(v) = mix(v x (2v + 1)), where v x (2v + 1) modulo 2^64 is a
//     permutation polynomial (each number has one image and one origin: the
//     quadratic of RC6) and mix brings its high bits down, since in products
//     modulo a power of two the low bits never hear from the high ones.
//   - The input is a counter: block n of the stream. The output is the last
//     layer plus the input (a residual connection), which makes the map from
//     counter to output one that cannot be run backwards, even with the key.
//   - Each evaluation gives 64 bytes, which are XORed onto the data.
//
// All of it is integer arithmetic, so every machine gets the same bytes.
const (
	outerLayers = 6
	outerUnits  = 8
	outerBlock  = outerUnits * 8
)

type outerCipher struct {
	weights [outerLayers][outerUnits][outerUnits]uint64
	biases  [outerLayers][outerUnits]uint64
	input   [outerUnits]uint64 // what the counter is laid over
	spread  [outerUnits]uint64 // odd: how the counter reaches each unit
}

func newOuterCipher(key []byte) *outerCipher {
	c := &outerCipher{}
	xof := sha3.NewSHAKE256()
	xof.Write([]byte("capsule-outer-cipher-v1\x00"))
	xof.Write(key)
	var b [8]byte
	next := func() uint64 {
		xof.Read(b[:])
		return binary.LittleEndian.Uint64(b[:])
	}
	for l := range c.weights {
		for i := range c.weights[l] {
			for j := range c.weights[l][i] {
				c.weights[l][i][j] = next() | 1 // odd: multiplying by it loses nothing
			}
			c.biases[l][i] = next()
		}
	}
	for i := range c.input {
		c.input[i] = next()
		c.spread[i] = next() | 1
	}
	return c
}

func outerActivation(v uint64) uint64 {
	t := v * (2*v + 1)
	t = bits.RotateLeft64(t, 32)
	return t ^ t>>29
}

// block writes block n of the keystream.
func (c *outerCipher) block(n uint64, out *[outerBlock]byte) {
	var x, in, y [outerUnits]uint64
	for i := range x {
		x[i] = c.input[i] + n*c.spread[i]
	}
	in = x
	for l := 0; l < outerLayers; l++ {
		for i := 0; i < outerUnits; i++ {
			sum := c.biases[l][i]
			w := &c.weights[l][i]
			for j := 0; j < outerUnits; j++ {
				sum += w[j] * x[j]
			}
			y[i] = outerActivation(sum)
		}
		x = y
	}
	for i := range x {
		binary.LittleEndian.PutUint64(out[8*i:], x[i]+in[i])
	}
}

// outerStream XORs the keystream onto whatever passes, by position.
type outerStream struct {
	c    *outerCipher
	pos  uint64
	pad  [outerBlock]byte
	have uint64 // the block the pad holds, plus one; 0 for none
}

func (s *outerStream) xor(p []byte) {
	for i := range p {
		n := s.pos / outerBlock
		if s.have != n+1 {
			s.c.block(n, &s.pad)
			s.have = n + 1
		}
		p[i] ^= s.pad[s.pos%outerBlock]
		s.pos++
	}
}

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

type outerReader struct {
	s outerStream
	r io.Reader
}

func (o *outerReader) Read(p []byte) (int, error) {
	n, err := o.r.Read(p)
	o.s.xor(p[:n])
	return n, err
}

// outerKeys makes, from the content key, the key AES gets and the key the
// outer cipher gets. Neither tells anything of the other: whoever takes the
// outer cipher apart, and its key with it, holds nothing of the AES key.
func outerKeys(content []byte) (aesKey, outerKey []byte) {
	derive := func(label string) []byte {
		key, err := hkdf.Key(sha512.New, content, nil, label, 32)
		if err != nil {
			panic(err) // only for an impossible output length
		}
		return key
	}
	return derive("capsule-enc2-aes-v1"), derive("capsule-enc2-outer-v1")
}
