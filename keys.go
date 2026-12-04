package main

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/mlkem"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha3"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	"github.com/cloudflare/circl/sign/mldsa/mldsa87"
	"github.com/cloudflare/circl/sign/slhdsa"

	"legacychain/capsule/internal/mceliece/mceliece6688128"
)

// Every signature here is two signatures over the same message, Ed25519 and
// ML-DSA, and both must verify. Every key wrap combines two key exchanges,
// X25519 and ML-KEM, and both shared secrets feed the wrapping key. An
// attacker has to break the classical scheme and the post-quantum one, so
// capsules stay safe if a large quantum computer breaks the first, or if a
// flaw is found in the newer second.
//
// The post-quantum half comes at two levels. Keys made now are level 5, the
// strongest the standards define: ML-DSA-87 and ML-KEM-1024. Keys made before
// 0.8.0 are level 3, ML-DSA-65 and ML-KEM-768, and go on working. A key's
// level is told by its length, and whatever is made with a key is of that
// key's level; nothing is ever checked or opened at a level other than the
// key's own.
//
// Level 7 is level 5 with a third wall that shares no mathematics with the
// other two, for whoever does not want to rest on lattices alone. A level 7
// signature carries a third signature, SLH-DSA-SHA2-256f, which needs
// nothing but a hash function to hold. A key wrap for a level 7 host mixes in
// a secret the sealer and the host share, handed over once by a way they
// trust: no public-key scheme is involved, so it holds whatever becomes of
// them. Level 7 is asked for; it costs 50 KB a signature.
//
// Hybrid public keys are 2 to 3 KB, too long to list in a manifest, so keys
// are named by id, the SHA-256 of the public key. Wherever a key is used, the
// full key travels with it and is checked against the id.

const (
	sigContext = "capsule"
	level3     = 3
	level5     = 5
	level7     = 7
	level9     = 9

	slhParams  = slhdsa.SHA2_256f
	slhPubSize = 64
	slhSigSize = 49856
	sharedSize = 32 // a level 7 host's shared secret, on a host made before 0.15.0
	// A host of level 7 or 9 made by 0.15.0 or later has a secret of 512
	// bits, and everything on the way from it to a capsule's content key is
	// as wide: the secret it shares, the key that wraps, the wrap itself.
	wideSize = 64
)

// signLevel tells a signing key's level from its length, or 0 if it is not one.
func signLevel(rawPub []byte) int {
	switch len(rawPub) {
	case ed25519.PublicKeySize + mldsa65.PublicKeySize:
		return level3
	case ed25519.PublicKeySize + mldsa87.PublicKeySize:
		return level5
	case ed25519.PublicKeySize + mldsa87.PublicKeySize + slhPubSize:
		return level7
	}
	return 0
}

// kemLevel tells a host encryption key's level from its length, or 0 if it is not one.
func kemLevel(rawPub []byte) int {
	switch len(rawPub) {
	case 32 + mlkem.EncapsulationKeySize768:
		return level3
	case 32 + mlkem.EncapsulationKeySize1024:
		return level5
	case 32 + mlkem.EncapsulationKeySize1024 + 1:
		// A level 7 host's key is a level 5 key marked as one: whoever wraps
		// for it must also mix in the secret they share.
		if rawPub[len(rawPub)-1] == level7 {
			return level7
		}
	case 32 + mlkem.EncapsulationKeySize1024 + sha256.Size + 1:
		// A level 9 host's key ends in the hash of its Classic McEliece key,
		// which is a megabyte and travels apart from it, in its host file.
		if rawPub[len(rawPub)-1] == level9 {
			return level9
		}
	}
	return 0
}

func levelName(level int) string {
	switch level {
	case level3:
		return "3 (ML-KEM-768 and ML-DSA-65, with X25519 and Ed25519)"
	case level7:
		return "7 (ML-KEM-1024 and a shared secret; ML-DSA-87 and SLH-DSA-SHA2-256f; with X25519 and Ed25519)"
	case level9:
		return "9 (ML-KEM-1024, Classic McEliece 6688128 and a shared secret; ML-DSA-87 and SLH-DSA-SHA2-256f; with X25519 and Ed25519)"
	}
	return "5 (ML-KEM-1024 and ML-DSA-87, with X25519 and Ed25519)"
}

// validLevel reports whether signing keys can be made at this level.
func validLevel(level int) bool { return level == level5 || level == level7 }

