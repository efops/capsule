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

// A host with a mesh secret makes no tunnel without it.
func TestMeshSecretIsAThirdWall(t *testing.T) {
	t.Setenv("CAPSULE_DATA", t.TempDir())
	withWall, without, other := t.TempDir(), t.TempDir(), t.TempDir()
	must(t, os.WriteFile(filepath.Join(withWall, "mesh.secret"), []byte(b64.EncodeToString(bytes.Repeat([]byte{1}, 32))+"\n"), 0o600))
	must(t, os.WriteFile(filepath.Join(other, "mesh.secret"), []byte(b64.EncodeToString(bytes.Repeat([]byte{2}, 32))), 0o600))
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
	if bytes.Compare(pa[:], pb[:]) > 0 {
		a, b, pa, pb = b, a, pb, pa
	}
	var none wgtypes.Key
	// Each end is asked under its own settings folder; a new pair of ends each time, so nothing is remembered.
	ends := func(makerConf, takerConf, ticks string, kem bool) (wgtypes.Key, wgtypes.Key) {
		t.Helper()
		t.Setenv("CAPSULE_PSK_TICKS", ticks)
		theirs := ""
		if kem {
			theirs = b.kemKey()
		}
		t.Setenv("CAPSULE_CONFIG", makerConf)
		made, _ := (&mesh{id: a, cards: cards}).preshared(pb, theirs)
		t.Setenv("CAPSULE_CONFIG", takerConf)
		took, _ := (&mesh{id: b, cards: cards}).preshared(pa, a.kemKey())
		return *made, *took
	}
	plain, got := ends(without, without, "7", true)
	if plain != got || plain == none {
		t.Fatal("without a mesh secret the two ends do not agree, as they did")
	}
	walled, got := ends(withWall, withWall, "11", true)
	if walled != got || walled == none {
		t.Fatal("two ends holding the mesh secret do not agree")
	}
	files, _ := filepath.Glob(filepath.Join(cards, "*.psk"))
	raw, _ := os.ReadFile(files[0])
	if !strings.Contains(string(raw), `"wall"`) || strings.Contains(string(raw), b64.EncodeToString(bytes.Repeat([]byte{1}, 32))) {
		t.Fatalf("the published secret does not name the mesh secret, or gives it away: %s", raw)
	}
	for name, c := range map[string][2]string{
		"the maker has it and the taker does not": {withWall, without},
		"the taker has it and the maker does not": {without, withWall},
		"each has another":                        {withWall, other},
	} {
		made, took := ends(c[0], c[1], "13", true)
		if made == took {
			t.Errorf("%s: the two ends still arrive at one secret", name)
		}
		if (c[0] != without && made == none) || (c[1] != without && took == none) {
			t.Errorf("%s: an end holding a mesh secret would talk without any secret", name)
		}
	}
	// A peer whose card has no ML-KEM key: with the mesh secret on both ends there is still a secret, the same on both.
	for _, f := range files {
		os.Remove(f)
	}
	t.Setenv("CAPSULE_CONFIG", withWall)
	made, _ := (&mesh{id: a, cards: cards}).preshared(pb, "")
	took, _ := (&mesh{id: b, cards: cards}).preshared(pa, "")
	if *made != *took || *made == none {
		t.Fatal("without ML-KEM keys, two ends holding the mesh secret do not agree on it alone")
	}
	t.Setenv("CAPSULE_CONFIG", without)
	if bare, _ := (&mesh{id: b, cards: cards}).preshared(pa, ""); *bare != none {
		t.Fatal("an end without a mesh secret made one up")
	}
}
