package main

import (
	"bytes"
	"crypto/mlkem"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.zx2c4.com/wireguard/wgctrl/wgtypes"
)

// The secrets of one tunnel, step after step, as its two ends work them out.
func TestTunnelSecretsFormAChain(t *testing.T) {
	t.Setenv("CAPSULE_DATA", t.TempDir())
	cards := t.TempDir()
	identity := func() *meshIdentity {
		key, err := wgtypes.GeneratePrivateKey()
		must(t, err)
		dk, err := mlkem.GenerateKey1024()
		must(t, err)
		return &meshIdentity{key: key, kem5: dk}
	}
	a, b := identity(), identity()
	pa, pb := a.key.PublicKey(), b.key.PublicKey()
	if bytes.Compare(pa[:], pb[:]) > 0 { // the end with the lower key makes the secrets
		a, b, pa, pb = b, a, pb, pa
	}
	maker, taker := &mesh{id: a, cards: cards}, &mesh{id: b, cards: cards}
	// Another length of epoch gives another epoch: a step.
	step := func(ticks string) (wgtypes.Key, wgtypes.Key) {
		t.Helper()
		t.Setenv("CAPSULE_PSK_TICKS", ticks)
		made, _ := maker.preshared(pb, b.kemKey())
		took, _ := taker.preshared(pa, a.kemKey())
		return *made, *took
	}
	published := func() (string, pskFile) {
		t.Helper()
		files, _ := filepath.Glob(filepath.Join(cards, "*.psk"))
		if len(files) != 1 {
			t.Fatalf("want one published secret, have %v", files)
		}
		raw, err := os.ReadFile(files[0])
		must(t, err)
		var f pskFile
		must(t, json.Unmarshal(raw, &f))
		return files[0], f
	}
	kept := func() string {
		files, _ := filepath.Glob(filepath.Join(dataDir(), "psk", "*.taken"))
		if len(files) != 1 {
			t.Fatalf("the taker keeps %v", files)
		}
		raw, _ := os.ReadFile(files[0])
		return string(raw)
	}
	var none wgtypes.Key

	first, got := step("7")
	if first != got || first == none {
		t.Fatal("the two ends do not agree on the first secret")
	}
	path, f := published()
	if f.Prev != "" || maker.psks[pb].Links != 0 {
		t.Fatal("the first secret claims to continue a chain")
	}
	var said pskChain
	raw, err := os.ReadFile(path + ".chain")
	must(t, err)
	must(t, json.Unmarshal(raw, &said))
	if said.Have != chainID(first) || said.Next == "" || strings.Contains(string(raw), taker.psks[pa].Next) {
		t.Fatalf("the taker did not publish what the next step needs, or published its one-time secret: %s", raw)
	}
	before := taker.psks[pa].Next

	second, got := step("11")
	_, f = published()
	if second != got || second == first || f.Prev != chainID(first) || f.CT2 == "" || maker.psks[pb].Links != 1 || taker.psks[pa].Links != 1 {
		t.Fatalf("the second secret does not continue from the first (links %d and %d)", maker.psks[pb].Links, taker.psks[pa].Links)
	}
	if now := kept(); strings.Contains(now, before) || strings.Contains(now, b64.EncodeToString(first[:])) {
		t.Fatal("the taker still keeps the one-time key it used, or the key before")
	}
	makerKept, _ := filepath.Glob(filepath.Join(dataDir(), "psk", "*.psk"))
	if raw, _ := os.ReadFile(makerKept[0]); strings.Contains(string(raw), b64.EncodeToString(first[:])) {
		t.Fatal("the maker still keeps the key before")
	}

	// The key cannot be worked out from this step alone: an end with the
	// taker's lasting key but nothing kept cannot follow. It says so, and
	// the maker begins a new chain.
	held := kept()
	files, _ := filepath.Glob(filepath.Join(dataDir(), "psk", "*.taken"))
	must(t, os.Remove(files[0]))
	amnesiac := &mesh{id: b, cards: cards}
	if k, _ := amnesiac.preshared(pa, a.kemKey()); *k != none {
		t.Fatal("an end that kept nothing worked out a chained secret")
	}
	raw, _ = os.ReadFile(path + ".chain")
	if !strings.Contains(string(raw), `"lost"`) {
		t.Fatalf("an end that could not follow did not say so: %s", raw)
	}
	again, _ := maker.preshared(pb, b.kemKey())
	_, f = published()
	if *again == second || f.Prev != "" || maker.psks[pb].Links != 0 {
		t.Fatal("the maker did not begin a new chain for an end that lost the old one")
	}
	if k, _ := amnesiac.preshared(pa, a.kemKey()); *k != *again {
		t.Fatal("the two ends do not agree on the new chain's first secret")
	}
	_ = held

	// A restart: what was kept is enough to go on with the same secret, and to continue the chain.
	restarted := &mesh{id: b, cards: cards}
	if k, _ := restarted.preshared(pa, a.kemKey()); *k != *again {
		t.Fatal("after a restart the taker holds another secret")
	}
	taker = restarted
	third, got := step("13")
	if third != got || maker.psks[pb].Links != 1 {
		t.Fatal("the chain did not continue after a restart")
	}
	fourth, got := step("17")
	if fourth != got || maker.psks[pb].Links != 2 || fourth == third {
		t.Fatal("the chain did not go on")
	}

	// An end from before 0.9.0 publishes nothing beside the secret: for it each secret stands alone, as it did.
	must(t, os.Remove(path+".chain"))
	t.Setenv("CAPSULE_PSK_TICKS", "19")
	alone, _ := maker.preshared(pb, b.kemKey())
	_, f = published()
	if f.Prev != "" || f.CT2 != "" || maker.psks[pb].Links != 0 {
		t.Fatal("a secret was chained for an end that did not ask for it")
	}
	if k, _ := taker.preshared(pa, a.kemKey()); *k != *alone {
		t.Fatal("the two ends do not agree on a secret that stands alone")
	}
}
