package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var b64 = base64.StdEncoding

// realRoot is false for an ordinary user, including while their capsule
// supervisor runs as "root" inside its own user namespace.
func realRoot() bool { return os.Geteuid() == 0 && os.Getenv("CAPSULE_USERNS") == "" }

// configDir holds this host's secret, trusted peer cards and revocations.
func configDir() string {
	if d := os.Getenv("CAPSULE_CONFIG"); d != "" {
		return d
	}
	if realRoot() {
		return "/etc/capsule"
	}
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(os.Getenv("HOME"), ".config")
	}
	return filepath.Join(base, "capsule")
}

// dataDir holds verified rootfs copies, run counters and the log.
func dataDir() string {
	if d := os.Getenv("CAPSULE_DATA"); d != "" {
		return d
	}
	if realRoot() {
		return "/var/lib/capsule"
	}
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		base = filepath.Join(os.Getenv("HOME"), ".local/share")
	}
	return filepath.Join(base, "capsule")
}

// hostDerive returns a key derived from the host's one secret, which never
// leaves the machine. Every host key (decryption, signing, mesh) comes from
// it, so there is a single file to protect and back up.
func hostDerive(label string) ([]byte, error) {
	path := filepath.Join(configDir(), "host.key")
	raw, err := os.ReadFile(path)
	if err == nil && len(strings.TrimSpace(string(raw))) == 0 {
		// An empty file is a secret whose creation was cut off by a crash
		// before it reached the disk. Nothing was ever derived from it.
		os.Remove(path)
		err = os.ErrNotExist
	}
	if os.IsNotExist(err) {
		if raw, err = createHostSecret(path); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	secret, _, ok := decodeSeed(string(raw))
	if !ok {
		return nil, errors.New(path + " is not a host secret")
	}
	if len(secret) == wideSize && label == hostBoxLabel {
		// A wide host: what its decryption key and the secrets it shares
		// are made from keeps all 512 bits. Its other keys (signing, the
		// mesh) are of kinds that have no use for more than 256.
		mac := hmac.New(sha512.New, secret)
		mac.Write([]byte(label))
		return mac.Sum(nil), nil
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(label))
	return mac.Sum(nil), nil
}

const hostBoxLabel = "capsule-host-box-v2"

// hostLevel is the level of this host's keys: 5 for a host whose secret was
// made by 0.8.0 or later, 3 for an older one. It is written with the secret,
// so a host's keys, and with them its ids, never change under it.
func hostLevel() (int, error) {
	if _, err := hostDerive("level"); err != nil { // makes the secret if there is none yet
		return 0, err
	}
	raw, err := os.ReadFile(filepath.Join(configDir(), "host.key"))
	if err != nil {
		return 0, err
	}
	_, level, ok := decodeSeed(string(raw))
	if !ok {
		return 0, errors.New("host.key is not a host secret")
	}
	return level, nil
}

// lookOnly is set by `capsule doctor`, which changes nothing on the host: no
// secret is made for a host that has none, and the id of a ledger met for
// the first time is not recorded.
var lookOnly bool

var errNoHostSecret = errors.New("this host has no secret yet: one is made the first time it is needed (capsule host)")

// createHostSecret writes a new secret so that it appears complete or not at
// all, even if this process is interrupted or another creates one at the same
// moment: the file is written and synced under a temporary name, then linked
// into place, which fails rather than overwrites if a secret already exists.
func createHostSecret(path string) ([]byte, error) {
	if lookOnly {
		return nil, errNoHostSecret
	}
	level, err := wantedLevel()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	secret := make([]byte, 32)
	if level >= level7 {
		secret = make([]byte, wideSize)
	}
	if _, err := rand.Read(secret); err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".host.key-")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	encoded := []byte(encodeSeed(secret, level) + "\n")
	if _, err := tmp.Write(encoded); err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return nil, err
	}
	if err := os.Link(tmp.Name(), path); err != nil {
		if os.IsExist(err) { // another process won; use its secret
			return os.ReadFile(path)
		}
		return nil, err
	}
	syncDir(filepath.Dir(path))
	return encoded, nil
}

// publishFile writes a file so that a reader sees the old one or the new one, never part of one.
func publishFile(file string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}

// syncDir makes a new or renamed entry in dir survive a power cut.
func syncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		d.Sync()
		d.Close()
	}
}

