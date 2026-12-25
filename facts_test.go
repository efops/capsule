package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func twoGPUs(memory int64) *factGPUs {
	return &factGPUs{Kind: "nvidia", Driver: "620.70.10", Devices: []factGPU{
		{Index: 0, UUID: "GPU-00000000-5936-4e8c-b7b8-859f344d1c79", Model: "L4", Memory: memory},
		{Index: 1, UUID: "GPU-00000001-5936-4e8c-b7b8-859f344d1c79", Model: "L4", Memory: memory},
	}}
}

// What a host has said of its GPUs is held against what a capsule asks for,
// with what the fleet's record already puts on that host laid out first.
func TestGpusFromWhatAHostSaid(t *testing.T) {
	const gb = int64(1) << 30
	for name, c := range map[string]struct {
		have   *factGPUs
		ask    Gpus
		placed []*Gpus
		want   string
	}{
		"no GPU":             {nil, Gpus{Count: 1}, nil, "has no NVIDIA GPU"},
		"one of two":         {twoGPUs(0), Gpus{Count: 1}, nil, ""},
		"more than it has":   {twoGPUs(0), Gpus{Count: 3}, nil, "asks for 3 and the host has 2"},
		"every one":          {twoGPUs(0), Gpus{All: true}, nil, ""},
		"an old driver":      {twoGPUs(0), Gpus{Count: 1, Driver: "630"}, nil, "needs driver 630 or newer and the host has 620.70.10"},
		"by index":           {twoGPUs(0), Gpus{IDs: []string{"1"}}, nil, ""},
		"by its own id":      {twoGPUs(0), Gpus{IDs: []string{"gpu-00000001-5936-4e8c-b7b8-859f344d1c79"}}, nil, ""},
		"one it has not":     {twoGPUs(0), Gpus{IDs: []string{"4"}}, nil, "has no GPU 4"},
		"memory, no limits":  {twoGPUs(0), Gpus{Count: 1, Memory: "8G"}, nil, "cannot hold a capsule to a part of the memory"},
		"memory that fits":   {twoGPUs(24 * gb), Gpus{Count: 1, Memory: "8G"}, nil, ""},
		"memory too large":   {twoGPUs(24 * gb), Gpus{Count: 1, Memory: "32G"}, nil, "GPU 0 has 24.0G"},
		"own, both in use":   {twoGPUs(0), Gpus{Count: 1, Own: true}, []*Gpus{{All: true}}, "only 0 can be given"},
		"own, one left":      {twoGPUs(0), Gpus{Count: 1, Own: true}, []*Gpus{{Count: 1}}, ""},
		"all owned already":  {twoGPUs(0), Gpus{Count: 1}, []*Gpus{{All: true, Own: true}}, "given to another capsule of the fleet alone"},
		"one owned, one not": {twoGPUs(0), Gpus{Count: 1}, []*Gpus{{Count: 1, Own: true}}, ""},
		"memory promised":    {twoGPUs(24 * gb), Gpus{Count: 2, Memory: "16G"}, []*Gpus{{Count: 1, Memory: "16G"}}, "only 1 can be given"},
		"memory spread out":  {twoGPUs(24 * gb), Gpus{Count: 1, Memory: "16G"}, []*Gpus{{Count: 1, Memory: "16G"}}, ""},
		"memory all gone":    {twoGPUs(24 * gb), Gpus{Count: 1, Memory: "16G"}, []*Gpus{{Count: 1, Memory: "16G"}, {Count: 1, Memory: "16G"}}, "only 0 can be given"},
	} {
		got := gpusFit(c.have, &c.ask, c.placed)
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
	if text := sizeText(24 * gb); text != "24.0G" {
		t.Fatalf("this test reads sizes as %q", text)
	}
}

// A cell that asks for GPUs goes to a host that has said it has them, and to
// no other; when that host is gone the cell waits, and each host has its reason.
func TestTissuePlacesByWhatAHostHas(t *testing.T) {
	manifests := map[string]Manifest{"llm": {Gpus: &Gpus{Count: 1}}, "web": {}}
	w := testWorld(t, 3, map[string]tissueCell{"llm": {Root: true, Standby: "warm"}, "web": {Root: true, Min: 3}}, manifests)
	a, b, c := w.t.Hosts[0], w.t.Hosts[1], w.t.Hosts[2]
	w.facts = map[string]*hostFacts{a.ID: {Host: a.ID}, b.ID: {Host: b.ID, Gpus: twoGPUs(0)}} // c has said nothing
	settle(w)
	if got := holders(w, "llm"); len(got) != 1 || got[0] != b.ID {
		t.Fatalf("llm must land on the host with the GPUs: %v", got)
	}
	if got := holders(w, "web"); len(got) != 3 {
		t.Errorf("a cell that asks for no GPU goes anywhere, as before: %v", got)
	}
	if u := w.understudy("llm", 0); u != "" {
		t.Errorf("no other host can stand by for a cell only one can run, yet %s does", u)
	}
	if why := w.why(a, "llm"); !strings.Contains(why, "has no NVIDIA GPU") {
		t.Errorf("a host without a GPU: %q", why)
	}
	if why := w.why(c, "llm"); !strings.Contains(why, "has not said what GPUs it has") {
		t.Errorf("a host that has said nothing: %q", why)
	}
	// The host with the GPUs goes silent: its lease lapses, and nobody takes the cell.
	w.alive[b.ID] = false
	w.now += 3 * w.t.lease()
	settle(w) // the others take their own cells up again; this one has nowhere to go
	if got := holders(w, "llm"); len(got) != 0 {
		t.Fatalf("with its only host gone the cell must wait, not go elsewhere: held by %v", got)
	}
	if why := w.why(b, "llm"); why != "silent" {
		t.Errorf("the host that is gone: %q", why)
	}
	// It comes back, and takes the cell again.
	w.alive[b.ID] = true
	settle(w)
	if got := holders(w, "llm"); len(got) != 1 || got[0] != b.ID {
		t.Fatalf("back on the host with the GPUs once it returns: %v", got)
	}

	// Two cells that each want a GPU to themselves fit on a host with two; a third does not.
	own := map[string]Manifest{"x": {Gpus: &Gpus{Count: 1, Own: true}}, "y": {Gpus: &Gpus{Count: 1, Own: true}}, "z": {Gpus: &Gpus{Count: 1, Own: true}}}
	w = testWorld(t, 2, map[string]tissueCell{"x": {Root: true}, "y": {Root: true}, "z": {Root: true}}, own)
	a, b = w.t.Hosts[0], w.t.Hosts[1]
	w.facts = map[string]*hostFacts{a.ID: {Host: a.ID}, b.ID: {Host: b.ID, Gpus: twoGPUs(0)}}
	settle(w)
	held := len(holders(w, "x")) + len(holders(w, "y")) + len(holders(w, "z"))
	if held != 2 {
		t.Fatalf("two GPUs carry two cells that each want one alone, not %d", held)
	}
	for _, cell := range []string{"x", "y", "z"} {
		if len(holders(w, cell)) == 0 {
			if why := w.why(b, cell); !strings.Contains(why, "to itself") && !strings.Contains(why, "alone") {
				t.Errorf("the cell left over: %q", why)
			}
		}
	}
}

// A host says what it has, signed; what is read back is only ever what that host signed.
func TestFactsSignedAndRead(t *testing.T) {
	newHost(t)
	t.Setenv("CAPSULE_GPU_ROOT", fakeDriver(t, "620.70.10", "0000:00:1e.0", "0000:00:1f.0"))
	conf := os.Getenv("CAPSULE_CONFIG")
	keys := t.TempDir()
	_, dev := newKey(t, keys, "dev")
	must(t, os.MkdirAll(filepath.Join(conf, "trust.d"), 0o755))
	pub, _ := os.ReadFile(filepath.Join(keys, "dev.pub"))
	must(t, os.WriteFile(filepath.Join(conf, "trust.d", "dev.pub"), pub, 0o644))
	gone := "sha256:" + strings.Repeat("ab", 32)
	must(t, os.WriteFile(filepath.Join(conf, "revoked"), []byte(gone+"\nnot a seal\n"), 0o644))
	must(t, os.WriteFile(filepath.Join(conf, "require"), []byte("outer\n"), 0o644))
	must(t, os.MkdirAll(filepath.Join(conf, "policy.d"), 0o755))
	must(t, os.WriteFile(filepath.Join(conf, "policy.d", "net.cue"), []byte(`capsule: network?: "none" | "mesh"`+"\n"), 0o644))

	f, err := gatherFacts()
	must(t, err)
	me, _ := hostID()
	if f.Host != me || f.Version != versionString() || len(f.Trust) != 1 || f.Trust[0] != dev ||
		len(f.Revoked) != 1 || f.Revoked[0] != gone || len(f.Requires) != 1 || f.Requires[0] != "outer" ||
		len(f.Rules) != 1 || f.Rules[0].Name != "net.cue" || f.Gpus == nil || len(f.Gpus.Devices) != 2 || f.Gpus.Driver != "620.70.10" {
		t.Fatalf("the host did not say what it has: %+v", f)
	}
	raw, _ := json.Marshal(f)
	if strings.Contains(string(raw), "secret") || strings.Contains(string(raw), "host.key") {
		t.Fatal("something that is not public is in what a host says")
	}

	l := dirLedger{t.TempDir()}
	sign, _ := hostSigner()
	if readFacts(l, me, sign.pub) != nil {
		t.Fatal("facts were read from an empty ledger")
	}
	// A host told to say nothing says nothing.
	must(t, os.WriteFile(filepath.Join(conf, "facts"), []byte("off\n"), 0o644))
	must(t, publishFacts(l))
	if readFacts(l, me, sign.pub) != nil {
		t.Fatal("a host whose settings say `facts off` published what it has")
	}
	must(t, os.Remove(filepath.Join(conf, "facts")))
	must(t, publishFacts(l))
	got := readFacts(l, me, sign.pub)
	if got == nil || got.Host != me || len(got.Gpus.Devices) != 2 {
		t.Fatalf("what was published was not read back: %+v", got)
	}
	// Said once a minute, not at every look.
	must(t, os.WriteFile(filepath.Join(conf, "require"), []byte("outer\nverity\n"), 0o644))
	must(t, publishFacts(l))
	if again := readFacts(l, me, sign.pub); len(again.Requires) != 1 {
		t.Error("it was said again within the minute")
	}
	must(t, os.WriteFile(filepath.Join(os.Getenv("CAPSULE_DATA"), "facts-said"), []byte("1\n"), 0o600))
	must(t, publishFacts(l))
	if again := readFacts(l, me, sign.pub); len(again.Requires) != 2 {
		t.Error("it was not said again after the minute")
	}
	// Another key's word for this host, and a changed word, are both nothing.
	other := newSigner([]byte(strings.Repeat("k", 32)))
	if readFacts(l, me, other.pub) != nil {
		t.Error("facts were accepted for a host known by another key")
	}
	forged := *got
	forged.Trust = append(forged.Trust, other.id())
	raw, _ = json.Marshal(forged)
	must(t, l.put(factsKey(me), raw))
	if readFacts(l, me, sign.pub) != nil {
		t.Error("facts changed after signing were accepted")
	}
	forged.Key = other.pub
	forged.Signature = other.sign(forged.message())
	raw, _ = json.Marshal(forged)
	must(t, l.put(factsKey(me), raw))
	if readFacts(l, me, sign.pub) != nil {
		t.Error("facts signed by another key were accepted")
	}

	// Whoever waits for an answer is told what the ledger shows of the host.
	card := hostCard{ID: me, SignKey: sign.pub}
	if hint := heardFrom(l, card, time.Now()); !strings.Contains(hint, "said nothing in this ledger") {
		t.Errorf("a host with nothing valid in the ledger: %q", hint)
	}
	os.Remove(filepath.Join(os.Getenv("CAPSULE_DATA"), "facts-said"))
	must(t, publishFacts(l))
	if hint := heardFrom(l, card, time.Now()); hint != "" {
		t.Errorf("a host that looked a moment ago: %q", hint)
	}
	if hint := heardFrom(l, card, time.Now().Add(20*time.Minute)); !strings.Contains(hint, "last looked at this ledger 20m ago") {
		t.Errorf("a host that has stopped looking: %q", hint)
	}
}

// The forecast for a host is the host's own checks, made with what it said.
func TestForecast(t *testing.T) {
	newHost(t)
	keys := t.TempDir()
	key, dev := newKey(t, keys, "dev")
	approver, approverID := newKey(t, keys, "approver")
	_, strangerID := newKey(t, keys, "stranger")
	now := time.Now()
	host := hashID("test-host", []byte{1})
	facts := func(change func(*hostFacts)) *hostFacts {
		f := &hostFacts{Host: host, Trust: []string{dev}, Time: now.Unix()}
		if change != nil {
			change(f)
		}
		return f
	}
	sealed := func(manifest string, hostFiles ...string) capsuleFacts {
		t.Helper()
		dir := newCapsule(t, manifest)
		_, err := sealCapsule(dir, key, hostFiles)
		must(t, err)
		c, err := readCapsuleFacts(dir, nil)
		must(t, err)
		return c
	}
	check := func(name string, c capsuleFacts, f *hostFacts, want string, wantUnknown bool) {
		t.Helper()
		reason, unknown := forecast(c, f, now)
		if unknown != wantUnknown || (want == "") != (reason == "") || !strings.Contains(reason, want) {
			t.Errorf("%s: got %q (unknown %v), want %q (unknown %v)", name, reason, unknown, want, wantUnknown)
		}
	}
	c := sealed(plain)
	check("a host that trusts the signer", c, facts(nil), "", false)
	check("a host that has said nothing", c, nil, "said nothing of itself", true)
	check("a host that trusts another key", c, facts(func(f *hostFacts) { f.Trust = []string{strangerID} }), "does not trust", false)
	check("a host that revoked it", c, facts(func(f *hostFacts) { f.Revoked = []string{c.sealID} }), "has been revoked", false)
	check("a host whose rule forbids it", c, facts(func(f *hostFacts) {
		f.Rules = []factRule{{Name: "limits.cue", Source: "capsule: limits: memory: string\n"}}
	}), "host rule limits.cue does not allow it", false)
	check("a host whose rule allows it", c, facts(func(f *hostFacts) {
		f.Rules = []factRule{{Name: "net.cue", Source: `capsule: network?: "none" | "mesh"` + "\n"}}
	}), "", false)
	check("a host with rules it could not publish", c, facts(func(f *hostFacts) { f.RulesLeftOut = true }), "too long to publish", true)

	revoked := c
	revoked.revokedBy = []string{strangerID}
	check("revoked for the fleet by a key the host does not trust", revoked, facts(nil), "", false)
	revoked.revokedBy = []string{dev}
	check("revoked for the fleet by a key it trusts", revoked, facts(nil), "revoked for the whole fleet", false)

	// A file changed after sealing is refused everywhere.
	changed := sealed(plain)
	must(t, os.WriteFile(filepath.Join(changed.dir, "rootfs/bin/app"), []byte("#!/bin/sh\necho evil\n"), 0o755))
	changed, err := readCapsuleFacts(changed.dir, nil)
	must(t, err)
	check("a changed file", changed, facts(nil), "rootfs was changed after sealing", false)

	// Windows are read on the host's own clock.
	soon := now.Add(time.Hour).UTC().Format(time.RFC3339)
	c = sealed(`{"name":"app","command":["/bin/app"],"policy":{"expires":"` + soon + `"}}`)
	check("inside its window", c, facts(nil), "", false)
	if when, what := holdsUntil(c, host, now); when.IsZero() || !strings.Contains(what, "window closes") || when.Sub(now) > time.Hour+time.Second {
		t.Errorf("when the window closes: %v, %q", when, what)
	}
	ahead := facts(func(f *hostFacts) { // its clock is two hours ahead of the beacon
		f.Time = now.Add(2 * time.Hour).Unix()
		f.Tick = clockTick(now)
	})
	check("a host whose clock is ahead", c, ahead, "which is 2h ahead of the beacon", false)
	c = sealed(`{"name":"app","command":["/bin/app"],"policy":{"not_before":"` + soon + `"}}`)
	check("before its window", c, facts(nil), "time-locked until", false)
	check("before its window, on a clock that is ahead", c, ahead, "", false)

	// A host list, which also needs the capsule to be encrypted for those hosts.
	listed := randomHost(t)
	file, listedID := hostFile(t, listed)
	c = sealed(`{"name":"app","command":["/bin/app"],"policy":{"hosts":["`+listedID+`"]}}`, file)
	check("a host that is not on the list", c, facts(nil), "not authorised", false)
	check("the host it was sealed for", c, facts(func(f *hostFacts) { f.Host = listedID }), "", false)
	check("that host, when it requires capsule's own cipher too", c, facts(func(f *hostFacts) {
		f.Host, f.Requires = listedID, []string{"outer"}
	}), "sealed without -outer", false)

	// Approvals, and the moment one that is needed lapses.
	c = sealed(`{"name":"app","command":["/bin/app"],"policy":{"approvals":{"required":1,"signers":["` + approverID + `"]}}}`)
	check("without its approval", c, facts(nil), "has 0 of 1 required approvals", false)
	must(t, cmdApprove([]string{"-key", approver, "-days", "3", c.dir}))
	check("with its approval", c, facts(nil), "", false)
	when, what := holdsUntil(c, host, now)
	if d := when.Sub(now); d < 71*time.Hour || d > 73*time.Hour || !strings.Contains(what, "approval lapses") {
		t.Errorf("when the approval lapses: %v (%v from now), %q", when, d, what)
	}
	must(t, cmdApprove([]string{"-key", approver, c.dir})) // replaced by one that never lapses
	if when, _ := holdsUntil(c, host, now); !when.IsZero() {
		t.Errorf("an approval that never lapses ends nothing, yet: %v", when)
	}

	// GPUs.
	c = sealed(`{"name":"app","command":["/bin/app"],"gpus":{"count":1,"driver":"620"}}`)
	check("a GPU capsule on a host without one", c, facts(nil), "gpus: the host has no NVIDIA GPU", false)
	check("a GPU capsule on a host with two", c, facts(func(f *hostFacts) { f.Gpus = twoGPUs(0) }), "", false)
	check("a GPU capsule on a host with an older driver", c, facts(func(f *hostFacts) {
		f.Gpus = twoGPUs(0)
		f.Gpus.Driver = "580.65.06"
	}), "needs driver 620 or newer", false)
}

// What changed between two releases is told field by field, lists as what came and went.
func TestManifestChanges(t *testing.T) {
	a := `{"name":"app","command":["/bin/app"],"network":"none","limits":{"memory":"64M","cpus":1},
		"policy":{"expires":"2027-01-01T00:00:00Z","hosts":["A","B"],"approvals":{"required":1,"signers":["X","Y"]}}}`
	b := `{"name":"app","command":["/bin/app","-v"],"network":"mesh","limits":{"memory":"128M","cpus":1},"gpus":{"count":1},
		"policy":{"expires":"2027-06-01T00:00:00Z","hosts":["B","C"],"approvals":{"required":2,"signers":["X","Y"]},"max_runs":3}}`
	got := map[string]change{}
	for _, ch := range manifestChanges([]byte(a), []byte(b)) {
		got[ch.Field] = ch
	}
	want := map[string]change{
		"command":                   {Added: []string{"-v"}},
		"network":                   {Old: "none", New: "mesh"},
		"limits.memory":             {Old: "64M", New: "128M"},
		"gpus.count":                {New: "1"},
		"policy.expires":            {Old: "2027-01-01T00:00:00Z", New: "2027-06-01T00:00:00Z"},
		"policy.hosts":              {Added: []string{"C"}, Removed: []string{"A"}},
		"policy.approvals.required": {Old: "1", New: "2"},
		"policy.max_runs":           {New: "3"},
	}
	if len(got) != len(want) {
		t.Errorf("got %d changes, want %d: %+v", len(got), len(want), got)
	}
	for field, w := range want {
		g := got[field]
		if g.Old != w.Old || g.New != w.New || strings.Join(g.Added, ",") != strings.Join(w.Added, ",") || strings.Join(g.Removed, ",") != strings.Join(w.Removed, ",") {
			t.Errorf("%s: got %+v, want %+v", field, g, w)
		}
	}
	if same := manifestChanges([]byte(a), []byte(a)); len(same) != 0 {
		t.Errorf("a manifest differs from itself: %+v", same)
	}
}
