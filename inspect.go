package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// `capsule inspect` says whether this host would run a capsule. Before a
// release goes out the same answer is wanted for every host it is meant for
// (-fleet), and what it changes in what a host decides by (-against).

// fleetHost is one host asked about: how to name it, and the key its facts are signed with.
type fleetHost struct {
	ID, SignKey, Label string
}

// hostVerdict is the forecast for one host.
type hostVerdict struct {
	Host    string  `json:"host"`
	Label   string  `json:"label,omitempty"`
	Verdict string  `json:"verdict"` // "run", "refuse" or "unknown"
	Reason  string  `json:"reason,omitempty"`
	Said    string  `json:"said,omitempty"`   // when the host said what the forecast goes by
	Age     *int64  `json:"age,omitempty"`    // how many seconds ago that was
	Until   string  `json:"until,omitempty"`  // the first moment it would no longer run it
	Ends    string  `json:"ends,omitempty"`   // what ends then
	Checks  []check `json:"checks,omitempty"` // with -explain: every check, and what would turn a failed one
	stale   bool    // its word is older than -max-age allows, and the reason says so
}

// change is one difference between two releases in what a host decides by.
type change struct {
	Field   string   `json:"field"`
	Old     string   `json:"old,omitempty"`
	New     string   `json:"new,omitempty"`
	Added   []string `json:"added,omitempty"`
	Removed []string `json:"removed,omitempty"`
}

const forecastNote = "A forecast, from what each host said of itself in the ledger: the host's own check when it starts the capsule is the one that counts. Not reckoned with: what is in use on a host at the moment (GPUs, cores, runs already counted there), and whether devices, interfaces and volumes the capsule names are there, or the data it names is held there."

// fleetHosts turns what -fleet was given into hosts: the word "tissue" for
// the hosts of the tissue in the ledger, anything else a host file.
func fleetHosts(l ledger, given []string) ([]fleetHost, error) {
	var hosts []fleetHost
	seen := map[string]bool{}
	add := func(h fleetHost) {
		if !seen[h.ID] {
			seen[h.ID] = true
			hosts = append(hosts, h)
		}
	}
	for _, g := range given {
		if g == "tissue" {
			t, found, err := readTissue(l, nil)
			if err != nil {
				return nil, err
			}
			if !found {
				return nil, errors.New("-fleet tissue: no tissue has been published to this ledger")
			}
			for _, h := range t.Hosts {
				add(fleetHost{ID: h.ID, SignKey: h.SignKey, Label: strings.Join(h.Labels, ",")})
			}
			continue
		}
		cards, err := loadHostCards([]string{g})
		if err != nil {
			return nil, err
		}
		add(fleetHost{ID: cards[0].ID, SignKey: cards[0].SignKey, Label: filepath.Base(g)})
	}
	return hosts, nil
}

// inspectFleet is `capsule inspect` with -fleet, -against or both.
// maxAge, when not zero, is how old a host's word may be: an older one is
// not gone by, and the answer for that host is "unknown".
func inspectFleet(dir string, fleet []string, against string, maxAge time.Duration, asJSON, explain bool) error {
	now := time.Now()
	var l ledger
	var hosts []fleetHost
	if len(fleet) > 0 {
		var err error
		if l, err = orderLedger(); err != nil {
			return fmt.Errorf("-fleet reads what the hosts said of themselves in the ledger: %w", err)
		}
		if hosts, err = fleetHosts(l, fleet); err != nil {
			return err
		}
	}
	c, err := readCapsuleFacts(dir, l)
	if err != nil {
		return err
	}
	var changes []change
	var older capsuleFacts
	if against != "" {
		if older, err = readCapsuleFacts(against, nil); err != nil {
			return fmt.Errorf("%s: %w", against, err)
		}
		changes = manifestChanges(older.manifestRaw, c.manifestRaw)
	}
	var verdicts []hostVerdict
	refused := 0
	for _, h := range hosts {
		f := readFacts(l, h.ID, h.SignKey)
		v := hostVerdict{Host: h.ID, Label: h.Label, Verdict: "run"}
		reason, unknown := forecast(c, f, now)
		switch {
		case unknown:
			v.Verdict, v.Reason = "unknown", reason
		case reason != "":
			v.Verdict, v.Reason = "refuse", reason
		}
		stale := false
		if f != nil {
			said := time.Unix(f.Time, 0)
			age := max(int64(now.Sub(said)/time.Second), 0)
			v.Said, v.Age = said.UTC().Format(time.RFC3339), &age
			if stale = maxAge > 0 && now.Sub(said) > maxAge; stale {
				v.Verdict, v.Reason = "unknown", fmt.Sprintf("what it said of itself is %s old, and -max-age allows %s", spanOf(now.Sub(said)), spanOf(maxAge))
			}
		}
		v.stale = stale
		if explain {
			v.Checks = forecastChecks(c, f, now)
		}
		if v.Verdict == "run" {
			if when, what := holdsUntil(c, h.ID, now); !when.IsZero() {
				v.Until, v.Ends = when.UTC().Format(time.RFC3339), what
			}
		} else {
			refused++
		}
		verdicts = append(verdicts, v)
	}
	if asJSON {
		out := map[string]any{"name": c.manifest.Name, "seal": c.sealID}
		if len(fleet) > 0 {
			out["hosts"], out["note"] = verdicts, forecastNote
		}
		if against != "" {
			if changes == nil {
				changes = []change{}
			}
			out["against"], out["changes"] = older.sealID, changes
		}
		raw, _ := json.MarshalIndent(out, "", "  ")
		fmt.Println(string(raw))
	} else {
		row := func(label, format string, a ...any) { fmt.Printf("%-10s %s\n", label, fmt.Sprintf(format, a...)) }
		row("name", "%s", c.manifest.Name)
		row("seal", "%s", c.sealID)
		if against != "" {
			row("against", "%s", older.sealID)
			if older.sealID == c.sealID {
				row("", "the same capsule")
			} else if len(changes) == 0 {
				row("", "nothing a host decides by has changed: the manifests are the same, and only the files differ")
			}
			for _, ch := range changes {
				var parts []string
				if ch.Old != "" || ch.New != "" {
					parts = append(parts, fmt.Sprintf("%s -> %s", orNone(ch.Old), orNone(ch.New)))
				}
				if len(ch.Added) > 0 {
					parts = append(parts, "added "+strings.Join(ch.Added, ", "))
				}
				if len(ch.Removed) > 0 {
					parts = append(parts, "removed "+strings.Join(ch.Removed, ", "))
				}
				fmt.Printf("  %-18s %s\n", ch.Field, strings.Join(parts, "; "))
			}
		}
		for _, v := range verdicts {
			name := idHex(v.Host)[:8]
			if v.Label != "" {
				name += " " + v.Label
			}
			line := "would run it"
			switch v.Verdict {
			case "refuse":
				line = "would refuse: " + v.Reason
			case "unknown":
				line = "cannot tell: " + v.Reason
			}
			if v.Until != "" {
				line += fmt.Sprintf(", until %s, when %s", v.Until, v.Ends)
			}
			if v.Said != "" && !v.stale {
				if said, _ := time.Parse(time.RFC3339, v.Said); now.Sub(said) > factsQuiet {
					line += fmt.Sprintf(" (going by what it said %s ago)", spanOf(now.Sub(said)))
				}
			}
			row("host", "%-24s %s", name, line)
			printChecks("             ", v.Checks)
		}
		if len(fleet) > 0 {
			fmt.Println("\n" + forecastNote)
		}
	}
	if refused > 0 {
		return exitError(1)
	}
	return nil
}