// wantedLevel is the level new hosts get: 5, or what CAPSULE_LEVEL asks
// for. Level 9 is a host's level; what it signs with is a level 7 key.
func wantedLevel() (int, error) {
	v := os.Getenv("CAPSULE_LEVEL")
	if v == "" {
		return level5, nil
	}
	if n, err := strconv.Atoi(v); err == nil && (validLevel(n) || n == level9) {
		return n, nil
	}
	return 0, fmt.Errorf("CAPSULE_LEVEL is %q: keys are made at level 5 or 7, hosts at 5, 7 or 9", v)
}

func derive(seed []byte, label string, size int) []byte {
	key, err := hkdf.Key(sha256.New, seed, nil, label, size)
	if err != nil {
		panic(err) // only for an impossible output length
	}
	return key
}

func hashID(label string, data []byte) string {
	sum := sha256.Sum256(append([]byte(label+"\x00"), data...))
	return b64.EncodeToString(sum[:])
}

// isID reports whether s has the form of a key id.
func isID(s string) bool {
	raw, err := b64.DecodeString(s)
	return err == nil && len(raw) == sha256.Size
}

// signer is a hybrid signing key, expanded from one 32-byte seed.
type signer struct {
	level int
	ed    ed25519.PrivateKey
	pq3   *mldsa65.PrivateKey // one of these two, by level
	pq5   *mldsa87.PrivateKey
	slh   *slhdsa.PrivateKey // level 7 only
	pub   string             // base64 of the Ed25519 public key followed by the ML-DSA one, and at level 7 the SLH-DSA one
}

// newSigner expands a seed into a key of the highest level.
func newSigner(seed []byte) *signer { return newSignerAt(seed, level5) }

func newSignerAt(seed []byte, level int) *signer {
	if level == level3 {
		ed := ed25519.NewKeyFromSeed(derive(seed, "capsule-sign-ed25519-v1", ed25519.SeedSize))
		var pqSeed [mldsa65.SeedSize]byte
		copy(pqSeed[:], derive(seed, "capsule-sign-mldsa65-v1", mldsa65.SeedSize))
		pqPub, pq := mldsa65.NewKeyFromSeed(&pqSeed)
		pub := append(append([]byte{}, ed.Public().(ed25519.PublicKey)...), pqPub.Bytes()...)
		return &signer{level: level3, ed: ed, pq3: pq, pub: b64.EncodeToString(pub)}
	}
	// Other labels at each level, so one seed never gives two keys that share a part.
	tag := "capsule-sign5-"
	if level == level7 {
		tag = "capsule-sign7-"
	}
	ed := ed25519.NewKeyFromSeed(derive(seed, tag+"ed25519-v1", ed25519.SeedSize))
	var pqSeed [mldsa87.SeedSize]byte
	copy(pqSeed[:], derive(seed, tag+"mldsa87-v1", mldsa87.SeedSize))
	pqPub, pq := mldsa87.NewKeyFromSeed(&pqSeed)
	pub := append(append([]byte{}, ed.Public().(ed25519.PublicKey)...), pqPub.Bytes()...)
	if level != level7 {
		return &signer{level: level5, ed: ed, pq5: pq, pub: b64.EncodeToString(pub)}
	}
	// SLH-DSA key generation reads three values of 32 bytes: here they come from the seed.
	slhPub, slh, err := slhdsa.GenerateKey(bytes.NewReader(derive(seed, tag+"slhdsa-v1", 96)), slhParams)
	if err != nil {
		panic(err) // the reader holds exactly what is read
	}
	rawSLH, err := slhPub.MarshalBinary()
	if err != nil || len(rawSLH) != slhPubSize {
		panic("SLH-DSA public key of an unexpected size")
	}
	return &signer{level: level7, ed: ed, pq5: pq, slh: &slh, pub: b64.EncodeToString(append(pub, rawSLH...))}
}

// A private key file holds the seed. One made before 0.8.0 is the seed alone
// and is a level 3 key; a level 5 key says so in front.
func encodeSeed(seed []byte, level int) string {
	if level == level3 {
		return b64.EncodeToString(seed)
	}
	return strconv.Itoa(level) + ":" + b64.EncodeToString(seed)
}

