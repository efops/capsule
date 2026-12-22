package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// Telemetry is what each capsule did over time: a line every few seconds,
// written by the capsule's own supervisor for as long as it runs. There is
// no collector and nothing listening; the lines are plain files in the data
// folder, kept for a set time and then removed.
//
// `capsule metrics` reads them back and says how a capsule compares with its
// own past. That comparison is arithmetic, not a model: it is the floor that
// works on every host, and the data a model can later be taught from.
//
// The host's operator sets the pace in <config>/telemetry:
//
//	every 10s     # how often a line is written (1s to 10m)
//	keep 7d       # how long lines are kept
//	off           # record nothing
type telemetrySettings struct {
	every time.Duration
	keep  time.Duration
	off   bool
}

func readTelemetrySettings() (telemetrySettings, error) {
	s := telemetrySettings{every: 10 * time.Second, keep: 7 * 24 * time.Hour}
	file := filepath.Join(configDir(), "telemetry")
	raw, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return s, nil
	} else if err != nil {
		return s, err
	}
	for n, line := range strings.Split(string(raw), "\n") {
		line, _, _ = strings.Cut(line, "#")
		words := strings.Fields(line)
		if len(words) == 0 {
			continue
		}
		bad := fmt.Errorf("%s line %d: want `every 10s`, `keep 7d` or `off`", file, n+1)
		switch {
		case words[0] == "off" && len(words) == 1:
			s.off = true
		case words[0] == "every" && len(words) == 2:
			d, err := parseSpan(words[1])
			if err != nil || d < time.Second || d > 10*time.Minute {
				return s, bad
			}
			s.every = d
		case words[0] == "keep" && len(words) == 2:
			d, err := parseSpan(words[1])
			if err != nil || d < time.Hour || d > 366*24*time.Hour {
				return s, bad
			}
			s.keep = d
		default:
			return s, bad
		}
	}
	return s, nil
}

// parseSpan reads a duration, with days as well as Go's own units.
func parseSpan(text string) (time.Duration, error) {
	if days, ok := strings.CutSuffix(text, "d"); ok {
		var n int
		if _, err := fmt.Sscanf(days, "%d", &n); err != nil || n < 1 || fmt.Sprint(n) != days {
			return 0, fmt.Errorf("%q is not a length of time", text)
		}
		return time.Duration(n) * 24 * time.Hour, nil
	}
	return time.ParseDuration(text)
}

// sample is one line of telemetry. Counters are differences since the line
// before, so a line stands on its own.
type sample struct {
	T    int64   `json:"t"`              // seconds since 1970
	I    string  `json:"i"`              // which instance: the end of its id
	Ev   string  `json:"ev,omitempty"`   // "start" or "exit" on the two lines that are not measurements
	Exit *int    `json:"exit,omitempty"` // exit status, on the exit line
	CPU  float64 `json:"cpu"`            // cores in use
	Thr  float64 `json:"thr,omitempty"`  // share of its CPU limit's periods in which it was held back; before 0.13.0 a time, which could pass 1
	Mem  int64   `json:"mem"`            // bytes of memory in use
	Lim  int64   `json:"lim,omitempty"`  // its memory limit, if it has one
	Pids int     `json:"pids"`           // processes and threads
	OOM  int     `json:"oom,omitempty"`  // times the kernel killed it for memory
	High int     `json:"high,omitempty"` // times it was slowed at its soft memory limit
	PC   float64 `json:"pc,omitempty"`   // percent of the last ten seconds some task waited for a CPU
	PM   float64 `json:"pm,omitempty"`   // ... for memory
	PI   float64 `json:"pi,omitempty"`   // ... for a disk
	RB   int64   `json:"rb,omitempty"`   // bytes read from disk
	WB   int64   `json:"wb,omitempty"`   // bytes written to disk
	GN   int     `json:"gn,omitempty"`   // GPUs it was given; on every measurement of a capsule that has any
	GPU  float64 `json:"gpu,omitempty"`  // percent of a GPU's time its processes computed on it, added up over its GPUs
	GMem int64   `json:"gmem,omitempty"` // bytes of GPU memory its processes hold

	secs float64 // seconds this line covers; worked out when read, for rates
}

func telemetryDir(name string) string { return filepath.Join(dataDir(), "telemetry", name) }

