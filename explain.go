package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// A refusal names the first thing that is wrong. A person who mends it then
// meets the next. `capsule inspect -explain` and `capsule doctor <dir>` go
// through every check a host makes, in the host's order, and say of each
// whether it holds and, where it does not, what would turn it.
//
// Nothing here decides anything: `capsule run` goes by openCapsule,
// checkPolicy and countRun, as before. These checks are made with the same
// parts those use, and explain_test.go holds them to the same answers.

// check is one of the checks a host makes before it runs a capsule.
type check struct {
	Name string `json:"check"`
	// Result is "pass", "fail", "unknown" when it cannot be told, or, from
	// `capsule doctor`, "absent" for what only some capsules ask for and
	// this host does not have.
	Result string `json:"result"`
	Detail string `json:"detail,omitempty"`
	Turn   string `json:"turn,omitempty"` // for a fail: what would turn it
	See    string `json:"see,omitempty"`  // the page that says how
}

// firstFail is the first check that does not hold, or nil.
func firstFail(checks []check) *check {
	for i := range checks {
		if checks[i].Result == "fail" {
			return &checks[i]
		}
	}
	return nil
}

// approvalsMissing says which of the signers a capsule names have no
// approval that counts now, and which of those had one that has lapsed.
func approvalsMissing(dir, sealID string, a *Approvals, now time.Time) (missing, lapsed []string) {
	valid, old := map[string]bool{}, map[string]bool{}
	for _, ap := range readApprovals(dir) {
		id := keyID(ap.Signer)
		if id == "" || !slices.Contains(a.Signers, id) || !verifySig(ap.Signer, ap.Signature, approvalMessage(sealID, ap.Expires)) {
			continue
		}
		if ap.Expires != 0 && now.Unix() >= ap.Expires {
			old[id] = true
		} else {
			valid[id] = true
		}
	}
	for _, id := range a.Signers {
		if !valid[id] {
			missing = append(missing, id)
			if old[id] {
				lapsed = append(lapsed, id)
			}
		}
	}
	return missing, lapsed
}

// approvalsTurn is what would turn a capsule short of approvals.
func approvalsTurn(got int, a *Approvals, missing, lapsed []string) string {
	need := a.Required - got
	turn := fmt.Sprintf("%d more, from any of: %s (capsule approve -key <their key> <dir>)", need, strings.Join(missing, ", "))
	if need == len(missing) {
		turn = fmt.Sprintf("%d more, from: %s (capsule approve -key <their key> <dir>)", need, strings.Join(missing, ", "))
	}
	if len(lapsed) > 0 {
		turn += "; lapsed: " + strings.Join(lapsed, ", ")
	}
	return turn
}

// filesMatch says whether a capsule's files are the ones its seal names:
// the rootfs in place, or the archive of an encrypted one.
func filesMatch(dir string, seal Seal) (detail string, err error) {
	if !seal.Encrypted {
		got, err := hashRootfs(filepath.Join(dir, "rootfs"))
		if err != nil {
			return "", err
		}
		if got != seal.Rootfs {
			return "", errors.New("rootfs was changed after sealing")
		}
		return "rootfs matches the seal", nil
	}
	enc := filepath.Join(dir, "rootfs.enc")
	f, err := os.Open(enc)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if seal.Archive == "" {
		return "the archive is not named by its seal (sealed before 0.23.0)", nil
	}
	got, err := archiveSum(f)
	if err != nil {
		return "", err
	}
	if got != seal.Archive {
		return "", errArchiveChanged
	}
	return "archive matches the seal", nil
}