// decodeSeed reads what encodeSeed wrote.
func decodeSeed(text string) ([]byte, int, bool) {
	text = strings.TrimSpace(text)
	level := level3
	if rest, ok := strings.CutPrefix(text, "5:"); ok {
		text, level = rest, level5
	} else if rest, ok := strings.CutPrefix(text, "7:"); ok {
		text, level = rest, level7
	} else if rest, ok := strings.CutPrefix(text, "9:"); ok {
		text, level = rest, level9
	}
	seed, err := b64.DecodeString(text)
	if err != nil || (len(seed) != 32 && !(len(seed) == wideSize && level >= level7)) {
		return nil, 0, false
	}
	return seed, level, true
}

// loadSigner reads a private key file written by keygen.
func loadSigner(path string) (*signer, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	seed, level, ok := decodeSeed(string(raw))
	if !ok || level == level9 || len(seed) != 32 { // 9 is a level hosts have; a signing key is of level 7 at most
		return nil, fmt.Errorf("%s: not a capsule private key", path)
	}
	return newSignerAt(seed, level), nil
}

func (s *signer) id() string { return keyID(s.pub) }

func (s *signer) sign(msg []byte) string {
	var sig []byte
	var err error
	if s.level == level3 {
		sig = make([]byte, ed25519.SignatureSize+mldsa65.SignatureSize)
		err = mldsa65.SignTo(s.pq3, msg, []byte(sigContext), true, sig[ed25519.SignatureSize:])
	} else {
		sig = make([]byte, ed25519.SignatureSize+mldsa87.SignatureSize)
		err = mldsa87.SignTo(s.pq5, msg, []byte(sigContext), true, sig[ed25519.SignatureSize:])
	}
	if err != nil {
		panic(err) // only for an over-long context, which is a constant here
	}
	copy(sig, ed25519.Sign(s.ed, msg))
	if s.level == level7 {
		third, err := slhdsa.SignRandomized(s.slh, rand.Reader, slhdsa.NewMessage(msg), []byte(sigContext))
		if err != nil || len(third) != slhSigSize {
			panic("SLH-DSA signing failed") // only if the system has no randomness left to give
		}
		sig = append(sig, third...)
	}
	return b64.EncodeToString(sig)
}

// keyID names a signing key by the hash of its public key, or returns "" if it is malformed.
func keyID(pub string) string {
	raw, err := b64.DecodeString(strings.TrimSpace(pub))
	if err != nil || signLevel(raw) == 0 {
		return ""
	}
	return hashID("capsule-sign-key-v1", raw)
}

// verifySig reports whether sig holds valid Ed25519 and ML-DSA signatures by
// pub over msg. The ML-DSA signature must be of the key's own level.
func verifySig(pub, sig string, msg []byte) bool {
	rawPub, err1 := b64.DecodeString(pub)
	rawSig, err2 := b64.DecodeString(sig)
	if err1 != nil || err2 != nil {
		return false
	}
	postQuantum, hashBased := false, true
	level := signLevel(rawPub)
	if level == level7 {
		// The third signature, and then the first two as at level 5.
		at := len(rawSig) - slhSigSize
		slhPub := slhdsa.PublicKey{ID: slhParams}
		if at <= 0 || slhPub.UnmarshalBinary(rawPub[len(rawPub)-slhPubSize:]) != nil {
			return false
		}
		hashBased = slhdsa.Verify(&slhPub, slhdsa.NewMessage(msg), rawSig[at:], []byte(sigContext))
		rawPub, rawSig, level = rawPub[:len(rawPub)-slhPubSize], rawSig[:at], level5
	}
	switch level {
	case level3:
		var pq mldsa65.PublicKey
		if len(rawSig) != ed25519.SignatureSize+mldsa65.SignatureSize || pq.UnmarshalBinary(rawPub[ed25519.PublicKeySize:]) != nil {
			return false
		}
		postQuantum = mldsa65.Verify(&pq, msg, []byte(sigContext), rawSig[ed25519.SignatureSize:])
	case level5:
		var pq mldsa87.PublicKey
		if len(rawSig) != ed25519.SignatureSize+mldsa87.SignatureSize || pq.UnmarshalBinary(rawPub[ed25519.PublicKeySize:]) != nil {
			return false
		}
		postQuantum = mldsa87.Verify(&pq, msg, []byte(sigContext), rawSig[ed25519.SignatureSize:])
	default:
		return false
	}
	classical := ed25519.Verify(rawPub[:ed25519.PublicKeySize], msg, rawSig[:ed25519.SignatureSize])
	return classical && postQuantum && hashBased
}

