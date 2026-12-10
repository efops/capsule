package main

import (
	"os"
	"path/filepath"
	"testing"
)

// The encrypted capsules a release sealed still open on the host they were
// sealed for, and what comes out is what was signed: with the standard
// cipher alone, and with capsule's own over it, in Go and, where the
// program is there, in Rust.
func TestSealedByEarlierReleasesOpens(t *testing.T) {
	for _, dir := range compatFixtures(t) {
		release := filepath.Base(dir)
		trusted := compatTrust(t, dir)
		secret, err := os.ReadFile(filepath.Join(dir, "host.secret"))
		must(t, err)
		for _, name := range []string{"encrypted", "outer"} {
			for _, mode := range []string{"off", ""} {
				label := release + "/" + name
				if mode == "off" {
					label += "/go"
				} else {
					label += "/as found"
				}
				t.Run(label, func(t *testing.T) {
					// The host of the fixtures, in a place of its own: nothing here writes into testdata.
					config := t.TempDir()
					must(t, os.WriteFile(filepath.Join(config, "host.key"), secret, 0o600))
					t.Setenv("CAPSULE_CONFIG", config)
					t.Setenv("CAPSULE_DATA", t.TempDir())
					t.Setenv("CAPSULE_CIPHER", mode)

					capsule := filepath.Join(dir, name)
					sc, err := openCapsule(capsule, trusted)
					must(t, err)
					out := filepath.Join(t.TempDir(), "rootfs")
					must(t, decryptRootfs(filepath.Join(capsule, "rootfs.enc"), sc, out))
					got, err := hashRootfs(out)
					must(t, err)
					if got != sc.Seal.Rootfs {
						t.Fatalf("what was opened is %s, what was sealed is %s", got, sc.Seal.Rootfs)
					}
					motd, err := os.ReadFile(filepath.Join(out, "etc/motd"))
					must(t, err)
					if string(motd) != "a capsule sealed by capsule "+release+"\n" {
						t.Fatalf("etc/motd reads %q", motd)
					}
				})
			}
		}
	}
}
