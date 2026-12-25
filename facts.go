package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
)

// What a host has is said by the host, signed, in the fleet ledger: the keys
// it trusts, the seals it has revoked, what it requires of a capsule, its own
// rules, and its GPUs. Two things are done with it, and neither is a decision
// about what the host runs:
//
//   - a tissue places a cell that asks for GPUs only on a host that has said
//     it has them, so the cell waits for such a host and is not handed to one
//     that would refuse it (see eligible);
//   - `capsule inspect -fleet` says beforehand which hosts would run a release
//     and why another would not (see forecast).
//
// The host's own check when it starts a capsule stays the only one that
// counts. A host that says it has what it has not gains nothing: it wins a
// slot, cannot start the cell, and the slot goes to the next host.

const (
	factsEvery    = time.Minute      // a host says it again this often, changed or not
	factsQuiet    = 3 * time.Minute  // a host not heard from for this long may have stopped looking
	factsRulesMax = 64 << 10         // bytes of rules a host publishes; longer ones are named as left out
	factsSkew     = 30 * time.Second // a clock this far from the beacon is said to be off
)

// factGPU is one GPU as the host tells of it.
type factGPU struct {
	Index int    `json:"index"`
	UUID  string `json:"uuid,omitempty"`
	Model string `json:"model,omitempty"`
	// Memory is the size of the memory a capsule can be held to a part of
	// (gpus.memory), or 0 where the kernel or the driver cannot hold it.
	Memory int64 `json:"memory,omitempty"`
}

type factGPUs struct {
	Kind    string    `json:"kind"`
	Driver  string    `json:"driver"`
	Devices []factGPU `json:"devices"`
}

// factRule is one of the host's own rules for what it runs (policy.d).
type factRule struct {
	Name   string `json:"name"`
	Source string `json:"source"`
}

// hostFacts is what one host publishes about itself. Nothing in it is
// secret, and nothing in it is about what the host is running.
type hostFacts struct {
	Host    string `json:"host"`    // its id
	Version string `json:"version"` // of capsule
	Kernel  string `json:"kernel,omitempty"`
	Arch    string `json:"arch"`
	Level   int    `json:"level"`
	Root    bool   `json:"root"`             // capsules are run with root here
	Memory  int64  `json:"memory,omitempty"` // of the machine, in bytes
	CPUs    int    `json:"cpus,omitempty"`

	Gpus *factGPUs `json:"gpus,omitempty"`

	Trust    []string   `json:"trust"`              // ids of the keys whose seals it runs
	Revoked  []string   `json:"revoked,omitempty"`  // seals it will not run
	Requires []string   `json:"requires,omitempty"` // "outer", "verity"
	Rules    []factRule `json:"rules,omitempty"`
	// RulesLeftOut is set when the host has rules too long to publish: what
	// they would say of a capsule cannot then be told from here.
	RulesLeftOut bool `json:"rules_left_out,omitempty"`

	Time int64 `json:"time"` // the host's clock when it said this, in Unix seconds
	// Tick is the beacon's count at that moment, when the host had it from
	// the beacon lately; with Time it shows a clock that is off.
	Tick uint64 `json:"tick,omitempty"`

	Key       string `json:"key"` // the host's signing key
	Signature string `json:"signature,omitempty"`
}

func (f hostFacts) message() []byte {
	f.Signature = ""
	raw, _ := json.Marshal(f)
	return append([]byte("capsule-host-facts-v1\n"), raw...)
}

func factsKey(host string) string { return "hosts/" + idHex(host) }

// skew is how far the host's clock was from the beacon when it spoke, or 0
// if that cannot be told or is too little to matter.
func (f hostFacts) skew() time.Duration {
	if f.Tick == 0 {
		return 0
	}
	beacon := tickGenesis + int64(f.Tick-1)*int64(tickPeriod/time.Second)
	d := time.Duration(f.Time-beacon) * time.Second
	if d > -factsSkew && d < factsSkew {
		return 0
	}
	return d
}