// trustSet is the ids of the signing keys a host accepts.
type trustSet map[string]bool

// signedBy reports whether pub is a trusted key and sig is its signature over msg.
func signedBy(trusted trustSet, pub, sig string, msg []byte) bool {
	id := keyID(pub)
	return id != "" && trusted[id] && verifySig(pub, sig, msg)
}

// hostKEM is a host's hybrid decryption key.
type hostKEM struct {
	x      *ecdh.PrivateKey
	m3     *mlkem.DecapsulationKey768 // one of these two, by the host's level
	m5     *mlkem.DecapsulationKey1024
	shared []byte // level 7 and up: the secret this host shares with those who seal for it
	seed   []byte // what named shared secrets are made from
	tag    string
	mc     *mcelieceKey // level 9: its Classic McEliece key
}

func newHostKEM(seed []byte, level int) (*hostKEM, error) {
	if level == level3 {
		x, err := ecdh.X25519().NewPrivateKey(derive(seed, "capsule-host-x25519-v1", 32))
		if err != nil {
			return nil, err
		}
		m, err := mlkem.NewDecapsulationKey768(derive(seed, "capsule-host-mlkem768-v1", mlkem.SeedSize))
		if err != nil {
			return nil, err
		}
		return &hostKEM{x: x, m3: m}, nil
	}
	tag := "capsule-host5-"
	switch level {
	case level7:
		tag = "capsule-host7-"
	case level9:
		tag = "capsule-host9-"
	}
	x, err := ecdh.X25519().NewPrivateKey(derive(seed, tag+"x25519-v1", 32))
	if err != nil {
		return nil, err
	}
	m, err := mlkem.NewDecapsulationKey1024(derive(seed, tag+"mlkem1024-v1", mlkem.SeedSize))
	if err != nil {
		return nil, err
	}
	h := &hostKEM{x: x, m5: m}
	if level >= level7 {
		h.seed, h.tag = seed, tag
		h.shared = h.sharedNamed("")
	}
	if level == level9 {
		if h.mc, err = hostMcEliece(derive(seed, tag+"mceliece6688128-v1", mcelieceSeedSize)); err != nil {
			return nil, err
		}
	}
	return h, nil
}

// sharedNamed is the secret this host shares under a name. The unnamed one
// is for all who seal for it; a named one is for one of them, and can be
// withdrawn without the others having to change theirs.
func (h *hostKEM) sharedNamed(name string) []byte {
	label := h.tag + "shared-v1"
	if name != "" {
		label += "\x00" + name
	}
	if len(h.seed) == wideSize {
		key, err := hkdf.Key(sha512.New, h.seed, nil, label, wideSize)
		if err != nil {
			panic(err) // only for an impossible output length
		}
		return key
	}
	return derive(h.seed, label, sharedSize)
}

func (h *hostKEM) level() int {
	switch {
	case h.m3 != nil:
		return level3
	case h.mc != nil:
		return level9
	case h.shared != nil:
		return level7
	}
	return level5
}

// public is the X25519 public key followed by the ML-KEM encapsulation key,
// and what marks a higher level.
func (h *hostKEM) public() []byte {
	if h.m5 == nil {
		return append(h.x.PublicKey().Bytes(), h.m3.EncapsulationKey().Bytes()...)
	}
	pub := append(h.x.PublicKey().Bytes(), h.m5.EncapsulationKey().Bytes()...)
	switch h.level() {
	case level7:
		pub = append(pub, level7)
	case level9:
		pub = append(append(pub, h.mc.pubHash[:]...), level9)
	}
	return pub
}

func (h *hostKEM) id() string { return hostKeyID(h.public()) }

func hostKeyID(pub []byte) string { return hashID("capsule-host-key-v1", pub) }

// ---- Classic McEliece, for level 9 ----

// A Classic McEliece key takes a second or more to work out and its public
// half is a megabyte, so a host works it out once and keeps it beside its
// secret, and the public half travels only in the host file. The host's key
// carries its hash, so the id still names all of it.
const mcelieceSeedSize = 32

type mcelieceKey struct {
	priv    []byte
	pubHash [sha256.Size]byte
}

type mcelieceKept struct {
	For     string `json:"for"` // which seed it was worked out from
	Private string `json:"private"`
	Hash    string `json:"hash"`
}

