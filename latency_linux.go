package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"

	"github.com/vishvananda/netlink"
	"github.com/vishvananda/netns"
	"golang.org/x/sys/unix"
)

// The latency profile is for programs that measure themselves in
// microseconds. Everything here happens before the program starts; once it
// runs, nothing of capsule sits between it and its cores, memory or network
// interface.
//
// Dedicated cores come from a set the host's operator has put aside in
// <config>/latency:
//
//	cores 2-7
//
// ideally the same cores the kernel was told to keep free at boot
// (isolcpus, nohz_full, rcu_nocbs). A capsule that asks for cores gets that
// many from the set, to itself, with no CPU quota to pause it. Every other
// capsule on the host is kept off the whole set.

// parseCPUList reads the kernel's list form, such as "0-3,6".
func parseCPUList(text string) ([]int, error) {
	var cpus []int
	for _, part := range strings.Split(strings.TrimSpace(text), ",") {
		if part == "" {
			continue
		}
		lo, hi, isRange := strings.Cut(part, "-")
		a, err := strconv.Atoi(strings.TrimSpace(lo))
		b := a
		if isRange && err == nil {
			b, err = strconv.Atoi(strings.TrimSpace(hi))
		}
		if err != nil || a < 0 || b < a || b > 4095 {
			return nil, fmt.Errorf("%q is not a list of cores", text)
		}
		for c := a; c <= b; c++ {
			cpus = append(cpus, c)
		}
	}
	sort.Ints(cpus)
	return slices.Compact(cpus), nil
}

func formatCPUList(cpus []int) string {
	var parts []string
	for _, c := range cpus {
		parts = append(parts, strconv.Itoa(c))
	}
	return strings.Join(parts, ",")
}

// hostLatency is the operator's file. Capsules run without root are held to
// it whatever their own configuration says, because it is the helper, which
// reads only this file, that gives them what they ask for.
const hostLatency = "/etc/capsule/latency"

// latencyRules is what a host's latency file says:
//
//	cores 2-7          # kept for capsules that ask for dedicated cores
//	nic enp1s0f1       # interfaces a capsule run without root may be handed
//	memory_lock        # capsules run without root may lock their memory
//	realtime           # capsules run without root may use real-time priority
//	hugepages          # capsules run without root may use the host's huge pages
//
// Root needs no leave for the last four; the lines are for the helper.
type latencyRules struct {
	cores      []int
	nics       []string
	memoryLock bool
	realtime   bool
	hugepages  bool
}

func latencyFile() string {
	if realRoot() {
		return filepath.Join(configDir(), "latency")
	}
	return hostLatency
}

// readLatencyRules returns empty rules for a host that has no file.
func readLatencyRules(file string) (*latencyRules, error) {
	rules := &latencyRules{}
	raw, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return rules, nil
	} else if err != nil {
		return nil, err
	}
	for n, line := range strings.Split(string(raw), "\n") {
		line, _, _ = strings.Cut(line, "#")
		words := strings.Fields(line)
		if len(words) == 0 {
			continue
		}
		bad := fmt.Errorf("%s line %d: want `cores 2-7`, `nic <interface>...`, `memory_lock`, `realtime` or `hugepages`", file, n+1)
		switch words[0] {
		case "cores":
			cores, err := parseCPUList(strings.Join(words[1:], ""))
			if err != nil || len(cores) == 0 {
				return nil, bad
			}
			rules.cores = cores
		case "nic":
			if len(words) < 2 {
				return nil, bad
			}
			for _, name := range words[1:] {
				if !nicRE.MatchString(name) {
					return nil, bad
				}
				rules.nics = append(rules.nics, name)
			}
		case "memory_lock":
			if len(words) != 1 {
				return nil, bad
			}
			rules.memoryLock = true
		case "realtime":
			if len(words) != 1 {
				return nil, bad
			}
			rules.realtime = true
		case "hugepages":
			if len(words) != 1 {
				return nil, bad
			}
			rules.hugepages = true
		default:
			return nil, bad
		}
	}
	return rules, nil
}

// reservedCores is the set this host keeps for latency-critical capsules, or nil.
func reservedCores() ([]int, error) {
	rules, err := readLatencyRules(latencyFile())
	if err != nil {
		return nil, err
	}
	return rules.cores, nil
}

