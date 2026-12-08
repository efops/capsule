// An attack on capsule's own cipher cut down to its first layer.
//
//	go run ./docs/cipher/attacks/layers-01 [docs/cipher/challenge/layers-01.txt]
//	go run ./docs/cipher/attacks/layers-01 -self
//
// From the known blocks of the challenge it works out what makes every later
// block and prints the next 4096 bytes, which is the challenge's question.
// It needs the key for nothing. docs/cipher/ATTACKS.md explains it; the
// comments here follow that page.
package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/bits"
	"math/rand"
	"os"
	"sort"
	"strings"
	"sync"
)

// bend is the activation of an even layer: section 4.2 of the specification.
func bend(v uint64) uint64 {
	t := v * (2*v + 1)
	t = bits.RotateLeft64(t, 32)
	return t ^ t>>29
}

// With one layer the eight units never meet. The layer's matrix is applied
// to base + n*spread, a line, so what goes into the bend of a unit is a
// line too, c + n*d, and the unit's word of block n is
//
//	out(n) = bend(c + n*d) + b + n*s        (mod 2^64)
//
// Four unknown words. v*(2v+1) along a line is a quadratic in n,
//
//	w(n) = 2d^2 n^2 + d(4c+1) n + c(2c+1)   (mod 2^64)
//
// and the bend puts the low half of w in the high half of its result and
// the high half of w, XORed with the low half shifted, in the low half.
type unit struct{ c, d, b, s uint64 }

func (u unit) word(n uint64) uint64 { return bend(u.c+n*u.d) + u.b + n*u.s }

const samples = 8 // how many blocks the lifting looks at

// slopes gives the candidates for d modulo 2^30. The high 29 bits of a
// word are bits 3..31 of w plus bits of the line b + n*s. A second
// difference over n removes the line and leaves that of a quadratic, which
// is the constant 4d^2, known up to what the bits below carry in.
func slopes(out []uint64) []uint32 {
	var found []uint32
	first := uint32((out[2]-2*out[1]+out[0])>>35) * 8
	for delta := int64(-64); delta <= 64; delta++ {
		v := first + uint32(delta)
		if v%4 != 0 {
			continue
		}
		fits := true
		for n := 0; n+2 < len(out) && fits; n++ {
			s8 := uint32((out[n+2]-2*out[n+1]+out[n])>>35) * 8
			if diff := int32(v - s8); diff < -22 || diff > 30 {
				fits = false
			}
		}
		if !fits {
			continue
		}
		// d^2 = v/4 modulo 2^30: its square roots, a bit at a time.
		target := v / 4
		roots := []uint32{0}
		for k := uint(1); k <= 30 && len(roots) > 0 && len(roots) <= 1<<14; k++ {
			mask := uint32(1)<<k - 1
			var next []uint32
			for _, x := range roots {
				for _, bit := range []uint32{0, 1 << (k - 1)} {
					if y := x | bit; (y*y-target)&mask == 0 {
						next = append(next, y)
					}
				}
			}
			roots = next
		}
		found = append(found, roots...)
	}
	return found
}

// carries lists what the low halves of the quadratic can carry into its
// high halves over the first blocks: floor((A n^2 + B n + C) / 2^32) for
// every B and C. The lifting below needs only this, not B and C. B is
// walked in steps; a pattern that lives between two steps is missed, and
// the caller tries again with a finer step.
func carries(a uint32, step uint64) [][samples]uint8 {
	seen := map[[samples]uint8]bool{}
	var list [][samples]uint8
	for b := uint64(0); b < 1<<32; b += step {
		var whole [samples]uint8
		var rest [samples]uint64
		var at []uint64
		for n := uint64(0); n < samples; n++ {
			r := uint64(a)*n*n + b*n
			whole[n], rest[n] = uint8(r>>32), r&0xffffffff
			at = append(at, 1<<32-rest[n]) // C from here on carries one more
		}
		sort.Slice(at, func(i, j int) bool { return at[i] < at[j] })
		for i := -1; i < len(at); i++ {
			c := uint64(0)
			if i >= 0 {
				c = at[i]
			}
			if c >= 1<<32 {
				continue
			}
			var p [samples]uint8
			for n := range p {
				p[n] = whole[n] + uint8((rest[n]+c)>>32)
			}
			if !seen[p] {
				seen[p] = true
				list = append(list, p)
			}
		}
	}
	return list
}