func mcelieceFiles() (kept, pub string) {
	return filepath.Join(configDir(), "host.mceliece"), filepath.Join(configDir(), "host.mceliece.pub")
}

// hostMcEliece returns the host's Classic McEliece key: what was kept, if it
// was worked out from this seed, and otherwise worked out now and kept.
func hostMcEliece(seed []byte) (*mcelieceKey, error) {
	keptFile, pubFile := mcelieceFiles()
	from := hashID("capsule-mceliece-kept-v1", seed)
	if raw, err := os.ReadFile(keptFile); err == nil {
		var k mcelieceKept
		if json.Unmarshal(raw, &k) == nil && k.For == from {
			priv, err1 := b64.DecodeString(k.Private)
			hash, err2 := b64.DecodeString(k.Hash)
			if err1 == nil && err2 == nil && len(priv) == mceliece6688128.PrivateKeySize && len(hash) == sha256.Size {
				key := &mcelieceKey{priv: priv}
				copy(key.pubHash[:], hash)
				return key, nil
			}
		}
	}
	pk, sk := mceliece6688128.Scheme().DeriveKeyPair(seed)
	pub, err := pk.MarshalBinary()
	if err != nil {
		return nil, err
	}
	priv, err := sk.MarshalBinary()
	if err != nil {
		return nil, err
	}
	key := &mcelieceKey{priv: priv, pubHash: sha256.Sum256(pub)}
	// Kept for the next time. If it cannot be, the key is worked out again each time: slow, not wrong.
	out, _ := json.Marshal(mcelieceKept{For: from, Private: b64.EncodeToString(priv), Hash: b64.EncodeToString(key.pubHash[:])})
	if os.MkdirAll(filepath.Dir(keptFile), 0o755) == nil {
		if publishFile(pubFile, pub, 0o644) == nil {
			publishFile(keptFile, out, 0o600)
		}
	}
	return key, nil
}

// publicMcEliece returns the public half, which is not kept in memory.
func (h *hostKEM) publicMcEliece() ([]byte, error) {
	_, pubFile := mcelieceFiles()
	if pub, err := os.ReadFile(pubFile); err == nil && sha256.Sum256(pub) == h.mc.pubHash {
		return pub, nil
	}
	pk, _ := mceliece6688128.Scheme().DeriveKeyPair(derive(h.seed, h.tag+"mceliece6688128-v1", mcelieceSeedSize))
	return pk.MarshalBinary()
}

// givenMcEliece holds the Classic McEliece keys of the host files named on the command line, by host id.
var givenMcEliece = map[string][]byte{}

// mcelieceFor finds a level 9 host's Classic McEliece key and checks it
// against the hash in the host's key: from a host file named on the command
// line, one kept in shared.d, or this host's own if it is that host.
func mcelieceFor(hostPub []byte) ([]byte, error) {
	id := hostKeyID(hostPub)
	want := hostPub[len(hostPub)-1-sha256.Size : len(hostPub)-1]
	check := func(pub []byte) bool {
		sum := sha256.Sum256(pub)
		return len(pub) == mceliece6688128.PublicKeySize && bytes.Equal(sum[:], want)
	}
	if pub, ok := givenMcEliece[id]; ok && check(pub) {
		return pub, nil
	}
	files, _ := filepath.Glob(filepath.Join(configDir(), "shared.d", "*.host"))
	for _, f := range files {
		var c hostCard
		if raw, err := os.ReadFile(f); err == nil && json.Unmarshal(raw, &c) == nil && c.ID == id {
			if pub, err := b64.DecodeString(c.McEliece); err == nil && check(pub) {
				return pub, nil
			}
		}
	}
	if _, err := os.Stat(filepath.Join(configDir(), "host.key")); err == nil {
		if self, err := hostBoxKey(); err == nil && self.mc != nil && self.id() == id {
			return self.publicMcEliece()
		}
	}
	return nil, fmt.Errorf("host %s is level 9: its host file is needed, which carries its Classic McEliece key. Give it with -host, or keep it as <name>.host in %s", id, filepath.Join(configDir(), "shared.d"))
}

// hostCard is what `capsule host -export` writes: what someone sealing a
// capsule for this host needs, and nothing secret.
type hostCard struct {
	ID   string `json:"id"`
	Key  string `json:"key"`  // hybrid encryption key
	Sign string `json:"sign"` // id of the key that signs this host's log and receipts
	// SignKey is that key in full, for checking a piece of this host's log that does not carry it.
	SignKey string `json:"sign_key,omitempty"`
	// McEliece is a level 9 host's Classic McEliece key, a megabyte of it.
	McEliece string `json:"mceliece,omitempty"`
}

