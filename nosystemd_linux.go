package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// capsule leans on systemd for four things: a cgroup a user may manage, the
// helper started for each request, a service to hold a capsule an order or
// a tissue started, and a timer. On a host without systemd (Alpine with
// OpenRC, or no service manager at all) each has a stand-in here:
//
//   - the helper hands a user's process a cgroup of its own;
//   - `capsule __helper-listen` accepts the helper's connections and starts
//     the helper for each, as systemd's socket does;
//   - `capsule __keep` holds one capsule and starts it again when it fails,
//     as a transient unit does;
//   - `capsule __timer` looks for orders and tends the tissue every few
//     seconds, as capsule-orders.timer does.
//
// The second and the fourth are processes that stay, which a host with
// systemd does not need of capsule: systemd is the one that waits there.
// They hold no state and do nothing between one request, or one look, and
// the next.

// hasSystemd reports whether systemd runs this host.
func hasSystemd() bool {
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return false
	}
	_, err := exec.LookPath("systemctl")
	return err == nil
}

// ---- the helper's listener ----

// cmdHelperListen accepts connections on the helper's socket and starts
// `capsule __helper` for each, with the connection where systemd would put it.
func cmdHelperListen() error {
	if !realRoot() {
		return errors.New("this command is internal: a host without systemd runs it as root, as the service capsule-helper")
	}
	if hasSystemd() {
		return errors.New("this host has systemd, which listens for the helper itself: systemctl enable --now capsule-helper.socket")
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	path := helperSocket()
	os.Remove(path)
	old := unix.Umask(0o177)
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	unix.Umask(old)
	if err != nil {
		return err
	}
	defer os.Remove(path)
	gid := 0
	if raw, err := os.ReadFile("/etc/group"); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			if f := strings.Split(line, ":"); len(f) >= 3 && f[0] == "capsule" {
				gid, _ = strconv.Atoi(f[2])
			}
		}
	}
	if gid == 0 {
		return errors.New("there is no group named capsule; its members are who the helper serves (addgroup -S capsule)")
	}
	if err := os.Chown(path, 0, gid); err != nil {
		return err
	}
	if err := os.Chmod(path, 0o660); err != nil {
		return err
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	go func() { <-stop; l.Close() }()
	slots := make(chan struct{}, 256) // as many at once as the socket unit allows
	for {
		conn, err := l.AcceptUnix()
		if err != nil {
			return nil // told to stop; helpers already serving go on until their capsules let go
		}
		file, err := conn.File()
		conn.Close()
		if err != nil {
			continue
		}
		select {
		case slots <- struct{}{}:
		default:
			file.Close()
			continue
		}
		cmd := exec.Command(self, "__helper")
		cmd.Env = append(os.Environ(), "LISTEN_FDS=1")
		cmd.ExtraFiles = []*os.File{file} // descriptor 3
		cmd.Stderr = os.Stderr
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		err = cmd.Start()
		file.Close()
		if err != nil {
			<-slots
			continue
		}
		go func() { cmd.Wait(); <-slots }()
	}
}

// ---- a cgroup for a user ----

const userCgroups = cgroupFS + "/capsule-users"

