package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// steady makes n measurements ten seconds apart ending at `end`.
func steady(end time.Time, n int, cpu float64, mem int64) []sample {
	var out []sample
	for i := n; i > 0; i-- {
		// A little wobble, as a real program has.
		wobble := float64(i%5-2) / 100
		out = append(out, sample{T: end.Add(-time.Duration(i) * 10 * time.Second).Unix(), I: "a", CPU: cpu + wobble*cpu, Mem: mem + int64(wobble*float64(mem)), Lim: 512 << 20, Pids: 12})
	}
	return out
}

func codes(d telemetryDigest) string {
	var all []string
	for _, n := range d.Notes {
		all = append(all, n.Code)
	}
	return strings.Join(all, " ")
}

func TestTelemetryComparesACapsuleWithItsOwnPast(t *testing.T) {
	now := time.Now()
	hourAgo := now.Add(-time.Hour)
	usual := steady(hourAgo, 600, 0.20, 100<<20)

	same := digestTelemetry("web", append(usual, steady(now, 360, 0.20, 100<<20)...), hourAgo)
	if len(same.Notes) != 0 {
		t.Errorf("a capsule doing what it always does was called unusual: %s", codes(same))
	}
	if same.Samples != 360 || same.Baseline != 600 {
		t.Errorf("counted %d measurements against %d earlier ones", same.Samples, same.Baseline)
	}

	busy := digestTelemetry("web", append(usual, steady(now, 360, 0.90, 100<<20)...), hourAgo)
	if codes(busy) != "cpu-unusual" {
		t.Errorf("four times its usual CPU should be the one thing noted, got: %q", codes(busy))
	}
	fat := digestTelemetry("web", append(usual, steady(now, 360, 0.20, 300<<20)...), hourAgo)
	if codes(fat) != "memory-unusual" {
		t.Errorf("three times its usual memory should be the one thing noted, got: %q", codes(fat))
	}

	// A program that has always been busy is not unusual for being busy.
	alwaysBusy := digestTelemetry("batch", append(steady(hourAgo, 600, 0.90, 100<<20), steady(now, 360, 0.90, 100<<20)...), hourAgo)
	if len(alwaysBusy.Notes) != 0 {
		t.Errorf("a capsule was judged against something other than its own past: %s", codes(alwaysBusy))
	}
	// With too little past, nothing is called unusual.
	young := digestTelemetry("new", append(steady(hourAgo, 5, 0.20, 100<<20), steady(now, 360, 0.90, 100<<20)...), hourAgo)
	if len(young.Notes) != 0 {
		t.Errorf("a capsule with almost no past was compared with it: %s", codes(young))
	}
}

func TestTelemetryNotesWhatIsWrongWhateverCameBefore(t *testing.T) {
	now := time.Now()
	hourAgo := now.Add(-time.Hour)
	run := steady(now, 100, 0.2, 100<<20)
	run[50].OOM = 1
	if d := digestTelemetry("web", run, hourAgo); !strings.Contains(codes(d), "oom") || d.OOMKills != 1 {
		t.Errorf("a kill for memory went unnoted: %q", codes(d))
	}
	for i := range run {
		run[i].OOM, run[i].Thr = 0, 0.6
	}
	if d := digestTelemetry("web", run, hourAgo); codes(d) != "throttled" {
		t.Errorf("a capsule held back 60%% of the time: %q", codes(d))
	}
	code := 1
	var crashing []sample
	for i := 0; i < 4; i++ {
		at := now.Add(-time.Duration(40-10*i) * time.Minute).Unix()
		crashing = append(crashing, sample{T: at, I: "x", Ev: "start"}, sample{T: at + 5, I: "x", CPU: 0.1, Mem: 1 << 20}, sample{T: at + 9, I: "x", Ev: "exit", Exit: &code})
	}
	if d := digestTelemetry("web", crashing, hourAgo); codes(d) != "failing" || d.Starts != 4 || d.Failures != 4 {
		t.Errorf("four failed runs: %q, %d starts, %d failures", codes(d), d.Starts, d.Failures)
	}

	// A leak: memory rising in a straight line towards the limit.
	var leak []sample
	for i := 0; i < 120; i++ {
		leak = append(leak, sample{T: hourAgo.Unix() + int64(i*30), I: "a", CPU: 0.1, Mem: 100<<20 + int64(i)*(2<<20), Lim: 512 << 20, Pids: 3})
	}
	d := digestTelemetry("web", leak, hourAgo)
	if !strings.Contains(codes(d), "climbing") {
		t.Fatalf("a steady climb towards the limit went unnoted: %q", codes(d))
	}
	for _, n := range d.Notes {
		// 172M left at 2M every 30 seconds is about 43 minutes.
		if n.Code == "climbing" && (n.Value < 0.6 || n.Value > 0.85) {
			t.Errorf("time to the limit was put at %.2f hours", n.Value)
		}
	}
	// Memory that is high but level is not a leak.
	if d := digestTelemetry("web", steady(now, 200, 0.1, 300<<20), hourAgo); strings.Contains(codes(d), "climbing") {
		t.Error("level memory was called a climb")
	}
}