// loadHostKeys reads exported host files and returns each host's encryption key by id.
func loadHostKeys(files []string) (map[string][]byte, error) {
	keys := map[string][]byte{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		var c hostCard
		pub, decodeErr := []byte(nil), error(nil)
		if err := json.Unmarshal(raw, &c); err == nil {
			pub, decodeErr = b64.DecodeString(c.Key)
		}
		if decodeErr != nil || kemLevel(pub) == 0 || hostKeyID(pub) != c.ID {
			return nil, fmt.Errorf("%s: not a host file from `capsule host -export`", filepath.Base(f))
		}
		if kemLevel(pub) == level9 {
			mc, err := b64.DecodeString(c.McEliece)
			sum := sha256.Sum256(mc)
			if err != nil || len(mc) != mceliece6688128.PublicKeySize || !bytes.Equal(sum[:], pub[len(pub)-1-sha256.Size:len(pub)-1]) {
				return nil, fmt.Errorf("%s: the host is level 9, and the file does not carry the Classic McEliece key its id names", filepath.Base(f))
			}
			givenMcEliece[c.ID] = mc
		}
		keys[c.ID] = pub
	}
	return keys, nil
}

// recipient is one part of the content key, wrapped for one authorised host.
type recipient struct {
	Host      string `json:"host"`
	Ephemeral string `json:"ephemeral"` // X25519
	KEM       string `json:"kem"`       // ML-KEM ciphertext
	Key       string `json:"key"`
	Shared    string `json:"shared,omitempty"`   // the name of the shared secret that went in, if it has one
	McEliece  string `json:"mceliece,omitempty"` // Classic McEliece ciphertext, for a level 9 host
}

// wrapSecret binds every shared secret and everything public about the
// exchange into the key that wraps the part. From level 5 on it is derived
// with SHA-512; from level 7 the secret the sealer and the host share goes in
// as well, and at level 9 the secret of the Classic McEliece exchange.
func wrapSecret(level int, classical, postQuantum, codeBased, shared []byte, sharedName string, ephemeral, kemCiphertext, hostPub []byte) ([]byte, error) {
	secret := append(append([]byte{}, postQuantum...), classical...)
	salt := append(append(append([]byte{}, ephemeral...), kemCiphertext...), hostPub...)
	if level >= level7 && len(shared) != sharedSize && len(shared) != wideSize {
		return nil, fmt.Errorf("a level %d key wrap needs the shared secret", level)
	}
	if level == level9 && len(codeBased) != mceliece6688128.SharedKeySize {
		return nil, errors.New("a level 9 key wrap needs the Classic McEliece exchange")
	}
	if len(shared) == wideSize {
		// A wide host: the wrapping key has 512 bits, as the secret has.
		label := "capsule-wrap-v6"
		if level == level9 {
			secret, label = append(secret, codeBased...), "capsule-wrap-v7"
		}
		return hkdf.Key(sha512.New, append(secret, shared...), append(salt, sharedName...), label, wideSize)
	}
	switch level {
	case level3:
		return hkdf.Key(sha256.New, secret, salt, "capsule-wrap-v2", 32)
	case level7:
		// The name is part of what is bound; an unnamed secret leaves the salt as 0.9.0 had it.
		return hkdf.Key(sha512.New, append(secret, shared...), append(salt, sharedName...), "capsule-wrap-v4", 32)
	case level9:
		return hkdf.Key(sha512.New, append(append(secret, codeBased...), shared...), append(salt, sharedName...), "capsule-wrap-v5", 32)
	}
	return hkdf.Key(sha512.New, secret, salt, "capsule-wrap-v3", 32)
}

// wideWrap wraps a part under a key of 512 bits that is used this once.
// AES has no key that long, so the part is covered with bytes drawn out of
// the key by SHAKE-256 and the result is signed with HMAC-SHA-512: two
// standards whose strength is not capped at 256 bits. A search for the key
// takes 2^512 tries, and about 2^256 steps of Grover's algorithm.
func wideWrap(key, part []byte) []byte {
	cover, mac := wideWrapKeys(key, len(part))
	out := make([]byte, len(part), len(part)+sha512.Size)
	subtle.XORBytes(out, part, cover)
	mac.Write(out)
	return mac.Sum(out)
}

