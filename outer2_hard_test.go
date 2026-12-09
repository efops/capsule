package main

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Section 8 of the specification: the words from P to 2^64 - 1 almost never
// reach a layer of the field by chance, so one vector puts them there.
func TestOuter2AroundThePrime(t *testing.T) {
	bias := [outer2Units]uint64{
		0x74e4183b4a8d6f78, 0xa0eb5e5c4a8d6f78, 0x6e89fbb54a8d6f78, 0x0000000000000000,
		0x0000000100000000, 0x48dcd21a4a8d6f78, 0x71b709f84a8d6f78, 0x0000003a00000000,
	}
	want := [outer2Units]uint64{
		0x6815837b22137910, 0xcbca70042f3f01c5, 0x941938508f5387d7, 0x1048ceb741ad4fc4,
		0x781ac6a21287a97f, 0xe0a672ae05051d9c, 0x01d5f9ca6f3d9edb, 0x7ad306d03fa72e62,
	}
	reach := [outer2Units]uint64{outer2Prime, outer2Prime + 1, 1<<64 - 1, 0, 1, outer2Prime - 1, outer2Prime + 29, 58}
	c := newOuter2Cipher(make([]byte, outer2Key), make([]byte, outer2Nonce))
	for i := 0; i < outer2Units; i++ {
		for j := 0; j < outer2Units; j++ {
			c.upper[0][i][j], c.lower[0][i][j] = 0, 0
		}
		c.upper[0][i][i] = 1
		if got := outerActivation(bias[i]); got != reach[i] {
			t.Fatalf("unit %d: the first layer gives %x, not %x", i, got, reach[i])
		}
	}
	c.bias[0] = bias
	var zeros [outer2Units]uint64
	if got := c.network(&zeros); got != want {
		t.Fatalf("got  %x\nwant %x", got, want)
	}
}

// Keys, nonces, lengths and numbers of layers drawn at random: the Go code,
// the Python reference and, where it is built, the Rust program give the
// same keystream, and the Go code and the reference the same tag. The
// three share no code. CAPSULE_FUZZ=n draws n cases in place of 12, from
// CAPSULE_FUZZ_SEED if that is set.
func TestOuter2ThreeImplementationsAgree(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not here")
	}
	program := "cipher/target/release/capsule-cipher"
	if _, err := os.Stat(program); err != nil {
		program = ""
		t.Log("cipher/target/release/capsule-cipher is not built: Go and Python only")
	}
	cases, seed := 12, int64(1)
	if n, err := strconv.Atoi(os.Getenv("CAPSULE_FUZZ")); err == nil && n > 0 {
		cases = n
	}
	if n, err := strconv.ParseInt(os.Getenv("CAPSULE_FUZZ_SEED"), 10, 64); err == nil {
		seed = n
	}
	run := func(name string, args ...string) []byte {
		out, err := exec.Command(name, args...).Output()
		if err != nil {
			t.Fatalf("%s %s: %v", name, strings.Join(args, " "), err)
		}
		raw, err := hex.DecodeString(strings.TrimSpace(string(out)))
		must(t, err)
		return raw
	}
	r := rand.New(rand.NewSource(seed))
	for n := 0; n < cases; n++ {
		key, nonce := make([]byte, outer2Key), make([]byte, outer2Nonce)
		r.Read(key)
		r.Read(nonce)
		switch n % 6 { // some keys and nonces that are not like the others
		case 1:
			key = bytes.Repeat([]byte{0xff}, outer2Key)
		case 2:
			nonce = make([]byte, outer2Nonce)
		}
		layers := 1 + r.Intn(outer2Layers)
		if n%3 == 0 {
			layers = outer2Layers
		}
		length := 1 + r.Intn(1500)
		what := fmt.Sprintf("case %d (seed %d): key %x nonce %x, %d bytes, %d layers", n, seed, key, nonce, length, layers)

		c := newOuter2Cipher(key, nonce)
		c.layers = layers
		stream := make([]byte, length)
		(&outer2Stream{c: c}).xor(stream)
		args := []string{"stream", hex.EncodeToString(key), hex.EncodeToString(nonce), strconv.Itoa(length), strconv.Itoa(layers)}
		if ref := run(python, append([]string{"docs/cipher/reference.py"}, args...)...); !bytes.Equal(ref, stream) {
			t.Fatalf("%s: the Go code and the reference give different keystream", what)
		}
		if program != "" {
			if rust := run(program, args...); !bytes.Equal(rust, stream) {
				t.Fatalf("%s: the Go code and the Rust program give different keystream", what)
			}
		}

		// The tag is defined for the whole network only. Written in pieces
		// of any size, it is the reference's over the whole.
		full := newOuter2Cipher(key, nonce)
		data := make([]byte, r.Intn(900))
		r.Read(data)
		h := outer2Hash{c: full}
		for rest := data; len(rest) > 0; {
			cut := 1 + r.Intn(len(rest))
			h.write(rest[:cut])
			rest = rest[cut:]
		}
		tag := h.tag()
		if ref := run(python, "docs/cipher/reference.py", "tag", hex.EncodeToString(key), hex.EncodeToString(nonce), hex.EncodeToString(data)); !bytes.Equal(ref, tag[:]) {
			t.Fatalf("%s: over %x the Go code and the reference give different tags", what, data)
		}
	}
}

