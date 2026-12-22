//go:build linux

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// limitMemory makes ready to hold a capsule to its GPU memory: it checks
// that this host can, hands the kernel's controller down to the capsule's
// cgroup, and reads what each GPU has left. Until the function it returns is
// called no other capsule with such a limit is placed, on this host by any
// user, so that two starting together do not both count the same room as
// free. A host that cannot hold the capsule to its limit refuses it here: it
// is never run without.
func (h *gpuHost) limitMemory(g *Gpus, cg string, rooms *map[int]gpuRoom) (func(), error) {
	cannot := func(why string) error {
		return fmt.Errorf("gpus: the capsule limits its GPU memory to %s, and %s", g.Memory, why)
	}
	top := cgroupFS
	if _, err := os.Stat(filepath.Join(top, "dmem.capacity")); err != nil {
		return nil, errNoDmem(g)
	}
	if !dmemHandDown(cg) {
		if realRoot() {
			return nil, cannot("the kernel's dmem controller could not be turned on for " + filepath.Dir(cg))
		}
		if err := helperGPUMemory(); err != nil || !dmemHandDown(cg) {
			return nil, cannot("the kernel's dmem controller has not been handed down to this user. That takes the capsule helper (see docs/INSTALL.md), or root writing +dmem to cgroup.subtree_control in " + rootsPart(cg) + " (see docs/GPU.md)")
		}
	}
	// Every user of the host can open this file, and nothing else locks it.
	lock, err := os.Open(h.Root + "/dev/nvidiactl")
	if err != nil {
		return nil, fmt.Errorf("gpus: %w", err)
	}
	for {
		if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		lock.Close()
		return nil, fmt.Errorf("gpus: %w", err)
	}
	*rooms, _ = gpuRooms(top, h.Devices)
	return func() { lock.Close() }, nil
}

// dmemHandDown turns the controller on in every cgroup from the top down to
// the one above cg, as far as this process may, and reports whether cg has it.
func dmemHandDown(cg string) bool {
	dir := cgroupFS
	parts := strings.Split(strings.Trim(strings.TrimPrefix(filepath.Dir(cg), cgroupFS), "/"), "/")
	for _, part := range append([]string{""}, parts...) {
		dir = filepath.Join(dir, part)
		os.WriteFile(filepath.Join(dir, "cgroup.subtree_control"), []byte("+dmem"), 0)
	}
	_, err := os.Stat(filepath.Join(cg, "dmem.max"))
	return err == nil
}

// rootsPart names the cgroups above cg that are root's to change.
func rootsPart(cg string) string {
	dir, last := cgroupFS, cgroupFS
	for _, part := range strings.Split(strings.Trim(strings.TrimPrefix(filepath.Dir(cg), cgroupFS), "/"), "/") {
		dir = filepath.Join(dir, part)
		var st syscall.Stat_t
		if syscall.Stat(filepath.Join(dir, "cgroup.subtree_control"), &st) != nil || !ownedByRoot(st.Uid) {
			break
		}
		last = dir
	}
	if last == cgroupFS {
		return cgroupFS
	}
	return cgroupFS + " and each folder down to " + last
}

// ownedByRoot: the host's root. To a process that is root of a user
// namespace of its own, user 0 is the user who started it and the host's
// root shows as nobody.
func ownedByRoot(uid uint32) bool {
	if os.Getenv("CAPSULE_USERNS") != "" {
		return uid != 0
	}
	return uid == 0
}

// setGPUMemory writes the capsule's limit for each GPU it was given, and
// reads it back: a limit the kernel did not take is a refusal.
func setGPUMemory(cg string, given []gpuDevice, rooms map[int]gpuRoom, limit int64) error {
	file := filepath.Join(cg, "dmem.max")
	for _, d := range given {
		region := rooms[d.Index].Region
		if err := os.WriteFile(file, []byte(region+" "+strconv.FormatInt(limit, 10)), 0); err != nil {
			return fmt.Errorf("gpus: the limit on the memory of GPU %d could not be set: %w", d.Index, err)
		}
		raw, _ := os.ReadFile(file)
		if got, ok := parseDmem(string(raw))[region]; !ok || got < 0 || got > limit {
			return fmt.Errorf("gpus: the kernel did not take the limit on the memory of GPU %d", d.Index)
		}
	}
	return nil
}

// helperGPUMemory asks the helper to hand the controller down to this user.
func helperGPUMemory() error {
	_, _, conn, err := askHelper(helperRequest{Op: "gpumemory"}, nil)
	if err != nil {
		return err
	}
	return conn.Close()
}

// helperHandDownDmem turns the kernel's controller for device memory on in
// the cgroups above the caller's that are root's, which is all a user needs
// from root to limit the GPU memory of capsules of their own. It gives
// nobody more of anything: a limit can only take away.
func helperHandDownDmem(pid int32) error {
	if _, err := os.Stat(filepath.Join(cgroupFS, "dmem.capacity")); err != nil {
		return errors.New("this host's kernel has no dmem cgroup controller (Linux 6.14 or newer)")
	}
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/cgroup", pid))
	if err != nil {
		return errors.New("the process that asked is gone")
	}
	dir := cgroupFS
	for _, part := range append([]string{""}, strings.Split(strings.Trim(strings.TrimPrefix(strings.TrimSpace(string(raw)), "0::"), "/"), "/")...) {
		if part == ".." || part == "." {
			return errors.New("not a cgroup")
		}
		dir = filepath.Join(dir, part)
		var st syscall.Stat_t
		control := filepath.Join(dir, "cgroup.subtree_control")
		if err := syscall.Lstat(control, &st); err != nil || st.Uid != 0 {
			break // from here down it is the user's own to turn on
		}
		os.WriteFile(control, []byte("+dmem"), 0)
	}
	return nil
}
