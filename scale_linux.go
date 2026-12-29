package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// replica is one running copy of an autoscaled capsule: a `capsule run`
// process of its own, with its own cgroup, volumes and mesh identity.
type replica struct {
	label   string
	cmd     *exec.Cmd
	exited  chan struct{}
	started time.Time

	cgroup  string   // known once the replica has registered itself
	ns      *os.File // its network namespace, for balancing a published port
	gpus    []int    // the GPUs it was given, by the host's order
	usage   uint64   // CPU microseconds at the last sample
	sampled time.Time
	active  atomic.Int64 // connections it is carrying from published ports
}

const (
	scaleEvery       = 2 * time.Second        // CPU is judged, and memory looked at, on this rhythm
	startEvery       = 250 * time.Millisecond // while a replica is starting, look for it this often
	softLimitPercent = 92                     // memory.high as a share of memory.max
	hotSamples       = 3                      // this many samples in a row above target before adding a replica
	holdEvery        = 50 * time.Millisecond  // a connection held for a replica that is starting tries it this often
	coldSample       = 5                      // this many in a row below half of target before removing one
)

// autoscale runs a capsule whose manifest has a "scale" section. It keeps
// between min and max replicas running, restarts those that exit as the
// manifest says, adds one when average CPU use, or how busy its GPUs are,
// stays above the target and removes one when it stays well below, raises a replica's memory limit as
// it nears it, and balances any published port across the replicas. The
// policy is sealed in the manifest; this process only carries it out.
func autoscale(dir string, m Manifest, childFlags []string, publish []publishSpec, trusted trustSet) error {
	sc := m.Scale
	cooldown, _ := time.ParseDuration(sc.Cooldown) // validated with the manifest
	if sc.Cooldown == "" {
		cooldown = 30 * time.Second
	}
	// With "idle" the capsule may be at no replica at all: a connection to a
	// published port starts one and is held until it answers, and when no
	// connection has come or gone for that long, the replicas stop.
	idle, _ := time.ParseDuration(sc.Idle) // validated with the manifest
	if idle > 0 && len(publish) == 0 {
		return errors.New("refusing to run: scale.idle starts the capsule at the first connection to a published port, and none is published (-publish)")
	}
	var lastUse, held atomic.Int64 // when a connection last came or went; how many are waiting for a replica
	wake := make(chan struct{}, 1)
	cpus := m.Limits.CPUs
	if cpus <= 0 {
		cpus = 1
	}
	var memoryMax int64
	if sc.MemoryMax != "" {
		memoryMax, _ = parseSizeText(sc.MemoryMax)
	}
	say := func(format string, a ...any) {
		fmt.Fprintf(os.Stderr, "capsule: scale: %s: %s\n", m.Name, fmt.Sprintf(format, a...))
	}

	var mu sync.Mutex // guards replicas, which the port balancers read
	replicas := map[int]*replica{}

	// A capsule that computes on GPUs has its replicas spread over the
	// host's, and gets no replica more than they have room for.
	var gpuHostNow *gpuHost
	gpuTool := ""
	if m.Gpus != nil {
		if h, err := findGPUs(gpuRoot()); err == nil {
			gpuHostNow = h
			if all, err := h.grantOf(h.Devices); err == nil {
				gpuTool = all.smi()
			}
		}
	}
	// How busy each GPU was at the last look, for whoever, and how much of
	// each this capsule's replicas took between them. Asking the driver's
	// tool takes about a second, so it is asked beside the loop.
	var busy, ours map[int]float64
	var looked sync.Mutex
	var lookAt []string // the replicas' cgroups
	if sc.GPU > 0 && gpuTool == "" {
		say("this host has no nvidia-smi to say how busy its GPUs are, so scale.gpu adds no replica here")
	} else if sc.GPU > 0 {
		go func() {
			for {
				looked.Lock()
				cgroups := lookAt
				looked.Unlock()
				pids := map[int]bool{}
				for _, cg := range cgroups {
					for pid := range cgroupPids(cg) {
						pids[pid] = true
					}
				}
				b, o := gpuBusy(gpuTool), gpuTimeOf(gpuTool, pids)
				looked.Lock()
				busy, ours = b, o
				looked.Unlock()
				time.Sleep(scaleEvery)
			}
		}()
	}
	// place says where the next replica would go. With underLoad, a GPU
	// that is itself busier than the target is no place for it.
	place := func(underLoad bool) ([]int, bool) {
		if gpuHostNow == nil {
			return nil, true // no GPUs asked for, or none here: the replica's own start says so
		}
		var rooms map[int]gpuRoom
		if m.Gpus.memory() > 0 {
			rooms, _ = gpuRooms(dmemTop, gpuHostNow.Devices)
		}
		taken := map[int]int{}
		for _, r := range replicas {
			for _, i := range r.gpus {
				taken[i]++
			}
		}
		above := 0.0
		if underLoad && sc.GPU > 0 {
			above = float64(sc.GPU)
		}
		looked.Lock()
		defer looked.Unlock()
		return gpuHostNow.placeReplica(m.Gpus, rooms, busy, taken, above)
	}

	var lookForNew func() // set once the loop's timers exist
	// start starts replica n. underLoad says it is one more because the
	// others are busy, which a GPU that is itself busy is no place for.
	start := func(n int, underLoad bool) error {
		label := "r" + strconv.Itoa(n)
		flags := childFlags
		if at, ok := place(underLoad); ok && len(at) > 0 {
			var ids []string
			for _, i := range at {
				ids = append(ids, strconv.Itoa(i))
			}
			flags = append(slices.Clone(flags), "-gpus-at", strings.Join(ids, ","))
		}
		args := append(append([]string{"run"}, flags...), "-replica", "-instance", label, dir)
		cmd := exec.Command("/proc/self/exe", args...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, os.Stdout, os.Stderr
		cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL, Setpgid: true}
		if err := cmd.Start(); err != nil {
			return err
		}
		r := &replica{label: label, cmd: cmd, exited: make(chan struct{}), started: time.Now()}
		go func() { cmd.Wait(); close(r.exited) }()
		mu.Lock()
		replicas[n] = r
		mu.Unlock()
		if lookForNew != nil {
			lookForNew()
		}
		return nil
	}
	forget := func(n int) {
		mu.Lock()
		if r := replicas[n]; r != nil && r.ns != nil {
			r.ns.Close()
		}
		delete(replicas, n)
		mu.Unlock()
	}
	stop := func(n int) {
		r := replicas[n]
		r.cmd.Process.Signal(syscall.SIGTERM) // the replica's own supervisor stops its capsule and cleans up
		select {
		case <-r.exited:
		case <-time.After(15 * time.Second):
			r.cmd.Process.Kill()
			<-r.exited
		}
		forget(n)
	}
	stopAll := func() {
		for n := range replicas {
			stop(n)
		}
	}
	lowestFree := func() int {
		for n := 1; ; n++ {
			if replicas[n] == nil {
				return n
			}
		}
	}
	highest := func() int {
		top := 0
		for n := range replicas {
			top = max(top, n)
		}
		return top
	}

	// A published port is one host port shared by all replicas. Each new
	// connection goes to a replica chosen by scale.balance.
	var turn atomic.Uint64
	dial := func(port int) (net.Conn, func(), error) {
		if idle > 0 {
			lastUse.Store(time.Now().UnixNano())
			held.Add(1)
			defer held.Add(-1)
		}
		until := time.Now().Add(holdFor)
		for {
			mu.Lock()
			var ready []*replica
			for _, r := range replicas {
				if r.ns != nil {
					ready = append(ready, r)
				}
			}
			mu.Unlock()
			sort.Slice(ready, func(i, j int) bool { return ready[i].label < ready[j].label })
			load := make([]int64, len(ready))
			for i, r := range ready {
				load[i] = r.active.Load()
			}
			err := errors.New("no replica is running yet")
			for _, i := range pickBackend(sc.Balance, load, turn.Add(1)) {
				var c net.Conn
				if c, err = dialCapsule(ready[i].ns, port); err == nil {
					r := ready[i]
					r.active.Add(1)
					return c, func() {
						r.active.Add(-1)
						lastUse.Store(time.Now().UnixNano())
					}, nil
				}
			}
			if idle == 0 {
				return nil, nil, err
			}
			if time.Now().After(until) {
				return nil, nil, fmt.Errorf("held for %s and no replica answered: %w", holdFor, err)
			}
			select { // the capsule is being started, or is to be
			case wake <- struct{}{}:
			default:
			}
			time.Sleep(holdEvery)
		}
	}
	// Where systemd holds a port for this unit (a socket unit beside the
	// service), that socket is used and not opened again. Then, when the
	// capsule goes idle, this process can end too: systemd starts it again
	// at the next connection.
	given := map[int]*os.File{}
	for _, f := range inherited() {
		if sa, err := unix.Getsockname(int(f.Fd())); err == nil {
			switch a := sa.(type) {
			case *unix.SockaddrInet4:
				given[a.Port] = f
			case *unix.SockaddrInet6:
				given[a.Port] = f
			}
		}
	}
	type bound struct {
		spec publishSpec
		file *os.File // from systemd, or nil
		l    net.Listener
	}
	var ports []*bound
	allGiven := len(publish) > 0
	listen := func(b *bound) error {
		var err error
		if b.file != nil {
			b.l, err = net.FileListener(b.file) // a copy: closing it leaves systemd's open
		} else {
			b.l, err = net.Listen("tcp", b.spec.host)
		}
		if err != nil {
			return err
		}
		port := b.spec.port
		go serve(b.l, fmt.Sprintf("publish %d", port), func() (net.Conn, func(), error) { return dial(port) })
		return nil
	}
	for _, p := range publish {
		b := &bound{spec: p}
		if _, hostPort, err := net.SplitHostPort(p.host); err == nil {
			if n, err := strconv.Atoi(hostPort); err == nil {
				b.file = given[n]
			}
		}
		allGiven = allGiven && b.file != nil
		if err := listen(b); err != nil {
			return err
		}
		ports = append(ports, b)
	}
	defer func() {
		for _, b := range ports {
			b.l.Close()
		}
	}()

	// With "fleet", hosts running this capsule share their load through the
	// ledger and take turns, so the fleet scales as one and the next replica
	// goes to the host with the fewest.
	var fleet ledger
	me := "self"
	if sc.Fleet {
		var err error
		if fleet, err = openLedger(); err != nil {
			return err
		} else if fleet == nil {
			return errors.New("scale.fleet needs the fleet ledger, and this host has none configured (see <config>/ledger)")
		}
		key, err := hostSigner()
		if err != nil {
			return err
		}
		me = key.id()
		if selfDelegation(m.Name) == nil {
			say("this host has not been delegated %q by a trusted key, so the other hosts will not count its load (see capsule delegate)", m.Name)
		}
	}
	// view publishes this host's load and returns everyone's, own first.
	view := func(own hostLoad) []hostLoad {
		all := []hostLoad{own}
		if fleet == nil {
			return all
		}
		key, err := hostSigner()
		if err != nil {
			return all
		}
		report := loadReport{hostLoad: own, Name: m.Name, Time: time.Now().Unix(), Signer: key.pub, Delegation: selfDelegation(m.Name)}
		report.Signature = key.sign(report.message())
		raw, _ := json.Marshal(report)
		prefix := "load/" + m.Name + "/"
		if err := fleet.put(prefix+idHex(me), raw); err != nil {
			say("could not share this host's load: %v", err)
		}
		keys, err := fleet.list(prefix)
		if err != nil {
			say("could not read the fleet's load: %v", err)
			return all
		}
		for _, k := range keys {
			var r loadReport
			raw, found, err := fleet.get(k)
			if err != nil || !found || json.Unmarshal(raw, &r) != nil || r.Name != m.Name || r.Host == me {
				continue
			}
			// A report counts only if it is recent, signed by the host it
			// claims to be from, and that host has been delegated this
			// capsule's name by a key we trust. A machine that merely has
			// write access to the ledger cannot steer the fleet's scaling.
			d := r.Delegation
			if keyID(r.Signer) != r.Host || time.Now().Unix()-r.Time > 15 || !verifySig(r.Signer, r.Signature, r.message()) ||
				d == nil || d.Host != r.Host || !slices.Contains(d.Names, m.Name) || !signedBy(trusted, d.Signer, d.Signature, d.message()) {
				continue
			}
			all = append(all, r.hostLoad)
		}
		return all
	}

	for len(replicas) < sc.Min {
		if err := start(lowestFree(), false); err != nil {
			stopAll()
			return err
		}
	}
	if idle > 0 {
		lastUse.Store(time.Now().UnixNano())
		say("nothing is running: the first connection to a published port starts a replica, and after %s without one it stops", idle)
	} else {
		say("%d replica(s) running, between %d and %d allowed", len(replicas), sc.Min, sc.Max)
	}
	debug.SetGCPercent(20) // this process lives as long as the service: keep it small
	debug.FreeOSMemory()

	// grow raises a replica's memory limit when it is close to it. The soft
	// limit (memory.high) sits just below the hard one, so in the moments
	// before this runs the kernel slows the capsule down rather than killing it.
	setLimit := func(r *replica, limit int64) error {
		if err := os.WriteFile(filepath.Join(r.cgroup, "memory.max"), []byte(strconv.FormatInt(limit, 10)), 0); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(r.cgroup, "memory.high"), []byte(strconv.FormatInt(limit/100*softLimitPercent, 10)), 0)
	}
	grow := func(r *replica) {
		limit, used := readInt(r.cgroup, "memory.max"), readInt(r.cgroup, "memory.current")
		if limit <= 0 || limit >= memoryMax || used*100 < limit*85 {
			return
		}
		bigger := min(limit+limit/2, memoryMax)
		if err := setLimit(r, bigger); err == nil {
			say("replica %s was using %dM of %dM; memory limit raised to %dM", r.label, used>>20, limit>>20, bigger>>20)
		}
	}

	// discover finds the cgroup and network of replicas that have registered since the last look.
	discover := func() {
		waiting := false
		for _, r := range replicas {
			waiting = waiting || r.cgroup == "" || (r.ns == nil && len(publish) > 0) || (m.Gpus != nil && r.gpus == nil)
		}
		if !waiting {
			return
		}
		byLabel := map[string]instance{}
		for _, inst := range running() {
			if inst.name == m.Name {
				byLabel[inst.label] = inst
			}
		}
		for _, r := range replicas {
			inst, ok := byLabel[r.label]
			if !ok {
				continue // still starting
			}
			r.cgroup = inst.cgroup
			if m.Gpus != nil && r.gpus == nil {
				for _, f := range strings.Fields(firstLine(inst.stage + ".gpus")) {
					if i, err := strconv.Atoi(f); err == nil {
						r.gpus = append(r.gpus, i)
					}
				}
			}
			if r.ns == nil && len(publish) > 0 {
				if pid := strings.Fields(firstLine(filepath.Join(r.cgroup, "cgroup.procs")) + " 0")[0]; pid != "0" {
					if ns, err := os.Open("/proc/" + pid + "/ns/net"); err == nil {
						mu.Lock()
						r.ns = ns
						mu.Unlock()
					}
				}
			}
		}
	}

	// Memory pressure is not polled for. The kernel is asked to say when a
	// replica crosses its soft limit, and this process sleeps until it does.
	pressure := make(chan struct{}, 1)
	watcher, watchErr := unix.InotifyInit1(unix.IN_CLOEXEC)
	if watchErr == nil {
		defer unix.Close(watcher)
		go func() {
			buf := make([]byte, 4096)
			for {
				if n, err := unix.Read(watcher, buf); err == unix.EINTR {
					continue
				} else if err != nil || n <= 0 {
					return
				}
				select {
				case pressure <- struct{}{}:
				default: // a wake-up is already pending
				}
			}
		}()
	}
	watched := map[string]bool{}

	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)
	cpuTick, startTick := time.NewTicker(scaleEvery), time.NewTicker(startEvery)
	defer cpuTick.Stop()
	defer startTick.Stop()
	lookForNew = func() { startTick.Reset(startEvery) }
	growAll := func() {
		for _, r := range replicas {
			if r.cgroup != "" {
				grow(r)
			}
		}
	}
	hot, cold := 0, 0
	saidFull := false
	changed := time.Now()
	lastStatus, finished := 0, false
	for {
		select {
		case <-sigs:
			stopAll()
			return nil
		case <-pressure:
			growAll()
			continue
		case <-wake:
			if len(replicas) == 0 {
				if err := start(lowestFree(), false); err != nil {
					say("a connection came and the capsule could not be started: %v", err)
				} else {
					say("a connection came with nothing running: starting a replica")
					hot, cold, changed = 0, 0, time.Now()
				}
			}
			continue
		case <-startTick.C:
			discover()
			waiting := false
			for _, r := range replicas {
				waiting = waiting || r.cgroup == "" || (r.ns == nil && len(publish) > 0)
				if r.cgroup != "" && memoryMax > 0 && watchErr == nil && !watched[r.cgroup] {
					watched[r.cgroup] = true // the watch goes away by itself when the cgroup does
					unix.InotifyAddWatch(watcher, filepath.Join(r.cgroup, "memory.events"), unix.IN_MODIFY)
					grow(r)
				}
			}
			if !waiting {
				startTick.Stop() // nothing is starting: stop waking up for it
			}
			continue
		case <-cpuTick.C:
			if memoryMax > 0 {
				growAll() // a replica sitting just under its soft limit raises no event
			}
		}

		// Replicas that exited by themselves: start them again, or not, as the manifest says.
		for n, r := range replicas {
			select {
			case <-r.exited:
			default:
				continue
			}
			status := r.cmd.ProcessState.ExitCode()
			if time.Since(r.started) < 3*time.Second && len(replicas) == 1 && r.cgroup == "" && status != 0 {
				return errors.New("the capsule did not start; see the error above") // refused or broken: do not loop on it
			}
			forget(n)
			if r.cgroup == "" && status != 0 && len(replicas) >= sc.Min && time.Since(r.started) < 10*time.Second {
				// One more than the floor that was refused, by a GPU that
				// another capsule took meanwhile for one: not a replica
				// that failed. Leave it, and look again after the cooldown.
				say("replica %s could not start; staying at %d here for now", r.label, len(replicas))
				hot, changed = 0, time.Now()
				continue
			}
			lastStatus = status
			if sc.Restart == "never" || (sc.Restart == "on-failure" && status == 0) {
				say("replica %s finished with status %d", r.label, status)
				finished = true
				continue
			}
			say("replica %s exited with status %d; starting it again", r.label, status)
			if err := start(n, false); err != nil {
				say("could not restart replica: %v", err)
			}
		}
		if len(replicas) == 0 && finished { // every replica has finished and none is to be restarted
			if lastStatus != 0 {
				return exitError(lastStatus)
			}
			return nil
		}

		// Idle: no connection is open or waiting, and none came or went for
		// the sealed time. Every replica stops. Where systemd holds every
		// published port, this process ends as well, and nothing of capsule
		// runs until the next connection.
		if idle > 0 && len(replicas) > 0 && held.Load() == 0 && time.Since(time.Unix(0, lastUse.Load())) >= idle {
			inUse := func() bool {
				n := held.Load()
				for _, r := range replicas {
					n += r.active.Load()
				}
				return n > 0
			}
			if !inUse() {
				if allGiven {
					// Stop taking connections first: one that arrives from
					// here on stays with systemd, and starts the next run.
					for _, b := range ports {
						b.l.Close()
					}
					time.Sleep(4 * holdEvery)
					if inUse() { // one came in at the last moment: it is served, not dropped
						for _, b := range ports {
							if err := listen(b); err != nil {
								stopAll()
								return err
							}
						}
						continue
					}
				}
				stopAll()
				hot, cold = 0, 0
				if allGiven {
					say("no connection for %s: stopped. systemd holds the port and starts this again at the next connection", idle)
					return nil
				}
				say("no connection for %s: stopped. The next connection starts a replica", idle)
				continue
			}
		}
		if idle > 0 && len(replicas) == 0 {
			hot, cold = 0, 0
			continue // nothing runs until a connection asks: load is not what starts it
		}

		total, measured := 0.0, 0
		for _, r := range replicas {
			if r.cgroup == "" {
				continue // still starting
			}
			if usage, at := cpuUsage(r.cgroup), time.Now(); usage > 0 {
				if !r.sampled.IsZero() && usage >= r.usage {
					total += float64(usage-r.usage) / float64(at.Sub(r.sampled).Microseconds()) / cpus * 100
					measured++
				}
				r.usage, r.sampled = usage, at
			}
		}
		own := hostLoad{Host: me, Replicas: len(replicas), Min: sc.Min, Max: sc.Max}
		if measured > 0 {
			own.CPU = total / float64(measured)
		} else if len(replicas) > 0 {
			continue // replicas are still starting; nothing to judge by yet
		}
		if sc.CPU == 0 && sc.GPU == 0 {
			continue
		}
		// What is compared with the target. For a capsule scaled by CPU it
		// is the CPU average, as it always was. One with a GPU target goes
		// by the share of a GPU's time that its replicas on that GPU took
		// between them: two replicas that fill one GPU are each at 100,
		// and a GPU another capsule keeps busy does not count. The load is
		// then a percent of the target, of whichever of the two measures
		// is nearer its own, and the target is 100.
		target, measure := float64(sc.CPU), "CPU at %.0f%% of limit"
		above, below := fmt.Sprintf("above the %d%% target", sc.CPU), fmt.Sprintf("well below the %d%% target", sc.CPU)
		if sc.GPU > 0 {
			var cgroups []string
			for _, r := range replicas {
				if r.cgroup != "" {
					cgroups = append(cgroups, r.cgroup)
				}
			}
			looked.Lock()
			lookAt = cgroups
			took := ours
			looked.Unlock()
			sum, n := 0.0, 0
			for _, r := range replicas {
				if r.cgroup == "" || len(r.gpus) == 0 {
					continue
				}
				most := 0.0
				for _, i := range r.gpus {
					most = max(most, took[i])
				}
				sum, n = sum+most, n+1
			}
			load := 0.0
			if n > 0 {
				load = sum / float64(n) / float64(sc.GPU) * 100
			}
			if sc.CPU > 0 {
				load = max(load, own.CPU/float64(sc.CPU)*100)
			}
			own.CPU, target, measure = load, 100, "load at %.0f%% of the target"
			// The load already is a percent of the target: naming
			// "the 100% target" would read as one somebody had set.
			above, below = "above it", "well below it"
		}
		// A host whose GPUs have no place for another replica says it is
		// full, so that in a fleet the next one goes to a host that has.
		var roomFor bool
		if m.Gpus != nil && len(replicas) < sc.Max {
			if _, roomFor = place(true); !roomFor {
				own.Max = len(replicas)
			}
		}
		if roomFor || m.Gpus == nil {
			saidFull = false
		}
		everyone := view(own)
		average, fleetReplicas := fleetAverage(everyone)

		// Add or remove a replica when the load has clearly moved, and it is this host's turn.
		switch {
		case fleetReplicas == 0:
			// Nothing is running anywhere, so someone must start. Count up to
			// it like any other decision: by then every host that began at
			// the same moment has seen the others' figures, and they agree
			// on which one of them it is.
			hot, cold = hot+1, 0
		case average > target:
			hot, cold = hot+1, 0
		case average < target/2:
			hot, cold = 0, cold+1
		default:
			hot, cold = 0, 0
		}
		if time.Since(changed) < cooldown {
			continue
		}
		switch {
		case hot >= hotSamples && len(replicas) < sc.Max && m.Gpus != nil && !roomFor:
			if !saidFull {
				say(measure+" across %d replica(s), above the target, and no GPU here has room for another replica that is not itself that busy: staying at %d here", average, fleetReplicas, len(replicas))
				saidFull = true
			}
		case hot >= hotSamples && len(replicas) < sc.Max && growTurn(everyone) == me:
			if err := start(lowestFree(), true); err != nil {
				say("could not add a replica: %v", err)
				continue
			}
			say(measure+" across %d replica(s), %s: now %d here", average, fleetReplicas, above, len(replicas))
			hot, changed = 0, time.Now()
		case cold >= coldSample && len(replicas) > sc.Min && (idle == 0 || len(replicas) > 1) && shrinkTurn(everyone) == me: // with idle, the last one goes by idleness, not by load
			stop(highest())
			say(measure+" across %d replica(s), %s: now %d here", average, fleetReplicas, below, len(replicas))
			cold, changed = 0, time.Now()
		}
	}
}