// explainHere makes every check this host would make of the capsule in dir,
// in the order a start makes them, and stops only where nothing further can
// be told: without a seal, or without a manifest that can be read.
func explainHere(dir string, keys trustSet, now time.Time) []check {
	var out []check
	pass := func(name, detail string) { out = append(out, check{Name: name, Result: "pass", Detail: detail}) }
	fail := func(name, detail, turn string) {
		out = append(out, check{Name: name, Result: "fail", Detail: detail, Turn: turn})
	}
	untold := func(why string, names ...string) {
		for _, n := range names {
			out = append(out, check{Name: n, Result: "unknown", Detail: why})
		}
	}

	seal, err := readSeal(dir)
	if err != nil {
		fail("seal", err.Error(), "seal it: capsule seal -key <file> "+dir)
		untold("it has no seal that can be read", "signer", "manifest", "policy", "files")
		return out
	}
	id := keyID(seal.PublicKey)
	if id == "" {
		fail("seal", "capsule.seal is malformed", "seal it again: capsule seal -key <file> "+dir)
		untold("its seal cannot be read", "signer", "manifest", "policy", "files")
		return out
	}
	pass("seal", seal.id())
	switch {
	case len(keys) == 0:
		fail("signer", fmt.Sprintf("no trusted keys (add one to %s or pass -trust)", trustDir),
			fmt.Sprintf("if this host is to run what key %s seals, put its .pub file in %s, or pass -trust <file>", id, trustDir))
	case !keys[id]:
		fail("signer", "sealed by a key this host does not trust",
			fmt.Sprintf("if this host is to run what key %s seals, put its .pub file in %s, or pass -trust <file>", id, trustDir))
	default:
		pass("signer", id+", which this host trusts")
	}
	if !verifySig(seal.PublicKey, seal.Signature, seal.message()) {
		fail("signature", "seal signature is invalid", "seal it again")
	} else {
		pass("signature", "made by that key over this seal")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "capsule.json"))
	if err != nil {
		fail("manifest", err.Error(), "")
		untold("its manifest cannot be read", "policy", "files")
		return out
	}
	if digest(raw) != seal.Manifest {
		fail("manifest", "capsule.json was changed after sealing", "put the sealed manifest back, or seal it again with a key this host trusts")
	} else {
		pass("manifest", "as it was sealed")
	}
	m, err := parseManifest(raw)
	if err != nil {
		fail("manifest", err.Error(), "")
		untold("its manifest cannot be read", "policy", "files")
		return out
	}
	sc := sealedCapsule{Manifest: m, ManifestRaw: raw, Seal: seal, ID: seal.id()}
	p := m.Policy

	// ---- what checkPolicy goes through, in its order ----
	revokedWhy, ledgerNote := "", ""
	if isRevoked(sc.ID, keys) {
		revokedWhy = "this seal has been revoked"
	} else if l, err := fleetLedger(p); err != nil {
		revokedWhy = err.Error()
	} else if l != nil {
		revoked, err := ledgerRevoked(l, sc.ID, keys)
		switch {
		case err != nil && p != nil && p.Fleet:
			revokedWhy = fmt.Sprintf("cannot check the fleet ledger, which this capsule requires: %v", err)
		case err != nil:
			ledgerNote = fmt.Sprintf("; the ledger could not be asked (%v)", err)
		case revoked:
			revokedWhy = "this seal has been revoked for the whole fleet"
		}
	}
	if revokedWhy != "" {
		turn := "a revoked seal does not run again: seal a new release"
		if !strings.Contains(revokedWhy, "revoked") {
			turn = "the ledger must be reachable from this host"
		}
		fail("revoked", revokedWhy, turn)
	} else {
		pass("revoked", "not revoked"+ledgerNote)
	}
	if m.Kind != "data" {
		if err := admit(raw); err != nil {
			fail("host rules", err.Error(), fmt.Sprintf("the rules are this host's own, in %s: the release has to fit them", filepath.Join(configDir(), "policy.d")))
		} else {
			pass("host rules", "within this host's own rules")
		}
	}
	if p != nil {
		if p.NotBefore != nil || p.Expires != nil {
			if last := lastLogTime(); now.Before(last.Add(-5 * time.Minute)) {
				fail("clock", fmt.Sprintf("host clock (%s) is behind its own record (%s); not trusting it for a time-limited capsule",
					now.UTC().Format(time.RFC3339), last.Format(time.RFC3339)), "set this host's clock right")
			}
			switch {
			case p.NotBefore != nil && now.Before(*p.NotBefore):
				fail("window", fmt.Sprintf("time-locked until %s", p.NotBefore.Format(time.RFC3339)), "it opens in "+spanOf(p.NotBefore.Sub(now)))
			case p.Expires != nil && !now.Before(*p.Expires):
				fail("window", fmt.Sprintf("expired at %s", p.Expires.Format(time.RFC3339)), "an expired release does not run again: seal a new one")
			case p.Expires != nil:
				pass("window", "open until "+p.Expires.Format(time.RFC3339))
			default:
				pass("window", "open since "+p.NotBefore.Format(time.RFC3339))
			}
		}
		if len(p.Hosts) > 0 {
			host, err := hostID()
			switch {
			case err != nil:
				fail("hosts", err.Error(), "")
			case !slices.Contains(p.Hosts, host):
				fail("hosts", "this host is not authorised to run it", fmt.Sprintf("this host's id (%s) has to be in policy.hosts, and the capsule sealed for it: capsule seal -host <this host's file>", host))
			case !seal.Encrypted:
				fail("hosts", "a host list only binds when the rootfs is encrypted to those hosts; seal it again", "seal it again with -host <host file> for each host")
			default:
				pass("hosts", fmt.Sprintf("this host is one of the %d it names", len(p.Hosts)))
			}
		}
		if p.Timelock {
			if seal.Timelock == nil {
				fail("time lock", "policy asks for a time lock but the seal has none; seal it again", "seal it again")
			} else {
				pass("time lock", "the seal carries it")
			}
		}
		if a := p.Approvals; a != nil {
			got := countApprovals(dir, sc.ID, a, now)
			if got < a.Required {
				missing, lapsed := approvalsMissing(dir, sc.ID, a, now)
				fail("approvals", fmt.Sprintf("has %d of %d required approvals", got, a.Required), approvalsTurn(got, a, missing, lapsed))
			} else {
				pass("approvals", fmt.Sprintf("%d of %d required", got, a.Required))
			}
		}
		// ---- what countRun would find, without counting a run ----
		if p.MaxRuns > 0 || len(p.Permits) > 0 {
			if err := runsLeft(dir, sc, now); err != nil {
				turn := "the runs it was allowed are used: a new release, or a new permit where it goes by permits"
				if strings.Contains(err.Error(), "no valid permit") {
					host, _ := hostID()
					turn = fmt.Sprintf("a permit for this host from one of: %s (capsule permit -key <their key> -host %s <dir>)", strings.Join(p.Permits, ", "), host)
				}
				fail("runs", err.Error(), turn)
			} else {
				pass("runs", "this host has runs of it left")
			}
		}
	}
	// ---- what a start finds after the policy holds ----
	if detail, err := filesMatch(dir, seal); err != nil {
		fail("files", err.Error(), "put the sealed files back, or seal it again with a key this host trusts")
	} else {
		pass("files", detail)
	}
	for _, d := range m.Data {
		if h, _, err := findData(d, keys, now); err != nil {
			fail("data "+d.Name, strings.TrimPrefix(err.Error(), "data "+d.Name+": "), "give this host the data it names: capsule data add <dir>")
		} else {
			pass("data "+d.Name, h.Seal+", held here")
		}
	}
	if m.Gpus != nil {
		if host, err := findGPUs(gpuRoot()); err != nil {
			fail("gpus", err.Error(), "")
		} else if grant, err := host.grant(m.Gpus); err != nil {
			fail("gpus", strings.TrimPrefix(err.Error(), "gpus: "), "")
		} else {
			pass("gpus", grant.describe())
		}
	}
	return out
}

