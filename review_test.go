package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// `inspect` must say what `run` would do for a capsule with no runs left, and
// must use nothing up by asking.
func TestRunsLeftAgreesWithCountRun(t *testing.T) {
	newHost(t)
	keys := t.TempDir()
	key, id := newKey(t, keys, "dev")
	trusted := trustSet{id: true}
	dir := newCapsule(t, `{"name":"app","command":["/x"],"policy":{"max_runs":2}}`)
	_, err := sealCapsule(dir, key, nil)
	must(t, err)
	sc, err := openCapsule(dir, trusted)
	must(t, err)
	now := time.Now()

	for i := 0; i < 5; i++ { // asking any number of times counts nothing
		must(t, runsLeft(dir, sc, now))
	}
	if _, err := os.Stat(filepath.Join(dataDir(), "runs")); !os.IsNotExist(err) {
		t.Fatal("asking whether runs are left wrote something")
	}
	must(t, countRun(dir, sc, now))
	must(t, runsLeft(dir, sc, now))
	must(t, countRun(dir, sc, now))
	wantErr(t, runsLeft(dir, sc, now), "already ran 2 of 2")
	wantErr(t, countRun(dir, sc, now), "already ran 2 of 2")

	// Across a fleet: the answer comes from the ledger, and takes no slot.
	asA, asB := twoHosts(t)
	asA()
	fleet := newCapsule(t, `{"name":"fleet","command":["/x"],"policy":{"max_runs":1,"fleet":true}}`)
	_, err = sealCapsule(fleet, key, nil)
	must(t, err)
	fsc, err := openCapsule(fleet, trusted)
	must(t, err)
	must(t, runsLeft(fleet, fsc, now))
	must(t, runsLeft(fleet, fsc, now))
	must(t, countRun(fleet, fsc, now))
	asB()
	wantErr(t, runsLeft(fleet, fsc, now), "all 1 fleet-wide runs have been used")
	wantErr(t, countRun(fleet, fsc, now), "all 1 fleet-wide runs have been used")
}

// What would not count, or would not hold, is said instead of done quietly.
func TestSaidWhenNothingIsChecked(t *testing.T) {
	newHost(t)
	keys := t.TempDir()
	key, _ := newKey(t, keys, "dev")
	self, err := hostBoxKey()
	must(t, err)
	selfFile, selfID := hostFile(t, self)

	plainDir := newCapsule(t, plain)
	wantErr(t, cmdSeal([]string{"-key", key, "-host", selfFile, plainDir}), "names no hosts")
	if _, err := os.Stat(filepath.Join(plainDir, "capsule.seal")); !os.IsNotExist(err) {
		t.Fatal("a seal was written by a seal -host that was refused")
	}
	must(t, cmdSeal([]string{"-key", key, "-host", selfFile, newCapsule(t, `{"name":"app","command":["/x"],"policy":{"hosts":["`+selfID+`"]}}`)}))

	must(t, cmdSeal([]string{"-key", key, plainDir}))
	wantErr(t, cmdApprove([]string{"-key", key, plainDir}), "asks for no approvals")
	if _, err := os.Stat(filepath.Join(plainDir, "capsule.approvals")); !os.IsNotExist(err) {
		t.Fatal("an approval that cannot count was recorded")
	}

	for manifest, want := range map[string]string{
		`{"name":"a","command":["/x"]}`:                                    "memory or processes",
		`{"name":"a","command":["/x"],"limits":{"memory":"32M"}}`:          "processes",
		`{"name":"a","command":["/x"],"limits":{"pids":8,"cpus":1}}`:       "memory",
		`{"name":"a","command":["/x"],"limits":{"memory":"32M","pids":8}}`: "",
		`{"name":"a","kind":"data"}`:                                       "",
	} {
		m, _, err := loadManifest(newCapsule(t, manifest))
		must(t, err)
		if got := noLimits(m); got != want {
			t.Errorf("%s: no limit on %q, want %q", manifest, got, want)
		}
	}
}
