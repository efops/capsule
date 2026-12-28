package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const someKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
const someSeal = "sha256:0000000000000000000000000000000000000000000000000000000000000000"

func TestDataManifests(t *testing.T) {
	for manifest, want := range map[string]string{
		`{"name":"m","kind":"model"}`:                                                                                                                    `kind, when set, is "data"`,
		`{"name":"m","kind":"data","command":["/x"]}`:                                                                                                    "holds only files",
		`{"name":"m","kind":"data","network":"host"}`:                                                                                                    "holds only files",
		`{"name":"m","kind":"data","volumes":[{"name":"v","path":"/v"}]}`:                                                                                "holds only files",
		`{"name":"m","kind":"data","data":[{"name":"x","path":"/x","signer":"` + someKey + `"}]}`:                                                        "holds only files",
		`{"name":"m","kind":"data","policy":{"max_runs":3}}`:                                                                                             "are for programs",
		`{"name":"m","kind":"data","policy":{"hosts":["` + someKey + `"]}}`:                                                                              "are for programs",
		`{"name":"m","kind":"data","policy":{"permits":["` + someKey + `"]}}`:                                                                            "are for programs",
		`{"name":"m","kind":"data","policy":{"not_before":"2030-01-01T00:00:00Z","expires":"2029-01-01T00:00:00Z"}}`:                                     "not_before must be earlier",
		`{"name":"a","command":["/x"],"data":[{"name":"m","path":"/m"}]}`:                                                                                "say which one",
		`{"name":"a","command":["/x"],"data":[{"name":"m","path":"/m","seal":"abc"}]}`:                                                                   "seal is the line",
		`{"name":"a","command":["/x"],"data":[{"name":"m","path":"/m","signer":"short"}]}`:                                                               "is not a key id",
		`{"name":"a","command":["/x"],"data":[{"name":"M","path":"/m","seal":"` + someSeal + `"}]}`:                                                      "name must match",
		`{"name":"a","command":["/x"],"data":[{"name":"m","path":"m","seal":"` + someSeal + `"}]}`:                                                       "clean absolute path",
		`{"name":"a","command":["/x"],"data":[{"name":"m","path":"/proc/m","seal":"` + someSeal + `"}]}`:                                                 "clean absolute path",
		`{"name":"a","command":["/x"],"data":[{"name":"m","path":"/m","seal":"` + someSeal + `"},{"name":"m","path":"/n","seal":"` + someSeal + `"}]}`:   "used twice",
		`{"name":"a","command":["/x"],"data":[{"name":"m","path":"/m","seal":"` + someSeal + `"}],"volumes":[{"name":"v","path":"/m"}]}`:                 "its path is taken",
		`{"name":"a","command":["/x"],"data":[{"name":"m","path":"/m","seal":"` + someSeal + `"}],"volumes":[{"name":"v","path":"/m/cache"}]}`:           "nothing is mounted inside data",
		`{"name":"a","command":["/x"],"data":[{"name":"m","path":"/m","seal":"` + someSeal + `"},{"name":"n","path":"/m/n","seal":"` + someSeal + `"}]}`: "nothing is mounted inside data",
	} {
		if _, err := parseManifest([]byte(manifest)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s\n  got %v, want an error containing %q", manifest, err, want)
		}
	}
	for _, manifest := range []string{
		`{"name":"m","kind":"data"}`,
		`{"name":"m","kind":"data","policy":{"expires":"2099-01-01T00:00:00Z","approvals":{"required":1,"signers":["` + someKey + `"]},"fleet":true}}`,
		`{"name":"a","command":["/x"],"data":[{"name":"m","path":"/m","signer":"` + someKey + `"},{"name":"n","path":"/data/n","seal":"` + someSeal + `","signer":"` + someKey + `"}],"volumes":[{"name":"v","path":"/data"}]}`,
	} {
		if _, err := parseManifest([]byte(manifest)); err != nil {
			t.Errorf("%s\n  refused: %v", manifest, err)
		}
	}
}

