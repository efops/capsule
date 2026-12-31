package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// initSpec is what the parent hands to the first process inside the namespaces.
type initSpec struct {
	Rootfs   string // verified copy in the store
	Stage    string
	Address  string // this instance's mesh address, if any
	Volumes  []volumeMount
	Manifest Manifest
	// Secrets are the names of what was handed in for this run. What they
	// hold is not here: it comes over descriptor 4, once.
	Secrets []string `json:",omitempty"`
	// Hugepages is a mount of the host's huge pages the helper made for a
	// capsule run without root, which cannot make its own.
	Hugepages string `json:",omitempty"`
	// GPU is what the capsule was given of the host's graphics processors.
	GPU *gpuGrant `json:",omitempty"`
}

// volumeMount is a host directory to mount at a path inside the capsule.
type volumeMount struct {
	Source, Path string
	Exec         bool
	ReadOnly     bool `json:",omitempty"` // the files of a data capsule
}

func cmdRun(args []string) error {
	fl := flag.NewFlagSet("run", flag.ExitOnError)
	var trust trustFlag
	fl.Var(&trust, "trust", "extra trusted public key file")
	instance := fl.String("instance", "", "label that tells replicas on one host apart: each gets its own volumes and mesh identity")
	listen := fl.Int("listen", 0, "mesh: host UDP port for this instance's tunnel (0 picks one)")
	cards := fl.String("peers", filepath.Join(configDir(), "peers.d"), "mesh: directory of signed peer cards")
	grants := fl.String("grants", grantsDir(), "cell: directory of signed grants this host presents")
	advertise := fl.String("advertise", "", "mesh: this host's IP, so a self-issued card tells peers where to connect")
	receiptPath := fl.String("receipt", "", "write a signed receipt of this run, including a hash of its output, to this file")
	isReplica := fl.Bool("replica", false, "internal: this run is one replica started by the autoscaler")
	gpusAt := fl.String("gpus-at", "", "internal: the GPUs the autoscaler chose for this replica, of a capsule that asks for a number of them")
	tissueState := fl.String("tissue", "", "internal: a directory through which a tissue tells this run its role, and how long its lease is good")
	var publish publishFlag
	fl.Var(&publish, "publish", "[addr:]hostport:capsuleport, for a port the manifest lists under publish")
	var secrets secretFlag
	fl.Var(&secrets, "secret", "NAME=<file>, or NAME for this command's own environment variable of that name: handed to this run only, as /run/secrets/NAME, if the manifest names it under secrets")
	fl.Parse(args)
	if fl.NArg() != 1 {
		return errors.New("usage: capsule run [-trust <pub>] [-publish host:capsule] [-secret NAME=<file>] [-receipt <file>] [mesh flags] <dir>")
	}
	if os.Geteuid() != 0 {
		if os.Getenv("CAPSULE_SCOPED") == "" {
			return reexecInScope(args)
		}
		return runInUserns(args)
	}
	rootless := !realRoot()
	if *advertise == "" {
		// The host's address for the mesh can be set once for every capsule it runs.
		*advertise = strings.TrimSpace(readText(filepath.Join(configDir(), "advertise")))
	}
	running() // clears up after any capsule here whose supervisor was killed, such as this one's predecessor
	// Children are killed if the thread that started them exits, so pin this one.
	runtime.LockOSThread()
	dir := fl.Arg(0)
	store, runDir := hostPaths()

	keys, err := loadTrust(trust)
	if err != nil {
		return err
	}
	sc, err := openCapsule(dir, keys)
	if err != nil {
		appendLog(logEntry{Event: "refused", Detail: dir + ": " + err.Error()})
		return fmt.Errorf("refusing to run: %w", err)
	}
	m := sc.Manifest
	if m.Kind == "data" {
		err := errors.New("it holds only data and has no command: give it to this host with `capsule data add`, and name it under `data` in the manifest of the program that uses it")
		appendLog(logEntry{Event: "refused", Capsule: m.Name, Seal: sc.ID, Detail: err.Error()})
		return fmt.Errorf("refusing to run: %w", err)
	}
	hostStore := store // where data capsules are kept, whatever store this capsule's own files go to
	for _, s := range secrets {
		if !slices.Contains(m.Secrets, s.name) {
			err := fmt.Errorf("secret %s: the manifest does not name it under secrets, so it is not handed in", s.name)
			appendLog(logEntry{Event: "refused", Capsule: m.Name, Seal: sc.ID, Detail: err.Error()})
			return fmt.Errorf("refusing to run: %w", err)
		}
	}
	if m.Scale != nil && !*isReplica {
		// A capsule with a scale section runs as a set of replicas, each a run of its own.
		for _, p := range publish {
			if !slices.Contains(m.Publish, p.port) {
				return fmt.Errorf("refusing to run: the manifest does not allow publishing port %d", p.port)
			}
		}
		var pass []string
		for _, t := range trust {
			pass = append(pass, "-trust", t)
		}
		pass = append(pass, "-peers", *cards, "-grants", *grants)
		if *advertise != "" {
			pass = append(pass, "-advertise", *advertise)
		}
		for _, s := range secrets {
			pass = append(pass, "-secret", s.raw) // each replica reads it for itself, and is handed it for its own run
		}
		return autoscale(dir, m, pass, publish, keys) // published ports are balanced across the replicas here
	}
	entry := logEntry{Capsule: m.Name, Seal: sc.ID, Rootfs: sc.Seal.Rootfs}
	refuse := func(err error) error {
		e := entry
		e.Event, e.Detail = "refused", err.Error()
		appendLog(e)
		return fmt.Errorf("refusing to run: %w", err)
	}

	now := time.Now()
	if err := checkPolicy(dir, sc, keys, now); err != nil {
		return refuse(err)
	}
	for _, p := range publish {
		if !slices.Contains(m.Publish, p.port) {
			return refuse(fmt.Errorf("the manifest does not allow publishing port %d", p.port))
		}
	}
	for _, stage := range m.Unlock { // settings whose time has come
		if !now.Before(stage.At) {
			if m.Env == nil {
				m.Env = map[string]string{}
			}
			maps.Copy(m.Env, stage.Env)
		}
	}
	storeLock, err := lockStore(store, syscall.LOCK_SH)
	if err != nil {
		return err
	}
	defer storeLock.Close()
	if sc.Seal.Encrypted {
		if outer, err := hostRequires("outer"); err != nil {
			return refuse(err)
		} else if outer {
			if !underOwnCipher(archiveMark(filepath.Join(dir, "rootfs.enc"))) {
				return refuse(errors.New("this host requires capsule's own cipher over an encrypted capsule, and this one was sealed without -outer"))
			}
		}
		// The plaintext must never sit on this host's disk. With root it goes
		// into an encrypted store kept on disk and shared by every run of
		// this seal. Without root, or if that cannot be set up, it goes into
		// memory-backed run state and is gone when the run ends.
		sealed := ""
		size := int64(0)
		if info, err := os.Stat(filepath.Join(dir, "rootfs.enc")); err == nil {
			size = info.Size()
		}
		open := openSealedStore
		if rootless {
			open = helperStore // the same store, opened for this user by the helper
		}
		if path, release, err := open(sc.Seal.Rootfs, size); err == nil {
			sealed = path
			defer release()
		} else if !errors.Is(err, errNoHelper) {
			fmt.Fprintln(os.Stderr, "capsule: keeping the decrypted capsule in memory, as the encrypted store is unavailable:", err)
		}
		if sealed != "" {
			store = sealed
		} else {
			suffix := make([]byte, 4)
			rand.Read(suffix)
			store = filepath.Join(runDir, "plain-"+hex.EncodeToString(suffix))
			// Held for as long as this supervisor lives. If it is killed
			// outright, the lock drops and the next capsule command removes
			// the decrypted copy it left in memory.
			if err := os.MkdirAll(runDir, 0o700); err != nil {
				return err
			}
			held, err := os.OpenFile(store+".lock", os.O_RDWR|os.O_CREATE, 0o600)
			if err != nil {
				return err
			}
			defer os.Remove(held.Name())
			defer held.Close()
			if err := syscall.Flock(int(held.Fd()), syscall.LOCK_EX); err != nil {
				return err
			}
			defer removeTree(store)
			keepOutOfSwap(rootless)
		}
	}
	needVerity, err := hostRequires("verity")
	if err != nil {
		return refuse(err)
	}
	if !sc.Seal.Encrypted && (needVerity || guardMode() == "image") && !verityWorks(store) {
		// The store's filesystem cannot put a file under fs-verity. The
		// capsule's files go into a filesystem of their own that can.
		bytes, files := treeNeeds(filepath.Join(dir, "rootfs"))
		open := openGuardedStore
		if rootless {
			open = helperGuardedStore
		}
		if path, release, err := open(sc.Seal.Rootfs, bytes, files); err == nil {
			store = path
			defer release()
		} else if !needVerity {
			if errors.Is(err, errNoHelper) {
				err = errors.New("that takes root, or membership of the capsule group")
			}
			fmt.Fprintln(os.Stderr, "capsule: running from files the kernel does not guard, as a filesystem with fs-verity could not be made for them:", err)
		}
	}
	rootfs, err := importRootfs(dir, sc, store)
	if err != nil {
		return refuse(err)
	}
	if needVerity && !guarded(rootfs, sc.Seal.Rootfs) {
		_, how := guardState(store)
		switch {
		case sc.Seal.Encrypted && strings.HasPrefix(store, runDir):
			how = "an encrypted capsule opened into memory cannot be put under fs-verity. With root, or as a member of the capsule group, it is kept in an encrypted filesystem of its own that can"
		case sc.Seal.Encrypted:
			how = "its encrypted store was made by a capsule older than 0.18.0, without fs-verity. `capsule prune` removes it once nothing runs from it, and the next run makes it again"
		case rootless:
			how += " (for a user that takes membership of the capsule group)"
		}
		return refuse(errors.New("this host runs a capsule only from files the kernel guards (require: verity), and these are not: " + how))
	}
	// The data it names: each checked as this capsule was, before a run is counted.
	dataMounts, dataLines, dataMarks, err := mountData(m, hostStore, keys, now, needVerity)
	if err != nil {
		return refuse(err)
	}
	for _, mark := range dataMarks {
		defer mark.Close() // held until the capsule is gone: `capsule prune` leaves the files while it is
	}
	entry.Data = dataLines
	if err := countRun(dir, sc, now); err != nil {
		return refuse(err)
	}
	spec := initSpec{Rootfs: rootfs, Manifest: m, Volumes: dataMounts}

	// Volumes belong to the capsule's name (and instance), not to one seal, so
	// data carries over when a new version is sealed. One running instance
	// holds them at a time.
	if len(m.Volumes) > 0 {
		unit := m.Name
		if *instance != "" {
			unit += "-" + *instance
		}
		home := filepath.Join(dataDir(), "volumes", unit)
		if err := os.MkdirAll(home, 0o700); err != nil {
			return err
		}
		held, err := os.OpenFile(filepath.Join(home, ".lock"), os.O_RDWR|os.O_CREATE, 0o600)
		if err != nil {
			return err
		}
		defer held.Close()
		if err := syscall.Flock(int(held.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			return refuse(fmt.Errorf("the volumes of %s are in use by another running instance; give replicas different -instance labels", unit))
		}
		for _, v := range m.Volumes {
			source := filepath.Join(home, v.Name)
			if v.Size != "" {
				var data string
				var closeVolume func()
				if rootless {
					data, closeVolume, err = helperVolume(unit, v.Name, v.Size, v.Encrypt)
					if errors.Is(err, errNoHelper) {
						return refuse(fmt.Errorf("volume %s has a size, which needs root or the capsule helper (see docs/INSTALL.md): a sized volume is its own filesystem", v.Name))
					}
				} else {
					data, closeVolume, err = openImageVolume(source+".img", source, v.Size, v.Encrypt)
				}
				if err != nil {
					return err
				}
				defer closeVolume() // runs after the capsule's cgroup is gone
				source = data
			} else if err := os.MkdirAll(source, 0o755); err != nil {
				return err
			}
			spec.Volumes = append(spec.Volumes, volumeMount{Source: source, Path: v.Path, Exec: v.Exec})
		}
	}

	var net *mesh
	if m.meshed() {
		id, err := newMeshIdentity(m.Name, *instance)
		if err != nil {
			return err
		}
		net = &mesh{id: id, name: m.Name, peers: m.peers(), cards: *cards, trusted: keys, cell: m.Network == "cell", user: rootless}
		if heartbeatEvery(*tissueState) > 0 {
			// The instances of this cell watch each other: one more peer, itself, on one port.
			net.peers = append(net.peers, Peer{Name: m.Name, InUDP: []int{pulsePort()}, OutUDP: []int{pulsePort()}})
		}
		for _, n := range m.Needs {
			if n.Port != 0 {
				net.cellNeeds = append(net.cellNeeds, n)
			}
		}
		for _, o := range m.Offers {
			if o.direct() {
				net.cellOffers = append(net.cellOffers, o)
			}
		}
		spec.Address = id.addr.String()
	}

	suffix := make([]byte, 4)
	rand.Read(suffix)
	id := m.Name + "-" + hex.EncodeToString(suffix)

	cg, err := newCgroup(id, m.Limits)
	if err != nil {
		return err
	}
	defer removeCgroup(cg)
	releaseCores, err := assignCores(cg, filepath.Join(runDir, id), m.Latency)
	if err != nil {
		return refuse(err)
	}
	defer releaseCores()
	if m.Scale != nil && m.Scale.MemoryMax != "" {
		// The autoscaler will raise this capsule's memory limit as it fills.
		// A soft limit just below the hard one, in place before the first
		// process starts, makes the kernel slow the capsule down there
		// instead of killing it, which gives the autoscaler time to act.
		if limit, err := parseSizeText(m.Limits.Memory); err == nil {
			os.WriteFile(filepath.Join(cg, "memory.high"), []byte(strconv.FormatInt(limit/100*softLimitPercent, 10)), 0)
		}
	}
	cgDir, err := os.Open(cg)
	if err != nil {
		return err
	}
	defer cgDir.Close()

	if m.Gpus != nil {
		// Found before anything is started: a host that cannot give what was
		// sealed refuses, and the refusal is in the log with its reason.
		host, err := findGPUs(gpuRoot())
		if err != nil {
			return refuse(fmt.Errorf("gpus: %w", err))
		}
		// The GPUs are marked as this capsule's for as long as this process
		// lives: one it asked to have to itself is given to no other.
		// A replica is told which GPUs by the autoscaler, which spreads the
		// replicas over the host's. It is the number that was sealed, of
		// GPUs this host has, and claimed like any other.
		ask := m.Gpus
		if at := strings.Split(*gpusAt, ","); *gpusAt != "" && *isReplica && ask.Count > 0 && len(at) == ask.Count {
			named := *ask
			named.Count, named.IDs = 0, at
			if named.validate() == nil {
				ask = &named
			}
		}
		var letGo func()
		if spec.GPU, letGo, err = host.grantFor(ask, cg); err != nil {
			return refuse(err)
		}
		defer letGo()
	}

	if m.Latency != nil && m.Latency.Hugepages && rootless {
		pages, letGo, err := helperHugepages(id)
		if errors.Is(err, errNoHelper) {
			return refuse(errors.New("latency: hugepages needs root, or the capsule helper (see docs/INSTALL.md)"))
		} else if err != nil {
			return refuse(err)
		}
		defer letGo()
		spec.Hugepages = pages
	}

	spec.Stage = filepath.Join(runDir, id)
	if err := os.MkdirAll(spec.Stage, 0o700); err != nil {
		return err
	}
	defer os.Remove(spec.Stage)
	// Held for as long as this supervisor lives. If it is killed outright,
	// the lock drops and the next ps, kill or prune clears up after it.
	alive, err := os.OpenFile(spec.Stage+".lock", os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer os.Remove(alive.Name())
	defer alive.Close()
	if err := syscall.Flock(int(alive.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	if err := os.WriteFile(spec.Stage+".label", []byte(m.Name+" "+*instance+"\n"), 0o644); err != nil {
		return err
	}
	defer os.Remove(spec.Stage + ".label")
	if spec.GPU != nil {
		// Which GPUs this run was given, for the autoscaler that looks after it.
		var at []string
		for _, d := range spec.GPU.Given {
			at = append(at, strconv.Itoa(d.Index))
		}
		os.WriteFile(spec.Stage+".gpus", []byte(strings.Join(at, " ")+"\n"), 0o644)
		defer os.Remove(spec.Stage + ".gpus")
	}
	// What an exec order needs to give a command the same confinement as the capsule's own program.
	if raw, err := json.Marshal(m); err == nil {
		os.WriteFile(spec.Stage+".manifest", raw, 0o600)
		defer os.Remove(spec.Stage + ".manifest")
	}
	for suffix, target := range map[string]string{".cg": cg, ".rootfs": rootfs} {
		if err := os.Symlink(target, spec.Stage+suffix); err != nil {
			return err
		}
		defer os.Remove(spec.Stage + suffix)
	}
	if *tissueState != "" {
		// What the tissue says of this instance, for the application to read: /run/capsule/role.
		spec.Volumes = append(spec.Volumes, volumeMount{Source: *tissueState, Path: "/run/capsule"})
	}
	if m.Network == "cell" {
		// Where the cell's sockets live: the application sees it as /run/cell.
		cellDir := spec.Stage + ".cell"
		if err := os.MkdirAll(cellDir, 0o755); err != nil {
			return err
		}
		defer removeTree(cellDir)
		spec.Volumes = append(spec.Volumes, volumeMount{Source: cellDir, Path: "/run/cell"})
	}
	storeLock.Close() // registered: prune can now see this run's rootfs is in use

	// The child builds its filesystem, then waits on this pipe until its
	// network is ready. Closing it without writing tells the child to give up.
	ready, start, err := os.Pipe()
	if err != nil {
		return err
	}
	defer start.Close()

	handed, err := secrets.read()
	if err != nil {
		return err
	}
	for name := range handed {
		spec.Secrets = append(spec.Secrets, name)
	}
	slices.Sort(spec.Secrets)
	specJSON, _ := json.Marshal(spec)
	flags := unix.CLONE_NEWNS | unix.CLONE_NEWPID | unix.CLONE_NEWUTS | unix.CLONE_NEWIPC
	if m.Network != "host" {
		flags |= unix.CLONE_NEWNET
	}
	cmd := exec.Command("/proc/self/exe", "__init")
	// The first process is already inside the capsule's limits, and the Go
	// runtime starts a thread for every core it may use: on a host with many
	// cores that alone went past a small pids limit. It only sets the capsule
	// up and then becomes the program, so one core is all it needs. This
	// environment is its own and is not the program's.
	cmd.Env = []string{"CAPSULE_SPEC=" + string(specJSON), "GOMAXPROCS=1"}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	output, input := sha256.New(), sha256.New()
	inputRecorded := false
	if *receiptPath != "" {
		cmd.Stdout = io.MultiWriter(os.Stdout, output)
		// What it is given is recorded as well, where that is a pipe or a
		// file. A terminal stays the capsule's own terminal.
		if info, err := os.Stdin.Stat(); err == nil && info.Mode()&os.ModeCharDevice == 0 {
			cmd.Stdin, inputRecorded = io.TeeReader(os.Stdin, input), true
			cmd.WaitDelay = 2 * time.Second // whoever gave it may keep the pipe open after the capsule has ended
		}
	}
	cmd.ExtraFiles = []*os.File{ready} // fd 3 in the child
	if len(handed) > 0 {
		// What the secrets hold goes to the capsule's first process over a
		// pipe and nowhere else: not in its environment, not in a file of
		// the host's, not in the log.
		from, to, err := os.Pipe()
		if err != nil {
			return err
		}
		defer from.Close()
		cmd.ExtraFiles = append(cmd.ExtraFiles, from) // fd 4
		raw, _ := json.Marshal(handed)
		go func() {
			to.Write(raw)
			to.Close()
		}()
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		UseCgroupFD: true, // start directly inside the cgroup, no window outside it
		CgroupFD:    int(cgDir.Fd()),
		Pdeathsig:   syscall.SIGKILL, // no daemon: if this process dies, so does the capsule
	}
	cmd.SysProcAttr.Cloneflags = uintptr(flags)

	// The capsule's first process is PID 1 in its namespace and ignores
	// ordinary signals, so stop it by killing the whole cgroup.
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)
	var stopped atomic.Bool
	go func() {
		stopped.Store(<-sigs == syscall.SIGTERM)
		killCgroup(cg)
	}()

	if err := cmd.Start(); err != nil {
		return err
	}
	ready.Close()
	keepToCores(cmd.Process.Pid, cg)
	abort := func(err error) error {
		start.Close()
		cmd.Wait()
		return err
	}
	if m.Network != "host" {
		ns, err := os.Open(fmt.Sprintf("/proc/%d/ns/net", cmd.Process.Pid))
		if err != nil {
			return abort(err)
		}
		defer ns.Close()
		if net != nil {
			defer pinNetwork(cmd.Process.Pid, spec.Stage+".netns")()
			if err := net.attach(ns, *listen, *advertise); err != nil {
				return abort(fmt.Errorf("mesh: %w", err))
			}
			defer net.close()
			defer net.removeCard()
			go net.watch()
			if m.Network == "cell" {
				receptors := &cell{m: m, ms: net, ns: ns, dir: spec.Stage + ".cell", grants: *grants, trusted: keys}
				if err := receptors.start(); err != nil {
					return abort(fmt.Errorf("cell: %w", err))
				}
			}
		}
		if err := startForwarding(ns, m, publish); err != nil {
			return abort(err)
		}
		if m.Latency != nil && m.Latency.Nic != nil {
			hand := handOverNic
			if rootless {
				hand = helperNic
			}
			giveBack, err := hand(ns, *m.Latency.Nic)
			if errors.Is(err, errNoHelper) {
				err = errors.New("handing a network interface to a capsule needs root, or the capsule helper (see docs/INSTALL.md)")
			}
			if err != nil {
				return abort(fmt.Errorf("latency: %s", strings.TrimPrefix(err.Error(), "latency: ")))
			}
			defer giveBack()
		}
	}
	if m.Latency != nil && rootless {
		// Only root can lift these limits, and inside the capsule nobody is.
		for which, wanted := range map[string]bool{"memory_lock": m.Latency.MemoryLock, "realtime": m.Latency.Realtime} {
			if !wanted {
				continue
			}
			err := helperLimit(cmd.Process.Pid, which)
			if errors.Is(err, errNoHelper) {
				err = fmt.Errorf("latency: %s needs root, or the capsule helper (see docs/INSTALL.md)", which)
			}
			if err != nil {
				return abort(err)
			}
		}
	}
	if *tissueState != "" {
		go keepLease(*tissueState, cg, m.Name)
		if every := heartbeatEvery(*tissueState); every > 0 && net != nil {
			if err := startHeart(net, *tissueState, every); err != nil {
				return abort(fmt.Errorf("heartbeat: %w", err))
			}
		}
	}
	started := entry
	started.Event, started.Detail, started.Secrets = "run", id, spec.Secrets
	if _, err := appendLog(started); err != nil {
		return abort(fmt.Errorf("cannot record the run, so not starting it: %w", err))
	}
	start.Write([]byte{1})
	start.Close()
	// From here the program itself runs. Whoever waits to see whether it came
	// up counts from this mark, not from the setup before it, which takes as
	// long as the host's keys and its ledger make it.
	os.WriteFile(spec.Stage+".started", nil, 0o644)
	defer os.Remove(spec.Stage + ".started")
	// From here this process only waits. Everything it needed to check and
	// start the capsule is garbage now: hand that memory back to the system.
	debug.SetGCPercent(20)
	debug.FreeOSMemory()
	telemetry := startTelemetry(cg, m.Name, id, spec.GPU)

	// A run with a sealed time limit is ended when that is up, like one
	// that was stopped, and its record says which.
	var outOfTime atomic.Bool
	if limit, _ := time.ParseDuration(m.Limits.Time); limit > 0 { // validated with the manifest
		timer := time.AfterFunc(limit, func() {
			outOfTime.Store(true)
			killCgroup(cg)
		})
		defer timer.Stop()
	}

	err = cmd.Wait()
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil // the capsule ended well; only its input was still open
	}
	code := 0
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code = exit.ExitCode()
		if ws, ok := exit.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			code = 128 + int(ws.Signal())
		}
	} else if err != nil {
		telemetry.finish(-1)
		return err
	}
	finished := entry
	if outOfTime.Load() {
		code = 124 // as timeout(1) says it
		finished.Ended = "time limit " + m.Limits.Time
		fmt.Fprintf(os.Stderr, "capsule: %s: ended: its time limit of %s is up\n", m.Name, m.Limits.Time)
	}
	telemetry.finish(code)

	finished.Event, finished.Detail, finished.Exit = "exit", id, &code
	if *receiptPath != "" {
		finished.Output = "sha256:" + hex.EncodeToString(output.Sum(nil))
	}
	if inputRecorded {
		finished.Input = "sha256:" + hex.EncodeToString(input.Sum(nil))
	}
	finished, err = appendLog(finished)
	if l, lerr := openLedger(); lerr == nil && l != nil {
		// Every run is also a chance to witness the rest of the fleet.
		if _, alerts, werr := witness(l); werr == nil {
			for _, alert := range alerts {
				fmt.Fprintln(os.Stderr, "capsule: ALERT:", alert)
			}
		}
	}
	if err == nil && *receiptPath != "" {
		key, kerr := hostSigner()
		if kerr != nil {
			return kerr
		}
		out, _ := json.MarshalIndent(receipt{Entry: finished, Key: key.pub}, "", "  ")
		err = os.WriteFile(*receiptPath, append(out, '\n'), 0o644)
	}
	if err != nil {
		return err
	}
	if code != 0 && !stopped.Load() { // being asked to stop is not a failure
		return exitError(code)
	}
	return nil
}

