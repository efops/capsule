package main

import (
	"strings"
	"testing"
	"time"
)

// A clock set back behind the host's own log must stay refused for a
// time-limited capsule on every attempt, not only on the first: the refusals
// are themselves written by the wrong clock, and must not become the record
// the next attempt is measured against.
func TestClockSetBackStaysRefused(t *testing.T) {
	newHost(t)
	keys := t.TempDir()
	key, id := newKey(t, keys, "dev")
	trusted := trustSet{id: true}
	real := time.Now().UTC().Truncate(time.Second)
	t.Cleanup(func() { logClock = time.Now })

	dir := newCapsule(t, `{"name":"app","command":["/x"],"policy":{"expires":"`+real.Add(-time.Minute).Format(time.RFC3339)+`"}}`)
	_, err := sealCapsule(dir, key, nil)
	must(t, err)
	sc, err := openCapsule(dir, trusted)
	must(t, err)
	// attempt is one `capsule run` by the given clock: the check, and the refusal recorded if it fails.
	attempt := func(now time.Time) error {
		logClock = func() time.Time { return now }
		err := checkPolicy(dir, sc, trusted, now)
		if err != nil {
			_, lerr := appendLog(logEntry{Event: "refused", Capsule: "app", Detail: err.Error()})
			must(t, lerr)
		}
		return err
	}

	wantErr(t, attempt(real), "expired at")
	back := real.Add(-time.Hour)
	for i := 0; i < 4; i++ { // a service that restarts keeps trying
		wantErr(t, attempt(back.Add(time.Duration(i)*time.Second)), "is behind its own record")
	}
	// Set back further still, and then forward again but short of the truth: no better.
	wantErr(t, attempt(real.Add(-48*time.Hour)), "is behind its own record")
	wantErr(t, attempt(real.Add(-10*time.Minute)), "is behind its own record")

	// The log says what happened: the wrong times as the clock gave them, each
	// carrying the latest time the log had seen, and the chain is whole.
	last, err := lastLogLine()
	must(t, err)
	if !strings.Contains(string(last), `"latest":"`+real.Format(time.RFC3339)+`"`) {
		t.Fatalf("the last entry does not carry the latest time on: %s", last)
	}
	if got := lastLogTime(); !got.Equal(real) {
		t.Fatalf("latest time in the log is %s, want %s", got, real)
	}
	must(t, cmdLog(nil))

	// The clock put right: the capsule is refused for what it is, and entries carry nothing extra.
	wantErr(t, attempt(real.Add(time.Minute)), "expired at")
	last, err = lastLogLine()
	must(t, err)
	if strings.Contains(string(last), `"latest"`) {
		t.Fatalf("an entry written by a clock that is not behind carries a latest time: %s", last)
	}
	must(t, cmdLog(nil))
}