// hold puts a sealed data capsule into the host's records, as `capsule data
// add` does after it has taken the files, with the time it was added.
func hold(t *testing.T, dir string, added int64) heldData {
	t.Helper()
	s, err := readSeal(dir)
	must(t, err)
	rec := dataRecordDir(s.id())
	must(t, os.MkdirAll(rec, 0o700))
	for _, name := range []string{"capsule.json", "capsule.seal"} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		must(t, err)
		must(t, os.WriteFile(filepath.Join(rec, name), raw, 0o600))
	}
	must(t, os.WriteFile(filepath.Join(rec, "added.json"), []byte(`{"added":`+strconv.FormatInt(added, 10)+`}`), 0o600))
	return heldData{Seal: s.id(), Signer: keyID(s.PublicKey)}
}

func TestFindData(t *testing.T) {
	newHost(t)
	keys := t.TempDir()
	dev, devID := newKey(t, keys, "dev")
	other, otherID := newKey(t, keys, "other")
	trusted := trustSet{devID: true}
	now := time.Now()
	sealed := func(manifest, key string, mark string) string {
		dir := newCapsule(t, manifest)
		must(t, os.WriteFile(filepath.Join(dir, "rootfs/mark"), []byte(mark), 0o644))
		_, err := sealCapsule(dir, key, nil)
		must(t, err)
		return dir
	}
	first := hold(t, sealed(`{"name":"llm","kind":"data"}`, dev, "one"), 1000)
	second := hold(t, sealed(`{"name":"llm","kind":"data"}`, dev, "two"), 2000)
	theirs := hold(t, sealed(`{"name":"llm","kind":"data"}`, other, "three"), 3000)
	expired := hold(t, sealed(`{"name":"old","kind":"data","policy":{"expires":"2001-01-01T00:00:00Z"}}`, dev, "four"), 4000)

	if got := listData(); len(got) != 4 || got[0].Seal != expired.Seal || got[3].Seal != first.Seal {
		t.Fatalf("the host's data, newest first: %+v", got)
	}
	// By seal: that one, whatever came later.
	if h, _, err := findData(DataRef{Name: "llm", Path: "/m", Seal: first.Seal}, trusted, now); err != nil || h.Seal != first.Seal {
		t.Errorf("by seal: %v %v", h.Seal, err)
	}
	// By signer alone: the one of that name this key sealed that the host was given last.
	if h, _, err := findData(DataRef{Name: "llm", Path: "/m", Signer: devID}, trusted, now); err != nil || h.Seal != second.Seal {
		t.Errorf("by signer: got %v, want the later one %v: %v", h.Seal, second.Seal, err)
	}
	for what, c := range map[string]struct {
		ref  DataRef
		want string
	}{
		"not held":                    {DataRef{Name: "words", Path: "/m", Signer: devID}, "not on this host"},
		"another seal of that name":   {DataRef{Name: "llm", Path: "/m", Seal: someSeal}, "not the one asked for"},
		"the seal, by another signer": {DataRef{Name: "llm", Path: "/m", Seal: first.Seal, Signer: otherID}, "not the one asked for"},
		"a signer the host distrusts": {DataRef{Name: "llm", Path: "/m", Seal: theirs.Seal}, "sealed by a key this host does not trust"},
		"past its time":               {DataRef{Name: "old", Path: "/m", Signer: devID}, "expired at"},
	} {
		if _, _, err := findData(c.ref, trusted, now); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want an error containing %q", what, err, c.want)
		}
	}
	// A record that was changed is not believed: the seal in it is checked.
	must(t, os.WriteFile(filepath.Join(dataRecordDir(second.Seal), "capsule.json"), []byte(`{"name":"llm","kind":"data","policy":{"fleet":false}}`), 0o600))
	if _, _, err := findData(DataRef{Name: "llm", Path: "/m", Seal: second.Seal}, trusted, now); err == nil || !strings.Contains(err.Error(), "changed after sealing") {
		t.Errorf("a changed record: %v", err)
	}
	// Revoked here: refused like a program.
	must(t, revokeHere(first.Seal))
	if _, _, err := findData(DataRef{Name: "llm", Path: "/m", Seal: first.Seal}, trusted, now); err == nil || !strings.Contains(err.Error(), "revoked") {
		t.Errorf("a revoked data capsule: %v", err)
	}
}