// printChecks writes checks one to a line, and under a failed one what would turn it.
func printChecks(indent string, checks []check) {
	width := 0
	for _, c := range checks {
		width = max(width, len(c.Name))
	}
	word := map[string]string{"pass": "ok", "fail": "NO", "unknown": "--", "absent": "--"}
	for _, c := range checks {
		fmt.Printf("%s%-*s  %s  %s\n", indent, width, c.Name, word[c.Result], c.Detail)
		if c.Result == "pass" {
			continue
		}
		if c.Turn != "" && c.Result == "fail" {
			fmt.Printf("%s%-*s      to turn it: %s\n", indent, width, "", c.Turn)
		} else if c.Turn != "" {
			fmt.Printf("%s%-*s      to have it: %s\n", indent, width, "", c.Turn)
		}
		if c.See != "" {
			fmt.Printf("%s%-*s      see: %s\n", indent, width, "", c.See)
		}
	}
}

// forecastChecks is forecast, check by check: what one host of a fleet would
// find, going by what it said of itself in the ledger. forecast gives the
// decision; this says everything that stands in its way.
func forecastChecks(c capsuleFacts, f *hostFacts, now time.Time) []check {
	var out []check
	pass := func(name, detail string) { out = append(out, check{Name: name, Result: "pass", Detail: detail}) }
	fail := func(name, detail, turn string) {
		out = append(out, check{Name: name, Result: "fail", Detail: detail, Turn: turn})
	}
	if f == nil {
		return []check{{Name: "host", Result: "unknown", Detail: "it has said nothing of itself in this ledger"}}
	}
	signer := keyID(c.seal.PublicKey)
	if !slices.Contains(f.Trust, signer) {
		fail("signer", "sealed by a key this host does not trust", fmt.Sprintf("the host has to trust key %s: its .pub file in the host's trust.d", signer))
	} else {
		pass("signer", signer+", which the host trusts")
	}
	if c.broken != nil {
		fail("seal", c.broken.Error(), "seal it again")
	} else {
		pass("seal", c.sealID)
	}
	revoked := slices.Contains(f.Revoked, c.sealID)
	fleetWide := slices.ContainsFunc(c.revokedBy, func(id string) bool { return slices.Contains(f.Trust, id) })
	switch {
	case revoked:
		fail("revoked", "this seal has been revoked", "a revoked seal does not run again: seal a new release")
	case fleetWide:
		fail("revoked", "this seal has been revoked for the whole fleet", "a revoked seal does not run again: seal a new release")
	default:
		pass("revoked", "not revoked")
	}
	if f.RulesLeftOut {
		out = append(out, check{Name: "host rules", Result: "unknown", Detail: "it has rules of its own too long to publish, so what they say of this capsule is not known here"})
	} else if err := admitRules(c.manifestRaw, f.Rules); err != nil {
		fail("host rules", err.Error(), "the rules are the host's own: the release has to fit them")
	} else {
		pass("host rules", "within the host's own rules")
	}
	m := c.manifest
	there := now.Add(f.skew())
	if p := m.Policy; p != nil {
		switch {
		case p.NotBefore != nil && there.Before(*p.NotBefore):
			fail("window", fmt.Sprintf("time-locked until %s", p.NotBefore.Format(time.RFC3339)), "it opens in "+spanOf(p.NotBefore.Sub(there)))
		case p.Expires != nil && !there.Before(*p.Expires):
			fail("window", fmt.Sprintf("expired at %s", p.Expires.Format(time.RFC3339)), "an expired release does not run again: seal a new one")
		case p.NotBefore != nil || p.Expires != nil:
			pass("window", "open")
		}
		if len(p.Hosts) > 0 {
			switch {
			case !slices.Contains(p.Hosts, f.Host):
				fail("hosts", "this host is not authorised to run it", "the host's id has to be in policy.hosts, and the capsule sealed for it")
			case !c.seal.Encrypted:
				fail("hosts", "a host list only binds when the rootfs is encrypted to those hosts; seal it again", "seal it again with -host <host file> for each host")
			default:
				pass("hosts", fmt.Sprintf("the host is one of the %d it names", len(p.Hosts)))
			}
		}
		if p.Timelock && c.seal.Timelock == nil {
			fail("time lock", "policy asks for a time lock but the seal has none; seal it again", "seal it again")
		}
		if a := p.Approvals; a != nil {
			got := countApprovals(c.dir, c.sealID, a, there)
			if got < a.Required {
				missing, lapsed := approvalsMissing(c.dir, c.sealID, a, there)
				fail("approvals", fmt.Sprintf("has %d of %d required approvals", got, a.Required), approvalsTurn(got, a, missing, lapsed))
			} else {
				pass("approvals", fmt.Sprintf("%d of %d required", got, a.Required))
			}
		}
		if len(p.Permits) > 0 {
			if permitsFor(c, f.Host, there) == 0 {
				fail("runs", "this host holds no valid permit to run it (going by the permits in this copy of the capsule)",
					fmt.Sprintf("a permit for the host from one of: %s (capsule permit -key <their key> -host %s <dir>)", strings.Join(p.Permits, ", "), f.Host))
			} else {
				pass("runs", "the host holds a permit")
			}
		}
		if p.Fleet && p.MaxRuns > 0 {
			if c.fleetRuns >= p.MaxRuns {
				fail("fleet runs", fmt.Sprintf("all %d fleet-wide runs have been used", p.MaxRuns), "the runs it was allowed are used: seal a new release")
			} else {
				pass("fleet runs", fmt.Sprintf("%d of %d used", c.fleetRuns, p.MaxRuns))
			}
		}
	}
	if c.seal.Encrypted {
		switch {
		case !slices.ContainsFunc(c.seal.Recipients, func(r recipient) bool { return r.Host == f.Host }):
			fail("encrypted", "it is encrypted, and not for this host: seal it with this host's file as well", "capsule seal -host <the host's file>")
		case slices.Contains(f.Requires, "outer") && !c.ownCipher:
			fail("encrypted", "this host requires capsule's own cipher over an encrypted capsule, and this one was sealed without -outer", "seal it again with -outer")
		default:
			pass("encrypted", "for this host")
		}
	}
	if m.Gpus != nil {
		if why := gpusFit(f.Gpus, m.Gpus, nil); why != "" {
			fail("gpus", why, "")
		} else {
			pass("gpus", "the host has what it asks for")
		}
	}
	return out
}

