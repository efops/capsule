package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const trustDir = "/etc/capsule/trust.d"

var digestRE = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// archiveRE is the form of Seal.Archive.
var archiveRE = regexp.MustCompile(`^sha512:[0-9a-f]{128}$`)

// Seal is capsule.seal: the two hashes and a signature over them. The
// recipients are outside the signature: changing them can only stop the
// rootfs decrypting, and what does decrypt is still checked against Rootfs.
//
// Archive is the SHA-512 of rootfs.enc, for an archive that carries
// capsule's own cipher (seal -outer), and is under the signature: such an
// archive is compared with it before that cipher is given a byte of it, so
// that the first code to handle what nobody has vouched for is a standard
// hash. Seals made before 0.23.0 have none and open as they always did.
type Seal struct {
	Version    int         `json:"version"`
	Rootfs     string      `json:"rootfs"`
	Manifest   string      `json:"manifest"`
	Archive    string      `json:"archive,omitempty"`
	PublicKey  string      `json:"public_key"`
	Signature  string      `json:"signature"`
	Encrypted  bool        `json:"encrypted,omitempty"` // rootfs is shipped as rootfs.enc
	Recipients []recipient `json:"recipients,omitempty"`
	Timelock   *timelock   `json:"timelock,omitempty"`
}

// message is what the signature is over. A seal that names its archive is
// signed under another heading, so the name cannot be taken out of it, nor
// put into one that was signed without.
func (s Seal) message() []byte {
	if s.Archive != "" {
		return []byte("capsule-seal-v2\n" + s.Rootfs + "\n" + s.Manifest + "\n" + s.Archive + "\n")
	}
	return s.content()
}

func (s Seal) content() []byte {
	return []byte("capsule-seal-v1\n" + s.Rootfs + "\n" + s.Manifest + "\n")
}

// id names one exact sealed capsule: approvals, revocations and run counts
// refer to it. It is the files and the manifest, not the archive: the same
// capsule sealed again, for other hosts, is the same capsule.
func (s Seal) id() string { return digest(s.content()) }

var errArchiveChanged = errors.New("rootfs.enc is not the archive that was sealed")

// archiveSum is the SHA-512 of everything r holds, in the form of Seal.Archive.
func archiveSum(r io.Reader) (string, error) {
	h := sha512.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return "sha512:" + hex.EncodeToString(h.Sum(nil)), nil
}

func readSeal(dir string) (Seal, error) {
	var s Seal
	raw, err := os.ReadFile(filepath.Join(dir, "capsule.seal"))
	if errors.Is(err, fs.ErrNotExist) {
		return s, errors.New("capsule is not sealed")
	} else if err != nil {
		return s, err
	}
	if err := json.Unmarshal(raw, &s); err != nil || s.Version != 1 || !digestRE.MatchString(s.Rootfs) || (s.Archive != "" && !archiveRE.MatchString(s.Archive)) {
		return s, errors.New("capsule.seal is malformed")
	}
	return s, nil
}

// sealedCapsule is a capsule whose seal has been checked against trusted keys.
type sealedCapsule struct {
	Manifest    Manifest
	ManifestRaw []byte
	Seal        Seal
	ID          string
}