// gatherFacts reads what this host would say of itself now.
func gatherFacts() (hostFacts, error) {
	var f hostFacts
	box, err := hostBoxKey()
	if err != nil {
		return f, err
	}
	sign, err := hostSigner()
	if err != nil {
		return f, err
	}
	f = hostFacts{Host: box.id(), Version: versionString(), Arch: runtime.GOARCH, Level: box.level(), Root: realRoot(),
		CPUs: runtime.NumCPU(), Time: time.Now().Unix(), Key: sign.pub, Trust: []string{}}
	if raw, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		f.Kernel = strings.TrimSpace(string(raw))
	}
	if raw, err := os.ReadFile("/proc/meminfo"); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			if fields := strings.Fields(line); len(fields) >= 2 && fields[0] == "MemTotal:" {
				kb, _ := strconv.ParseInt(fields[1], 10, 64)
				f.Memory = kb << 10
			}
		}
	}
	if host, err := findGPUs(gpuRoot()); err == nil && len(host.Devices) > 0 {
		f.Gpus = &factGPUs{Kind: "nvidia", Driver: host.Version}
		rooms, _ := gpuRooms(dmemTop, host.Devices)
		for _, d := range host.Devices {
			f.Gpus.Devices = append(f.Gpus.Devices, factGPU{Index: d.Index, UUID: d.UUID, Model: d.Model, Memory: rooms[d.Index].Size})
		}
	}
	trusted, err := loadTrust(nil)
	if err != nil {
		return f, err
	}
	for id := range trusted {
		f.Trust = append(f.Trust, id)
	}
	sort.Strings(f.Trust)
	f.Revoked = revokedHere(trusted)
	for _, word := range []string{"outer", "verity"} {
		on, err := hostRequires(word)
		if err != nil {
			return f, err
		}
		if on {
			f.Requires = append(f.Requires, word)
		}
	}
	rules, _ := filepath.Glob(filepath.Join(configDir(), "policy.d", "*.cue"))
	sort.Strings(rules)
	size := 0
	for _, rule := range rules {
		src, err := os.ReadFile(rule)
		if err != nil {
			return f, err
		}
		if size += len(src); size > factsRulesMax {
			f.Rules, f.RulesLeftOut = nil, true
			break
		}
		f.Rules = append(f.Rules, factRule{Name: filepath.Base(rule), Source: string(src)})
	}
	if tick, ok := cachedTick(); ok {
		f.Tick = tick
	}
	return f, nil
}

// cachedTick is the beacon's count as a pass over the tissue last had it
// from the beacon, carried forward. It asks nobody: a host that has not heard
// the beacon lately simply does not say.
func cachedTick() (uint64, bool) {
	raw, err := os.ReadFile(filepath.Join(dataDir(), "tissue", "tick"))
	if err != nil {
		return 0, false
	}
	roundText, atText, _ := strings.Cut(strings.TrimSpace(string(raw)), " ")
	round, _ := strconv.ParseUint(roundText, 10, 64)
	at, _ := strconv.ParseInt(atText, 10, 64)
	// Carried forward by the host's clock from the moment the beacon was
	// asked, as a pass does: set against that same clock, what is left is
	// how far the clock was from the beacon at that moment.
	if age := time.Now().Unix() - at; round > 0 && age >= 0 && age < 300 {
		return round + uint64(age)/uint64(tickPeriod/time.Second), true
	}
	return 0, false
}

