package main

import (
	"bufio"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// `capsule dashboard` shows what `capsule metrics` knows, as a page. It is a
// program someone starts and stops, not a service: nothing runs when nobody
// is looking, and nothing is recorded for it that was not recorded already.
// It only reads, and only for whoever started it:
//
//   - it listens on this machine alone; from elsewhere it is reached through
//     an SSH tunnel, so capsule has no login to get wrong;
//   - the address it prints carries a key made for that run, which the
//     browser keeps as a cookie. Another user of the machine, who could reach
//     the port, cannot read through it what the files' permissions deny them;
//   - it answers no request that names the machine otherwise than as itself,
//     which is what a page elsewhere would need to reach it from a browser.

//go:embed dashboard.html
var dashboardPage []byte

const (
	dashboardPoints = 360 // points across a chart, whatever the period
	dashboardCookie = "capsule_dashboard"
)

func cmdDashboard(args []string) error {
	fl := flag.NewFlagSet("dashboard", flag.ExitOnError)
	listen := fl.String("listen", "127.0.0.1:7070", "address on this machine to serve the page on")
	fl.Parse(args)
	if fl.NArg() != 0 {
		return errors.New("usage: capsule dashboard [-listen 127.0.0.1:7070]")
	}
	host, _, err := net.SplitHostPort(*listen)
	if ip := net.ParseIP(host); err != nil || ip == nil || !ip.IsLoopback() {
		return errors.New("dashboard: -listen must be an address of this machine alone, such as 127.0.0.1:7070. To look from elsewhere: ssh -L 7070:127.0.0.1:7070 <this host>")
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	d := &dashboard{key: hex.EncodeToString(raw), files: map[string]*telemetryFile{}}
	l, err := net.Listen("tcp", *listen)
	if err != nil {
		return err
	}
	fmt.Printf("capsule dashboard: http://%s/?key=%s\nIt reads this host's telemetry and changes nothing. Ctrl-C ends it.\n", l.Addr(), d.key)
	server := &http.Server{Handler: d, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	return server.Serve(l)
}

type dashboard struct {
	key   string
	mu    sync.Mutex
	files map[string]*telemetryFile // telemetry already read, by file
}

// telemetryFile is one day of one capsule, as far as it has been read. Only
// what was written since is read the next time.
type telemetryFile struct {
	size    int64
	samples []sample
}

func (d *dashboard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; img-src data:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	// A page elsewhere can make a browser ask this port, but only under a
	// name of its own choosing: answer to this machine's names alone.
	name, _, err := net.SplitHostPort(r.Host)
	if ip := net.ParseIP(name); err != nil || (name != "localhost" && (ip == nil || !ip.IsLoopback())) {
		http.Error(w, "capsule dashboard answers on this machine's own address only", http.StatusForbidden)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "the dashboard only reads", http.StatusMethodNotAllowed)
		return
	}
	if key := r.URL.Query().Get("key"); r.URL.Path == "/" && key != "" {
		if subtle.ConstantTimeCompare([]byte(key), []byte(d.key)) != 1 {
			http.Error(w, "that key is not this run's: use the address `capsule dashboard` printed", http.StatusForbidden)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: dashboardCookie, Value: d.key, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		http.Redirect(w, r, "/", http.StatusSeeOther) // the key does not stay in the address bar or the history
		return
	}
	if c, err := r.Cookie(dashboardCookie); err != nil || subtle.ConstantTimeCompare([]byte(c.Value), []byte(d.key)) != 1 {
		http.Error(w, "open the address `capsule dashboard` printed, with its key", http.StatusForbidden)
		return
	}
	switch r.URL.Path {
	case "/":
		h.Set("Content-Type", "text/html; charset=utf-8")
		w.Write(dashboardPage)
	case "/api/overview":
		d.answer(w, func() (any, error) { return d.overview(dashboardSince(r)) })
	case "/api/capsule":
		name := r.URL.Query().Get("name")
		if !nameRE.MatchString(name) {
			http.Error(w, "no such capsule", http.StatusNotFound)
			return
		}
		d.answer(w, func() (any, error) { return d.capsule(name, dashboardSince(r)) })
	default:
		http.NotFound(w, r)
	}
}

func (d *dashboard) answer(w http.ResponseWriter, of func() (any, error)) {
	d.mu.Lock()
	v, err := of()
	d.mu.Unlock()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// dashboardSince reads the period asked for, in seconds: between a minute and what is kept.
func dashboardSince(r *http.Request) time.Duration {
	n, err := strconv.Atoi(r.URL.Query().Get("since"))
	if err != nil || n < 60 {
		n = 3600
	}
	return time.Duration(min(n, 366*24*3600)) * time.Second
}

// read returns everything kept of a capsule's telemetry, oldest first,
// reading only what was written since it last looked.
func (d *dashboard) read(name string, keep time.Duration) ([]sample, error) {
	files, _ := filepath.Glob(filepath.Join(telemetryDir(name), "*.jsonl"))
	sort.Strings(files)
	oldest := time.Now().Add(-keep - 24*time.Hour)
	var all []sample
	for _, file := range files {
		day, err := time.Parse("20060102", strings.TrimSuffix(filepath.Base(file), ".jsonl"))
		if err != nil || day.Add(24*time.Hour).Before(oldest) {
			delete(d.files, file)
			continue
		}
		info, err := os.Stat(file)
		if err != nil {
			continue
		}
		known := d.files[file]
		if known == nil || info.Size() < known.size {
			known = &telemetryFile{}
			d.files[file] = known
		}
		if info.Size() > known.size {
			f, err := os.Open(file)
			if err != nil {
				return nil, err
			}
			// Whole lines only: one still being written is left for the next look.
			in := bufio.NewReader(io.NewSectionReader(f, known.size, info.Size()-known.size))
			for {
				line, err := in.ReadBytes('\n')
				if err != nil {
					break
				}
				known.size += int64(len(line))
				var s sample
				if json.Unmarshal(line, &s) == nil {
					known.samples = append(known.samples, s)
				}
			}
			f.Close()
		}
		all = append(all, known.samples...)
	}
	sort.SliceStable(all, func(a, b int) bool { return all[a].T < all[b].T })
	return all, nil
}

type dashboardCapsule struct {
	Name    string          `json:"name"`
	Running bool            `json:"running"`
	Last    int64           `json:"last"` // when it was last measured
	CPU     float64         `json:"cpu"`  // as last measured, over its running instances
	Mem     int64           `json:"mem"`
	Limit   int64           `json:"limit,omitempty"`
	Pids    int             `json:"pids"`
	GPUs    int             `json:"gpus,omitempty"` // GPUs its running instances were given
	GPU     float64         `json:"gpu,omitempty"`  // percent of a GPU's time, as last measured
	GMem    int64           `json:"gmem,omitempty"` // bytes of GPU memory
	Digest  telemetryDigest `json:"digest"`
	Spark   []*float64      `json:"spark"` // cores in use across the period
}

type dashboardOverview struct {
	Now      int64              `json:"now"`
	Since    int64              `json:"since"`
	Every    int                `json:"every"` // seconds between measurements
	Host     string             `json:"host,omitempty"`
	Version  string             `json:"version"`
	Capsules []dashboardCapsule `json:"capsules"`
}

func (d *dashboard) overview(since time.Duration) (any, error) {
	settings, err := readTelemetrySettings()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := dashboardOverview{Now: now.Unix(), Since: now.Add(-since).Unix(), Every: int(settings.every / time.Second), Version: versionString(), Capsules: []dashboardCapsule{}}
	if _, err := os.Stat(filepath.Join(configDir(), "host.key")); err == nil { // never the first to make a host's secret
		out.Host, _ = hostID()
	}
	names := telemetryNames()
	sort.Strings(names)
	for _, name := range names {
		all, err := d.read(name, settings.keep)
		if err != nil {
			return nil, err
		}
		c := dashboardCapsule{Name: name, Digest: digestTelemetry(name, all, now.Add(-since))}
		if c.Digest.Notes == nil {
			c.Digest.Notes = []note{}
		}
		// What it is doing now: the last measurement of each instance that has not ended.
		stale := now.Add(-3*settings.every - 5*time.Second).Unix()
		last := map[string]sample{}
		for _, s := range all[max(0, len(all)-2000):] {
			if s.Ev == "exit" {
				delete(last, s.I)
			} else if s.Ev == "" {
				last[s.I] = s
			}
			c.Last = max(c.Last, s.T)
		}
		for _, s := range last {
			if s.T >= stale {
				c.Running = true
				c.CPU += s.CPU
				c.Mem += s.Mem
				c.Limit += s.Lim
				c.Pids += s.Pids
				c.GPUs += s.GN
				c.GPU += s.GPU
				c.GMem += s.GMem
			}
		}
		c.Spark = dashboardSeries(all, now.Add(-since).Unix(), now.Unix(), 60).CPU
		out.Capsules = append(out.Capsules, c)
	}
	return out, nil
}

// dashboardLines is a period cut into equal steps. A step in which nothing
// was measured holds null, so a chart shows the gap instead of bridging it.
type dashboardLines struct {
	From  int64      `json:"from"`
	Step  float64    `json:"step"`            // seconds
	CPU   []*float64 `json:"cpu"`             // cores in use
	Thr   []*float64 `json:"thr"`             // share of the time held back, 0 to 1
	Mem   []*float64 `json:"mem"`             // bytes
	Pids  []*float64 `json:"pids"`            // processes and threads
	PC    []*float64 `json:"pc"`              // percent of the time waiting, for a CPU
	PM    []*float64 `json:"pm"`              // ... memory
	PI    []*float64 `json:"pi"`              // ... a disk
	Read  []*float64 `json:"read"`            // bytes a second
	Write []*float64 `json:"write"`           //
	GPU   []*float64 `json:"gpu,omitempty"`   // percent of a GPU's time; only for a capsule that was given a GPU in the period
	GMem  []*float64 `json:"gmem,omitempty"`  // bytes of GPU memory
	Limit int64      `json:"limit,omitempty"` // memory limit, if it was the same throughout
	// Bridge is how many empty steps in a row are no gap at all, only steps
	// finer than the capsule was measured: a line is drawn across that many.
	Bridge int `json:"bridge"`
}

// dashboardSeries cuts a period into steps. At each moment of measurement the
// instances running then are added up (pressure and throttling excepted,
// where the highest stands); a step then shows the mean of those moments for
// CPU, throttling and disk rates, and the highest for memory, processes and
// pressure. Instances that ran one after the other within a step are
// therefore not counted as if they had run together.
func dashboardSeries(all []sample, from, to int64, points int) dashboardLines {
	step := float64(to-from) / float64(points)
	type moment struct{ cpu, thr, mem, pids, pc, pm, pi, read, write, gpu, gmem float64 }
	withGPU := false
	steps := make([]map[int64]*moment, points)
	var spacings []float64
	lastAt := map[string]int64{}
	limits := map[int64]bool{}
	for _, s := range all {
		if s.Ev != "" {
			if s.Ev == "exit" {
				delete(lastAt, s.I)
			}
			continue
		}
		prev, seen := lastAt[s.I]
		lastAt[s.I] = s.T
		if s.T < from || s.T > to {
			continue
		}
		at := min(int(float64(s.T-from)/step), points-1)
		if steps[at] == nil {
			steps[at] = map[int64]*moment{}
		}
		m := steps[at][s.T]
		if m == nil {
			m = &moment{}
			steps[at][s.T] = m
		}
		m.cpu += s.CPU
		m.mem += float64(s.Mem)
		m.pids += float64(s.Pids)
		m.gpu += s.GPU
		m.gmem += float64(s.GMem)
		withGPU = withGPU || s.GN > 0
		m.thr, m.pc, m.pm, m.pi = max(m.thr, min(s.Thr, 1)), max(m.pc, s.PC), max(m.pm, s.PM), max(m.pi, s.PI)
		if seen && s.T > prev {
			spacings = append(spacings, float64(s.T-prev))
		}
		if seen && s.T > prev { // bytes are those since the instance's line before
			m.read += float64(s.RB) / float64(s.T-prev)
			m.write += float64(s.WB) / float64(s.T-prev)
		}
		limits[s.Lim] = true
	}
	l := dashboardLines{From: from, Step: step}
	mk := func() []*float64 { return make([]*float64, points) }
	l.CPU, l.Thr, l.Mem, l.Pids, l.PC, l.PM, l.PI, l.Read, l.Write = mk(), mk(), mk(), mk(), mk(), mk(), mk(), mk(), mk()
	if withGPU {
		l.GPU, l.GMem = mk(), mk()
	}
	for i, moments := range steps {
		if moments == nil {
			continue
		}
		var cpu, thr, mem, pids, pc, pm, pi, read, write, gpu, gmem float64
		for _, m := range moments {
			gpu += m.gpu
			gmem = max(gmem, m.gmem)
			cpu += m.cpu
			thr += m.thr
			read += m.read
			write += m.write
			mem, pids = max(mem, m.mem), max(pids, m.pids)
			pc, pm, pi = max(pc, m.pc), max(pm, m.pm), max(pi, m.pi)
		}
		n := float64(len(moments))
		cpu, thr, read, write = cpu/n, thr/n, read/n, write/n
		if withGPU {
			gpu /= n
			l.GPU[i], l.GMem[i] = &gpu, &gmem
		}
		l.CPU[i], l.Thr[i], l.Mem[i], l.Pids[i], l.PC[i], l.PM[i], l.PI[i], l.Read[i], l.Write[i] = &cpu, &thr, &mem, &pids, &pc, &pm, &pi, &read, &write
	}
	if len(limits) == 1 {
		for lim := range limits {
			l.Limit = lim
		}
	}
	if len(spacings) > 0 && step > 0 {
		// Two and a half times the usual pace is still the same line; more is a gap.
		l.Bridge = int(2.5 * median(spacings) / step)
	}
	return l
}

type dashboardEvent struct {
	T        int64  `json:"t"`
	Instance string `json:"instance"`
	Event    string `json:"event"` // start, exit
	Exit     *int   `json:"exit,omitempty"`
	OOM      bool   `json:"oom,omitempty"`
}

type dashboardRecord struct {
	Time   string `json:"time"`
	Event  string `json:"event"`
	Detail string `json:"detail,omitempty"`
	Exit   *int   `json:"exit,omitempty"`
}

type dashboardDetail struct {
	Name   string            `json:"name"`
	Now    int64             `json:"now"`
	Digest telemetryDigest   `json:"digest"`
	Lines  dashboardLines    `json:"lines"`
	Events []dashboardEvent  `json:"events"`
	Record []dashboardRecord `json:"record"` // the end of what the host's signed record says of it
}

func (d *dashboard) capsule(name string, since time.Duration) (any, error) {
	settings, err := readTelemetrySettings()
	if err != nil {
		return nil, err
	}
	all, err := d.read(name, settings.keep)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	from := now.Add(-since)
	out := dashboardDetail{Name: name, Now: now.Unix(), Digest: digestTelemetry(name, all, from), Events: []dashboardEvent{}, Record: []dashboardRecord{}}
	if out.Digest.Notes == nil {
		out.Digest.Notes = []note{}
	}
	out.Lines = dashboardSeries(all, from.Unix(), now.Unix(), dashboardPoints)
	for _, s := range all {
		if s.T < from.Unix() {
			continue
		}
		if s.Ev != "" {
			out.Events = append(out.Events, dashboardEvent{T: s.T, Instance: s.I, Event: s.Ev, Exit: s.Exit})
		} else if s.OOM > 0 {
			out.Events = append(out.Events, dashboardEvent{T: s.T, Instance: s.I, Event: "killed for memory", OOM: true})
		}
	}
	if len(out.Events) > 500 {
		out.Events = out.Events[len(out.Events)-500:]
	}
	out.Record = dashboardRecordOf(name, 50)
	return out, nil
}

// dashboardRecordOf returns the last entries about a capsule in the host's
// record. It reads the end of the file only, and does not check the chain:
// `capsule log` does that.
func dashboardRecordOf(name string, n int) []dashboardRecord {
	out := []dashboardRecord{}
	f, err := os.Open(logPath())
	if err != nil {
		return out
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return out
	}
	const window = 8 << 20
	start := max(info.Size()-window, 0)
	in := bufio.NewReaderSize(io.NewSectionReader(f, start, info.Size()-start), 1<<20)
	if start > 0 {
		in.ReadBytes('\n') // the rest of a line that began before the window
	}
	for {
		line, err := in.ReadBytes('\n')
		if err != nil {
			break
		}
		var e logEntry
		if json.Unmarshal(line, &e) == nil && e.Capsule == name {
			out = append(out, dashboardRecord{Time: e.Time, Event: e.Event, Detail: e.Detail, Exit: e.Exit})
		}
	}
	return out[max(len(out)-n, 0):]
}
