package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// carryOut performs one order that has passed every check. Each action is a
// fixed piece of code here: nothing in an order is ever handed to a shell.
func carryOut(o order, left time.Duration) (string, error) {
	switch o.Action {
	case "ps":
		var out bytes.Buffer
		err := listRunning(&out)
		return out.String(), err
	case "metrics":
		since := time.Hour
		if v, set := o.Params["since"]; set {
			since, _ = parseSpan(v)
		}
		var out bytes.Buffer
		err := reportTelemetry(&out, []string{o.Capsule}, since, false)
		return out.String(), err
	case "log":
		n := 20
		if v, set := o.Params["lines"]; set {
			n, _ = strconv.Atoi(v)
		}
		return tailLog(n)
	case "fetch":
		trusted, err := loadTrust(nil)
		if err != nil {
			return "", err
		}
		return fetchRelease(o.Capsule, "", trusted)
	case "revoke":
		return "this host will not run " + o.Params["seal"] + " again", revokeHere(o.Params["seal"])
	case "resize":
		limits, err := orderLimits(o.Params)
		if err != nil {
			return "", err
		}
		n := 0
		for _, inst := range running() {
			if inst.name == o.Capsule {
				if err := applyLimits(inst.cgroup, limits); err != nil {
					return "", err
				}
				n++
			}
		}
		if n == 0 {
			return "", fmt.Errorf("%s is not running here", o.Capsule)
		}
		return fmt.Sprintf("resized %d instance(s) of %s", n, o.Capsule), nil
	case "run":
		return startCapsule(o.Capsule)
	case "stop":
		return stopCapsule(o.Capsule)
	case "exec":
		limit := orderExecLimit
		if v, set := o.Params["timeout"]; set {
			limit, _ = time.ParseDuration(v)
		}
		return execIn(o.Capsule, o.Params["instance"], o.Command, min(limit, left))
	}
	return "", fmt.Errorf("%q is not an action", o.Action)
}

// tailLog returns the last n entries of the host's record.
func tailLog(n int) (string, error) {
	raw, err := os.ReadFile(logPath())
	if os.IsNotExist(err) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	return strings.Join(lines[max(len(lines)-n, 0):], "\n"), nil
}

// ---- run and stop ----

// A capsule lives only as long as its supervisor, and an order must not
// leave anything of capsule's own running to keep it alive. So a started
// capsule is handed to systemd as a service: the unit the installer provides
// when there is one, otherwise a transient unit made on the spot.

const unitTemplate = "/etc/systemd/system/capsule@.service"

func systemctl(args ...string) ([]byte, error) {
	if !realRoot() {
		args = append([]string{"--user"}, args...)
	}
	return exec.Command("systemctl", args...).CombinedOutput()
}

func capsuleUnits(name string) []string {
	units := []string{"capsule-run-" + name + ".service", cellUnit(name)}
	// The installed unit runs what is in the host's usual places, so it only stands in when those are in use.
	if _, err := os.Stat(unitTemplate); err == nil && realRoot() && dataDir() == "/var/lib/capsule" && configDir() == "/etc/capsule" {
		units = append([]string{"capsule@" + name + ".service"}, units...)
	}
	return units
}

func instancesNamed(name string) (ids []string) {
	for id, inst := range running() {
		if inst.name == name {
			ids = append(ids, id)
		}
	}
	return ids
}

// cellUnit is the unit a tissue runs a cell in. It never fetches by itself: which release runs is the tissue's to decide.
func cellUnit(name string) string {
	if os.Getenv("CAPSULE_DATA") == "" {
		return "capsule-cell-" + name + ".service"
	}
	// Several sets of capsule state on one machine, as in tests, must not share a unit.
	return "capsule-cell-" + name + "-" + idHex(digest([]byte(dataDir())))[:8] + ".service"
}

func startCapsule(name string) (string, error) { return startCapsuleUnit(name, "", true, "") }