// verdictHere is the decision this host would make of the capsule in dir, as
// a start makes it and in a start's order: nil if it would run.
func verdictHere(dir string, keys trustSet, now time.Time) error {
	sc, err := openCapsule(dir, keys)
	if err != nil {
		return err
	}
	if err := checkPolicy(dir, sc, keys, now); err != nil {
		return err
	}
	if err := runsLeft(dir, sc, now); err != nil {
		return err
	}
	if _, err := filesMatch(dir, sc.Seal); err != nil {
		return err
	}
	for _, d := range sc.Manifest.Data {
		if _, _, err := findData(d, keys, now); err != nil {
			return err
		}
	}
	if sc.Manifest.Gpus != nil {
		host, err := findGPUs(gpuRoot())
		if err != nil {
			return fmt.Errorf("gpus: %w", err)
		}
		if _, err := host.grant(sc.Manifest.Gpus); err != nil {
			return err
		}
	}
	return nil
}

// explainJSON is `capsule inspect -explain -json`.
func explainJSON(dir string, trust []string) error {
	keys, err := loadTrust(trust)
	if err != nil {
		return err
	}
	now := time.Now()
	out := map[string]any{"checks": explainHere(dir, keys, now), "verdict": "run"}
	if m, _, err := loadManifest(dir); err == nil {
		out["name"] = m.Name
	}
	if seal, err := readSeal(dir); err == nil {
		out["seal"] = seal.id()
	}
	verdict := verdictHere(dir, keys, now)
	if verdict != nil {
		out["verdict"], out["reason"] = "refuse", verdict.Error()
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false) // a line that says "-trust <file>" is read by people too
	enc.SetIndent("", "  ")
	enc.Encode(out)
	if verdict != nil {
		return exitError(1)
	}
	return nil
}