// revokedHere lists the seals this host will not run: its operator's own
// list, and the signed notices it holds from keys it trusts.
func revokedHere(trusted trustSet) []string {
	seen := map[string]bool{}
	if raw, err := os.ReadFile(filepath.Join(configDir(), "revoked")); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			if line = strings.TrimSpace(line); sealIDRE.MatchString(line) {
				seen[line] = true
			}
		}
	}
	files, _ := filepath.Glob(filepath.Join(configDir(), "revoked.d", "*.json"))
	for _, file := range files {
		raw, err := os.ReadFile(file)
		var r revocation
		if err == nil && json.Unmarshal(raw, &r) == nil && sealIDRE.MatchString(r.Seal) && signedBy(trusted, r.Signer, r.Signature, r.message()) {
			seen[r.Seal] = true
		}
	}
	var out []string
	for id := range seen {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// publishFacts puts what this host has in the ledger, once a minute at most.
// It is called wherever the host looks at the ledger anyway. Failing to say
// it stops nothing: the error is for whoever wants to print it.
func publishFacts(l ledger) error {
	if l == nil || factsOff() {
		return nil
	}
	marker := filepath.Join(dataDir(), "facts-said")
	if raw, err := os.ReadFile(marker); err == nil {
		at, _ := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
		if age := time.Now().Unix() - at; age >= 0 && age < int64(factsEvery/time.Second) {
			return nil
		}
	}
	f, err := gatherFacts()
	if err != nil {
		return err
	}
	sign, err := hostSigner()
	if err != nil {
		return err
	}
	f.Signature = sign.sign(f.message())
	raw, _ := json.Marshal(f)
	if err := l.put(factsKey(f.Host), raw); err != nil {
		return err
	}
	if os.MkdirAll(dataDir(), 0o700) == nil {
		os.WriteFile(marker, []byte(strconv.FormatInt(f.Time, 10)+"\n"), 0o600)
	}
	return nil
}

// factsOff reports whether this host's operator has told it to say nothing
// of itself: the settings file `facts` holding the word "off". The fleet
// then cannot tell what the host has: `inspect -fleet` says so, and a tissue
// gives it no cell that asks for GPUs.
func factsOff() bool {
	raw, err := os.ReadFile(filepath.Join(configDir(), "facts"))
	return err == nil && strings.TrimSpace(string(raw)) == "off"
}

// readFacts returns what a host has published, if it is there and signed by
// the key that host is known by. Whoever can write to the ledger can hide
// what a host said, and can put back something it said earlier, but cannot
// make it say anything.
func readFacts(l ledger, host, signKey string) *hostFacts {
	raw, found, err := l.get(factsKey(host))
	var f hostFacts
	if err != nil || !found || json.Unmarshal(raw, &f) != nil || f.Host != host || f.Key != signKey || !verifySig(f.Key, f.Signature, f.message()) {
		return nil
	}
	return &f
}

// printFacts is `capsule host -facts`: what this host tells the fleet.
func printFacts(asJSON bool) error {
	f, err := gatherFacts()
	if err != nil {
		return err
	}
	if asJSON {
		f.Key = ""
		out, _ := json.MarshalIndent(f, "", "  ")
		fmt.Println(string(out))
		return nil
	}
	row := func(label, format string, a ...any) { fmt.Printf("%-10s %s\n", label, fmt.Sprintf(format, a...)) }
	how := "with root"
	if !f.Root {
		how = "without root"
	}
	row("host", "%s", f.Host)
	row("capsule", "%s, %s, runs capsules %s", f.Version, levelName(f.Level), how)
	row("machine", "%s, Linux %s, %d CPUs, %s of memory", f.Arch, orDash(f.Kernel), f.CPUs, sizeText(f.Memory))
	if f.Gpus == nil {
		row("gpus", "none")
	} else {
		row("gpus", "%d, %s driver %s", len(f.Gpus.Devices), f.Gpus.Kind, f.Gpus.Driver)
		for _, d := range f.Gpus.Devices {
			memory := "its memory cannot be limited for a capsule"
			if d.Memory > 0 {
				memory = sizeText(d.Memory) + " of memory a capsule can be held to a part of"
			}
			row("  gpu", "%d: %s (%s), %s", d.Index, orDash(d.Model), d.UUID, memory)
		}
	}
	row("trusts", "%d key(s)", len(f.Trust))
	for _, id := range f.Trust {
		row("", "%s", id)
	}
	row("revoked", "%d seal(s)", len(f.Revoked))
	if len(f.Requires) > 0 {
		row("requires", "%s", strings.Join(f.Requires, ", "))
	}
	switch {
	case f.RulesLeftOut:
		row("rules", "too long to publish (over %d KB): what they say of a capsule is not known to the fleet", factsRulesMax>>10)
	case len(f.Rules) > 0:
		var names []string
		for _, r := range f.Rules {
			names = append(names, r.Name)
		}
		row("rules", "%s", strings.Join(names, ", "))
	}
	if factsOff() {
		fmt.Println("\nThis host says none of this to the fleet: its settings file `facts` says off.")
		return nil
	}
	fmt.Println("\nThis is what the host says of itself in the fleet ledger, signed, about once a minute when it looks for\norders or tends a tissue. With no ledger configured it is said to nobody.")
	return nil
}

// ---- would a host run it? ----

// capsuleFacts is what is the same about a capsule whichever host is asked:
// read once, then held against each host.
type capsuleFacts struct {
	dir         string
	seal        Seal
	sealID      string
	manifest    Manifest
	manifestRaw []byte
	broken      error    // the capsule as it lies here would be refused anywhere: a changed file, a bad signature
	ownCipher   bool     // its archive carries capsule's own cipher
	revokedBy   []string // ids of the keys that have revoked it for the fleet, in the ledger
	fleetRuns   int      // fleet-wide runs taken, or -1 if the ledger could not say
}

// readCapsuleFacts reads a capsule directory as inspect does. l may be nil.
func readCapsuleFacts(dir string, l ledger) (capsuleFacts, error) {
	c := capsuleFacts{dir: dir, fleetRuns: -1}
	seal, err := readSeal(dir)
	if err != nil {
		return c, err
	}
	raw, err := os.ReadFile(filepath.Join(dir, "capsule.json"))
	if err != nil {
		return c, err
	}
	c.seal, c.sealID, c.manifestRaw = seal, seal.id(), raw
	switch {
	case keyID(seal.PublicKey) == "":
		c.broken = errors.New("capsule.seal is malformed")
	case !verifySig(seal.PublicKey, seal.Signature, seal.message()):
		c.broken = errors.New("seal signature is invalid")
	case digest(raw) != seal.Manifest:
		c.broken = errors.New("capsule.json was changed after sealing")
	}
	if c.manifest, err = parseManifest(raw); err != nil && c.broken == nil {
		c.broken = err
	}
	if c.broken == nil && !seal.Encrypted {
		if got, err := hashRootfs(filepath.Join(dir, "rootfs")); err != nil {
			c.broken = err
		} else if got != seal.Rootfs {
			c.broken = errors.New("rootfs was changed after sealing")
		}
	}
	if seal.Encrypted {
		enc := filepath.Join(dir, "rootfs.enc")
		c.ownCipher = underOwnCipher(archiveMark(enc))
		if f, err := os.Open(enc); err != nil {
			if c.broken == nil {
				c.broken = err
			}
		} else {
			if seal.Archive != "" && c.broken == nil {
				if got, err := archiveSum(f); err != nil {
					c.broken = err
				} else if got != seal.Archive {
					c.broken = errArchiveChanged
				}
			}
			f.Close()
		}
	}
	if l != nil {
		keys, err := l.list("revoked/" + idHex(c.sealID) + "/")
		for _, key := range keys {
			var r revocation
			if raw, found, gerr := l.get(key); gerr == nil && found && json.Unmarshal(raw, &r) == nil && r.Seal == c.sealID && verifySig(r.Signer, r.Signature, r.message()) {
				c.revokedBy = append(c.revokedBy, keyID(r.Signer))
			}
		}
		if p := c.manifest.Policy; err == nil && p != nil && p.Fleet && p.MaxRuns > 0 {
			if taken, err := l.list("runs/" + idHex(c.sealID) + "/"); err == nil {
				c.fleetRuns = len(taken)
			}
		}
	}
	return c, nil
}

// forecast says whether a host would run a capsule now, going by what the
// host has published: "" if it would, or why not. unknown is set when it
// cannot be told. The checks are the host's own, in the host's order, each
// made with the host's facts in place of this machine's.
func forecast(c capsuleFacts, f *hostFacts, now time.Time) (reason string, unknown bool) {
	if f == nil {
		return "it has said nothing of itself in this ledger (a host does from 0.24.0 on, when it looks for orders or tends a tissue)", true
	}
	if !slices.Contains(f.Trust, keyID(c.seal.PublicKey)) {
		return "sealed by a key this host does not trust", false
	}
	if c.broken != nil {
		return c.broken.Error(), false
	}
	if slices.Contains(f.Revoked, c.sealID) {
		return "this seal has been revoked", false
	}
	for _, id := range c.revokedBy {
		if slices.Contains(f.Trust, id) {
			return "this seal has been revoked for the whole fleet", false
		}
	}
	if f.RulesLeftOut {
		return "it has rules of its own too long to publish, so what they say of this capsule is not known here", true
	}
	if err := admitRules(c.manifestRaw, f.Rules); err != nil {
		return err.Error(), false
	}
	m := c.manifest
	there := now.Add(f.skew()) // the time on the host's own clock
	clock := ""
	if d := f.skew(); d != 0 {
		clock = fmt.Sprintf(" (by its own clock, which is %s %s the beacon)", spanOf(d), map[bool]string{true: "ahead of", false: "behind"}[d > 0])
	}
	if p := m.Policy; p != nil {
		switch {
		case p.NotBefore != nil && there.Before(*p.NotBefore):
			return fmt.Sprintf("time-locked until %s%s", p.NotBefore.Format(time.RFC3339), clock), false
		case p.Expires != nil && !there.Before(*p.Expires):
			return fmt.Sprintf("expired at %s%s", p.Expires.Format(time.RFC3339), clock), false
		case len(p.Hosts) > 0 && !slices.Contains(p.Hosts, f.Host):
			return "this host is not authorised to run it", false
		case len(p.Hosts) > 0 && !c.seal.Encrypted:
			return "a host list only binds when the rootfs is encrypted to those hosts; seal it again", false
		case p.Timelock && c.seal.Timelock == nil:
			return "policy asks for a time lock but the seal has none; seal it again", false
		}
		if a := p.Approvals; a != nil {
			if got := countApprovals(c.dir, c.sealID, a, there); got < a.Required {
				return fmt.Sprintf("has %d of %d required approvals", got, a.Required), false
			}
		}
		if len(p.Permits) > 0 && permitsFor(c, f.Host, there) == 0 {
			return "this host holds no valid permit to run it (going by the permits in this copy of the capsule)", false
		}
		if p.Fleet && p.MaxRuns > 0 && c.fleetRuns >= p.MaxRuns {
			return fmt.Sprintf("all %d fleet-wide runs have been used", p.MaxRuns), false
		}
	}
	if c.seal.Encrypted {
		if !slices.ContainsFunc(c.seal.Recipients, func(r recipient) bool { return r.Host == f.Host }) {
			return "it is encrypted, and not for this host: seal it with this host's file as well", false
		}
		if slices.Contains(f.Requires, "outer") && !c.ownCipher {
			return "this host requires capsule's own cipher over an encrypted capsule, and this one was sealed without -outer", false
		}
	}
	if m.Gpus != nil {
		if why := gpusFit(f.Gpus, m.Gpus, nil); why != "" {
			return "gpus: " + why, false
		}
	}
	return "", false
}

// permitsFor adds up the valid permits a capsule directory holds for a host.
func permitsFor(c capsuleFacts, host string, now time.Time) int {
	total := 0
	for _, p := range readPermits(c.dir) {
		if p.Seal != c.sealID || p.Host != host || p.Runs < 1 || (p.Expires != 0 && now.Unix() >= p.Expires) {
			continue
		}
		if slices.Contains(c.manifest.Policy.Permits, keyID(p.Signer)) && verifySig(p.Signer, p.Signature, p.message()) {
			total += p.Runs
		}
	}
	return total
}

// holdsUntil is the first moment at which a capsule that may run now no
// longer may, and what ends then: its window closing, an approval lapsing
// that it cannot do without, or, for one host, the last of its permits. The
// zero time is never. host may be "".
func holdsUntil(c capsuleFacts, host string, now time.Time) (time.Time, string) {
	var when time.Time
	what := ""
	sooner := func(t time.Time, why string) {
		if when.IsZero() || t.Before(when) {
			when, what = t, why
		}
	}
	p := c.manifest.Policy
	if p == nil {
		return when, what
	}
	if p.Expires != nil {
		sooner(*p.Expires, "its window closes (policy.expires)")
	}
	if a := p.Approvals; a != nil {
		// Each signer's approval that counts now, by when it lapses; never is last.
		lapses := map[string]int64{}
		for _, ap := range readApprovals(c.dir) {
			id := keyID(ap.Signer)
			if id == "" || !slices.Contains(a.Signers, id) || (ap.Expires != 0 && now.Unix() >= ap.Expires) || !verifySig(ap.Signer, ap.Signature, approvalMessage(c.sealID, ap.Expires)) {
				continue
			}
			if old, seen := lapses[id]; !seen || old != 0 && (ap.Expires == 0 || ap.Expires > old) {
				lapses[id] = ap.Expires
			}
		}
		var ends []int64
		for _, e := range lapses {
			if e != 0 {
				ends = append(ends, e)
			}
		}
		slices.Sort(ends)
		// It can lose this many and still have enough.
		if spare := len(lapses) - a.Required; spare >= 0 && spare < len(ends) {
			sooner(time.Unix(ends[spare], 0), fmt.Sprintf("an approval lapses and fewer than the %d required are left", a.Required))
		}
	}
	if host != "" && len(p.Permits) > 0 {
		last, never := int64(0), false
		for _, pm := range readPermits(c.dir) {
			if pm.Seal != c.sealID || pm.Host != host || pm.Runs < 1 || (pm.Expires != 0 && now.Unix() >= pm.Expires) ||
				!slices.Contains(p.Permits, keyID(pm.Signer)) || !verifySig(pm.Signer, pm.Signature, pm.message()) {
				continue
			}
			never = never || pm.Expires == 0
			last = max(last, pm.Expires)
		}
		if !never && last != 0 {
			sooner(time.Unix(last, 0), "the last of this host's permits lapses")
		}
	}
	return when, what
}

// spanOf writes a length of time roughly, for a person.
func spanOf(d time.Duration) string {
	if d < 0 {
		d = -d
	}
	switch {
	case d < 2*time.Minute:
		return fmt.Sprintf("%ds", int(d/time.Second))
	case d < 2*time.Hour:
		return fmt.Sprintf("%dm", int(d/time.Minute))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d/time.Hour))
	}
	return fmt.Sprintf("%dd", int(d/(24*time.Hour)))
}