func digest(b []byte) string {
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// permBits are the mode bits a rootfs entry keeps.
const permBits = fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky

// hashRootfs hashes the tree deterministically: path, type and permission
// bits, then the link target or file contents. Ownership is not an input:
// the runtime makes every file root-owned when it imports the rootfs.
func hashRootfs(root string) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		mode := info.Mode()
		if mode&fs.ModeSymlink != 0 {
			mode = fs.ModeSymlink // link permissions differ between systems and mean nothing
		}
		fmt.Fprintf(h, "%q %o ", filepath.ToSlash(rel), uint32(mode&(fs.ModeType|permBits)))
		switch {
		case mode.IsDir():
		case mode&fs.ModeSymlink != 0:
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			fmt.Fprintf(h, "%q", target)
		case mode.IsRegular():
			f, err := os.Open(p)
			if err != nil {
				return err
			}
			fh := sha256.New()
			_, err = io.Copy(fh, f)
			f.Close()
			if err != nil {
				return err
			}
			fmt.Fprintf(h, "%x", fh.Sum(nil))
		default:
			return fmt.Errorf("%s: devices, sockets and fifos are not allowed in a rootfs", rel)
		}
		h.Write([]byte{'\n'})
		return nil
	})
	if err != nil {
		return "", err
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

// loadTrust reads the host's trusted public keys plus any given on the command line.
func loadTrust(extra []string) (trustSet, error) {
	paths, _ := filepath.Glob(filepath.Join(trustDir, "*.pub"))
	if own := filepath.Join(configDir(), "trust.d"); own != trustDir {
		// A user's own settings can add keys for what that user runs, as -trust does.
		more, _ := filepath.Glob(filepath.Join(own, "*.pub"))
		paths = append(paths, more...)
	}
	trusted := trustSet{}
	for _, p := range append(paths, extra...) {
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		id := keyID(string(raw))
		if id == "" {
			return nil, fmt.Errorf("%s: not a capsule public key (keys from older builds must be made again with keygen)", p)
		}
		trusted[id] = true
	}
	return trusted, nil
}

// openCapsule reads the seal and manifest once and checks the signature was
// made by a trusted key. The manifest it returns is parsed from the bytes
// that were verified.
func openCapsule(dir string, trusted trustSet) (sealedCapsule, error) {
	var sc sealedCapsule
	if len(trusted) == 0 {
		return sc, fmt.Errorf("no trusted keys (add one to %s or pass -trust)", trustDir)
	}
	s, err := readSeal(dir)
	if err != nil {
		return sc, err
	}
	if id := keyID(s.PublicKey); id == "" {
		return sc, errors.New("capsule.seal is malformed")
	} else if !trusted[id] {
		return sc, errors.New("sealed by a key this host does not trust")
	}
	if !verifySig(s.PublicKey, s.Signature, s.message()) {
		return sc, errors.New("seal signature is invalid")
	}
	manifest, err := os.ReadFile(filepath.Join(dir, "capsule.json"))
	if err != nil {
		return sc, err
	}
	if digest(manifest) != s.Manifest {
		return sc, errors.New("capsule.json was changed after sealing")
	}
	m, err := parseManifest(manifest)
	return sealedCapsule{Manifest: m, ManifestRaw: manifest, Seal: s, ID: s.id()}, err
}

// verifyCapsule checks the seal and, when the rootfs is not encrypted, the rootfs in place.
func verifyCapsule(dir string, trusted trustSet) error {
	sc, err := openCapsule(dir, trusted)
	if err != nil || sc.Seal.Encrypted {
		return err
	}
	got, err := hashRootfs(filepath.Join(dir, "rootfs"))
	if err != nil {
		return err
	}
	if got != sc.Seal.Rootfs {
		return errors.New("rootfs was changed after sealing")
	}
	return nil
}

// cmdKeygen writes a private key, its public key and that key's id.
func cmdKeygen(args []string) error {
	fl := flag.NewFlagSet("keygen", flag.ExitOnError)
	want, err := wantedLevel()
	if err != nil {
		return err
	}
	want = min(want, level7) // 9 is a level hosts have: its signing keys are level 7 keys
	level := fl.Int("level", want, "5, or 7 for a third signature that rests on a hash function alone, at 50 KB a signature")
	fl.Parse(args)
	args = fl.Args()
	if len(args) != 1 || !validLevel(*level) {
		return errors.New("usage: capsule keygen [-level 5|7] <name>")
	}
	seed := make([]byte, 32)
	if _, err := rand.Read(seed); err != nil {
		return err
	}
	key := newSignerAt(seed, *level)
	keyFile, err := os.OpenFile(args[0]+".key", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer keyFile.Close()
	if _, err := fmt.Fprintln(keyFile, encodeSeed(seed, *level)); err != nil {
		return err
	}
	if err := os.WriteFile(args[0]+".pub", []byte(key.pub+"\n"), 0o644); err != nil {
		return err
	}
	return os.WriteFile(args[0]+".id", []byte(key.id()+"\n"), 0o644)
}

// outerLayer says whether what is sealed in this run gets capsule's own cipher over the standard one.
var outerLayer bool

func cmdSeal(args []string) error {
	fl := flag.NewFlagSet("seal", flag.ExitOnError)
	keyPath := fl.String("key", "", "private key file")
	var hosts ruleFlag
	fl.Var(&hosts, "host", "host file from `capsule host -export`, one for each id in policy.hosts (repeatable)")
	var shared ruleFlag
	fl.Var(&shared, "shared", "for a level 7 host: its secret from `capsule host -secret` (repeatable)")
	outer := fl.Bool("outer", false, "when the capsule is encrypted: lay capsule's own cipher over the standard one, under a key of its own")
	fl.Parse(args)
	if fl.NArg() != 1 || *keyPath == "" {
		return errors.New("usage: capsule seal -key <file> [-host <host file> [-shared <secret file>]]... [-outer] <dir>")
	}
	outerLayer = *outer
	if err := loadSharedSecrets(shared); err != nil {
		return err
	}
	m, _, err := loadManifest(fl.Arg(0))
	if err != nil {
		return err
	}
	if len(hosts) > 0 {
		// -host only gives the keys of the hosts the manifest names. Without
		// policy.hosts nothing would be encrypted or held to a host, and the
		// capsule would run anywhere while looking as if it could not.
		if m.Policy == nil || len(m.Policy.Hosts) == 0 {
			return errors.New("-host was given, but the manifest names no hosts, so the capsule would not be encrypted or held to any host. Put each host's id in policy.hosts (`capsule host` prints it) and seal again")
		}
	}
	s, err := sealCapsule(fl.Arg(0), *keyPath, hosts)
	if err != nil {
		return err
	}
	fmt.Println("sealed", s.id()) // the name inspect, build and the log give it
	if missing := noLimits(m); missing != "" {
		fmt.Fprintf(os.Stderr, "capsule: warning: the manifest sets no limit on %s, so the capsule may use all the host has. Set limits (memory, pids) in the manifest and seal again\n", missing)
	}
	return nil
}

// noLimits names what a program's manifest leaves without a limit, of the two
// a program can take a host down by: memory and the number of processes. CPU
// time without a limit is shared out by the kernel, and is not warned about.
// A data capsule runs nothing and has no limits.
func noLimits(m Manifest) string {
	if m.Kind == "data" {
		return ""
	}
	var missing []string
	if m.Limits.Memory == "" {
		missing = append(missing, "memory")
	}
	if m.Limits.Pids == 0 {
		missing = append(missing, "processes")
	}
	return strings.Join(missing, " or ")
}

// sealCapsule hashes and signs a capsule directory. A host list or a time
// lock is only enforceable as encryption, so either one also writes
// rootfs.enc, readable only by those hosts and only after that time.
func sealCapsule(dir, keyPath string, hostFiles []string) (Seal, error) {
	var s Seal
	key, err := loadSigner(keyPath)
	if err != nil {
		return s, err
	}
	hostKeys, err := loadHostKeys(hostFiles)
	if err != nil {
		return s, err
	}
	m, manifest, err := loadManifest(dir)
	if err != nil {
		return s, err
	}
	rootfs, err := hashRootfs(filepath.Join(dir, "rootfs"))
	if err != nil {
		return s, err
	}
	s = Seal{Version: 1, Rootfs: rootfs, Manifest: digest(manifest)}
	os.Remove(filepath.Join(dir, "rootfs.enc")) // never leave one from an earlier seal beside a new seal
	if p := m.Policy; p != nil && (len(p.Hosts) > 0 || p.Timelock) {
		var hostPart, timePart []byte
		if len(p.Hosts) > 0 {
			hostPart = make([]byte, 32)
			if outerLayer {
				hostPart = make([]byte, outer2Key) // all the key capsule's own cipher takes
			}
			rand.Read(hostPart)
			for _, host := range p.Hosts {
				pub, ok := hostKeys[host]
				if !ok {
					return s, fmt.Errorf("policy.hosts lists %s but its host file was not given; run `capsule host -export` on that host and pass the file with -host", host)
				}
				r, err := wrapKey(hostPart, pub)
				if err != nil {
					return s, fmt.Errorf("policy.hosts: %w", err)
				}
				s.Recipients = append(s.Recipients, r)
			}
		}
		if p.Timelock {
			timePart = make([]byte, 32)
			rand.Read(timePart)
			if s.Timelock, err = lockKey(timePart, *p.NotBefore); err != nil {
				return s, err
			}
		}
		out, err := os.Create(filepath.Join(dir, "rootfs.enc"))
		if err != nil {
			return s, err
		}
		// Under capsule's own cipher the archive itself goes under the signature.
		whole := sha512.New()
		if err := encryptTreeUnder(filepath.Join(dir, "rootfs"), io.MultiWriter(out, whole), sealingKey(hostPart, timePart, outerLayer), outerLayer); err != nil {
			out.Close()
			return s, err
		}
		if err := out.Close(); err != nil {
			return s, err
		}
		s.Encrypted = true
		if outerLayer {
			s.Archive = "sha512:" + hex.EncodeToString(whole.Sum(nil))
		}
	}
	s.PublicKey = key.pub
	s.Signature = key.sign(s.message())
	out, _ := json.MarshalIndent(s, "", "  ")
	return s, os.WriteFile(filepath.Join(dir, "capsule.seal"), append(out, '\n'), 0o644)
}

// trustFlag collects repeated -trust flags.
type trustFlag []string

func (t *trustFlag) String() string     { return strings.Join(*t, ",") }
func (t *trustFlag) Set(v string) error { *t = append(*t, v); return nil }

func cmdVerify(args []string) error {
	fl := flag.NewFlagSet("verify", flag.ExitOnError)
	var trust trustFlag
	fl.Var(&trust, "trust", "extra trusted public key file")
	fl.Parse(args)
	if fl.NArg() != 1 {
		return errors.New("usage: capsule verify [-trust <pub>] <dir>")
	}
	keys, err := loadTrust(trust)
	if err != nil {
		return err
	}
	if err := verifyCapsule(fl.Arg(0), keys); err != nil {
		return err
	}
	fmt.Println("ok")
	return nil
}