func wideUnwrap(key, wrapped []byte) ([]byte, error) {
	if len(wrapped) < sha512.Size {
		return nil, errors.New("capsule.seal is malformed")
	}
	body, tag := wrapped[:len(wrapped)-sha512.Size], wrapped[len(wrapped)-sha512.Size:]
	cover, mac := wideWrapKeys(key, len(body))
	mac.Write(body)
	if !hmac.Equal(mac.Sum(nil), tag) {
		return nil, errors.New("the key wrap does not open")
	}
	part := make([]byte, len(body))
	subtle.XORBytes(part, body, cover)
	return part, nil
}

func wideWrapKeys(key []byte, n int) (cover []byte, mac hash.Hash) {
	xof := sha3.NewSHAKE256()
	xof.Write([]byte("capsule-wide-wrap-v1\x00"))
	xof.Write(key)
	macKey := make([]byte, wideSize)
	xof.Read(macKey)
	cover = make([]byte, n)
	xof.Read(cover)
	return cover, hmac.New(sha512.New, macKey)
}

// sharedSecret is what `capsule host -secret` writes on a host of level 7 or
// 9: the secret to hand, by a way both trust, to whoever seals capsules for it.
type sharedSecret struct {
	Host   string `json:"host"`
	Name   string `json:"name,omitempty"` // whose it is, if it was made for one sealer
	Secret string `json:"secret"`
}

type heldSecret struct {
	name   string
	secret []byte
}

// given holds the shared secrets named on the command line, by host id.
var given = map[string]heldSecret{}

func readSharedSecret(path string) (string, heldSecret, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", heldSecret{}, err
	}
	var f sharedSecret
	secret, decodeErr := []byte(nil), error(nil)
	if err := json.Unmarshal(raw, &f); err == nil {
		secret, decodeErr = b64.DecodeString(f.Secret)
	}
	if decodeErr != nil || (len(secret) != sharedSize && len(secret) != wideSize) || !isID(f.Host) || (f.Name != "" && !nameRE.MatchString(f.Name)) {
		return "", heldSecret{}, fmt.Errorf("%s: not a secret from `capsule host -secret`", filepath.Base(path))
	}
	return f.Host, heldSecret{f.Name, secret}, nil
}

// loadSharedSecrets takes in the files given with -shared.
func loadSharedSecrets(files []string) error {
	for _, f := range files {
		host, held, err := readSharedSecret(f)
		if err != nil {
			return err
		}
		given[host] = held
	}
	return nil
}

// sharedFor finds the secret shared with a host of level 7 or 9: one given on
// the command line, one kept in shared.d, or this host's own if it is that host.
func sharedFor(hostPub []byte) (heldSecret, error) {
	id := hostKeyID(hostPub)
	if s, ok := given[id]; ok {
		return s, nil
	}
	files, _ := filepath.Glob(filepath.Join(configDir(), "shared.d", "*.secret"))
	for _, f := range files {
		if host, held, err := readSharedSecret(f); err == nil && host == id {
			return held, nil
		}
	}
	if _, err := os.Stat(filepath.Join(configDir(), "host.key")); err == nil {
		if self, err := hostBoxKey(); err == nil && self.shared != nil && self.id() == id {
			return heldSecret{"", self.shared}, nil
		}
	}
	return heldSecret{}, fmt.Errorf("host %s is level %d: the secret it shares is needed as well as its host file. Get it there with `capsule host -secret`, bring it over by a way you trust, and give it with -shared or keep it in %s", id, kemLevel(hostPub), filepath.Join(configDir(), "shared.d"))
}

// withdrawn reports whether this host has withdrawn the shared secret of
// that name: it is listed in shared.withdrawn, one name a line, the unnamed
// secret as "-".
func withdrawn(name string) bool {
	raw, err := os.ReadFile(filepath.Join(configDir(), "shared.withdrawn"))
	if err != nil {
		return false
	}
	if name == "" {
		name = "-"
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.TrimSpace(line) == name {
			return true
		}
	}
	return false
}