// helperGiveCgroup makes a cgroup that belongs to the calling user and puts
// the calling process in it, which is what a systemd user session does for
// a user elsewhere. It moves that one process and no other.
func helperGiveCgroup(cred *unix.Ucred) error {
	if hasSystemd() {
		return errors.New("this host has systemd: a user's session gives them a cgroup")
	}
	if _, err := os.Stat(cgroupFS + "/cgroup.controllers"); err != nil {
		return errors.New("cgroup v2 is not mounted at " + cgroupFS)
	}
	var st unix.Stat_t
	if err := unix.Stat(fmt.Sprintf("/proc/%d", cred.Pid), &st); err != nil || st.Uid != cred.Uid {
		return errors.New("the process that asked is gone")
	}
	mine := filepath.Join(userCgroups, strconv.Itoa(int(cred.Uid)))
	if err := os.MkdirAll(mine, 0o755); err != nil {
		return err
	}
	for _, cg := range []string{cgroupFS, userCgroups, mine} {
		enableControllers(cg)
	}
	// What earlier runs of this user left, now empty.
	// Only one with no process anywhere in it, and not one made a moment
	// ago, whose process is still on its way in: once in, a run never
	// leaves its cgroup empty, so an empty one is never entered again.
	if old, err := os.ReadDir(mine); err == nil {
		for _, e := range old {
			dir := filepath.Join(mine, e.Name())
			info, err := os.Stat(dir)
			if err != nil || !e.IsDir() || time.Since(info.ModTime()) < time.Minute {
				continue
			}
			if events, err := os.ReadFile(filepath.Join(dir, "cgroup.events")); err == nil && strings.Contains(string(events), "populated 0") {
				removeEmptyCgroups(dir)
			}
		}
	}
	// A process may be moved between two cgroups by one who may write
	// cgroup.procs of both and of the cgroup above them both. This lets the
	// user move their own processes among their own cgroups, an exec order
	// into a capsule for one, and nowhere else. The limits set on this
	// folder stay root's.
	if err := os.Chown(filepath.Join(mine, "cgroup.procs"), int(cred.Uid), 0); err != nil {
		return err
	}
	suffix := make([]byte, 6)
	rand.Read(suffix)
	cg := filepath.Join(mine, "s-"+hex.EncodeToString(suffix))
	if err := os.Mkdir(cg, 0o755); err != nil {
		return err
	}
	// Delegation, as the kernel defines it: the directory and these three files.
	for _, name := range []string{"", "cgroup.procs", "cgroup.subtree_control", "cgroup.threads"} {
		if err := os.Chown(filepath.Join(cg, name), int(cred.Uid), int(cred.Gid)); err != nil {
			os.Remove(cg)
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(cg, "cgroup.procs"), []byte(strconv.Itoa(int(cred.Pid))), 0); err != nil {
		os.Remove(cg)
		return fmt.Errorf("moving the process into its cgroup: %w", err)
	}
	return nil
}

// removeEmptyCgroups removes a cgroup and those beneath it, as far as they hold no process.
func removeEmptyCgroups(cg string) {
	if below, err := os.ReadDir(cg); err == nil {
		for _, e := range below {
			if e.IsDir() {
				removeEmptyCgroups(filepath.Join(cg, e.Name()))
			}
		}
	}
	os.Remove(cg) // the kernel refuses while anything is in it
}

// inUserCgroup reports whether this process is in a cgroup the helper gave this user.
func inUserCgroup() bool {
	own, err := ownCgroup()
	return err == nil && strings.HasPrefix(own, filepath.Join(userCgroups, strconv.Itoa(os.Getuid()))+"/")
}

// helperCgroup asks the helper for a cgroup this process may manage.
func helperCgroup() error {
	_, _, conn, err := askHelper(helperRequest{Op: "cgroup"}, nil)
	if err != nil {
		return err
	}
	conn.Close()
	return nil
}

// ---- keeping a capsule ----

// A keeper is to a host without systemd what a transient unit is to one
// with: a process of its own session that runs one capsule, starts it again
// two seconds after it fails, and ends when the capsule ends well or the
// keeper is told to stop. It is named as the unit would be.

func keeperFile(unit, ext string) string {
	_, runDir := hostPaths()
	return filepath.Join(runDir, "units", unit+ext)
}

// keeperActive reports whether a keeper holds this unit: it does for as long as it has its file locked.
func keeperActive(unit string) bool {
	f, err := os.OpenFile(keeperFile(unit, ".pid"), os.O_RDWR, 0)
	if err != nil {
		return false
	}
	defer f.Close()
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		return false
	}
	return true
}

// keeperStart starts a keeper for `capsule <argv...>` and returns once it holds the unit.
func keeperStart(unit string, argv []string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(keeperFile(unit, "")), 0o700); err != nil {
		return err
	}
	log, err := os.OpenFile(keeperFile(unit, ".log"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer log.Close()
	cmd := exec.Command(self, append([]string{"__keep", unit}, argv...)...)
	cmd.Stdout, cmd.Stderr = log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	pid := cmd.Process.Pid
	cmd.Process.Release()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if keeperActive(unit) {
			return nil
		}
		if syscall.Kill(pid, 0) != nil {
			break
		}
	}
	return fmt.Errorf("the keeper of %s did not start; see %s", unit, keeperFile(unit, ".log"))
}