// admitRules applies a host's own rules to a manifest, as admit does on the
// host itself with the rules in its settings.
func admitRules(manifest []byte, rules []factRule) error {
	if len(rules) == 0 {
		return nil
	}
	ctx := cuecontext.New()
	v := ctx.CompileString("capsule: _").FillPath(cue.ParsePath("capsule"), ctx.CompileBytes(manifest))
	for _, rule := range rules {
		checked := v.Unify(ctx.CompileBytes([]byte(rule.Source), cue.Filename(rule.Name)))
		if err := checked.Validate(cue.Concrete(true)); err != nil {
			return fmt.Errorf("host rule %s does not allow it: %s", rule.Name, cueProblems(err))
		}
	}
	return nil
}

// ---- GPUs, from what a host said ----

// gpusFit says why a host that has published these GPUs could not give a
// capsule what it asks for, or "" if it could. placed are the requests of
// what the fleet's own record says is already on that host: they are laid
// out first, each as the host would lay it out, and the capsule gets what is
// left. It reckons with capsules of the fleet only: what else uses a GPU on
// the host is the host's to know, and its own check when it starts the
// capsule is the one that counts.
func gpusFit(have *factGPUs, g *Gpus, placed []*Gpus) string {
	kind := g.Kind
	if kind == "" {
		kind = "nvidia"
	}
	switch {
	case have == nil || len(have.Devices) == 0 || have.Kind != kind:
		return "the host has no " + map[string]string{"nvidia": "NVIDIA"}[kind] + " GPU"
	case g.Driver != "" && driverOlder(have.Driver, g.Driver):
		return fmt.Sprintf("the capsule needs driver %s or newer and the host has %s", g.Driver, have.Driver)
	case g.Count > len(have.Devices):
		return fmt.Sprintf("the capsule asks for %d and the host has %d", g.Count, len(have.Devices))
	}
	type state struct {
		users    int
		owned    bool
		promised int64
	}
	states := make([]state, len(have.Devices))
	// place lays one request out and marks what it takes; why is "" if it fits.
	place := func(g *Gpus) (why string) {
		memory := g.memory()
		can := func(i int) string {
			d, s := have.Devices[i], states[i]
			switch {
			case s.owned:
				return fmt.Sprintf("GPU %d is given to another capsule of the fleet alone", d.Index)
			case g.Own && s.users > 0:
				return fmt.Sprintf("the capsule asks for GPU %d to itself, and another capsule of the fleet has it", d.Index)
			case memory > 0 && d.Memory == 0:
				return fmt.Sprintf("the capsule limits its GPU memory to %s, and the host cannot hold a capsule to a part of the memory of GPU %d (that takes Linux 6.14 and, for NVIDIA, driver 620)", g.Memory, d.Index)
			case memory > d.Memory:
				return fmt.Sprintf("the capsule asks for %s of GPU memory and GPU %d has %s", g.Memory, d.Index, sizeText(d.Memory))
			case memory > d.Memory-s.promised:
				return fmt.Sprintf("the capsule asks for %s of GPU memory, and of GPU %d's %s only %s is not promised to other capsules of the fleet", g.Memory, d.Index, sizeText(d.Memory), sizeText(d.Memory-s.promised))
			}
			return ""
		}
		var take []int
		switch {
		case g.All:
			for i := range have.Devices {
				if why := can(i); why != "" {
					return why
				}
				take = append(take, i)
			}
		case len(g.IDs) > 0:
			for _, id := range g.IDs {
				at := slices.IndexFunc(have.Devices, func(d factGPU) bool { return id == strconv.Itoa(d.Index) || strings.EqualFold(id, d.UUID) })
				if at < 0 {
					return fmt.Sprintf("the host has no GPU %s (it has %d)", id, len(have.Devices))
				}
				if why := can(at); why != "" {
					return why
				}
				take = append(take, at)
			}
		default:
			order := make([]int, len(have.Devices))
			for i := range order {
				order[i] = i
			}
			if memory > 0 { // the most memory not promised first, as the host does
				sort.SliceStable(order, func(a, b int) bool {
					return have.Devices[order[a]].Memory-states[order[a]].promised > have.Devices[order[b]].Memory-states[order[b]].promised
				})
			}
			first := ""
			for _, i := range order {
				if why := can(i); why != "" {
					if first == "" {
						first = why
					}
				} else if len(take) < g.Count {
					take = append(take, i)
				}
			}
			if len(take) < g.Count {
				if len(have.Devices) == 1 {
					return first
				}
				return fmt.Sprintf("the capsule asks for %d, and of the host's %d only %d can be given (the first that cannot: %s)", g.Count, len(have.Devices), len(take), first)
			}
		}
		for _, i := range take {
			states[i].users++
			states[i].owned = states[i].owned || g.Own
			states[i].promised += memory
		}
		return ""
	}
	for _, other := range placed {
		if other != nil && other.validate() == nil {
			place(other) // one that does not fit by this reckoning is the host's affair, and takes nothing here
		}
	}
	return place(g)
}