// wrapKey encrypts part so that only the holder of the host's secret can
// recover it, and only by undoing every key exchange.
func wrapKey(part, hostPub []byte) (recipient, error) {
	var r recipient
	level := kemLevel(hostPub)
	if level == 0 {
		return r, errors.New("not a host encryption key")
	}
	x, err := ecdh.X25519().NewPublicKey(hostPub[:32])
	if err != nil {
		return r, err
	}
	eph, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return r, err
	}
	classical, err := eph.ECDH(x)
	if err != nil {
		return r, err
	}
	var held heldSecret
	if level >= level7 {
		if held, err = sharedFor(hostPub); err != nil {
			return r, err
		}
	}
	var codeBased, codeCiphertext []byte
	if level == level9 {
		mcPub, err := mcelieceFor(hostPub)
		if err != nil {
			return r, err
		}
		pk, err := mceliece6688128.Scheme().UnmarshalBinaryPublicKey(mcPub)
		if err != nil {
			return r, err
		}
		if codeCiphertext, codeBased, err = mceliece6688128.Scheme().Encapsulate(pk); err != nil {
			return r, err
		}
	}
	var postQuantum, ciphertext []byte
	if level == level3 {
		ek, err := mlkem.NewEncapsulationKey768(hostPub[32:])
		if err != nil {
			return r, err
		}
		postQuantum, ciphertext = ek.Encapsulate()
	} else {
		ek, err := mlkem.NewEncapsulationKey1024(hostPub[32 : 32+mlkem.EncapsulationKeySize1024])
		if err != nil {
			return r, err
		}
		postQuantum, ciphertext = ek.Encapsulate()
	}
	key, err := wrapSecret(level, classical, postQuantum, codeBased, held.secret, held.name, eph.PublicKey().Bytes(), ciphertext, hostPub)
	if err != nil {
		return r, err
	}
	var wrapped []byte
	if len(key) == wideSize {
		wrapped = wideWrap(key, part)
	} else {
		aead, err := newGCM(key)
		if err != nil {
			return r, err
		}
		// The wrapping key is used exactly once, so a fixed nonce is safe.
		wrapped = aead.Seal(nil, make([]byte, aead.NonceSize()), part, nil)
	}
	r = recipient{
		Host:      hostKeyID(hostPub),
		Ephemeral: b64.EncodeToString(eph.PublicKey().Bytes()),
		KEM:       b64.EncodeToString(ciphertext),
		Key:       b64.EncodeToString(wrapped),
		Shared:    held.name,
	}
	if codeCiphertext != nil {
		r.McEliece = b64.EncodeToString(codeCiphertext)
	}
	return r, nil
}

func unwrapKey(r recipient, host *hostKEM) ([]byte, error) {
	ephRaw, err1 := b64.DecodeString(r.Ephemeral)
	ciphertext, err2 := b64.DecodeString(r.KEM)
	wrapped, err3 := b64.DecodeString(r.Key)
	codeCiphertext, err4 := b64.DecodeString(r.McEliece)
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil || (r.Shared != "" && !nameRE.MatchString(r.Shared)) {
		return nil, errors.New("capsule.seal is malformed")
	}
	eph, err := ecdh.X25519().NewPublicKey(ephRaw)
	if err != nil {
		return nil, err
	}
	classical, err := host.x.ECDH(eph)
	if err != nil {
		return nil, err
	}
	level := host.level()
	var postQuantum []byte
	if host.m5 != nil {
		postQuantum, err = host.m5.Decapsulate(ciphertext)
	} else {
		postQuantum, err = host.m3.Decapsulate(ciphertext)
	}
	if err != nil {
		return nil, err
	}
	var shared, codeBased []byte
	if level >= level7 {
		if host.seed != nil && withdrawn(r.Shared) {
			return nil, errors.New("the shared secret it was sealed with has been withdrawn on this host")
		}
		shared = host.shared
		if r.Shared != "" && host.seed != nil {
			shared = host.sharedNamed(r.Shared)
		}
	}
	if level == level9 {
		sk, err := mceliece6688128.Scheme().UnmarshalBinaryPrivateKey(host.mc.priv)
		if err != nil {
			return nil, err
		}
		if codeBased, err = mceliece6688128.Scheme().Decapsulate(sk, codeCiphertext); err != nil {
			return nil, err
		}
	}
	key, err := wrapSecret(level, classical, postQuantum, codeBased, shared, r.Shared, ephRaw, ciphertext, host.public())
	if err != nil {
		return nil, err
	}
	if len(key) == wideSize {
		return wideUnwrap(key, wrapped)
	}
	aead, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	return aead.Open(nil, make([]byte, aead.NonceSize()), wrapped, nil)
}