// A lifter finds, for one candidate slope and one pattern of carries, the
// low halves: c modulo 2^29 and the quadratic Q that the high halves of the
// coefficients make, so that the high half of w(n) is Q(n) + carry(n).
//
// The low half of a word is, exactly and modulo 2^32,
//
//	lo(n) = a(n) + b + n*s,   a(n) = H(n) ^ ((H(n) >> 29) | (L(n) << 3))
//
// with H and L the halves of w(n). Blocks 0 and 1 give b and s in terms of
// a(0) and a(1), so for every other n
//
//	a(n) = K(n) + (1-n)*a(0) + n*a(1),   K(n) = lo(n) - lo(0) - n*(lo(1) - lo(0))
//
// Bit j of a(n), for j of 3 and more, is bit j of H(n) XOR bit j-3 of L(n):
// it needs Q, a(0) and a(1) up to bit j and c up to bit j-3. So the bits are
// guessed from the lowest up, and a guess is kept only while every block
// agrees. The lowest three bits of a(n) hold the top of H(n), which is not
// known until the end: a(0) and a(1) are guessed there and the others are
// not compared.
type lifter struct {
	k     [samples]uint32 // K(n)
	carry [samples]uint8
	d     uint32 // modulo 2^29
	found func(c29, qa, qb, qc, a0, a1 uint32) bool
}

func (l *lifter) clean(n uint32, c, qa, qb, qc uint32) uint32 {
	h := qa*n*n + qb*n + qc + uint32(l.carry[n])
	v := c + n*l.d
	return h ^ (v*(2*v+1))<<3
}

// level sets bit j of Q (and bit j-3 of c) every way and goes on with those that fit.
func (l *lifter) level(j uint, c, qa, qb, qc, low0, low1 uint32) bool {
	if j == 32 {
		return l.found(c, qa, qb, qc, low0, low1)
	}
	mask := uint32(1)<<(j+1) - 1
	if j == 31 {
		mask = 0xffffffff
	}
	cbits := []uint32{0}
	if j >= 3 {
		cbits = []uint32{0, 1 << (j - 3)}
	}
	for q := uint32(0); q < 8; q++ {
		na, nb, nc := qa|(q&1)<<j, qb|(q>>1&1)<<j, qc|(q>>2&1)<<j
		for _, cb := range cbits {
			nw := c | cb
			if j >= 3 {
				a0 := l.clean(0, nw, na, nb, nc)&^7 | low0
				a1 := l.clean(1, nw, na, nb, nc)&^7 | low1
				fits := true
				for n := uint32(2); n < samples; n++ {
					want := l.k[n] + (1-n)*a0 + n*a1
					if (want^l.clean(n, nw, na, nb, nc))&mask>>3 != 0 {
						fits = false
						break
					}
				}
				if !fits {
					continue
				}
			}
			if l.level(j+1, nw, na, nb, nc, low0, low1) {
				return true
			}
		}
	}
	return false
}

// solve finds c, d, b and s of one unit from its word in each known block.
func solve(out []uint64) (unit, bool) {
	var k [samples]uint32
	lo := func(n int) uint32 { return uint32(out[n]) }
	for n := uint32(0); n < samples; n++ {
		k[n] = lo(int(n)) - lo(0) - n*(lo(1)-lo(0))
	}
	for step := uint64(1 << 20); step >= 1<<14; step >>= 2 {
		for _, d30 := range slopes(out) {
			a := 2 * d30 * d30
			for _, pattern := range carries(a, step) {
				var answer unit
				l := &lifter{k: k, carry: pattern, d: d30 & (1<<29 - 1)}
				l.found = func(c29, qa, qb, qc, low0, low1 uint32) bool {
					u, ok := finish(out, d30, c29, qa, qb, qc)
					if ok {
						answer = u
					}
					return ok
				}
				for low := uint32(0); low < 64; low++ {
					if l.level(0, 0, 0, 0, 0, low&7, low>>3) {
						return answer, true
					}
				}
			}
		}
	}
	return unit{}, false
}

