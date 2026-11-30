package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestNotesAgainstAFarm measures the notes of `capsule metrics` against
// incidents whose times are known. It needs what test/farm.sh leaves behind,
// so it only runs when told where that is:
//
//	CAPSULE_FARMS=/farms/a:/farms/b go test -run NotesAgainstAFarm -v
//
// Every ten seconds of the last 40% of each farm it asks what `capsule
// metrics -since 1m` would have said at that moment, with everything before
// as the capsule's past. A stretch of time with notes is an alarm. An alarm
// that overlaps an incident (or the 90 seconds after it) caught it; any
// other alarm is a false one.
func TestNotesAgainstAFarm(t *testing.T) {
	farms := os.Getenv("CAPSULE_FARMS")
	if farms == "" {
		t.Skip("set CAPSULE_FARMS to the folders test/farm.sh wrote")
	}
	const window, step, grace, merge, heldOut = 60, 10, 90, 120, 0.4

	type incident struct {
		Start, End    int64
		Kind, Capsule string
		caughtAfter   int64 // seconds, or -1
	}
	type result struct {
		profile   string
		hours     float64
		incidents []incident
		false     int
		falseBy   map[string]int
	}
	var results []result
	var lock sync.Mutex
	var wait sync.WaitGroup
	busy := make(chan struct{}, 8)

	for _, farm := range filepath.SplitList(farms) {
		var start, end int64
		raw, err := os.ReadFile(filepath.Join(farm, "window"))
		if err != nil {
			t.Fatal(err)
		}
		fmt.Sscan(string(raw), &start, &end)
		var labels []incident
		raw, _ = os.ReadFile(filepath.Join(farm, "labels.jsonl"))
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			var in incident
			if json.Unmarshal([]byte(line), &in) == nil {
				in.caughtAfter = -1
				labels = append(labels, in)
			}
		}
		dirs, _ := filepath.Glob(filepath.Join(farm, "data/telemetry/*"))
		for _, dir := range dirs {
			wait.Add(1)
			go func() {
				defer wait.Done()
				busy <- struct{}{}
				defer func() { <-busy }()
				name := filepath.Base(dir)
				var all []sample
				files, _ := filepath.Glob(filepath.Join(dir, "*.jsonl"))
				for _, file := range files {
					f, err := os.Open(file)
					if err != nil {
						continue
					}
					lines := bufio.NewScanner(f)
					for lines.Scan() {
						var s sample
						if json.Unmarshal(lines.Bytes(), &s) == nil && s.T <= end {
							all = append(all, s)
						}
					}
					f.Close()
				}
				sort.SliceStable(all, func(a, b int) bool { return all[a].T < all[b].T })
				if len(all) == 0 {
					return
				}
				last := all[len(all)-1].T
				cut := start + int64(float64(min(end, last)-start)*(1-heldOut))
				r := result{profile: strings.TrimRight(name, "0123456789"), hours: float64(last-cut) / 3600, falseBy: map[string]int{}}
				for _, in := range labels {
					if in.Capsule == name && in.Start >= cut && in.Start <= last {
						r.incidents = append(r.incidents, in)
					}
				}
				// Alarms: stretches with notes; two less than `merge` apart are one.
				type alarm struct {
					from, to int64
					codes    map[string]bool
				}
				var alarms []alarm
				upTo := 0
				for now := cut; now <= last; now += step {
					for upTo < len(all) && all[upTo].T <= now {
						upTo++
					}
					d := digestTelemetry(name, all[:upTo], time.Unix(now-window, 0))
					if len(d.Notes) == 0 {
						continue
					}
					if n := len(alarms); n == 0 || now-alarms[n-1].to >= merge {
						alarms = append(alarms, alarm{from: now, codes: map[string]bool{}})
					}
					a := &alarms[len(alarms)-1]
					a.to = now
					for _, n := range d.Notes {
						a.codes[n.Code] = true
					}
				}
				for _, a := range alarms {
					matched := false
					for i := range r.incidents {
						in := &r.incidents[i]
						if a.from <= in.End+grace && a.to >= in.Start {
							matched = true
							if in.caughtAfter < 0 {
								in.caughtAfter = max(0, a.from-in.Start)
							}
						}
					}
					if !matched {
						r.false++
						for code := range a.codes {
							r.falseBy[code]++
						}
					}
				}
				lock.Lock()
				results = append(results, r)
				lock.Unlock()
			}()
		}
	}
	wait.Wait()

	type count struct{ caught, of int }
	var total count
	var hours float64
	var falseAlarms int
	var delays []float64
	kinds, falseBy := map[string]*count{}, map[string]int{}
	profiles := map[string]*struct {
		hours float64
		false int
	}{}
	for _, r := range results {
		hours += r.hours
		falseAlarms += r.false
		p := profiles[r.profile]
		if p == nil {
			p = &struct {
				hours float64
				false int
			}{}
			profiles[r.profile] = p
		}
		p.hours += r.hours
		p.false += r.false
		for code, n := range r.falseBy {
			falseBy[code] += n
		}
		for _, in := range r.incidents {
			k := kinds[in.Kind]
			if k == nil {
				k = &count{}
				kinds[in.Kind] = k
			}
			k.of++
			total.of++
			if in.caughtAfter < 0 {
				t.Logf("  missed: %s on %s", in.Kind, in.Capsule)
			}
			if in.caughtAfter >= 0 {
				k.caught++
				total.caught++
				delays = append(delays, float64(in.caughtAfter))
			}
		}
	}
	if hours == 0 {
		t.Fatal("no telemetry found in ", farms)
	}
	t.Logf("%d of %d incidents caught over %.1f capsule-hours; %.3f false alarms per capsule-hour; median time to notice %.0fs",
		total.caught, total.of, hours, float64(falseAlarms)/hours, median(delays))
	for _, kind := range sortedKeys(kinds) {
		t.Logf("  %-8s %d of %d", kind, kinds[kind].caught, kinds[kind].of)
	}
	for _, profile := range sortedKeys(profiles) {
		t.Logf("  false alarms per hour, %-6s %.2f", profile, float64(profiles[profile].false)/profiles[profile].hours)
	}
	for _, code := range sortedKeys(falseBy) {
		t.Logf("  false alarms with %-18s %d", code, falseBy[code])
	}
}

func sortedKeys[V any](m map[string]V) []string {
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