// readTelemetry returns a capsule's lines from the given moment on, oldest first.
func readTelemetry(name string, from time.Time) ([]sample, error) {
	files, _ := filepath.Glob(filepath.Join(telemetryDir(name), "*.jsonl"))
	sort.Strings(files)
	var all []sample
	for _, file := range files {
		day, err := time.Parse("20060102", strings.TrimSuffix(filepath.Base(file), ".jsonl"))
		if err != nil || day.Add(24*time.Hour).Before(from) {
			continue
		}
		f, err := os.Open(file)
		if err != nil {
			return nil, err
		}
		lines := bufio.NewScanner(f)
		for lines.Scan() {
			var s sample
			// A line cut short by a crash is skipped: the rest is still good.
			if json.Unmarshal(lines.Bytes(), &s) == nil && s.T >= from.Unix() {
				all = append(all, s)
			}
		}
		f.Close()
	}
	sort.SliceStable(all, func(a, b int) bool { return all[a].T < all[b].T })
	return all, nil
}

// note is one thing worth a person's attention, with a code a program can act on.
type note struct {
	Code  string  `json:"code"`
	Text  string  `json:"text"`
	Value float64 `json:"value,omitempty"`
}

// digestOf is how one capsule did over a stretch of time.
type telemetryDigest struct {
	Capsule   string  `json:"capsule"`
	Since     int64   `json:"since"`
	Samples   int     `json:"samples"`
	Instances int     `json:"instances"`
	Starts    int     `json:"starts"`
	Exits     int     `json:"exits"`
	Failures  int     `json:"failures"` // exits with a status other than 0
	CPUAvg    float64 `json:"cpu_avg"`
	CPUMax    float64 `json:"cpu_max"`
	MemAvg    int64   `json:"mem_avg"`
	MemMax    int64   `json:"mem_max"`
	MemLimit  int64   `json:"mem_limit,omitempty"`
	Throttled float64 `json:"throttled"` // share of its CPU periods, 0 to 1
	OOMKills  int     `json:"oom_kills"`
	GPUs      int     `json:"gpus,omitempty"`        // GPUs it was given, if any; the four below are only there with it
	GPUAvg    float64 `json:"gpu_avg,omitempty"`     // percent of a GPU's time
	GPUMax    float64 `json:"gpu_max,omitempty"`     //
	GPUMemAvg int64   `json:"gpu_mem_avg,omitempty"` // bytes of GPU memory
	GPUMemMax int64   `json:"gpu_mem_max,omitempty"` //
	Baseline  int     `json:"baseline"`              // measurements from before, that it was compared with
	Notes     []note  `json:"notes"`
}

// How far from its usual a reading must be before it is worth a note, in
// robust standard deviations, and how many earlier readings make a "usual".
// A level it has been at before is usual too: within sameAt deviations of it,
// on usualAfter separate occasions. With stretchesMin past stretches to go
// by, the deviation is taken from how it moves from one stretch to the next.
const (
	unusualAt    = 6.0
	baselineMin  = 30
	sameAt       = 3.0
	usualAfter   = 3
	stretchesMin = 10
	throttledBad = 0.2
	nearLimit    = 0.9
)