// keeperStop tells a unit's keeper to stop its capsule and go, and waits for that.
func keeperStop(unit string) {
	raw, err := os.ReadFile(keeperFile(unit, ".pid"))
	pid, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 1 || !keeperActive(unit) {
		return
	}
	syscall.Kill(pid, syscall.SIGTERM)
	for deadline := time.Now().Add(25 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if !keeperActive(unit) {
			return
		}
	}
	syscall.Kill(pid, syscall.SIGKILL)
}

// keeperUnits lists the units keepers hold now.
func keeperUnits() (units []string) {
	files, _ := filepath.Glob(keeperFile("*", ".pid"))
	for _, f := range files {
		if unit := strings.TrimSuffix(filepath.Base(f), ".pid"); keeperActive(unit) {
			units = append(units, unit)
		}
	}
	return units
}

// cmdKeep is the keeper: capsule __keep <unit> <arguments of capsule...>
func cmdKeep(args []string) error {
	if len(args) < 2 {
		return errors.New("this command is internal: capsule starts it to hold a capsule on a host without systemd")
	}
	unit, argv := args[0], args[1:]
	self, err := os.Executable()
	if err != nil {
		return err
	}
	held, err := os.OpenFile(keeperFile(unit, ".pid"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	if err := syscall.Flock(int(held.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fmt.Errorf("%s is held by another keeper", unit)
	}
	held.Truncate(0)
	held.WriteAt([]byte(strconv.Itoa(os.Getpid())+"\n"), 0)
	defer os.Remove(held.Name())
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	signal.Ignore(syscall.SIGHUP)
	for {
		cmd := exec.Command(self, argv...)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		// The lock is the keeper's alone: a capsule that outlived it must not seem to hold the unit.
		cmd.Env = os.Environ()
		if err := cmd.Start(); err != nil {
			return err
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case err := <-done:
			if err == nil {
				return nil // it ended well: nothing to start again
			}
			// The log is in memory on most hosts: one that fails for days must not fill it.
			if info, statErr := os.Stderr.Stat(); statErr == nil && info.Mode().IsRegular() && info.Size() > 1<<20 {
				os.Stderr.Truncate(0)
			}
			fmt.Fprintf(os.Stderr, "%s capsule: %s ended (%v); starting it again in 2s\n", time.Now().UTC().Format(time.RFC3339), unit, err)
		case <-stop:
			// The supervisor is signalled alone: it stops the capsule's cgroup and cleans up.
			cmd.Process.Signal(syscall.SIGTERM)
			select {
			case <-done:
			case <-time.After(15 * time.Second):
				cmd.Process.Kill()
				<-done
			}
			return nil
		}
		select {
		case <-time.After(2 * time.Second):
		case <-stop:
			return nil
		}
	}
}

// cmdUnits is for a host without systemd: capsule __units [stop [<unit>...]]
// lists the capsules keepers hold, or stops them.
func cmdUnits(args []string) error {
	if len(args) == 0 {
		for _, unit := range keeperUnits() {
			fmt.Println(unit)
		}
		return nil
	}
	if args[0] != "stop" {
		return errors.New("usage: capsule __units [stop [<unit>...]]")
	}
	units := args[1:]
	if len(units) == 0 {
		units = keeperUnits()
	}
	for _, unit := range units {
		keeperStop(unit)
	}
	return nil
}

// stopUnit stops a unit an order or a tissue started, whoever holds it.
func stopUnit(unit string) {
	if hasSystemd() {
		systemctl("stop", unit)
		return
	}
	keeperStop(unit)
}

// ---- the timer ----

// cmdTimer does what capsule-orders.timer and its service do: every five
// seconds, carry out the orders waiting for this host and do its part of
// the tissue. Each look is a process of its own, as it is under systemd.
func cmdTimer(args []string) error {
	if len(args) != 0 {
		return errors.New("this command is internal: a host without systemd runs it as the service capsule-orders")
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	last := map[string]string{}
	for {
		for _, what := range []string{"orders", "tend"} {
			// Said once, not every five seconds for as long as it stays true:
			// the log is a file here, with no journal to bound it.
			out, _ := exec.Command(self, what).CombinedOutput()
			if string(out) != last[what] {
				last[what] = string(out)
				os.Stdout.Write(out)
			}
		}
		select {
		case <-time.After(5 * time.Second):
		case <-stop:
			return nil
		}
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
