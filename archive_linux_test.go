package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A capsule sealed with capsule's own cipher over the standard one names its
// archive under the signature, and the archive is compared with that name
// before the cipher is given any of it.
func TestArchiveUnderTheSeal(t *testing.T) {
	newHost(t)
	t.Setenv("CAPSULE_CIPHER", "off") // the Go code, so that the test does not depend on a program beside it
	keys := t.TempDir()
	key, id := newKey(t, keys, "dev")
	trusted := trustSet{id: true}
	self, err := hostBoxKey()
	must(t, err)
	selfFile, selfID := hostFile(t, self)
	manifest := `{"name":"app","command":["/bin/app"],"policy":{"hosts":["` + selfID + `"]}}`
	sealWith := func(dir string, outer bool) Seal {
		t.Helper()
		outerLayer = outer
		defer func() { outerLayer = false }()
		s, err := sealCapsule(dir, key, []string{selfFile})
		must(t, err)
		return s
	}
	opens := func(dir string) error {
		t.Helper()
		sc, err := openCapsule(dir, trusted)
		if err != nil {
			return err
		}
		out := filepath.Join(t.TempDir(), "rootfs")
		if err := decryptRootfs(filepath.Join(dir, "rootfs.enc"), sc, out); err != nil {
			return err
		}
		got, err := hashRootfs(out)
		must(t, err)
		if got != sc.Seal.Rootfs {
			t.Fatalf("what was opened is %s, what was sealed is %s", got, sc.Seal.Rootfs)
		}
		return nil
	}
	enc := func(dir string) string { return filepath.Join(dir, "rootfs.enc") }
	rewriteSeal := func(dir string, change func(map[string]any)) {
		t.Helper()
		path := filepath.Join(dir, "capsule.seal")
		raw, err := os.ReadFile(path)
		must(t, err)
		var fields map[string]any
		must(t, json.Unmarshal(raw, &fields))
		change(fields)
		raw, err = json.Marshal(fields)
		must(t, err)
		must(t, os.WriteFile(path, raw, 0o644))
	}

	// Without the outer cipher nothing changes: no name, the seal of always.
	dir := newCapsule(t, manifest)
	bare := sealWith(dir, false)
	if bare.Archive != "" {
		t.Fatalf("a capsule sealed without -outer names its archive: %s", bare.Archive)
	}
	must(t, opens(dir))

	// With it, the archive is named, and the name is the archive's SHA-512.
	layered := sealWith(dir, true)
	if !archiveRE.MatchString(layered.Archive) {
		t.Fatalf("the seal names its archive as %q", layered.Archive)
	}
	f, err := os.Open(enc(dir))
	must(t, err)
	sum, err := archiveSum(f)
	f.Close()
	must(t, err)
	if sum != layered.Archive {
		t.Fatalf("the seal names %s, the archive is %s", layered.Archive, sum)
	}
	must(t, opens(dir))
	// The capsule is the same capsule, sealed either way: approvals and revocations go on applying.
	if bare.id() != layered.id() {
		t.Fatal("the capsule's id depends on how its archive was made")
	}

	// One bit of the outer cipher's own tag, the archive's last byte. Before
	// the archive was named, only that cipher could notice; now the hash
	// refuses first, and says so.
	good, err := os.ReadFile(enc(dir))
	must(t, err)
	bad := append([]byte(nil), good...)
	bad[len(bad)-1] ^= 1
	must(t, os.WriteFile(enc(dir), bad, 0o644))
	wantErr(t, opens(dir), "not the archive that was sealed")
	// Anywhere else, a byte more, a byte less, another archive altogether: the same.
	bad = append([]byte(nil), good...)
	bad[len(bad)/2] ^= 0x80
	must(t, os.WriteFile(enc(dir), bad, 0o644))
	wantErr(t, opens(dir), "not the archive that was sealed")
	must(t, os.WriteFile(enc(dir), append(append([]byte(nil), good...), 'x'), 0o644))
	wantErr(t, opens(dir), "not the archive that was sealed")
	must(t, os.WriteFile(enc(dir), good[:len(good)-1], 0o644))
	wantErr(t, opens(dir), "not the archive that was sealed")
	must(t, os.WriteFile(enc(dir), good, 0o644))
	must(t, opens(dir))

	// The name cannot be taken out of the seal, changed, or written wrongly.
	sealed, err := os.ReadFile(filepath.Join(dir, "capsule.seal"))
	must(t, err)
	rewriteSeal(dir, func(f map[string]any) { delete(f, "archive") })
	wantErr(t, opens(dir), "seal signature is invalid")
	must(t, os.WriteFile(filepath.Join(dir, "capsule.seal"), sealed, 0o644))
	rewriteSeal(dir, func(f map[string]any) { f["archive"] = "sha512:" + strings.Repeat("0", 128) })
	wantErr(t, opens(dir), "seal signature is invalid")
	must(t, os.WriteFile(filepath.Join(dir, "capsule.seal"), sealed, 0o644))
	rewriteSeal(dir, func(f map[string]any) { f["archive"] = "sha512:short" })
	wantErr(t, opens(dir), "malformed")
	must(t, os.WriteFile(filepath.Join(dir, "capsule.seal"), sealed, 0o644))

	// Nor put into a seal that was signed without it: an archive made
	// without the outer cipher, with a name added afterwards.
	sealWith(dir, false)
	f, err = os.Open(enc(dir))
	must(t, err)
	sum, err = archiveSum(f)
	f.Close()
	must(t, err)
	rewriteSeal(dir, func(f map[string]any) { f["archive"] = sum })
	wantErr(t, opens(dir), "seal signature is invalid")
}