func orNone(s string) string {
	if s == "" {
		return "(not set)"
	}
	return s
}

// manifestChanges lists what differs between two manifests, field by field.
// The limits and the policy are taken apart one level further, since those
// are what a release is most often changed in; a list is told as what was
// added to it and what was removed. Everything a host decides by is in the
// manifest, so nothing is left out by going through it whole.
func manifestChanges(older, newer []byte) []change {
	var a, b map[string]json.RawMessage
	if json.Unmarshal(older, &a) != nil || json.Unmarshal(newer, &b) != nil {
		return nil
	}
	var out []change
	var walk func(prefix string, a, b map[string]json.RawMessage)
	walk = func(prefix string, a, b map[string]json.RawMessage) {
		keys := map[string]bool{}
		for k := range a {
			keys[k] = true
		}
		for k := range b {
			keys[k] = true
		}
		var names []string
		for k := range keys {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, k := range names {
			x, y := compactJSON(a[k]), compactJSON(b[k])
			if x == y {
				continue
			}
			field := prefix + k
			var ma, mb map[string]json.RawMessage
			if prefix == "" && (k == "policy" || k == "limits" || k == "gpus" || k == "scale" || k == "latency") || prefix == "policy." && k == "approvals" {
				// Either side may be missing: then every part of the other is new, or gone.
				okA := len(a[k]) == 0 || json.Unmarshal(a[k], &ma) == nil
				okB := len(b[k]) == 0 || json.Unmarshal(b[k], &mb) == nil
				if okA && okB {
					walk(field+".", ma, mb)
					continue
				}
			}
			var la, lb []json.RawMessage
			if (len(a[k]) == 0 || json.Unmarshal(a[k], &la) == nil) && (len(b[k]) == 0 || json.Unmarshal(b[k], &lb) == nil) && len(la)+len(lb) > 0 {
				ch := change{Field: field}
				as, bs := texts(la), texts(lb)
				for _, v := range bs {
					if !slices.Contains(as, v) {
						ch.Added = append(ch.Added, v)
					}
				}
				for _, v := range as {
					if !slices.Contains(bs, v) {
						ch.Removed = append(ch.Removed, v)
					}
				}
				if len(ch.Added)+len(ch.Removed) == 0 {
					ch.Old, ch.New = x, y // the same things in another order, which can matter, as in a command
				}
				out = append(out, ch)
				continue
			}
			out = append(out, change{Field: field, Old: bareJSON(x), New: bareJSON(y)})
		}
	}
	walk("", a, b)
	return out
}

func compactJSON(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var buf bytes.Buffer
	if json.Compact(&buf, raw) != nil {
		return string(raw)
	}
	return buf.String()
}

// bareJSON shows a JSON string without its quotes; anything else as it is.
func bareJSON(s string) string {
	var text string
	if json.Unmarshal([]byte(s), &text) == nil {
		return text
	}
	return s
}

func texts(list []json.RawMessage) []string {
	var out []string
	for _, v := range list {
		out = append(out, bareJSON(compactJSON(v)))
	}
	return out
}
