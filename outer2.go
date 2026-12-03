package main

import (
	"crypto/hkdf"
	"crypto/sha3"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"io"
	"math/bits"
)

// Version 2 of capsule's own cipher. docs/CIPHER.md is its specification;
// this is the implementation the specification is checked against.
//
// Like version 1 (outer.go) it is a network of whole numbers whose weights
// are the key, run over a counter, and it is still only a layer over
// AES-256-GCM, because nobody but its author has tried to break it. What
// changed:
//
//   - Two number systems instead of one. Even layers work modulo 2^64, as
//     before. Odd layers work modulo the prime 2^64 - 59, where every number
//     but zero has an inverse and nothing is a matter of bits. A pattern
//     that survives one kind of layer is not a pattern in the other.
//   - Every layer is a permutation. Version 1 drew eight by eight weights
//     and made them odd, which makes a matrix that loses seven bits a layer.
//     Here a layer's matrix is the product of a lower and an upper triangle
//     with a diagonal that can be divided by, which can always be undone.
//   - Twelve layers instead of six.
//   - A key of 512 bits, and a nonce of 128 bits for each archive, so the
//     same key never gives the same stream twice.
//   - A tag of its own over the whole archive.
const (
	outer2Layers = 12
	outer2Units  = 8
	outer2Block  = outer2Units * 8
	outer2Key    = 64
	outer2Nonce  = 16
	outer2Tag    = 32
	outer2Hashes = 4
	// The largest prime below 2^64.
	outer2Prime = 1<<64 - 59
)

type outer2Cipher struct {
	// A layer's matrix is lower x upper. upper[i][j] is used for j >= i,
	// lower[i][j] for j < i; the diagonal of lower is one.
	upper   [outer2Layers][outer2Units][outer2Units]uint64
	lower   [outer2Layers][outer2Units][outer2Units]uint64
	bias    [outer2Layers][outer2Units]uint64
	base    [outer2Units]uint64 // what the counter is laid over
	spread  [outer2Units]uint64 // odd: how the counter reaches each unit
	tagBase [outer2Units]uint64 // what the hash of the archive is laid over
	tagKeys [outer2Hashes]uint64
	layers  int // outer2Layers, except where the tests ask how few would do
}

// fieldElement brings a number below the prime. Like the rest of the
// arithmetic here it is written without a branch on what it is given.
func fieldElement(v uint64) uint64 {
	_, below := bits.Sub64(v, outer2Prime, 0) // 1 if v is below the prime already
	return v - outer2Prime&(below-1)
}

// fieldReduce gives c x 2^128 + hi x 2^64 + lo modulo the prime, for small c.
// 2^64 is 59 there, and 2^128 is 59 x 59.
func fieldReduce(c, hi, lo uint64) uint64 {
	h, l := bits.Mul64(hi, 59) // h < 59
	s, carry1 := bits.Add64(lo, l, 0)
	s, carry2 := bits.Add64(s, h*59+c*3481, 0)
	s, carry3 := bits.Add64(s, (carry1+carry2)*59, 0)
	s += 59 & -carry3 // s is small after wrapping: this cannot wrap again
	return fieldElement(s)
}

func fieldMul(a, b uint64) uint64 {
	hi, lo := bits.Mul64(a, b)
	return fieldReduce(0, hi, lo)
}

func newOuter2Cipher(key, nonce []byte) *outer2Cipher {
	c := &outer2Cipher{layers: outer2Layers}
	xof := sha3.NewSHAKE256()
	xof.Write([]byte("capsule-outer-cipher-v2\x00"))
	xof.Write(key)
	xof.Write(nonce)
	var b [8]byte
	next := func() uint64 {
		xof.Read(b[:])
		return binary.LittleEndian.Uint64(b[:])
	}
	nonZero := func(v uint64) uint64 {
		if v = fieldElement(v); v == 0 {
			return 1
		}
		return v
	}
	for l := 0; l < outer2Layers; l++ {
		field := l%2 == 1
		for i := 0; i < outer2Units; i++ {
			for j := i; j < outer2Units; j++ {
				v := next()
				switch {
				case field && i == j:
					v = nonZero(v)
				case field:
					v = fieldElement(v)
				case i == j:
					v |= 1
				}
				c.upper[l][i][j] = v
			}
		}
		for i := 1; i < outer2Units; i++ {
			for j := 0; j < i; j++ {
				v := next()
				if field {
					v = fieldElement(v)
				}
				c.lower[l][i][j] = v
			}
		}
		for i := 0; i < outer2Units; i++ {
			v := next()
			if field {
				v = fieldElement(v)
			}
			c.bias[l][i] = v
		}
	}
	for i := range c.base {
		c.base[i] = next()
	}
	for i := range c.spread {
		c.spread[i] = next() | 1
	}
	for i := range c.tagBase {
		c.tagBase[i] = next()
	}
	for i := range c.tagKeys {
		c.tagKeys[i] = nonZero(next())
	}
	return c
}

