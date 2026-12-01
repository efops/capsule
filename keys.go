package main

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/mlkem"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	"github.com/cloudflare/circl/sign/mldsa/mldsa87"
	"github.com/cloudflare/circl/sign/slhdsa"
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

	slhParams  = slhdsa.SHA2_256f
	slhPubSize = 64
	slhSigSize = 49856
	sharedSize = 32 // a level 7 host's shared secret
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
	}
	return 0
}

func levelName(level int) string {
	switch level {
	case level3:
		return "3 (ML-KEM-768 and ML-DSA-65, with X25519 and Ed25519)"
	case level7:
		return "7 (ML-KEM-1024 and a shared secret; ML-DSA-87 and SLH-DSA-SHA2-256f; with X25519 and Ed25519)"
	}
	return "5 (ML-KEM-1024 and ML-DSA-87, with X25519 and Ed25519)"
}

// validLevel reports whether keys can be made at this level.
func validLevel(level int) bool { return level == level5 || level == level7 }

// wantedLevel is the level new keys and new hosts get: 5, or what
// CAPSULE_LEVEL asks for.
func wantedLevel() (int, error) {
	v := os.Getenv("CAPSULE_LEVEL")
	if v == "" {
		return level5, nil
	}
	if n, err := strconv.Atoi(v); err == nil && validLevel(n) {
		return n, nil
	}
	return 0, fmt.Errorf("CAPSULE_LEVEL is %q: keys are made at level 5 or 7", v)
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
	}
	seed, err := b64.DecodeString(text)
	if err != nil || len(seed) != 32 {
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
	if !ok {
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
	shared []byte // level 7: the secret this host shares with those who seal for it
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
	if level == level7 {
		tag = "capsule-host7-"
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
	if level == level7 {
		h.shared = derive(seed, tag+"shared-v1", sharedSize)
	}
	return h, nil
}

// public is the X25519 public key followed by the ML-KEM encapsulation key.
func (h *hostKEM) public() []byte {
	if h.m5 != nil {
		pub := append(h.x.PublicKey().Bytes(), h.m5.EncapsulationKey().Bytes()...)
		if h.shared != nil {
			pub = append(pub, level7)
		}
		return pub
	}
	return append(h.x.PublicKey().Bytes(), h.m3.EncapsulationKey().Bytes()...)
}

func (h *hostKEM) id() string { return hostKeyID(h.public()) }

func hostKeyID(pub []byte) string { return hashID("capsule-host-key-v1", pub) }

// hostCard is what `capsule host -export` writes: what someone sealing a
// capsule for this host needs, and nothing secret.
type hostCard struct {
	ID   string `json:"id"`
	Key  string `json:"key"`  // hybrid encryption key
	Sign string `json:"sign"` // id of the key that signs this host's log and receipts
	// SignKey is that key in full, for checking a piece of this host's log that does not carry it.
	SignKey string `json:"sign_key,omitempty"`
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
}

// wrapSecret binds both shared secrets and everything public about the
// exchange into the key that wraps the part. Level 5 derives it with SHA-512.
// At level 7 the secret the sealer and the host share goes in as well.
func wrapSecret(level int, classical, postQuantum, shared, ephemeral, kemCiphertext, hostPub []byte) ([]byte, error) {
	secret := append(append([]byte{}, postQuantum...), classical...)
	salt := append(append(append([]byte{}, ephemeral...), kemCiphertext...), hostPub...)
	switch level {
	case level3:
		return hkdf.Key(sha256.New, secret, salt, "capsule-wrap-v2", 32)
	case level7:
		if len(shared) != sharedSize {
			return nil, errors.New("a level 7 key wrap needs the shared secret")
		}
		return hkdf.Key(sha512.New, append(secret, shared...), salt, "capsule-wrap-v4", 32)
	}
	return hkdf.Key(sha512.New, secret, salt, "capsule-wrap-v3", 32)
}

// sharedSecret is what `capsule host -secret` writes on a level 7 host: the
// secret to hand, by a way both trust, to whoever seals capsules for it.
type sharedSecret struct {
	Host   string `json:"host"`
	Secret string `json:"secret"`
}

// given holds the shared secrets named on the command line, by host id.
var given = map[string][]byte{}

func readSharedSecret(path string) (string, []byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", nil, err
	}
	var f sharedSecret
	secret, decodeErr := []byte(nil), error(nil)
	if err := json.Unmarshal(raw, &f); err == nil {
		secret, decodeErr = b64.DecodeString(f.Secret)
	}
	if decodeErr != nil || len(secret) != sharedSize || !isID(f.Host) {
		return "", nil, fmt.Errorf("%s: not a secret from `capsule host -secret`", filepath.Base(path))
	}
	return f.Host, secret, nil
}

// loadSharedSecrets takes in the files given with -shared.
func loadSharedSecrets(files []string) error {
	for _, f := range files {
		host, secret, err := readSharedSecret(f)
		if err != nil {
			return err
		}
		given[host] = secret
	}
	return nil
}

// sharedFor finds the secret shared with a level 7 host: one given on the
// command line, one kept in shared.d, or this host's own if it is that host.
func sharedFor(hostPub []byte) ([]byte, error) {
	id := hostKeyID(hostPub)
	if s, ok := given[id]; ok {
		return s, nil
	}
	files, _ := filepath.Glob(filepath.Join(configDir(), "shared.d", "*.secret"))
	for _, f := range files {
		if host, secret, err := readSharedSecret(f); err == nil && host == id {
			return secret, nil
		}
	}
	if _, err := os.Stat(filepath.Join(configDir(), "host.key")); err == nil {
		if self, err := hostBoxKey(); err == nil && self.shared != nil && self.id() == id {
			return self.shared, nil
		}
	}
	return nil, fmt.Errorf("host %s is level 7: the secret it shares is needed as well as its host file. Get it there with `capsule host -secret`, bring it over by a way you trust, and give it with -shared or keep it in %s", id, filepath.Join(configDir(), "shared.d"))
}

// wrapKey encrypts part so that only the holder of the host's secret can
// recover it, and only by undoing both key exchanges.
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
	var shared []byte
	if level == level7 {
		if shared, err = sharedFor(hostPub); err != nil {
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
	key, err := wrapSecret(level, classical, postQuantum, shared, eph.PublicKey().Bytes(), ciphertext, hostPub)
	if err != nil {
		return r, err
	}
	aead, err := newGCM(key)
	if err != nil {
		return r, err
	}
	// The wrapping key is used exactly once, so a fixed nonce is safe.
	wrapped := aead.Seal(nil, make([]byte, aead.NonceSize()), part, nil)
	return recipient{
		Host:      hostKeyID(hostPub),
		Ephemeral: b64.EncodeToString(eph.PublicKey().Bytes()),
		KEM:       b64.EncodeToString(ciphertext),
		Key:       b64.EncodeToString(wrapped),
	}, nil
}

func unwrapKey(r recipient, host *hostKEM) ([]byte, error) {
	ephRaw, err1 := b64.DecodeString(r.Ephemeral)
	ciphertext, err2 := b64.DecodeString(r.KEM)
	wrapped, err3 := b64.DecodeString(r.Key)
	if err1 != nil || err2 != nil || err3 != nil {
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
	level, postQuantum := level3, []byte(nil)
	if host.m5 != nil {
		level = level5
		if host.shared != nil {
			level = level7
		}
		postQuantum, err = host.m5.Decapsulate(ciphertext)
	} else {
		postQuantum, err = host.m3.Decapsulate(ciphertext)
	}
	if err != nil {
		return nil, err
	}
	key, err := wrapSecret(level, classical, postQuantum, host.shared, ephRaw, ciphertext, host.public())
	if err != nil {
		return nil, err
	}
	aead, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	return aead.Open(nil, make([]byte, aead.NonceSize()), wrapped, nil)
}