// digestTelemetry sums up the lines from `since` on, and compares them with
// the lines before. The comparison is by median and median absolute
// deviation, which a few wild readings cannot drag about.
func digestTelemetry(name string, all []sample, since time.Time) telemetryDigest {
	d := telemetryDigest{Capsule: name, Since: since.Unix(), Notes: []note{}}
	var before, now []sample
	seen := map[string]bool{}
	lastAt := map[string]int64{} // by instance, to know how long each line covers
	for _, s := range all {
		if at, ok := lastAt[s.I]; ok && s.T > at {
			s.secs = float64(s.T - at)
		}
		lastAt[s.I] = s.T
		if s.T < since.Unix() {
			if s.Ev == "" {
				before = append(before, s)
			}
			continue
		}
		seen[s.I] = true
		switch s.Ev {
		case "start":
			d.Starts++
		case "exit":
			d.Exits++
			if s.Exit != nil && *s.Exit != 0 {
				d.Failures++
			}
		default:
			now = append(now, s)
		}
	}
	d.Samples, d.Instances, d.Baseline = len(now), len(seen), len(before)
	if len(now) == 0 {
		return d
	}
	var cpu, mem, thr, gpu, gmem float64
	for _, s := range now {
		gpu += s.GPU
		gmem += float64(s.GMem)
		d.GPUs = max(d.GPUs, s.GN)
		d.GPUMax = math.Max(d.GPUMax, s.GPU)
		d.GPUMemMax = max(d.GPUMemMax, s.GMem)
		cpu += s.CPU
		mem += float64(s.Mem)
		thr += min(s.Thr, 1) // telemetry from before 0.13.0 can say more
		d.CPUMax = math.Max(d.CPUMax, s.CPU)
		d.MemMax = max(d.MemMax, s.Mem)
		d.OOMKills += s.OOM
		if s.Lim > 0 {
			d.MemLimit = s.Lim
		}
	}
	n := float64(len(now))
	d.CPUAvg, d.MemAvg, d.Throttled = cpu/n, int64(mem/n), thr/n
	if d.GPUs > 0 {
		d.GPUAvg, d.GPUMemAvg = math.Round(gpu/n*10)/10, int64(gmem/n)
	}

	add := func(code string, value float64, text string, args ...any) {
		d.Notes = append(d.Notes, note{Code: code, Value: math.Round(value*100) / 100, Text: fmt.Sprintf(text, args...)})
	}
	// What needs no comparison: these are wrong whatever came before.
	if d.OOMKills > 0 {
		add("oom", float64(d.OOMKills), "the kernel killed it for memory %d time(s): its memory limit is too low for what it does, or it leaks", d.OOMKills)
	}
	if d.Throttled >= throttledBad {
		add("throttled", d.Throttled, "it was held back by its CPU limit in %.0f%% of its periods", d.Throttled*100)
	}
	if d.MemLimit > 0 && float64(d.MemMax) >= nearLimit*float64(d.MemLimit) && d.OOMKills == 0 {
		add("near-limit", float64(d.MemMax)/float64(d.MemLimit), "memory reached %s of its %s limit", sizeText(d.MemMax), sizeText(d.MemLimit))
	}
	if d.Failures >= 3 {
		add("failing", float64(d.Failures), "it ended with an error %d times", d.Failures)
	}
	if hours, ok := timeToLimit(now, d.MemLimit); ok {
		add("climbing", hours, "memory is climbing steadily; at this rate it reaches its limit in about %s", spanText(hours))
	}
	// What is only wrong for this capsule: far from its own usual.
	if len(before) >= baselineMin {
		// Past stretches as long as this one, to see whether it has been here before.
		length := now[len(now)-1].T - since.Unix() + 1
		stretches := map[int64][]sample{}
		for _, s := range before {
			n := (since.Unix() - 1 - s.T) / length
			stretches[n] = append(stretches[n], s)
		}
		// The median of each past stretch, oldest first, and which stretch it was.
		type place struct {
			n  int64
			at float64
		}
		places := func(of func(sample) float64) []place {
			var out []place
			for n, stretch := range stretches {
				if len(stretch)*2 >= len(now) { // less than that, and too little was recorded to say where it was
					at, _ := medianAndSpread(stretch, of)
					out = append(out, place{n, at})
				}
			}
			sort.Slice(out, func(a, b int) bool { return out[a].n > out[b].n })
			return out
		}
		compare := func(code, what string, floor float64, of func(sample) float64, show func(float64) string) {
			is, _ := medianAndSpread(now, of)
			was, spread := medianAndSpread(before, of)
			past := places(of)
			if len(past) >= stretchesMin {
				// With enough past, the measure is how much it moves from one stretch to the next.
				var levels, moves []float64
				for i, p := range past {
					levels = append(levels, p.at)
					if i > 0 && past[i-1].n == p.n+1 {
						moves = append(moves, math.Abs(p.at-past[i-1].at))
					}
				}
				was, spread = median(levels), 1.4826*median(moves)
			}
			// The floor keeps a capsule that never varied from being called unusual over nothing.
			spread = math.Max(spread, math.Max(floor, 0.05*math.Abs(was)))
			z := (is - was) / spread
			if math.Abs(z) < unusualAt {
				return
			}
			// A program with a rhythm (a job every few minutes, a busy hour every
			// day) is far from its median every time, and that is its usual. So a
			// level it has been at on several separate occasions is not noted.
			occasions, last := 0, int64(-2)
			for _, p := range past {
				if math.Abs(p.at-is) < sameAt*spread {
					if p.n != last-1 { // stretches side by side are one occasion
						occasions++
					}
					last = p.n
				}
			}
			if occasions >= usualAfter {
				return
			}
			direction := "above"
			if z < 0 {
				direction = "below"
			}
			add(code, z, "%s is far %s its usual: %s now, %s before", what, direction, show(is), show(was))
		}
		cores := func(v float64) string { return fmt.Sprintf("%.2f cores", v) }
		percent := func(v float64) string { return fmt.Sprintf("%.0f%%", v) }
		compare("cpu-unusual", "CPU use", 0.02, func(s sample) float64 { return s.CPU }, cores)
		compare("memory-unusual", "memory", 1<<20, func(s sample) float64 { return float64(s.Mem) }, func(v float64) string { return sizeText(int64(v)) })
		compare("processes-unusual", "the number of processes", 2, func(s sample) float64 { return float64(s.Pids) }, func(v float64) string { return fmt.Sprintf("%.0f", v) })
		compare("cpu-pressure", "waiting for a CPU", 2, func(s sample) float64 { return s.PC }, percent)
		compare("memory-pressure", "waiting for memory", 2, func(s sample) float64 { return s.PM }, percent)
		compare("disk-pressure", "waiting for a disk", 2, func(s sample) float64 { return s.PI }, percent)
		rate := func(v float64) string { return sizeText(int64(v)) + " a second" }
		compare("writes-unusual", "writing to disk", 256<<10, func(s sample) float64 { return perSecond(s.WB, s.secs) }, rate)
		compare("reads-unusual", "reading from disk", 256<<10, func(s sample) float64 { return perSecond(s.RB, s.secs) }, rate)
		if d.GPUs > 0 {
			// Only against measurements that had a GPU too: a release that gained one is not unusual for it.
			withGPU := before[:0:0]
			for _, s := range before {
				if s.GN > 0 {
					withGPU = append(withGPU, s)
				}
			}
			if before = withGPU; len(before) >= baselineMin {
				compare("gpu-unusual", "GPU use", 5, func(s sample) float64 { return s.GPU }, percent)
				compare("gpu-memory-unusual", "GPU memory", 64<<20, func(s sample) float64 { return float64(s.GMem) }, func(v float64) string { return sizeText(int64(v)) })
			}
		}
	}
	return d
}