func TestTelemetrySettingsAndFiles(t *testing.T) {
	t.Setenv("CAPSULE_CONFIG", t.TempDir())
	t.Setenv("CAPSULE_DATA", t.TempDir())
	if s, err := readTelemetrySettings(); err != nil || s.off || s.every != 10*time.Second || s.keep != 7*24*time.Hour {
		t.Fatalf("defaults: %+v %v", s, err)
	}
	file := filepath.Join(configDir(), "telemetry")
	os.WriteFile(file, []byte("every 1s  # for a test\nkeep 2d\n"), 0o644)
	if s, err := readTelemetrySettings(); err != nil || s.every != time.Second || s.keep != 48*time.Hour {
		t.Fatalf("read wrongly: %+v %v", s, err)
	}
	for _, bad := range []string{"every 10ms", "every 1h", "keep 5m", "keep", "on", "every ten", "keep 1.5d"} {
		os.WriteFile(file, []byte(bad+"\n"), 0o644)
		if _, err := readTelemetrySettings(); err == nil {
			t.Errorf("%q should be refused", bad)
		}
	}
	// Lines are read back in order of time, and a line cut short is skipped.
	dir := telemetryDir("web")
	os.MkdirAll(dir, 0o700)
	day := time.Now().UTC().Format("20060102")
	now := time.Now().Unix()
	lines := `{"t":` + itoa(now-20) + `,"i":"a","cpu":0.5,"mem":1048576,"pids":2}` + "\n" + `{"t":` + itoa(now-30) + `,"i":"b","cpu":0.1,"mem":1,"pids":1}` + "\n" + `{"t":` + itoa(now-10) + `,"i":"a","cp`
	os.WriteFile(filepath.Join(dir, day+".jsonl"), []byte(lines), 0o600)
	got, err := readTelemetry("web", time.Now().Add(-time.Hour))
	if err != nil || len(got) != 2 || got[0].I != "b" || got[1].CPU != 0.5 {
		t.Fatalf("read back: %+v %v", got, err)
	}
	if names := telemetryNames(); len(names) != 1 || names[0] != "web" {
		t.Errorf("names: %v", names)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// everySecond makes one measurement a second for `seconds` ending at `end`;
// `at` is given how many seconds before the end each one is.
func everySecond(end time.Time, seconds int, at func(ago int) sample) []sample {
	var out []sample
	for ago := seconds; ago > 0; ago-- {
		s := at(ago)
		s.T, s.I, s.Lim, s.Pids = end.Unix()-int64(ago), "a", 512<<20, 12
		out = append(out, s)
	}
	return out
}

func TestTelemetryKnowsAProgramWithARhythm(t *testing.T) {
	now := time.Now()
	minuteAgo := now.Add(-time.Minute)
	// A job that is busy for a minute in every `period` seconds, and idle between.
	job := func(period int) func(int) sample {
		return func(ago int) sample {
			if ago%period < 60 {
				return sample{CPU: 0.90 + float64(ago%7-3)/100, Mem: 150 << 20}
			}
			return sample{CPU: 0.01, Mem: 30 << 20}
		}
	}
	for _, period := range []int{240, 250, 307} {
		// The last minute is the busy one: far from the median, and nothing new.
		d := digestTelemetry("batch", everySecond(now, 2*3600, job(period)), minuteAgo)
		if len(d.Notes) != 0 {
			t.Errorf("a job every %d seconds was called unusual while it ran: %s", period, codes(d))
		}
		// Twice the memory it has ever taken is new, rhythm or not.
		past := everySecond(minuteAgo, 2*3600, job(period))
		fat := everySecond(now, 60, func(int) sample { return sample{CPU: 0.90, Mem: 300 << 20} })
		if d := digestTelemetry("batch", append(past, fat...), minuteAgo); codes(d) != "memory-unusual" {
			t.Errorf("a job every %d seconds took twice its memory: %q", period, codes(d))
		}
		// So is a level between its two usual ones, where it never stays.
		between := everySecond(now, 60, func(int) sample { return sample{CPU: 0.45, Mem: 30 << 20} })
		if d := digestTelemetry("batch", append(past, between...), minuteAgo); codes(d) != "cpu-unusual" {
			t.Errorf("a job every %d seconds sat between idle and busy for a minute: %q", period, codes(d))
		}
	}

	// Where it has been only once before is still worth a note: once is an
	// incident, not a rhythm.
	once := everySecond(minuteAgo, 2*3600, func(ago int) sample {
		if ago > 3000 && ago <= 3180 {
			return sample{CPU: 0.90, Mem: 100 << 20}
		}
		return sample{CPU: 0.20 + float64(ago%5-2)/100, Mem: 100 << 20}
	})
	again := everySecond(now, 60, func(int) sample { return sample{CPU: 0.90, Mem: 100 << 20} })
	if d := digestTelemetry("web", append(once, again...), minuteAgo); codes(d) != "cpu-unusual" {
		t.Errorf("the second time at a level it was at once before: %q", codes(d))
	}

	// A program that has stopped doing anything is below everywhere it has
	// been, even when its load wanders so widely that the median alone could not say so.
	wandering := func(ago int) sample {
		return sample{CPU: 0.20 + 0.06*float64((ago/600)%4) + float64(ago%5-2)/100, Mem: 100 << 20}
	}
	hung := everySecond(now, 60, func(int) sample { return sample{CPU: 0.005, Mem: 100 << 20} })
	if d := digestTelemetry("db", append(everySecond(minuteAgo, 2*3600, wandering), hung...), minuteAgo); codes(d) != "cpu-unusual" {
		t.Errorf("a program that stopped: %q", codes(d))
	}
	if d := digestTelemetry("db", everySecond(now, 2*3600, wandering), minuteAgo); len(d.Notes) != 0 {
		t.Errorf("a program whose load wanders was called unusual: %s", codes(d))
	}
}

func TestTelemetryComparesDiskUse(t *testing.T) {
	now := time.Now()
	minuteAgo := now.Add(-time.Minute)
	// 50K a second, as a small database writes.
	quiet := func(int) sample { return sample{CPU: 0.1, Mem: 100 << 20, WB: 50 << 10} }
	storm := everySecond(now, 60, func(int) sample { return sample{CPU: 0.1, Mem: 100 << 20, WB: 16 << 20} })
	d := digestTelemetry("db", append(everySecond(minuteAgo, 3600, quiet), storm...), minuteAgo)
	if codes(d) != "writes-unusual" {
		t.Fatalf("a storm of writes: %q", codes(d))
	}
	if !strings.Contains(d.Notes[0].Text, "16M a second now, 50K a second before") {
		t.Errorf("said: %s", d.Notes[0].Text)
	}
	if d := digestTelemetry("db", everySecond(now, 3600, quiet), minuteAgo); len(d.Notes) != 0 {
		t.Errorf("steady writing was called unusual: %s", codes(d))
	}
	// The same bytes over lines ten seconds apart are a tenth of the rate.
	slow := steady(minuteAgo, 600, 0.1, 100<<20)
	for i := range slow {
		slow[i].WB = 5 << 20 // 512K a second
	}
	last := steady(now, 6, 0.1, 100<<20)
	for i := range last {
		last[i].WB = 5 << 20
	}
	if d := digestTelemetry("db", append(slow, last...), minuteAgo); len(d.Notes) != 0 {
		t.Errorf("the pace of the lines was taken for a change in writing: %s", codes(d))
	}
}

// Held back is a share of periods, never more than all of them, whatever
// the number of threads that waited.
func TestHeldBackIsAShareOfPeriods(t *testing.T) {
	for _, c := range []struct {
		periods, throttled int64
		want               float64
	}{{0, 0, 0}, {10, 0, 0}, {10, 5, 0.5}, {10, 10, 1}, {10, 12, 1}, {0, 3, 0}} {
		if got := heldBack(c.periods, c.throttled); got != c.want {
			t.Errorf("%d of %d periods: %v, want %v", c.throttled, c.periods, got, c.want)
		}
	}
}