// hostBoxKey decrypts capsules addressed to this host. The id of its public half is the host's id.
func hostBoxKey() (*hostKEM, error) {
	seed, err := hostDerive(hostBoxLabel)
	if err != nil {
		return nil, err
	}
	level, err := hostLevel()
	if err != nil {
		return nil, err
	}
	return newHostKEM(seed, level)
}

// hostSigner signs this host's log entries, run receipts and self-issued cards.
func hostSigner() (*signer, error) {
	seed, err := hostDerive("capsule-host-sign-v2")
	if err != nil {
		return nil, err
	}
	level, err := hostLevel()
	if err != nil {
		return nil, err
	}
	return newSignerAt(seed, min(level, level7)), nil // a level 9 host signs as a level 7 one does
}

func hostID() (string, error) {
	key, err := hostBoxKey()
	if err != nil {
		return "", err
	}
	return key.id(), nil
}

// cmdHost prints this host's ids, or with -export the file someone needs to
// seal an encrypted capsule for it.
func cmdHost(args []string) error {
	fl := flag.NewFlagSet("host", flag.ExitOnError)
	export := fl.Bool("export", false, "print this host's public keys as a host file, for `capsule seal -host`")
	secret := fl.Bool("secret", false, "on a host of level 7 or 9: print the secret it shares with those who seal for it, for `capsule seal -shared`. Not to be sent by a way you do not trust")
	whose := fl.String("for", "", "with -secret: a name; the secret is then that sealer's own, and can be withdrawn alone")
	gpus := fl.Bool("gpus", false, "print the graphics processors of this host and what of its driver a capsule that asks for `gpus` is given")
	facts := fl.Bool("facts", false, "print what this host says of itself in the fleet ledger: the keys it trusts, what it requires, its GPUs")
	asJSON := fl.Bool("json", false, "with -gpus or -facts: as JSON")
	fl.Parse(args)
	if *whose != "" && (!*secret || !nameRE.MatchString(*whose)) {
		return errors.New("usage: capsule host -secret [-for <name>]")
	}
	if *gpus {
		return printGPUs(*asJSON)
	}
	if *facts {
		return printFacts(*asJSON)
	}
	box, err := hostBoxKey()
	if err != nil {
		return err
	}
	sign, err := hostSigner()
	if err != nil {
		return err
	}
	if *secret {
		if box.shared == nil {
			return errors.New("this host is not level 7 or 9: it shares no secret. Only its host file is needed to seal for it")
		}
		if withdrawn(*whose) {
			return errors.New("that secret has been withdrawn on this host (shared.withdrawn): give out one under another name")
		}
		out, _ := json.MarshalIndent(sharedSecret{Host: box.id(), Name: *whose, Secret: b64.EncodeToString(box.sharedNamed(*whose))}, "", "  ")
		fmt.Println(string(out))
		return nil
	}
	if *export {
		card := hostCard{ID: box.id(), Key: b64.EncodeToString(box.public()), Sign: sign.id(), SignKey: sign.pub}
		if box.mc != nil {
			mc, err := box.publicMcEliece()
			if err != nil {
				return err
			}
			card.McEliece = b64.EncodeToString(mc)
		}
		out, _ := json.MarshalIndent(card, "", "  ")
		fmt.Println(string(out))
		return nil
	}
	level := levelName(box.level())
	if len(box.seed) == wideSize {
		level += "; its secret and what it shares have 512 bits"
	}
	fmt.Printf("id    %s\nsign  %s\nlevel %s\n", box.id(), sign.id(), level)
	return nil
}

// hostRequires reads the settings file `require`: one word a line, each
// something this host asks of what it runs, beyond what a capsule's own
// policy says. A word it does not know is an error, not something to ignore.
//
//	outer   an encrypted capsule must carry capsule's own cipher over the
//	        standard one, and what this host encrypts itself carries it too
//	verity  a capsule runs only from files the kernel holds under fs-verity
func hostRequires(word string) (bool, error) {
	file := filepath.Join(configDir(), "require")
	raw, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	found := false
	for _, line := range strings.Split(string(raw), "\n") {
		line, _, _ = strings.Cut(line, "#")
		switch line = strings.TrimSpace(line); line {
		case "":
		case "outer", "verity":
			found = found || line == word
		default:
			return false, fmt.Errorf("%s: %q is not something a host can require (known: outer, verity)", file, line)
		}
	}
	return found, nil
}