func perSecond(bytes int64, secs float64) float64 {
	if secs <= 0 {
		return 0
	}
	return float64(bytes) / secs
}

// medianAndSpread gives the median of a reading and its spread, as the
// median absolute deviation scaled to match a standard deviation.
func medianAndSpread(samples []sample, of func(sample) float64) (float64, float64) {
	values := make([]float64, len(samples))
	for i, s := range samples {
		values[i] = of(s)
	}
	mid := median(values)
	for i, v := range values {
		values[i] = math.Abs(v - mid)
	}
	return mid, 1.4826 * median(values)
}

func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := slices.Clone(values)
	sort.Float64s(sorted)
	if n := len(sorted); n%2 == 1 {
		return sorted[n/2]
	} else {
		return (sorted[n/2-1] + sorted[n/2]) / 2
	}
}

// timeToLimit says in how many hours memory reaches its limit, if it has
// been rising in close to a straight line: the signature of a leak. It needs
// one instance's unbroken run, a rise worth mentioning, and less than a day to go.
func timeToLimit(now []sample, limit int64) (float64, bool) {
	if limit <= 0 || len(now) < 20 {
		return 0, false
	}
	last := now[len(now)-1].I
	var xs, ys []float64
	for _, s := range now {
		if s.I == last {
			xs = append(xs, float64(s.T))
			ys = append(ys, float64(s.Mem))
		}
	}
	if len(xs) < 20 {
		return 0, false
	}
	n := float64(len(xs))
	var sx, sy float64
	for i := range xs {
		sx += xs[i]
		sy += ys[i]
	}
	mx, my := sx/n, sy/n
	var sxx, sxy, syy float64
	for i := range xs {
		sxx += (xs[i] - mx) * (xs[i] - mx)
		sxy += (xs[i] - mx) * (ys[i] - my)
		syy += (ys[i] - my) * (ys[i] - my)
	}
	if sxx == 0 || syy == 0 {
		return 0, false
	}
	slope := sxy / sxx // bytes a second
	fit := sxy * sxy / (sxx * syy)
	rose := slope * (xs[len(xs)-1] - xs[0])
	left := float64(limit) - ys[len(ys)-1]
	if slope <= 0 || fit < 0.9 || rose < 0.05*float64(limit) || left <= 0 {
		return 0, false
	}
	hours := left / slope / 3600
	return hours, hours < 24
}

func sizeText(bytes int64) string {
	switch {
	case bytes >= 1<<30:
		return fmt.Sprintf("%.1fG", float64(bytes)/(1<<30))
	case bytes >= 1<<20:
		return fmt.Sprintf("%.0fM", float64(bytes)/(1<<20))
	default:
		return fmt.Sprintf("%dK", bytes>>10)
	}
}