// holdFor is how long a connection that found nothing running is held for
// the replica it started to answer.
var holdFor = 5 * time.Minute

// inherited returns the listening sockets this process was started with by
// systemd, for a unit that has a socket unit of the same name: descriptors 3
// and up, said in LISTEN_FDS to the process named in LISTEN_PID.
func inherited() []*os.File {
	n, err := strconv.Atoi(os.Getenv("LISTEN_FDS"))
	if err != nil || n < 1 || n > 64 || os.Getenv("LISTEN_PID") != strconv.Itoa(os.Getpid()) {
		return nil
	}
	var files []*os.File
	for fd := 3; fd < 3+n; fd++ {
		unix.CloseOnExec(fd) // the capsule is not to have the host's listening socket
		files = append(files, os.NewFile(uintptr(fd), "systemd socket"))
	}
	return files
}

// loadReport is a host's signed statement of its load for one capsule.
type loadReport struct {
	hostLoad
	Name       string      `json:"name"`
	Time       int64       `json:"time"`
	Signer     string      `json:"signer"`
	Signature  string      `json:"signature"`
	Delegation *delegation `json:"delegation,omitempty"`
}

func (r loadReport) message() []byte {
	return []byte(fmt.Sprintf("capsule-load-v1\n%s\n%s\n%d\n%d\n%d\n%.3f\n%d\n", r.Name, r.Host, r.Replicas, r.Min, r.Max, r.CPU, r.Time))
}

func readInt(cgroup, file string) int64 {
	raw, _ := os.ReadFile(filepath.Join(cgroup, file))
	n, _ := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64) // "max" reads as 0: no limit to compare against
	return n
}

func cpuUsage(cgroup string) uint64 {
	raw, _ := os.ReadFile(filepath.Join(cgroup, "cpu.stat"))
	for _, line := range strings.Split(string(raw), "\n") {
		if rest, ok := strings.CutPrefix(line, "usage_usec "); ok {
			n, _ := strconv.ParseUint(rest, 10, 64)
			return n
		}
	}
	return 0
}
