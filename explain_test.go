package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The lines of `inspect -explain` are made apart from the decision a start
// makes. This holds the two together: for every state below the first line
// that fails says what the decision says, and no line fails where the
// decision is to run.
func TestExplainSaysWhatAStartDecides(t *testing.T) {
	newHost(t)
	keys := t.TempDir()
	key, id := newKey(t, keys, "dev")
	otherKey, _ := newKey(t, keys, "other")
	aliceKey, alice := newKey(t, keys, "alice")
	bobKey, bob := newKey(t, keys, "bob")
	trusted := trustSet{id: true}
	self, err := hostBoxKey()
	must(t, err)
	selfFile, selfID := hostFile(t, self)
	strangerFile, strangerID := hostFile(t, randomHost(t))
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	approvals := `{"name":"app","command":["/x"],"policy":{"approvals":{"required":2,"signers":["` + alice + `","` + bob + `"]}}}`

	cases := []struct {
		name     string
		manifest string
		sealWith string
		prepare  func(dir string)
		fails    []string // the checks that must fail, in order
	}{
		{name: "sound", manifest: plain},
		{name: "too early", manifest: `{"name":"app","command":["/x"],"policy":{"not_before":"2026-06-02T00:00:00Z"}}`, fails: []string{"window"}},
		{name: "expired", manifest: `{"name":"app","command":["/x"],"policy":{"expires":"2026-06-01T00:00:00Z"}}`, fails: []string{"window"}},
		{name: "in its window", manifest: `{"name":"app","command":["/x"],"policy":{"not_before":"2026-05-01T00:00:00Z","expires":"2026-07-01T00:00:00Z"}}`},
		{name: "another host's", manifest: `{"name":"app","command":["/x"],"policy":{"hosts":["` + strangerID + `"]}}`, fails: []string{"hosts"}},
		{name: "this host's", manifest: `{"name":"app","command":["/x"],"policy":{"hosts":["` + selfID + `"]}}`},
		{name: "no approvals", manifest: approvals, fails: []string{"approvals"}},
		{name: "one approval", manifest: approvals, prepare: func(dir string) { must(t, cmdApprove([]string{"-key", aliceKey, dir})) }, fails: []string{"approvals"}},
		{name: "both approvals", manifest: approvals, prepare: func(dir string) {
			must(t, cmdApprove([]string{"-key", aliceKey, dir}))
			must(t, cmdApprove([]string{"-key", bobKey, dir}))
		}},
		{name: "unknown signer", manifest: plain, sealWith: otherKey, fails: []string{"signer"}},
		{name: "manifest changed", manifest: plain, prepare: func(dir string) {
			must(t, os.WriteFile(filepath.Join(dir, "capsule.json"), []byte(strings.Replace(plain, `"app"`, `"apq"`, 1)), 0o644))
		}, fails: []string{"manifest"}},
		{name: "a file changed", manifest: plain, prepare: func(dir string) {
			must(t, os.WriteFile(filepath.Join(dir, "rootfs", "added"), []byte("x"), 0o644))
		}, fails: []string{"files"}},
		{name: "revoked", manifest: plain, prepare: func(dir string) {
			seal, err := readSeal(dir)
			must(t, err)
			must(t, os.WriteFile(filepath.Join(configDir(), "revoked"), []byte(seal.id()+"\n"), 0o644))
		}, fails: []string{"revoked"}},
		// The reason for all of this: several things wrong, and each of them said in one go.
		{name: "three things wrong", manifest: approvals, sealWith: otherKey, prepare: func(dir string) {
			must(t, cmdApprove([]string{"-key", aliceKey, dir}))
			must(t, os.WriteFile(filepath.Join(dir, "rootfs", "added"), []byte("x"), 0o644))
		}, fails: []string{"signer", "approvals", "files"}},
	}
	for _, c := range cases {
		os.Remove(filepath.Join(configDir(), "revoked"))
		dir := newCapsule(t, c.manifest)
		with := key
		if c.sealWith != "" {
			with = c.sealWith
		}
		_, err := sealCapsule(dir, with, []string{selfFile, strangerFile})
		must(t, err)
		if c.prepare != nil {
			c.prepare(dir)
		}
		checks := explainHere(dir, trusted, now)
		var failed []string
		for _, ch := range checks {
			if ch.Result == "fail" {
				failed = append(failed, ch.Name)
			}
		}
		if strings.Join(failed, ",") != strings.Join(c.fails, ",") {
			t.Errorf("%s: failed checks %v, want %v", c.name, failed, c.fails)
		}
		verdict := verdictHere(dir, trusted, now)
		first := firstFail(checks)
		switch {
		case verdict == nil && first != nil:
			t.Errorf("%s: a start would run it, and the check %q fails: %s", c.name, first.Name, first.Detail)
		case verdict != nil && first == nil:
			t.Errorf("%s: a start would refuse (%v), and no check fails", c.name, verdict)
		case verdict != nil && first.Detail != verdict.Error():
			t.Errorf("%s: a start says %q, the first failed check says %q", c.name, verdict, first.Detail)
		}
		for _, ch := range checks {
			if ch.Result == "fail" && ch.Turn == "" {
				t.Errorf("%s: the failed check %q does not say what would turn it", c.name, ch.Name)
			}
		}
	}

	// Who is missing, and whose approval lapsed.
	dir := newCapsule(t, approvals)
	_, err = sealCapsule(dir, key, nil)
	must(t, err)
	must(t, cmdApprove([]string{"-key", aliceKey, dir}))
	seal, err := readSeal(dir)
	must(t, err)
	m, _, err := loadManifest(dir)
	must(t, err)
	missing, lapsed := approvalsMissing(dir, seal.id(), m.Policy.Approvals, now)
	if len(missing) != 1 || missing[0] != bob || len(lapsed) != 0 {
		t.Errorf("missing %v lapsed %v, want bob missing and none lapsed", missing, lapsed)
	}
	must(t, cmdApprove([]string{"-key", bobKey, "-days", "1", dir}))
	missing, lapsed = approvalsMissing(dir, seal.id(), m.Policy.Approvals, time.Now().AddDate(0, 0, 2))
	if len(missing) != 1 || missing[0] != bob || len(lapsed) != 1 || lapsed[0] != bob {
		t.Errorf("two days on: missing %v lapsed %v, want bob's approval lapsed", missing, lapsed)
	}
}