// finish takes what the lifting found to the whole of c and d. The top
// bits of their low halves are tried every way; each way fixes the carries
// for every block, and so the high half of w(n) for every block, from which
// the high halves of c and d follow a bit at a time: bit k of w depends on
// the bits of c and d up to k and no further.
func finish(out []uint64, d30, c29, qa, qb, qc uint32) (unit, bool) {
	blocks := uint64(len(out))
	for top := uint32(0); top < 32; top++ {
		dlo := uint64(d30 | (top&3)<<30)
		clo := uint64(c29 | (top>>2)<<29)
		ra, rb, rc := (2*dlo*dlo)&0xffffffff, (dlo*(4*clo+1))&0xffffffff, (clo*(2*clo+1))&0xffffffff
		high := make([]uint32, blocks)
		for n := uint64(0); n < blocks; n++ {
			m := uint32(n)
			high[n] = qa*m*m + qb*m + qc + uint32((ra*n*n+rb*n+rc)>>32)
		}
		type pair struct{ c, d uint64 }
		list := []pair{{clo, dlo}}
		for k := uint(33); k <= 64 && len(list) > 0; k++ {
			var next []pair
			for _, p := range list {
				for extra := uint64(0); extra < 4; extra++ {
					c, d := p.c|(extra&1)<<(k-1), p.d|(extra>>1)<<(k-1)
					fits := true
					for n := uint64(0); n < blocks; n++ {
						v := c + n*d
						if (v*(2*v+1))>>(k-1)&1 != uint64(high[n]>>(k-33)&1) {
							fits = false
							break
						}
					}
					if fits {
						next = append(next, pair{c, d})
					}
				}
			}
			list = next
		}
		for _, p := range list {
			u := unit{c: p.c, d: p.d}
			u.b = out[0] - bend(u.c)
			u.s = out[1] - bend(u.c+u.d) - u.b
			whole := true
			for n := uint64(0); n < blocks; n++ {
				if u.word(n) != out[n] {
					whole = false
					break
				}
			}
			if whole {
				return u, true
			}
		}
	}
	return unit{}, false
}

// attack solves the eight units, each on a processor of its own.
func attack(words [8][]uint64) ([8]unit, bool) {
	var units [8]unit
	var ok [8]bool
	var wg sync.WaitGroup
	for i := range words {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			units[i], ok[i] = solve(words[i])
			if ok[i] {
				fmt.Fprintf(os.Stderr, "unit %d: c=%016x d=%016x b=%016x s=%016x\n", i, units[i].c, units[i].d, units[i].b, units[i].s)
			} else {
				fmt.Fprintf(os.Stderr, "unit %d: not solved\n", i)
			}
		}(i)
	}
	wg.Wait()
	for _, good := range ok {
		if !good {
			return units, false
		}
	}
	return units, true
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "-self" {
		// Units drawn here, solved, and compared: the attack against an answer that is known.
		r := rand.New(rand.NewSource(1))
		var truth [8]unit
		var words [8][]uint64
		for i := range truth {
			truth[i] = unit{r.Uint64(), r.Uint64(), r.Uint64(), r.Uint64() | 1}
			for n := uint64(0); n < 512; n++ {
				words[i] = append(words[i], truth[i].word(n))
			}
		}
		got, ok := attack(words)
		for i := range got {
			for n := uint64(512); n < 576; n++ {
				ok = ok && got[i].word(n) == truth[i].word(n)
			}
		}
		if !ok {
			fmt.Println("the attack did not find units that were drawn here")
			os.Exit(1)
		}
		fmt.Println("ok: eight units drawn here were found, and give the same later blocks")
		return
	}
	path := "docs/cipher/challenge/layers-01.txt"
	if len(os.Args) == 2 {
		path = os.Args[1]
	}
	file, err := os.Open(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	fields := map[string]string{}
	scan := bufio.NewScanner(file)
	scan.Buffer(make([]byte, 1<<20), 1<<20)
	for scan.Scan() {
		if line := strings.TrimSpace(scan.Text()); line != "" && !strings.HasPrefix(line, "#") {
			name, value, _ := strings.Cut(line, " ")
			fields[name] = strings.TrimSpace(value)
		}
	}
	if fields["layers"] != "1" {
		fmt.Fprintln(os.Stderr, "this attack is for the cipher with one layer")
		os.Exit(2)
	}
	known, err := hex.DecodeString(fields["known"])
	if err != nil || len(known) < 64*16 {
		fmt.Fprintln(os.Stderr, "the file's known blocks cannot be read")
		os.Exit(2)
	}
	blocks := len(known) / 64
	var words [8][]uint64
	for n := 0; n < blocks; n++ {
		for i := range words {
			words[i] = append(words[i], binary.LittleEndian.Uint64(known[64*n+8*i:]))
		}
	}
	units, ok := attack(words)
	if !ok {
		fmt.Fprintln(os.Stderr, "NOT solved")
		os.Exit(1)
	}
	var answer []byte
	for n := uint64(blocks); n < uint64(blocks)+64; n++ {
		for _, u := range units {
			answer = binary.LittleEndian.AppendUint64(answer, u.word(n))
		}
	}
	if sum := sha256.Sum256(answer); hex.EncodeToString(sum[:]) != fields["next"] {
		fmt.Fprintln(os.Stderr, "NOT solved: the next 4096 bytes do not have the SHA-256 in the file")
		os.Exit(1)
	}
	fmt.Fprintln(os.Stderr, "solved: the SHA-256 of the next 4096 bytes is the one in the file")
	fmt.Println(hex.EncodeToString(answer))
}
