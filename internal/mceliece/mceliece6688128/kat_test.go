package mceliece6688128

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"testing"

	"legacychain/capsule/internal/mceliece/nist"
)

// The known-answer test of the NIST submission: ten key pairs, ciphertexts
// and shared secrets made from the reference generator's seeds, written out
// in the submission's own format. The hash is that of the file the reference
// implementation in C writes.
func TestKnownAnswers(t *testing.T) {
	const want = "3f926328959729c61a11b11ab6326246a42d9b3e76943bba2625342ea33723e2"
	scheme := Scheme()
	var seed [48]byte
	kseed := make([]byte, scheme.SeedSize())
	for i := range seed {
		seed[i] = byte(i)
	}
	f := sha256.New()
	g := nist.NewDRBG(&seed)
	fmt.Fprintf(f, "# kem/%s\n\n", scheme.Name())
	for i := 0; i < 10; i++ {
		g.Fill(seed[:])
		fmt.Fprintf(f, "count = %d\nseed = %X\n", i, seed)
		g2 := nist.NewDRBG(&seed)
		g2.Fill(kseed)
		pk, sk := scheme.DeriveKeyPair(kseed)
		ppk, _ := pk.MarshalBinary()
		psk, _ := sk.MarshalBinary()
		ct, ss, err := scheme.EncapsulateDeterministically(pk, seed[:])
		if err != nil {
			t.Fatal(err)
		}
		ss2, err := scheme.Decapsulate(sk, ct)
		if err != nil || !bytes.Equal(ss, ss2) {
			t.Fatalf("count %d: the two sides hold different secrets (%v)", i, err)
		}
		fmt.Fprintf(f, "pk = %X\nsk = %X\nct = %X\nss = %X\n\n", ppk, psk, ct, ss)
	}
	if got := fmt.Sprintf("%x", f.Sum(nil)); got != want {
		t.Fatalf("known answers: %s, want %s", got, want)
	}
}

// A ciphertext that was changed gives another secret, never the right one and never an error to learn from.
func TestChangedCiphertext(t *testing.T) {
	scheme := Scheme()
	pk, sk := scheme.DeriveKeyPair(bytes.Repeat([]byte{7}, scheme.SeedSize()))
	ct, ss, err := scheme.Encapsulate(pk)
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range []int{0, len(ct) / 2, len(ct) - 1} {
		changed := append([]byte{}, ct...)
		changed[at] ^= 1
		got, err := scheme.Decapsulate(sk, changed)
		if err != nil || bytes.Equal(got, ss) {
			t.Fatalf("a ciphertext changed at byte %d: secret equal %v, error %v", at, bytes.Equal(got, ss), err)
		}
	}
	_, other := scheme.DeriveKeyPair(bytes.Repeat([]byte{8}, scheme.SeedSize()))
	if got, _ := scheme.Decapsulate(other, ct); bytes.Equal(got, ss) {
		t.Fatal("another key opened it")
	}
}

// The same first vector, written the way PQClean's test writes it, against
// the hash PQClean publishes for its own C implementation of this parameter
// set (crypto_kem/mceliece6688128/META.yml, nistkat-sha256). That project
// and this code have no line in common.
func TestKnownAnswerOfAnotherImplementation(t *testing.T) {
	const want = "4c825bf86378d76b197caca6f957942c0cc98b50ce4a6b26cad6efa25d1d20c6"
	scheme := Scheme()
	var seed [48]byte
	for i := range seed {
		seed[i] = byte(i)
	}
	first := nist.NewDRBG(&seed)
	first.Fill(seed[:])
	kseed := make([]byte, scheme.SeedSize())
	second := nist.NewDRBG(&seed)
	second.Fill(kseed)
	pk, sk := scheme.DeriveKeyPair(kseed)
	ppk, _ := pk.MarshalBinary()
	psk, _ := sk.MarshalBinary()
	ct, ss, err := scheme.EncapsulateDeterministically(pk, seed[:])
	if err != nil {
		t.Fatal(err)
	}
	f := sha256.New()
	fmt.Fprintf(f, "count = 0\nseed = %X\npk = %X\nsk = %X\nct = %X\nss = %X\n", seed, ppk, psk, ct, ss)
	if got := fmt.Sprintf("%x", f.Sum(nil)); got != want {
		t.Fatalf("PQClean's known answer: %s, want %s", got, want)
	}
}
