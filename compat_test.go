package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// compatFixtures returns the folders of testdata/compat, one for each release
// whose sealed capsules are kept, and fails if there are none: a promise
// that nothing checks is not being kept.
func compatFixtures(t *testing.T) []string {
	t.Helper()
	dirs, err := filepath.Glob("testdata/compat/*/signer.id")
	must(t, err)
	if len(dirs) == 0 {
		t.Fatal("testdata/compat holds no capsules sealed by earlier releases")
	}
	for i, d := range dirs {
		dirs[i] = filepath.Dir(d)
	}
	return dirs
}

func compatTrust(t *testing.T, dir string) trustSet {
	t.Helper()
	id, err := os.ReadFile(filepath.Join(dir, "signer.id"))
	must(t, err)
	return trustSet{strings.TrimSpace(string(id)): true}
}

// What a release of capsule sealed, this code still accepts: the seal reads,
// the signature holds, the manifest and the files are the ones signed. The
// encrypted ones are opened in compat_linux_test.go.
func TestSealedByEarlierReleases(t *testing.T) {
	for _, dir := range compatFixtures(t) {
		release := filepath.Base(dir)
		trusted := compatTrust(t, dir)
		t.Run(release+"/plain", func(t *testing.T) {
			must(t, verifyCapsule(filepath.Join(dir, "plain"), trusted))
		})
		for _, name := range []string{"encrypted", "outer"} {
			t.Run(release+"/"+name, func(t *testing.T) {
				sc, err := openCapsule(filepath.Join(dir, name), trusted)
				must(t, err)
				if !sc.Seal.Encrypted || len(sc.Seal.Recipients) != 1 {
					t.Fatalf("the seal reads as encrypted=%v for %d hosts, not as encrypted for one", sc.Seal.Encrypted, len(sc.Seal.Recipients))
				}
				if sc.Manifest.Name != "compat-"+name {
					t.Fatalf("the manifest reads as %q", sc.Manifest.Name)
				}
			})
		}
		// The fixtures are only worth something if a change to them is still noticed.
		t.Run(release+"/a stranger's key", func(t *testing.T) {
			wantErr(t, verifyCapsule(filepath.Join(dir, "plain"), trustSet{"someone else": true}), "does not trust")
		})
	}
}