// Does the time the network takes depend on what it works on? Networks
// whose weights and inputs are all zeros, all ones, or words around the
// prime are timed against networks of random words, turn and turn about.
// It is a measurement of this machine, noisy by nature, so it runs only
// when asked: CAPSULE_TIMING=1 go test -run TestOuter2Timing -v
func TestOuter2Timing(t *testing.T) {
	if os.Getenv("CAPSULE_TIMING") == "" {
		t.Skip("set CAPSULE_TIMING=1 to measure")
	}
	r := rand.New(rand.NewSource(7))
	filled := func(word func(field bool) uint64) (*outer2Cipher, [outer2Units]uint64) {
		c := &outer2Cipher{layers: outer2Layers}
		var in [outer2Units]uint64
		for l := 0; l < outer2Layers; l++ {
			for i := 0; i < outer2Units; i++ {
				for j := 0; j < outer2Units; j++ {
					c.upper[l][i][j], c.lower[l][i][j] = word(l%2 == 1), word(l%2 == 1)
				}
				c.bias[l][i] = word(l%2 == 1)
			}
		}
		for i := range in {
			in[i] = word(false)
		}
		return c, in
	}
	edges := []uint64{outer2Prime - 1, outer2Prime - 2, 0, 1, 58}
	classes := []struct {
		name string
		word func(field bool) uint64
	}{
		{"random", func(field bool) uint64 {
			if field {
				return fieldElement(r.Uint64())
			}
			return r.Uint64()
		}},
		{"zeros", func(bool) uint64 { return 0 }},
		{"ones", func(field bool) uint64 {
			if field {
				return outer2Prime - 1
			}
			return 1<<64 - 1
		}},
		{"around the prime", func(bool) uint64 { return edges[r.Intn(len(edges))] }},
		{"random again", func(field bool) uint64 {
			if field {
				return fieldElement(r.Uint64())
			}
			return r.Uint64()
		}},
	}
	const rounds, calls = 400, 2000
	ciphers := make([]*outer2Cipher, len(classes))
	inputs := make([][outer2Units]uint64, len(classes))
	times := make([][]float64, len(classes))
	for k, class := range classes {
		ciphers[k], inputs[k] = filled(class.word)
	}
	var sink uint64
	for round := 0; round < rounds; round++ {
		for _, k := range r.Perm(len(classes)) {
			c, in := ciphers[k], inputs[k]
			start := time.Now()
			for n := 0; n < calls; n++ {
				out := c.network(&in)
				sink += out[0]
			}
			times[k] = append(times[k], float64(time.Since(start).Nanoseconds())/calls)
		}
	}
	_ = sink
	// The slowest tenth of each is the machine doing something else.
	stats := func(v []float64) (mean, variance float64, n int) {
		v = append([]float64{}, v...)
		sort.Float64s(v)
		v = v[:len(v)*9/10]
		for _, x := range v {
			mean += x
		}
		mean /= float64(len(v))
		for _, x := range v {
			variance += (x - mean) * (x - mean)
		}
		return mean, variance / float64(len(v)-1), len(v)
	}
	m0, v0, n0 := stats(times[0])
	for k := 1; k < len(classes); k++ {
		m, v, n := stats(times[k])
		welch := (m - m0) / math.Sqrt(v/float64(n)+v0/float64(n0))
		t.Logf("%-17s %7.2f ns a call, random %7.2f: %+.2f%%, t = %+.1f", classes[k].name, m, m0, 100*(m-m0)/m0, welch)
		// One part in a hundred is far more than chance gives and far less
		// than a branch or a slow multiplication would.
		if math.Abs(m-m0)/m0 > 0.01 {
			t.Errorf("%s: the network takes %.2f%% longer or shorter than under random words", classes[k].name, 100*(m-m0)/m0)
		}
	}
}