// startCapsuleUnit starts a capsule under systemd and waits for it to be
// up. With no unit named it picks the usual one for an order. exactly names
// the release to fetch, if not the current one; runArgs are further flags
// for `capsule run`.
func startCapsuleUnit(name, unit string, fetch bool, exactly string, runArgs ...string) (string, error) {
	sysd := hasSystemd()
	if ids := instancesNamed(name); len(ids) > 0 {
		return name + " is already running: " + strings.Join(ids, " "), nil
	}
	trusted, err := loadTrust(nil)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(dataDir(), "apps", name)
	note := ""
	if _, _, err := blobs(); err == nil && fetch {
		// Pick up the current release first. A host that already has the
		// capsule can still start it while the ledger is out of reach.
		if note, err = fetchRelease(name, "", trusted, exactly); err != nil {
			if _, serr := readSeal(dir); serr != nil {
				return "", err
			}
			note = "starting the copy already here; could not fetch: " + err.Error()
		}
	}
	if err := verifyCapsule(dir, trusted); err != nil {
		return note, fmt.Errorf("refusing to run: %w", err)
	}
	if err := fetchData(dir, trusted); err != nil {
		return note, fmt.Errorf("refusing to run: %w", err)
	}
	began := time.Now().Add(-time.Second)
	if unit == "" {
		unit = capsuleUnits(name)[0]
	}
	if strings.HasPrefix(unit, "capsule@") {
		if out, err := systemctl("start", unit); err != nil {
			return note, fmt.Errorf("starting %s: %s", unit, strings.TrimSpace(string(out)))
		}
	} else if !sysd {
		// No systemd: a keeper holds the capsule, as a transient unit would.
		keeperStop(unit)
		if err := keeperStart(unit, append(append([]string{"run"}, runArgs...), dir)); err != nil {
			return note, fmt.Errorf("starting %s: %w", unit, err)
		}
	} else {
		self, err := os.Executable()
		if err != nil {
			return note, err
		}
		// A unit of this name that is failing or winding down would be in the way.
		if state, _ := systemctl("is-active", unit); strings.TrimSpace(string(state)) != "inactive" {
			systemctl("stop", unit)
		}
		systemctl("reset-failed", unit)
		args := []string{"--unit", unit, "--collect", "--quiet",
			"-p", "Restart=on-failure", "-p", "RestartSec=2", "-p", "KillMode=process", "-p", "TimeoutStopSec=15"}
		if !realRoot() {
			// Without root the supervisor needs a cgroup of its own to manage; the service's is handed to it.
			args = append([]string{"--user"}, append(args, "-p", "Delegate=yes", "--setenv", "CAPSULE_SCOPED=1")...)
		}
		// CAPSULE_GPU_ROOT is the tests' stand-in for a host with GPUs (see gpuRoot).
		for _, v := range []string{"CAPSULE_CONFIG", "CAPSULE_DATA", "CAPSULE_RUN", "CAPSULE_GPU_ROOT"} {
			if os.Getenv(v) != "" {
				args = append(args, "--setenv", v+"="+os.Getenv(v))
			}
		}
		args = append(append(append(args, "--", self, "run"), runArgs...), dir)
		for attempt := 0; ; attempt++ {
			out, err := exec.Command("systemd-run", args...).CombinedOutput()
			if err == nil {
				break
			}
			// systemd may take a moment to forget a unit that has just stopped.
			if attempt == 20 || !strings.Contains(string(out), "already loaded") {
				return note, fmt.Errorf("starting %s: %s%s", unit, strings.TrimSpace(string(out)), noUserSystemd(string(out)))
			}
			time.Sleep(250 * time.Millisecond)
		}
	}
	// Up means still up a moment later: a program that dies at once is seen
	// for an instant each time systemd tries it again, and must not count.
	//
	// The moment counts from when the program itself was let go (the mark
	// `run` leaves then), not from when the instance appeared: the setup
	// before it, signing the record of the run among it, takes seconds on a
	// host of level 9, and a program that cannot start would have counted as
	// up for having been set up slowly. A start that is still being set up
	// is waited for longer than one of which nothing is to be seen.
	seen, known := map[string]time.Time{}, map[string]bool{}
	wait := time.Now()
	for deadline, longest := wait.Add(10*time.Second), wait.Add(90*time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		now := map[string]bool{}
		for id, inst := range running() {
			if inst.name != name {
				continue
			}
			now[id], known[id] = true, true
			if _, err := os.Stat(inst.stage + ".started"); err != nil {
				// Being set up. It gets ten seconds more from now, within the longest wait.
				if more := time.Now().Add(10 * time.Second); more.After(deadline) && more.Before(longest) {
					deadline = more
				}
				continue
			}
			if first, was := seen[id]; !was {
				seen[id] = time.Now()
			} else if time.Since(first) >= 1500*time.Millisecond {
				return strings.TrimSpace(note + "\nstarted " + strings.Join(instancesNamed(name), " ")), nil
			}
		}
		// Two that came and went are enough to know: systemd is trying a program that does not stay.
		gone := 0
		for id := range known {
			if !now[id] {
				gone++
			}
		}
		if gone >= 2 {
			break
		}
		if why := refusedSince(name, began); why != "" {
			stopUnit(unit) // do not leave it trying again every two seconds
			return note, errors.New(why)
		}
	}
	if len(known) > 0 {
		return note, fmt.Errorf("%s starts and stops again at once; its program is failing (unit %s)", name, unit)
	}
	return note, fmt.Errorf("%s was started as %s but is not running yet; look at the host's record with a log order", name, unit)
}

