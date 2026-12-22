package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// recorder writes one capsule instance's telemetry. It lives in the
// capsule's supervisor, which is there for exactly as long as the capsule is.
type recorder struct {
	cg, dir, instance string
	every             time.Duration
	stop              chan struct{}
	done              sync.WaitGroup
	last              counters
	lastAt            time.Time
	gpus              int    // how many GPUs the capsule was given
	smi               string // the host's nvidia-smi, which says what each process does on them; "" without one
}

// counters are the kernel's running totals a sample is the difference of.
type counters struct {
	cpuUsec                 int64
	periods, throttled      int64 // of the CPU limit: how many periods there were, and in how many it ran out
	oomKills, high          int
	readBytes, writtenBytes int64
}

// startTelemetry begins recording, unless the host has turned it off. It
// never stops a capsule from running: a host that cannot record runs it unrecorded.
func startTelemetry(cg, name, id string, gpu *gpuGrant) *recorder {
	settings, err := readTelemetrySettings()
	if err != nil || settings.off {
		return nil
	}
	dir := telemetryDir(name)
	if os.MkdirAll(dir, 0o700) != nil {
		return nil
	}
	// Lines older than the host keeps go when a capsule of this name next starts.
	files, _ := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	for _, file := range files {
		day, err := time.Parse("20060102", strings.TrimSuffix(filepath.Base(file), ".jsonl"))
		if err == nil && time.Since(day) > settings.keep+24*time.Hour {
			os.Remove(file)
		}
	}
	_, short, _ := strings.Cut(id, name+"-")
	r := &recorder{cg: cg, dir: dir, instance: short, every: settings.every, stop: make(chan struct{})}
	if gpu != nil {
		r.gpus, r.smi = len(gpu.Given), gpu.smi()
	}
	r.last, r.lastAt = r.read(), time.Now()
	r.write(sample{T: r.lastAt.Unix(), I: r.instance, Ev: "start", Lim: r.number("memory.max")})
	r.done.Add(1)
	go func() {
		defer r.done.Done()
		tick := time.NewTicker(r.every)
		defer tick.Stop()
		for {
			select {
			case <-r.stop:
				return
			case <-tick.C:
				r.write(r.sample())
			}
		}
	}()
	return r
}

// finish records how the capsule ended.
func (r *recorder) finish(code int) {
	if r == nil {
		return
	}
	close(r.stop)
	r.done.Wait()
	// One last measurement: what killed a capsule often happens in its final moment, between two lines.
	r.write(r.sample())
	r.write(sample{T: time.Now().Unix(), I: r.instance, Ev: "exit", Exit: &code})
}

func (r *recorder) text(file string) string {
	raw, _ := os.ReadFile(filepath.Join(r.cg, file))
	return string(raw)
}

func (r *recorder) number(file string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(r.text(file)), 10, 64) // "max" reads as 0: no limit
	return n
}

// field finds `key value` on a line of its own, as cpu.stat and memory.events are laid out.
func field(text, key string) int64 {
	for _, line := range strings.Split(text, "\n") {
		if rest, ok := strings.CutPrefix(line, key+" "); ok {
			n, _ := strconv.ParseInt(strings.TrimSpace(rest), 10, 64)
			return n
		}
	}
	return 0
}

// pressure reads the share of the last ten seconds in which some task waited.
func pressure(text string) float64 {
	line, _, _ := strings.Cut(text, "\n")
	for _, word := range strings.Fields(line) {
		if v, ok := strings.CutPrefix(word, "avg10="); ok {
			f, _ := strconv.ParseFloat(v, 64)
			return f
		}
	}
	return 0
}

func (r *recorder) read() counters {
	cpu, events := r.text("cpu.stat"), r.text("memory.events")
	c := counters{
		cpuUsec: field(cpu, "usage_usec"), periods: field(cpu, "nr_periods"), throttled: field(cpu, "nr_throttled"),
		oomKills: int(field(events, "oom_kill")), high: int(field(events, "high")),
	}
	for _, word := range strings.Fields(r.text("io.stat")) { // one line per disk; add them up
		if v, ok := strings.CutPrefix(word, "rbytes="); ok {
			n, _ := strconv.ParseInt(v, 10, 64)
			c.readBytes += n
		} else if v, ok := strings.CutPrefix(word, "wbytes="); ok {
			n, _ := strconv.ParseInt(v, 10, 64)
			c.writtenBytes += n
		}
	}
	return c
}

func (r *recorder) sample() sample {
	now, c := time.Now(), r.read()
	usec := float64(now.Sub(r.lastAt).Microseconds())
	if usec <= 0 {
		usec = 1
	}
	round := func(v float64) float64 { return float64(int64(v*1000+0.5)) / 1000 }
	s := sample{
		T: now.Unix(), I: r.instance,
		CPU:  round(float64(c.cpuUsec-r.last.cpuUsec) / usec),
		Thr:  round(heldBack(c.periods-r.last.periods, c.throttled-r.last.throttled)),
		Mem:  r.number("memory.current"),
		Lim:  r.number("memory.max"),
		Pids: int(r.number("pids.current")),
		OOM:  c.oomKills - r.last.oomKills,
		High: c.high - r.last.high,
		PC:   pressure(r.text("cpu.pressure")),
		PM:   pressure(r.text("memory.pressure")),
		PI:   pressure(r.text("io.pressure")),
		RB:   c.readBytes - r.last.readBytes,
		WB:   c.writtenBytes - r.last.writtenBytes,
	}
	if r.gpus > 0 {
		s.GN = r.gpus
		s.GPU, s.GMem = gpuUse(r.smi, cgroupPids(r.cg))
	}
	r.last, r.lastAt = c, now
	return s
}

// write appends one line to today's file. Instances of the same capsule
// share it: a line is written in one call, so they do not interleave.
func (r *recorder) write(s sample) {
	line, err := json.Marshal(s)
	if err != nil {
		return
	}
	file := filepath.Join(r.dir, time.Unix(s.T, 0).UTC().Format("20060102")+".jsonl")
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return
	}
	f.Write(append(line, '\n'))
	f.Close()
}

// cgroupPids is every process in a cgroup and in the cgroups under it.
func cgroupPids(cg string) map[int]bool {
	pids := map[int]bool{}
	filepath.WalkDir(cg, func(path string, d os.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		raw, _ := os.ReadFile(filepath.Join(path, "cgroup.procs"))
		for _, word := range strings.Fields(string(raw)) {
			if pid, err := strconv.Atoi(word); err == nil {
				pids[pid] = true
			}
		}
		return nil
	})
	return pids
}