// secretFlag is what run -secret was given: a name the manifest must list,
// and where what it holds is to be read from.
type secretFlag []secretArg

type secretArg struct{ raw, name, file string }

func (s *secretFlag) String() string { return fmt.Sprint(len(*s)) }
func (s *secretFlag) Set(v string) error {
	name, file, _ := strings.Cut(v, "=")
	if !secretRE.MatchString(name) || (strings.Contains(v, "=") && file == "") {
		return errors.New("want NAME=<file>, or NAME for the environment variable of that name")
	}
	for _, have := range *s {
		if have.name == name {
			return fmt.Errorf("%s is given twice", name)
		}
	}
	*s = append(*s, secretArg{v, name, file})
	return nil
}

// secretsMax is how much the secrets of one run may hold between them. It
// is what a pipe takes without anybody reading, with room to spare.
const secretsMax = 32 << 10

// read returns what each secret holds, exactly as the file or the variable has it.
func (s secretFlag) read() (map[string][]byte, error) {
	if len(s) == 0 {
		return nil, nil
	}
	held, total := map[string][]byte{}, 0
	for _, a := range s {
		var value []byte
		if a.file == "" {
			v, ok := os.LookupEnv(a.name)
			if !ok {
				return nil, fmt.Errorf("secret %s: no file was named and the environment has no variable %s", a.name, a.name)
			}
			value = []byte(v)
		} else {
			raw, err := os.ReadFile(a.file)
			if err != nil {
				return nil, fmt.Errorf("secret %s: %w", a.name, err)
			}
			value = raw
		}
		if total += len(value); total > secretsMax {
			return nil, fmt.Errorf("secrets: more than %d KiB between them", secretsMax>>10)
		}
		held[a.name] = value
	}
	return held, nil
}
