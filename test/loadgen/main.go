// loadgen behaves like a program, for telemetry to be recorded from: a
// profile of ordinary behaviour, and incidents at set times.
//
//	loadgen -profile web -seed 7 -cycle 1200 -incidents 1795970000:180:leak,1795971000:120:spin
//
// Profiles (what "normal" looks like):
//
//	web     CPU follows a daily curve (compressed to -cycle seconds) with noise and short bursts
//	batch   idle, with a heavy job every few minutes that also takes memory
//	cache   memory fills to a plateau and stays; little CPU
//	db      steady CPU, memory in a slow sawtooth, a write to disk every few seconds
//	idle    almost nothing, a rare spike
//
// Incidents (start:seconds:kind, start in seconds since 1970):
//
//	leak     memory rises in a straight line and is not given back until the incident ends
//	spin     every core it can get is burned
//	threads  threads pile up
//	disk     a storm of writes
//	hang     everything stops: no CPU at all
//	crash    the program exits with status 1; restarted, it does so again until the incident is over
package main

import (
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

type incident struct {
	start, end int64
	kind       string
}

var (
	duty    atomic.Int64 // CPU wanted, in thousandths of a core
	spinAll atomic.Bool
)

func burner() {
	const slice = 20 * time.Millisecond
	for {
		want := float64(duty.Load()) / 1000
		if spinAll.Load() {
			want = 1
		}
		busy := time.Duration(math.Min(want, 1) * float64(slice))
		end := time.Now().Add(busy)
		for time.Now().Before(end) {
		}
		time.Sleep(slice - busy)
	}
}

func main() {
	profile := flag.String("profile", "web", "web, batch, cache, db or idle")
	seed := flag.Int64("seed", 1, "what makes one instance differ from another")
	cycle := flag.Float64("cycle", 1200, "seconds a day takes")
	plan := flag.String("incidents", "", "start:seconds:kind,...")
	scratchDir := flag.String("scratch", "/tmp", "where to write files; a volume, for the writes to reach a disk")
	flag.Parse()

	var incidents []incident
	for _, item := range strings.Split(*plan, ",") {
		parts := strings.Split(item, ":")
		if len(parts) != 3 {
			continue
		}
		start, _ := strconv.ParseInt(parts[0], 10, 64)
		length, _ := strconv.ParseInt(parts[1], 10, 64)
		incidents = append(incidents, incident{start, start + length, parts[2]})
	}
	current := func(now int64) string {
		for _, in := range incidents {
			if now >= in.start && now < in.end {
				return in.kind
			}
		}
		return ""
	}
	if current(time.Now().Unix()) == "crash" {
		time.Sleep(2 * time.Second)
		os.Exit(1)
	}

	rng := rand.New(rand.NewSource(*seed))
	workers := runtime.NumCPU()
	for i := 0; i < workers; i++ {
		go burner()
	}
	// Each instance has its own level, so no two capsules share a normal.
	level := 0.7 + 0.6*rng.Float64()
	phase := rng.Float64() * 2 * math.Pi

	var held [][]byte   // ordinary memory
	var leaked [][]byte // an incident's
	hold := func(target int) {
		const chunk = 1 << 20
		for len(held)*chunk < target {
			b := make([]byte, chunk)
			for i := 0; i < chunk; i += 4096 {
				b[i] = 1
			}
			held = append(held, b)
		}
		if len(held)*chunk > target+chunk {
			held = held[:target/chunk]
		}
	}
	scratch := *scratchDir + "/loadgen.scratch"
	block := make([]byte, 256<<10)
	stopThreads := make(chan struct{})
	threads := 0
	started := time.Now()
	burst := 0

	for tick := 0; ; tick++ {
		now := time.Now()
		secs := now.Sub(started).Seconds()
		day := 0.5 + 0.5*math.Sin(2*math.Pi*float64(now.Unix())/(*cycle)+phase) // 0 at night, 1 at noon
		noise := rng.NormFloat64()
		var cpu float64 // cores, across all workers
		mem := 20 << 20
		switch *profile {
		case "web":
			if burst == 0 && rng.Float64() < 0.01 {
				burst = 3 + rng.Intn(5)
			}
			cpu = level * (0.05 + 0.30*day + 0.02*noise)
			if burst > 0 {
				cpu += 0.3
				burst--
			}
			mem = int(level * float64(60<<20+int(20*day*float64(1<<20))))
		case "batch":
			period := int(240 * level)
			if tick%period < 60 {
				cpu, mem = 0.9+0.05*noise, int(level*float64(150<<20))
			} else {
				cpu, mem = 0.01, 30<<20
			}
		case "cache":
			fill := math.Min(1, secs/600)
			cpu = level * (0.03 + 0.01*noise)
			mem = int(level * (20 + 180*fill) * float64(1<<20))
		case "db":
			cpu = level * (0.15 + 0.03*noise + 0.05*day)
			saw := float64(tick%120) / 120
			mem = int(level * (80 + 40*saw) * float64(1<<20))
			if tick%5 == 0 {
				if f, err := os.OpenFile(scratch, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600); err == nil {
					f.Write(block)
					f.Sync()
					f.Close()
				}
			}
		default: // idle
			cpu = 0.005
			if rng.Float64() < 0.003 {
				cpu = 0.5
			}
			mem = 12 << 20
		}

		kind := current(now.Unix())
		spinAll.Store(kind == "spin")
		switch kind {
		case "crash":
			os.Exit(1)
		case "hang":
			cpu = 0
		case "leak":
			b := make([]byte, 1<<20)
			for i := range b {
				b[i] = byte(i)
			}
			leaked = append(leaked, b)
		case "threads":
			for i := 0; i < 2; i++ {
				threads++
				go func() {
					runtime.LockOSThread() // a real thread, as a leaked connection handler would be
					<-stopThreads
				}()
			}
		case "disk":
			if f, err := os.OpenFile(scratch+".storm", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600); err == nil {
				for i := 0; i < 64; i++ {
					f.Write(block)
				}
				f.Sync()
				f.Close()
			}
		}
		if kind != "leak" && leaked != nil {
			leaked = nil
			runtime.GC()
		}
		if kind != "threads" && threads > 0 {
			close(stopThreads)
			stopThreads, threads = make(chan struct{}), 0
		}
		hold(mem)
		duty.Store(int64(math.Max(0, cpu) / float64(workers) * 1000))
		if tick%300 == 0 {
			fmt.Printf("loadgen %s seed %d: %.2f cores, %dM, incident %q\n", *profile, *seed, cpu, mem>>20, kind)
		}
		if kind == "hang" {
			time.Sleep(time.Duration(incidentLeft(incidents, now.Unix())) * time.Second)
			continue
		}
		time.Sleep(time.Second)
	}
}

func incidentLeft(incidents []incident, now int64) int64 {
	for _, in := range incidents {
		if now >= in.start && now < in.end {
			return in.end - now
		}
	}
	return 1
}