// network runs the layers over in and adds in to what comes out, which is
// what keeps anyone, key or no key, from running it backwards.
func (c *outer2Cipher) network(in *[outer2Units]uint64) [outer2Units]uint64 {
	x := *in
	var u [outer2Units]uint64
	for l := 0; l < c.layers; l++ {
		upper, lower, bias := &c.upper[l], &c.lower[l], &c.bias[l]
		if l%2 == 0 {
			for i := 0; i < outer2Units; i++ {
				var sum uint64
				for j := i; j < outer2Units; j++ {
					sum += upper[i][j] * x[j]
				}
				u[i] = sum
			}
			for i := 0; i < outer2Units; i++ {
				sum := u[i] + bias[i]
				for j := 0; j < i; j++ {
					sum += lower[i][j] * u[j]
				}
				x[i] = outerActivation(sum)
			}
			continue
		}
		for i := range x {
			x[i] = fieldElement(x[i])
		}
		for i := 0; i < outer2Units; i++ {
			var top, hi, lo, carry uint64
			for j := i; j < outer2Units; j++ {
				ph, pl := bits.Mul64(upper[i][j], x[j])
				lo, carry = bits.Add64(lo, pl, 0)
				hi, carry = bits.Add64(hi, ph, carry)
				top += carry
			}
			u[i] = fieldReduce(top, hi, lo)
		}
		for i := 0; i < outer2Units; i++ {
			var top, hi, carry uint64
			lo, carry := bits.Add64(u[i], bias[i], 0)
			hi = carry
			for j := 0; j < i; j++ {
				ph, pl := bits.Mul64(lower[i][j], u[j])
				lo, carry = bits.Add64(lo, pl, 0)
				hi, carry = bits.Add64(hi, ph, carry)
				top += carry
			}
			v := fieldReduce(top, hi, lo)
			x[i] = fieldMul(fieldMul(v, v), v) // the cube: a permutation, since 3 does not divide the prime less one
		}
	}
	for i := range x {
		x[i] += in[i]
	}
	return x
}

// block writes block n of the keystream.
func (c *outer2Cipher) block(n uint64, out *[outer2Block]byte) {
	var in [outer2Units]uint64
	for i := range in {
		in[i] = c.base[i] + n*c.spread[i]
	}
	x := c.network(&in)
	for i := range x {
		binary.LittleEndian.PutUint64(out[8*i:], x[i])
	}
}

// outer2Stream XORs the keystream onto whatever passes, by position.
type outer2Stream struct {
	c    *outer2Cipher
	pos  uint64
	pad  [outer2Block]byte
	have uint64 // the block the pad holds, plus one; 0 for none
}

func (s *outer2Stream) xor(p []byte) {
	for len(p) > 0 {
		n, at := s.pos/outer2Block, s.pos%outer2Block
		if s.have != n+1 {
			s.c.block(n, &s.pad)
			s.have = n + 1
		}
		take := min(uint64(len(p)), outer2Block-at)
		subtle.XORBytes(p[:take], p[:take], s.pad[at:at+take])
		p = p[take:]
		s.pos += take
	}
}

// outer2Hash is the tag in the making: four polynomials over the prime
// field, each in a secret point of its own, taken over the archive seven
// bytes at a time. Two archives agree in all four with a chance of about
// (their length in bytes / 2^67) to the fourth power.
type outer2Hash struct {
	c       *outer2Cipher
	sums    [outer2Hashes]uint64
	pending [7]byte
	held    int
	length  uint64
}

func (h *outer2Hash) limb(v uint64) {
	for k := range h.sums {
		s, carry := bits.Add64(h.sums[k], v, 0)
		h.sums[k] = fieldMul(s+59&-carry, h.c.tagKeys[k])
	}
}

func (h *outer2Hash) write(p []byte) {
	h.length += uint64(len(p))
	if h.held > 0 {
		n := copy(h.pending[h.held:], p)
		h.held += n
		p = p[n:]
		if h.held < 7 {
			return
		}
		h.limb(limb7(h.pending[:]))
		h.held = 0
	}
	for ; len(p) >= 7; p = p[7:] {
		h.limb(limb7(p))
	}
	h.held = copy(h.pending[:], p)
}

// limb7 reads seven bytes as a number and sets the bit above them, so that
// a short last limb can never be taken for a full one.
func limb7(p []byte) uint64 {
	return uint64(p[0]) | uint64(p[1])<<8 | uint64(p[2])<<16 | uint64(p[3])<<24 |
		uint64(p[4])<<32 | uint64(p[5])<<40 | uint64(p[6])<<48 | 1<<56
}