// Cores the helper has given to capsules run without root are recorded here,
// one file each, locked by the helper for as long as the capsule holds them.
const helperCoresDir = helperMounts + "/cores"

// lockCores serialises every choice of dedicated cores on this host, root's
// and the helper's alike.
func lockCores() (*os.File, error) {
	if err := os.MkdirAll(helperCoresDir, 0o700); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(filepath.Join(helperMounts, "cores.lock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		lock.Close()
		return nil, err
	}
	return lock, nil
}

// coresInUse is every dedicated core a running capsule holds. Call it with lockCores held.
func coresInUse() map[int]bool {
	taken := map[int]bool{}
	note := func(file string) {
		raw, _ := os.ReadFile(file)
		cores, _ := parseCPUList(string(raw))
		for _, c := range cores {
			taken[c] = true
		}
	}
	for _, inst := range running() { // also clears away the records of runs that are gone
		note(inst.stage + ".cores")
	}
	records, _ := filepath.Glob(helperCoresDir + "/*")
	for _, record := range records {
		f, err := os.Open(record)
		if err != nil {
			continue
		}
		if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
			os.Remove(record) // its helper is gone, and so is the capsule
		} else {
			note(record)
		}
		f.Close()
	}
	return taken
}

// pickCores chooses wants free cores from the reserved set.
func pickCores(reserved []int, wants int) ([]int, error) {
	if len(reserved) == 0 {
		return nil, errors.New("latency: this host has set no cores aside; put a line like `cores 2-7` in " + latencyFile())
	}
	taken := coresInUse()
	var mine []int
	for _, c := range reserved {
		if !taken[c] && len(mine) < wants {
			mine = append(mine, c)
		}
	}
	if len(mine) < wants {
		return nil, fmt.Errorf("latency: %d dedicated core(s) asked for, %d of this host's %d are free", wants, len(mine), len(reserved))
	}
	return mine, nil
}

// assignCores pins the capsule's cgroup. A capsule with latency.cores gets
// that many reserved cores no other capsule has, and memory from their NUMA
// node. Any other capsule is confined to the cores that are not reserved.
// stage names this run; the choice is recorded beside it so that other runs
// can see which cores are taken.
func assignCores(cg, stage string, l *Latency) (release func(), err error) {
	release = func() {}
	reserved, err := reservedCores()
	if err != nil {
		return release, err
	}
	wants := 0
	if l != nil {
		wants = l.Cores
	}
	if wants == 0 {
		if len(reserved) == 0 {
			return release, nil
		}
		online, err := os.ReadFile("/sys/devices/system/cpu/online")
		if err != nil {
			return release, nil
		}
		all, _ := parseCPUList(string(online))
		rest := slices.DeleteFunc(all, func(c int) bool { return slices.Contains(reserved, c) })
		if len(rest) > 0 {
			// Best effort: a host that cannot set this still runs the capsule, only without the fence.
			os.WriteFile(filepath.Join(cg, "cpuset.cpus"), []byte(formatCPUList(rest)), 0)
		}
		return release, nil
	}
	if !realRoot() {
		// The helper keeps the host's one account of who has which core.
		list, letGo, err := helperCores(wants)
		if errors.Is(err, errNoHelper) {
			return release, errors.New("latency: dedicated cores need root, or the capsule helper (see docs/INSTALL.md)")
		} else if err != nil {
			return release, err
		}
		if err := os.WriteFile(filepath.Join(cg, "cpuset.cpus"), []byte(list), 0); err != nil {
			letGo()
			return release, fmt.Errorf("latency: cannot pin to cores %s: the cpuset controller is not handed down to this user's session. dist/install.sh sets that up; it applies from the user's next login, or once their `user@<uid>.service` is restarted", list)
		}
		if cores, err := parseCPUList(list); err == nil {
			if nodes := numaNodes(cores); nodes != "" {
				os.WriteFile(filepath.Join(cg, "cpuset.mems"), []byte(nodes), 0)
			}
		}
		return letGo, nil
	}
	lock, err := lockCores()
	if err != nil {
		return release, err
	}
	defer lock.Close()
	mine, err := pickCores(reserved, wants)
	if err != nil {
		return release, err
	}
	if err := os.MkdirAll(filepath.Dir(stage), 0o700); err != nil {
		return release, err
	}
	list := formatCPUList(mine)
	if err := os.WriteFile(filepath.Join(cg, "cpuset.cpus"), []byte(list), 0); err != nil {
		return release, fmt.Errorf("latency: cannot pin to cores %s (is the cpuset controller available?): %w", list, err)
	}
	if nodes := numaNodes(mine); nodes != "" {
		os.WriteFile(filepath.Join(cg, "cpuset.mems"), []byte(nodes), 0) // memory from the cores' own node
	}
	if err := os.WriteFile(stage+".cores", []byte(list+"\n"), 0o600); err != nil {
		return release, err
	}
	return func() { os.Remove(stage + ".cores") }, nil
}