func spanText(hours float64) string {
	if hours < 1 {
		return fmt.Sprintf("%.0f minutes", math.Max(1, hours*60))
	}
	return fmt.Sprintf("%.1f hours", hours)
}

// telemetryNames lists the capsules this host has telemetry for.
func telemetryNames() []string {
	entries, _ := os.ReadDir(filepath.Join(dataDir(), "telemetry"))
	var names []string
	for _, e := range entries {
		if e.IsDir() && nameRE.MatchString(e.Name()) {
			names = append(names, e.Name())
		}
	}
	return names
}

// reportTelemetry writes what `capsule metrics` and a metrics order show.
func reportTelemetry(w io.Writer, names []string, since time.Duration, asJSON bool) error {
	settings, err := readTelemetrySettings()
	if err != nil {
		return err
	}
	from := time.Now().Add(-since)
	var digests []telemetryDigest
	for _, name := range names {
		// Everything kept is read: what came before `since` is what it is compared with.
		all, err := readTelemetry(name, time.Now().Add(-settings.keep-24*time.Hour))
		if err != nil {
			return err
		}
		digests = append(digests, digestTelemetry(name, all, from))
	}
	if asJSON {
		out := json.NewEncoder(w)
		out.SetIndent("", " ")
		return out.Encode(digests)
	}
	if len(digests) == 0 {
		fmt.Fprintln(w, "no telemetry on this host yet: it is written while a capsule runs")
		return nil
	}
	// The GPU's columns are there when a capsule in the list was given one.
	withGPU := slices.ContainsFunc(digests, func(d telemetryDigest) bool { return d.GPUs > 0 })
	fmt.Fprintf(w, "%-20s %8s %9s %9s %9s %9s %6s %5s %6s", "CAPSULE", "SAMPLES", "CPU AVG", "CPU MAX", "MEM AVG", "MEM MAX", "THROT", "OOM", "EXITS")
	if withGPU {
		fmt.Fprintf(w, " %8s %8s %9s %9s", "GPU AVG", "GPU MAX", "GMEM AVG", "GMEM MAX")
	}
	fmt.Fprintln(w)
	for _, d := range digests {
		fmt.Fprintf(w, "%-20s %8d %9.2f %9.2f %9s %9s %5.0f%% %5d %6d", d.Capsule, d.Samples, d.CPUAvg, d.CPUMax,
			sizeText(d.MemAvg), sizeText(d.MemMax), d.Throttled*100, d.OOMKills, d.Exits)
		if d.GPUs > 0 {
			fmt.Fprintf(w, " %7.0f%% %7.0f%% %9s %9s", d.GPUAvg, d.GPUMax, sizeText(d.GPUMemAvg), sizeText(d.GPUMemMax))
		} else if withGPU {
			fmt.Fprintf(w, " %8s %8s %9s %9s", "-", "-", "-", "-")
		}
		fmt.Fprintln(w)
	}
	quiet := true
	for _, d := range digests {
		for _, n := range d.Notes {
			if quiet {
				fmt.Fprintln(w)
			}
			quiet = false
			fmt.Fprintf(w, "%s: %s\n", d.Capsule, n.Text)
		}
	}
	if quiet {
		fmt.Fprintf(w, "\nnothing out of the ordinary in the last %s\n", since)
	}
	return nil
}

func cmdMetrics(args []string) error {
	fl := flag.NewFlagSet("metrics", flag.ExitOnError)
	since := fl.String("since", "1h", "how far back to look, such as 30m, 6h or 2d")
	asJSON := fl.Bool("json", false, "print the figures and notes as JSON")
	fl.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: capsule metrics [-since 1h] [-json] [name...]")
		fl.PrintDefaults()
	}
	fl.Parse(args)
	span, err := parseSpan(*since)
	if err != nil || span <= 0 {
		return errors.New("-since wants a length of time, such as 30m, 6h or 2d")
	}
	names := fl.Args()
	for _, name := range names {
		if !nameRE.MatchString(name) {
			return fmt.Errorf("%q is not a capsule name", name)
		}
	}
	if len(names) == 0 {
		names = telemetryNames()
	}
	return reportTelemetry(os.Stdout, names, span, *asJSON)
}

// heldBack is the share of a CPU limit's periods in which the capsule used
// its whole allowance and had to wait for the next. The kernel also counts
// the time spent waiting, but adds it up over every core that waited, so
// with several threads it passes the time that went by.
func heldBack(periods, throttled int64) float64 {
	if periods <= 0 || throttled <= 0 {
		return 0
	}
	return min(float64(throttled)/float64(periods), 1)
}