// noUserSystemd adds, to systemd's own words that it could not be reached,
// what that means for a host that runs capsules without root: the answer to
// an order then says what to do, to the one who sent it and in the host's record.
func noUserSystemd(out string) string {
	if realRoot() || !strings.Contains(out, "Failed to connect") {
		return ""
	}
	return ". This user's own systemd cannot be reached from where `capsule orders` was run. It runs while the user is logged in, and always after `loginctl enable-linger <user>`; orders are to be looked for from inside it, as the installed timer does (`systemctl --user enable --now capsule-orders.timer`)"
}

// refusedSince finds why the host most recently refused to run a capsule, if it has since t.
func refusedSince(name string, t time.Time) string {
	text, _ := tailLog(20)
	why := ""
	for _, line := range strings.Split(text, "\n") {
		var e logEntry
		if json.Unmarshal([]byte(line), &e) != nil || e.Event != "refused" {
			continue
		}
		when, _ := time.Parse(time.RFC3339, e.Time)
		if !when.Before(t.Truncate(time.Second)) && (e.Capsule == name || strings.Contains(e.Detail, "/"+name+":")) {
			why = "refused to run: " + e.Detail
		}
	}
	return why
}

func stopCapsule(name string) (string, error) {
	stopped := false
	if !hasSystemd() {
		for _, unit := range capsuleUnits(name) {
			if keeperActive(unit) {
				keeperStop(unit)
				stopped = true
			}
		}
		// A capsule the host's own service manager runs would be started again at once: it is asked to stop it.
		if service := "capsule." + name; realRoot() && fileExists("/etc/init.d/"+service) {
			if exec.Command("rc-service", "-q", service, "status").Run() == nil {
				if out, err := exec.Command("rc-service", "-q", service, "stop").CombinedOutput(); err != nil {
					return "", fmt.Errorf("stopping %s: %s", service, strings.TrimSpace(string(out)))
				}
				stopped = true
			}
		}
	} else {
		for _, unit := range capsuleUnits(name) {
			if out, _ := systemctl("is-active", unit); strings.TrimSpace(string(out)) != "inactive" && strings.TrimSpace(string(out)) != "failed" && strings.TrimSpace(string(out)) != "unknown" {
				if out, err := systemctl("stop", unit); err != nil {
					return "", fmt.Errorf("stopping %s: %s", unit, strings.TrimSpace(string(out)))
				}
				stopped = true
			}
		}
	}
	// Whatever was started by hand, outside any unit.
	for _, inst := range running() {
		if inst.name == name {
			if err := killCgroup(inst.cgroup); err != nil {
				return "", err
			}
			stopped = true
		}
	}
	if !stopped {
		return name + " was not running", nil
	}
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if len(instancesNamed(name)) == 0 {
			return "stopped " + name, nil
		}
	}
	return "", fmt.Errorf("%s is still running", name)
}

// ---- exec ----

// enterSpec is what a command joining a running capsule is told.
type enterSpec struct {
	Command  []string
	Env      []string
	Syscalls []string
	UnixOnly bool
	Cores    []int `json:",omitempty"` // the capsule's cores, if it was given any in particular
}