// tag closes the hash: what the polynomials came to, and the length, go
// through the network, and half of what comes out is the tag.
func (h *outer2Hash) tag() [outer2Tag]byte {
	sums := h.sums
	if h.held > 0 {
		var v uint64
		for i := 0; i < h.held; i++ {
			v |= uint64(h.pending[i]) << (8 * i)
		}
		v |= 1 << (8 * h.held)
		last := outer2Hash{c: h.c, sums: sums}
		last.limb(v)
		sums = last.sums
	}
	in := h.c.tagBase
	for k := range sums {
		in[k] += sums[k]
	}
	in[outer2Hashes] += h.length
	x := h.c.network(&in)
	var tag [outer2Tag]byte
	for i := 0; i < outer2Tag/8; i++ {
		binary.LittleEndian.PutUint64(tag[8*i:], x[i])
	}
	return tag
}

// outer2Writer writes what follows the mark of an archive: the nonce, the
// stream under the cipher, and on Close the tag over all of it, mark included.
type outer2Writer struct {
	s   outer2Stream
	h   outer2Hash
	w   io.Writer
	buf []byte
}

func newOuter2Writer(w io.Writer, key, nonce []byte, mark string) (*outer2Writer, error) {
	c := newOuter2Cipher(key, nonce)
	o := &outer2Writer{s: outer2Stream{c: c}, h: outer2Hash{c: c}, w: w}
	o.h.write([]byte(mark))
	o.h.write(nonce)
	_, err := w.Write(nonce)
	return o, err
}

func (o *outer2Writer) Write(p []byte) (int, error) {
	o.buf = append(o.buf[:0], p...) // the caller's bytes are not ours to change
	o.s.xor(o.buf)
	o.h.write(o.buf)
	if _, err := o.w.Write(o.buf); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (o *outer2Writer) Close() error {
	tag := o.h.tag()
	_, err := o.w.Write(tag[:])
	return err
}

// outer2Reader takes the cipher off again. The last bytes of the archive
// are the tag, so it always holds that many back; finish reads to the end
// and compares.
type outer2Reader struct {
	s       outer2Stream
	h       outer2Hash
	r       io.Reader
	buf     []byte
	scratch []byte
	eof     bool
}

func newOuter2Reader(r io.Reader, key []byte, mark string) (*outer2Reader, error) {
	nonce := make([]byte, outer2Nonce)
	if _, err := io.ReadFull(r, nonce); err != nil {
		return nil, errors.New("encrypted rootfs is cut short")
	}
	c := newOuter2Cipher(key, nonce)
	o := &outer2Reader{s: outer2Stream{c: c}, h: outer2Hash{c: c}, r: r, scratch: make([]byte, 64<<10)}
	o.h.write([]byte(mark))
	o.h.write(nonce)
	return o, nil
}

func (o *outer2Reader) Read(p []byte) (int, error) {
	for len(o.buf) <= outer2Tag && !o.eof {
		n, err := o.r.Read(o.scratch)
		o.buf = append(o.buf, o.scratch[:n]...)
		if err == io.EOF {
			o.eof = true
		} else if err != nil {
			return 0, err
		}
	}
	if len(o.buf) < outer2Tag {
		return 0, errors.New("encrypted rootfs is cut short")
	}
	n := copy(p, o.buf[:len(o.buf)-outer2Tag])
	if n == 0 {
		if len(p) == 0 {
			return 0, nil
		}
		return 0, io.EOF
	}
	o.h.write(p[:n])
	o.s.xor(p[:n])
	o.buf = o.buf[:copy(o.buf, o.buf[n:])]
	return n, nil
}

// finish is called when everything the archive holds has been read. It
// fails if there is more, or if the tag is not the one this key gives.
func (o *outer2Reader) finish() error {
	var one [1]byte
	if n, err := o.Read(one[:]); n != 0 {
		return errors.New("encrypted rootfs has more in it than it should")
	} else if err != io.EOF {
		return err
	}
	tag := o.h.tag()
	if subtle.ConstantTimeCompare(tag[:], o.buf) != 1 {
		return errors.New("encrypted rootfs was changed: the tag of capsule's own cipher does not match")
	}
	return nil
}

// outer2Keys makes, from a content key, the key AES gets and the key the
// outer cipher gets. Neither tells anything of the other: whoever takes the
// outer cipher apart, and its key with it, holds nothing of the AES key.
func outer2Keys(content []byte) (aesKey, outerKey []byte) {
	derive := func(label string, n int) []byte {
		key, err := hkdf.Key(sha512.New, content, nil, label, n)
		if err != nil {
			panic(err) // only for an impossible output length
		}
		return key
	}
	return derive("capsule-enc3-aes-v1", 32), derive("capsule-enc3-outer-v1", outer2Key)
}