// keepToCores makes sure the capsule's first process runs only on the cores
// its cgroup was given. Kernels before 6.4 start a process placed straight
// into a cgroup with its parent's cores, not the cgroup's; every process
// after it inherits from the first, so setting that one right is enough.
// It has not yet started the program: it is still waiting to be told to.
func keepToCores(pid int, cg string) {
	cores := coresOf(cg)
	if len(cores) == 0 {
		return
	}
	var set unix.CPUSet
	for _, c := range cores {
		set.Set(c)
	}
	unix.SchedSetaffinity(pid, &set)
}

// coresOf is the cores a capsule's cgroup holds it to, or nil if it was given none in particular.
func coresOf(cg string) []int {
	own, _ := os.ReadFile(filepath.Join(cg, "cpuset.cpus"))
	if strings.TrimSpace(string(own)) == "" {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(cg, "cpuset.cpus.effective"))
	if err != nil {
		return nil
	}
	cores, _ := parseCPUList(string(raw))
	return cores
}

// numaNodes lists the memory nodes the given cores sit on.
func numaNodes(cores []int) string {
	var nodes []int
	for _, c := range cores {
		matches, _ := filepath.Glob(fmt.Sprintf("/sys/devices/system/cpu/cpu%d/node*", c))
		for _, m := range matches {
			if n, err := strconv.Atoi(strings.TrimPrefix(filepath.Base(m), "node")); err == nil {
				nodes = append(nodes, n)
			}
		}
	}
	sort.Ints(nodes)
	return formatCPUList(slices.Compact(nodes))
}

// handOverNic moves one of the host's network interfaces into the capsule
// and sets it up there, since the program has no privilege to do so itself.
// The interface is the capsule's alone until it ends, when it is moved back.
// Only root can do this: the helper does it for a capsule run without root.
func handOverNic(ns *os.File, nic Nic) (giveBack func(), err error) {
	link, err := netlink.LinkByName(nic.Name)
	if err != nil {
		return nil, fmt.Errorf("this host has no network interface %s", nic.Name)
	}
	home, err := os.Open("/proc/self/ns/net")
	if err != nil {
		return nil, err
	}
	if err := netlink.LinkSetNsFd(link, int(ns.Fd())); err != nil {
		home.Close()
		return nil, fmt.Errorf("moving %s into the capsule: %w", nic.Name, err)
	}
	inside, err := netlink.NewHandleAt(netns.NsHandle(ns.Fd()))
	giveBack = func() {
		if inside != nil {
			if link, err := inside.LinkByName(nic.Name); err == nil {
				inside.LinkSetDown(link)
				inside.LinkSetNsFd(link, int(home.Fd()))
			}
			inside.Close()
		}
		home.Close()
	}
	if err != nil {
		giveBack()
		return nil, err
	}
	fail := func(err error) (func(), error) {
		giveBack()
		return nil, fmt.Errorf("setting up %s in the capsule: %w", nic.Name, err)
	}
	if link, err = inside.LinkByName(nic.Name); err != nil {
		return fail(err)
	}
	if nic.Address != "" {
		addr, err := netlink.ParseAddr(nic.Address)
		if err != nil {
			return fail(err)
		}
		if err := inside.AddrAdd(link, addr); err != nil {
			return fail(err)
		}
	}
	if err := inside.LinkSetUp(link); err != nil {
		return fail(err)
	}
	if nic.Gateway != "" {
		if err := inside.RouteAdd(&netlink.Route{LinkIndex: link.Attrs().Index, Gw: net.ParseIP(nic.Gateway)}); err != nil {
			return fail(err)
		}
	}
	return giveBack, nil
}