// limitedBuffer keeps the first part of what is written to it and counts the rest as written.
type limitedBuffer struct {
	bytes.Buffer
	max int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := b.max - b.Len(); room > 0 {
		b.Buffer.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

// execIn runs a command inside a running capsule and returns what it
// printed. The command is in the capsule's namespaces and its cgroup from its
// first instruction, and gives up every privilege the same way the capsule's
// own program did: no capabilities, the same system call filter, the same
// read-only root. It can do nothing the capsule could not.
func execIn(name, label string, command []string, limit time.Duration) (string, error) {
	var inst instance
	found := 0
	for _, i := range running() {
		if i.name == name && (label == "" || i.label == label) {
			inst = i
			found++
		}
	}
	switch {
	case found == 0:
		return "", fmt.Errorf("%s is not running here", name)
	case found > 1 && label == "":
		return "", fmt.Errorf("%d instances of %s are running here; name one with instance=<label>", found, name)
	}
	var m Manifest
	raw, err := os.ReadFile(inst.stage + ".manifest")
	if err != nil || json.Unmarshal(raw, &m) != nil {
		return "", errors.New("this capsule was started by an older capsule and cannot be entered; restart it")
	}
	pid, err := firstProcess(inst.cgroup)
	if err != nil {
		return "", err
	}
	nsenter, err := exec.LookPath("nsenter")
	if err != nil {
		return "", errors.New("exec orders need nsenter (util-linux) on the host")
	}
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	mnt, err := os.Open(fmt.Sprintf("/proc/%d/ns/mnt", pid))
	if err != nil {
		return "", err
	}
	defer mnt.Close()
	cg, err := os.Open(inst.cgroup)
	if err != nil {
		return "", err
	}
	defer cg.Close()

	spec := enterSpec{Command: command, Syscalls: m.Syscalls, UnixOnly: m.socketsOnly(), Cores: coresOf(inst.cgroup)}
	env := map[string]string{"PATH": defaultPath, "HOME": "/"}
	for k, v := range m.Env {
		env[k] = v
	}
	for k, v := range env {
		spec.Env = append(spec.Env, k+"="+v)
	}
	specJSON, _ := json.Marshal(spec)

	args := []string{"-t", strconv.Itoa(pid)}
	if !realRoot() {
		// The capsule belongs to a user namespace this user owns. Keeping
		// this user's ids is what makes them root inside it and nowhere else.
		args = append(args, "-U", "--preserve-credentials")
	}
	// Every namespace but the mount one, which the command joins itself: it
	// has to find this program on the host first.
	args = append(args, "-n", "-p", "-i", "-u", "--", self, "__enter")
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	runtime.LockOSThread() // the child is killed if the thread that started it exits
	defer runtime.UnlockOSThread()
	cmd := exec.CommandContext(ctx, nsenter, args...)
	cmd.Env = []string{"CAPSULE_ENTER=" + string(specJSON), "GOMAXPROCS=1"} // as for the first process: it runs inside the capsule's pids limit
	out := &limitedBuffer{max: orderOutputMax}
	cmd.Stdout, cmd.Stderr = out, out
	cmd.ExtraFiles = []*os.File{mnt} // fd 3
	cmd.SysProcAttr = &syscall.SysProcAttr{
		UseCgroupFD: true, // inside the capsule's limits from the start, and gone with it
		CgroupFD:    int(cg.Fd()),
		Setpgid:     true,
		Pdeathsig:   syscall.SIGKILL,
	}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 2 * time.Second
	if !realRoot() && !hasSystemd() && !inUserCgroup() {
		helperCgroup() // a process can be put in the capsule's cgroup only from another of this user's
	}
	if err := cmd.Start(); err != nil {
		if errors.Is(err, syscall.EACCES) && !realRoot() {
			if !hasSystemd() {
				return "", errors.New("cannot join the capsule's cgroup from here: on a host without systemd that needs the capsule helper and membership of the capsule group")
			}
			return "", errors.New("cannot join the capsule's cgroup from here: run `capsule orders` from this user's systemd session, as the installed timer does")
		}
		return "", err
	}
	err = cmd.Wait()
	if ctx.Err() != nil {
		err = fmt.Errorf("the command was stopped after %s", limit.Round(time.Second))
	}
	return out.String(), err
}

// firstProcess finds the capsule's own program: the process that is number 1 in its namespace.
func firstProcess(cgroup string) (int, error) {
	raw, err := os.ReadFile(filepath.Join(cgroup, "cgroup.procs"))
	if err != nil {
		return 0, err
	}
	for _, field := range strings.Fields(string(raw)) {
		status, _ := os.ReadFile("/proc/" + field + "/status")
		for _, line := range strings.Split(string(status), "\n") {
			if rest, ok := strings.CutPrefix(line, "NSpid:"); ok {
				ids := strings.Fields(rest)
				if len(ids) > 1 && ids[len(ids)-1] == "1" {
					return strconv.Atoi(field)
				}
			}
		}
	}
	return 0, errors.New("the capsule's first process is gone")
}

// enterCapsule is the far side of execIn. It arrives already in the
// capsule's cgroup and in all of its namespaces except the mount namespace,
// steps into that, sheds every privilege and becomes the command.
func enterCapsule() error {
	runtime.LockOSThread()
	var spec enterSpec
	if err := json.Unmarshal([]byte(os.Getenv("CAPSULE_ENTER")), &spec); err != nil || len(spec.Command) == 0 {
		return errors.New("this command is internal; use an exec order")
	}
	if len(spec.Cores) > 0 {
		// Kernels before 6.4 start this process on its parent's cores, not the capsule's.
		var set unix.CPUSet
		for _, c := range spec.Cores {
			set.Set(c)
		}
		unix.SchedSetaffinity(0, &set)
	}
	// A thread may change mount namespace only if it shares its view of the
	// filesystem with no other thread.
	if err := unix.Unshare(unix.CLONE_FS); err != nil {
		return fmt.Errorf("unshare: %w", err)
	}
	if err := unix.Setns(3, unix.CLONE_NEWNS); err != nil {
		return fmt.Errorf("joining the capsule's filesystem: %w", err)
	}
	unix.Close(3)
	if err := unix.Chdir("/"); err != nil {
		return err
	}
	path := defaultPath
	for _, kv := range spec.Env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			path = v
		}
	}
	bin, err := lookPath(spec.Command[0], path)
	if err != nil {
		return err
	}
	if err := dropPrivileges(spec.Syscalls, spec.UnixOnly); err != nil {
		return err
	}
	return fmt.Errorf("exec %s: %w", bin, unix.Exec(bin, spec.Command, spec.Env))
}
