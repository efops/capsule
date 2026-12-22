package main

import (
	"bufio"
	"context"
	"debug/elf"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Gpus is what a capsule asks for of the host's graphics processors. It is
// part of the manifest and so of the seal: a release cannot take a GPU it
// was not signed for, and a host without one refuses it with the reason.
//
// Exactly one of count, all and ids is set.
type Gpus struct {
	Count int      `json:"count,omitempty"` // this many, taken in the host's order
	All   bool     `json:"all,omitempty"`   // every one the host has
	IDs   []string `json:"ids,omitempty"`   // these: an index ("0") or a GPU's own id ("GPU-5e3c...")
	Kind  string   `json:"kind,omitempty"`  // whose driver: "nvidia", which is also what is meant when it is left out
	// Driver is the oldest driver the program works with, such as "580" or
	// "580.65": the CUDA runtime is in the capsule, and a driver older than
	// that runtime was made for gives it no GPU. A host with an older driver
	// refuses the capsule before it starts, with both versions.
	Driver string `json:"driver,omitempty"`
	// Own asks for the GPUs to be given to no other capsule while this one
	// runs, as latency.cores does for processors. It holds among capsules:
	// see claim.
	Own bool `json:"own,omitempty"`
	// Memory is the most GPU memory the capsule may hold on each GPU it is
	// given, such as "8G". The kernel keeps it: see gpumem.go. A host that
	// cannot keep it refuses the capsule.
	Memory string `json:"memory,omitempty"`
}

var gpuDriverRE = regexp.MustCompile(`^[0-9]{2,4}(\.[0-9]{1,4}){0,2}$`)

// driverOlder reports whether the driver version have is older than want.
// Both are numbers between dots; a part that is left out counts as 0, so
// "580" is met by every 580.x.
func driverOlder(have, want string) bool {
	h, w := strings.Split(have, "."), strings.Split(want, ".")
	for i := 0; i < len(h) || i < len(w); i++ {
		var a, b int
		if i < len(h) {
			a, _ = strconv.Atoi(h[i])
		}
		if i < len(w) {
			b, _ = strconv.Atoi(w[i])
		}
		if a != b {
			return a < b
		}
	}
	return false
}

var gpuIDRE = regexp.MustCompile(`^([0-9]{1,3}|GPU-[0-9a-fA-F-]{8,64})$`)

func (g *Gpus) validate() error {
	set := 0
	if g.Count != 0 {
		set++
	}
	if g.All {
		set++
	}
	if len(g.IDs) > 0 {
		set++
	}
	switch {
	case g.Kind != "" && g.Kind != "nvidia":
		return fmt.Errorf(`gpus: kind %q is not one capsule knows; it knows "nvidia"`, g.Kind)
	case g.Driver != "" && !gpuDriverRE.MatchString(g.Driver):
		return fmt.Errorf(`gpus: driver %q is not a version such as "580" or "580.65"`, g.Driver)
	case g.Memory != "" && g.memory() <= 0:
		return fmt.Errorf(`gpus: memory %q is not a size such as "8G" or "512M"`, g.Memory)
	case set != 1:
		return errors.New("gpus: say how many (count), every one (all) or which (ids), and only one of the three")
	case g.Count < 0 || g.Count > 64:
		return errors.New("gpus: count is out of range")
	case len(g.IDs) > 64:
		return errors.New("gpus: too many ids")
	}
	seen := map[string]bool{}
	for _, id := range g.IDs {
		if !gpuIDRE.MatchString(id) {
			return fmt.Errorf(`gpus: %q is not an index such as "0" or an id such as "GPU-5e3c..."`, id)
		}
		if seen[strings.ToLower(id)] {
			return fmt.Errorf("gpus: %s is named twice", id)
		}
		seen[strings.ToLower(id)] = true
	}
	return nil
}

// memory is the limit in bytes, or 0 for none.
func (g *Gpus) memory() int64 {
	if g.Memory == "" {
		return 0
	}
	n, err := parseSizeText(g.Memory)
	if err != nil || n < 1<<20 {
		return -1
	}
	return n
}

func (g *Gpus) String() string {
	which := strconv.Itoa(g.Count)
	switch {
	case g.All:
		which = "every one the host has"
	case len(g.IDs) > 0:
		which = strings.Join(g.IDs, ", ")
	}
	if g.Own {
		which += ", shared with no other capsule"
	}
	if g.Memory != "" {
		which += ", up to " + g.Memory + " of the memory of each"
	}
	if g.Driver != "" {
		which += ", with driver " + g.Driver + " or newer"
	}
	return which
}

// gpuDevice is one graphics processor of the host.
type gpuDevice struct {
	Index int    // its place in the host's order, which is the order of its place on the bus
	Minor int    // /dev/nvidia<Minor>
	UUID  string // GPU-..., the same on every start
	Model string
	Bus   string
}

// gpuHost is what the host has: the driver that is loaded, its processors,
// and the files of the driver that a program needs beside it.
type gpuHost struct {
	Root    string // "" on a real host; see gpuRoot
	Version string // of the driver, such as 550.54.14
	Devices []gpuDevice
}

// gpuGrant is what one capsule is given, worked out before it starts and
// carried out by its first process. Paths are the host's.
type gpuGrant struct {
	Version string
	Given   []gpuDevice
	Devices []string          // device files, as the host names them
	Root    string            // what the host's names are relative to (the test's stand-in), or ""
	Libs    []string          // the driver's libraries
	Links   map[string]string // name a program asks for -> file name in Libs, such as libcuda.so.1 -> libcuda.so.550.54.14
	Bins    []string          // the driver's own tools
}

// Where a capsule finds what it was given.
const (
	gpuLibDir = "/usr/lib/capsule-gpu"
	gpuBinDir = "/usr/lib/capsule-gpu/bin"
)

// gpuRoot is the folder that stands in for the host's / when capsule looks
// for the driver. It is "" except in capsule's own tests, which have no GPU
// and build a driver's files in a folder: CAPSULE_GPU_ROOT names it. Whoever
// can set it can only point capsule at files they could have read anyway.
func gpuRoot() string {
	return strings.TrimRight(os.Getenv("CAPSULE_GPU_ROOT"), "/")
}

var errNoGPU = errors.New("this host has no NVIDIA driver loaded")

// findGPUs reads what the loaded NVIDIA driver says about itself.
func findGPUs(root string) (*gpuHost, error) {
	h := &gpuHost{Root: root}
	if v, err := os.ReadFile(root + "/sys/module/nvidia/version"); err == nil {
		h.Version = strings.TrimSpace(string(v))
	} else if v, err := os.ReadFile(root + "/proc/driver/nvidia/version"); err == nil {
		// NVRM version: NVIDIA UNIX x86_64 Kernel Module  550.54.14  Thu Feb 22 ...
		// NVRM version: NVIDIA UNIX Open Kernel Module for x86_64  580.82.07  Release Build ...
		if m := regexp.MustCompile(`Kernel Module.*?\s([0-9]+(?:\.[0-9]+)+)\s`).FindStringSubmatch(string(v)); m != nil {
			h.Version = m[1]
		}
	}
	if !regexp.MustCompile(`^[0-9]+(\.[0-9]+)+$`).MatchString(h.Version) {
		return nil, errNoGPU
	}
	files, _ := filepath.Glob(root + "/proc/driver/nvidia/gpus/*/information")
	for _, file := range files {
		f, err := os.Open(file)
		if err != nil {
			continue
		}
		d := gpuDevice{Minor: -1, Bus: filepath.Base(filepath.Dir(file))}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			key, value, ok := strings.Cut(sc.Text(), ":")
			value = strings.TrimSpace(value)
			if !ok {
				continue
			}
			switch strings.TrimSpace(key) {
			case "Model":
				d.Model = value
			case "GPU UUID":
				d.UUID = value
			case "Device Minor":
				if n, err := strconv.Atoi(value); err == nil && n >= 0 {
					d.Minor = n
				}
			case "Bus Location":
				d.Bus = value
			}
		}
		f.Close()
		if d.Minor >= 0 {
			h.Devices = append(h.Devices, d)
		}
	}
	// The order every tool of the driver uses: by place on the bus.
	sort.Slice(h.Devices, func(i, j int) bool { return h.Devices[i].Bus < h.Devices[j].Bus })
	for i := range h.Devices {
		h.Devices[i].Index = i
	}
	return h, nil
}

// choose picks the processors a manifest asks for, or says why it cannot.
func (h *gpuHost) choose(g *Gpus) ([]gpuDevice, error) {
	have := len(h.Devices)
	switch {
	case have == 0:
		return nil, errors.New("gpus: the NVIDIA driver is loaded but reports no GPU")
	case g.All:
		return slices.Clone(h.Devices), nil
	case g.Count > 0:
		if g.Count > have {
			return nil, fmt.Errorf("gpus: the capsule asks for %d and this host has %d", g.Count, have)
		}
		return slices.Clone(h.Devices[:g.Count]), nil
	}
	var out []gpuDevice
	for _, id := range g.IDs {
		found := false
		for _, d := range h.Devices {
			if id == strconv.Itoa(d.Index) || strings.EqualFold(id, d.UUID) {
				if slices.ContainsFunc(out, func(o gpuDevice) bool { return o.Minor == d.Minor }) {
					return nil, fmt.Errorf("gpus: %s names a GPU that is already named", id)
				}
				out, found = append(out, d), true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("gpus: this host has no GPU %s (it has %d)", id, have)
		}
	}
	return out, nil
}

// The folders a distribution keeps a driver's libraries in. What
// /etc/ld.so.conf.d names is added to them.
var gpuLibDirs = []string{
	"/usr/lib/x86_64-linux-gnu", "/usr/lib/aarch64-linux-gnu", "/usr/lib64", "/usr/lib",
	"/lib/x86_64-linux-gnu", "/lib/aarch64-linux-gnu", "/lib64",
	"/usr/lib/x86_64-linux-gnu/nvidia/current", "/usr/lib/aarch64-linux-gnu/nvidia/current",
	"/usr/lib64/nvidia", "/usr/lib/nvidia", "/usr/lib64-nvidia", "/usr/local/nvidia/lib64", "/opt/nvidia/lib64",
}

var gpuTools = []string{"nvidia-smi", "nvidia-debugdump", "nvidia-cuda-mps-control", "nvidia-cuda-mps-server"}

// grant works out everything a capsule needs to use the chosen processors:
// their device files, the driver's control devices, and the driver's
// libraries, which have to be the host's own because they must be of the
// version of the driver in the kernel.
func (h *gpuHost) grant(g *Gpus) (*gpuGrant, error) {
	if err := h.driverFits(g); err != nil {
		return nil, err
	}
	given, err := h.choose(g)
	if err != nil {
		return nil, err
	}
	if g.memory() > 0 {
		// What a run would find now, without taking anything.
		rooms, ok := gpuRooms(dmemTop, h.Devices)
		if !ok {
			return nil, errNoDmem(g)
		}
		if g.Count > 0 {
			given = given[:0]
			var short error
			for _, d := range byRoom(h.Devices, rooms) {
				if err := g.fits(d, rooms); err != nil {
					if short == nil {
						short = err
					}
				} else if len(given) < g.Count {
					given = append(given, d)
				}
			}
			if len(given) < g.Count {
				return nil, short
			}
			sort.Slice(given, func(i, j int) bool { return given[i].Index < given[j].Index })
		}
		for _, d := range given {
			if err := g.fits(d, rooms); err != nil {
				return nil, err
			}
		}
	}
	return h.grantOf(given)
}

// dmemTop is the cgroup filesystem, where the kernel's files for device memory are.
var dmemTop = "/sys/fs/cgroup"

func errNoDmem(g *Gpus) error {
	return fmt.Errorf("gpus: the capsule limits its GPU memory to %s, and this host's kernel cannot hold it to that (it takes Linux 6.14 or newer, which has the dmem cgroup controller)", g.Memory)
}

func (h *gpuHost) driverFits(g *Gpus) error {
	if g.Driver != "" && driverOlder(h.Version, g.Driver) {
		return fmt.Errorf("gpus: the capsule needs driver %s or newer and this host has %s", g.Driver, h.Version)
	}
	return nil
}

// grantFor is grant for a capsule that is about to run: the GPUs are also
// claimed, and stay claimed until the release it returns is called. cg is
// the capsule's cgroup, where a limit on GPU memory is set before anything
// runs in it.
func (h *gpuHost) grantFor(g *Gpus, cg string) (*gpuGrant, func(), error) {
	if err := h.driverFits(g); err != nil {
		return nil, nil, err
	}
	var rooms map[int]gpuRoom
	if g.memory() > 0 {
		// One capsule is placed at a time: the next one counts what this
		// one was promised.
		placed, err := h.limitMemory(g, cg, &rooms)
		if err != nil {
			return nil, nil, err
		}
		defer placed()
	}
	given, release, err := h.claim(g, rooms)
	if err != nil {
		return nil, nil, err
	}
	if rooms != nil {
		if err := setGPUMemory(cg, given, rooms, g.memory()); err != nil {
			release()
			return nil, nil, err
		}
	}
	grant, err := h.grantOf(given)
	if err != nil {
		release()
		return nil, nil, err
	}
	return grant, release, nil
}

// fits says why a capsule that limits its GPU memory cannot go on GPU d, or nil.
func (g *Gpus) fits(d gpuDevice, rooms map[int]gpuRoom) error {
	if rooms == nil {
		return nil
	}
	r := rooms[d.Index]
	switch {
	case r.Region == "":
		return fmt.Errorf("gpus: the capsule limits its GPU memory to %s, and this host's driver does not account the memory of GPU %d to the kernel, so nothing would hold it to that (for NVIDIA it takes driver 620 or newer)", g.Memory, d.Index)
	case g.memory() > r.Size:
		return fmt.Errorf("gpus: the capsule asks for %s of GPU memory and GPU %d has %s", g.Memory, d.Index, sizeText(r.Size))
	case g.memory() > r.free():
		return fmt.Errorf("gpus: the capsule asks for %s of GPU memory, and of GPU %d's %s only %s is not promised to others", g.Memory, d.Index, sizeText(r.Size), sizeText(r.free()))
	}
	return nil
}

// claim chooses the GPUs as choose does and marks them as in use by a
// capsule, so that a GPU one capsule asked to have to itself ("own") is
// given to no other. The mark is a lock on the GPU's device file, held by
// the process that looks after the capsule: shared for an ordinary capsule,
// exclusive for one that asked for its own. The kernel keeps it, so it is
// the same for capsules started with root and without, needs nothing
// written anywhere, and is gone the moment the holder is, however it ends.
//
// With count, the GPUs are the first that can be had: one held as another
// capsule's own is passed over, and a capsule that wants its own passes
// over every GPU a capsule is using.
//
// A capsule that limits its GPU memory (rooms is then what each GPU has
// left) goes to the GPUs with the most memory not promised to others, and
// to none that has less than it asks for.
//
// It holds among capsules. The driver makes its device files for every user
// of the host, and a program outside capsule that opens one takes no lock.
func (h *gpuHost) claim(g *Gpus, rooms map[int]gpuRoom) ([]gpuDevice, func(), error) {
	var held []*os.File
	release := func() {
		for _, f := range held {
			f.Close()
		}
	}
	take := func(d gpuDevice) (bool, error) {
		f, err := os.Open(h.Root + "/dev/nvidia" + strconv.Itoa(d.Minor))
		if err != nil {
			return false, fmt.Errorf("gpus: GPU %d: %w", d.Index, err)
		}
		if err := gpuLock(f, g.Own); err != nil {
			f.Close()
			if errors.Is(err, errGPUHeld) {
				return false, nil
			}
			return false, fmt.Errorf("gpus: GPU %d: %w", d.Index, err)
		}
		held = append(held, f)
		return true, nil
	}
	held1 := func(d gpuDevice) error {
		if g.Own {
			return fmt.Errorf("gpus: the capsule asks for GPU %d to itself, and another capsule is using it", d.Index)
		}
		return fmt.Errorf("gpus: GPU %d is given to another capsule alone", d.Index)
	}
	if g.Count > 0 {
		if g.Count > len(h.Devices) {
			return nil, nil, fmt.Errorf("gpus: the capsule asks for %d and this host has %d", g.Count, len(h.Devices))
		}
		var given []gpuDevice
		var short error
		devices := h.Devices
		if rooms != nil {
			devices = byRoom(devices, rooms)
		}
		for _, d := range devices {
			if err := g.fits(d, rooms); err != nil {
				if short == nil {
					short = err
				}
				continue
			}
			got, err := take(d)
			if err != nil {
				release()
				return nil, nil, err
			}
			if got {
				if given = append(given, d); len(given) == g.Count {
					sort.Slice(given, func(i, j int) bool { return given[i].Index < given[j].Index })
					return given, release, nil
				}
			}
		}
		release()
		if len(h.Devices) == 0 {
			_, err := h.choose(g)
			return nil, nil, err
		}
		if short != nil {
			if len(h.Devices) == 1 {
				return nil, nil, short
			}
			return nil, nil, fmt.Errorf("gpus: the capsule asks for %d with %s of memory each, and of this host's %d only %d can give that (the first that cannot: %s)", g.Count, g.Memory, len(h.Devices), len(given), strings.TrimPrefix(short.Error(), "gpus: "))
		}
		if g.Own {
			return nil, nil, fmt.Errorf("gpus: the capsule asks for %d to itself, and of this host's %d only %d are not in use by another capsule", g.Count, len(h.Devices), len(given))
		}
		return nil, nil, fmt.Errorf("gpus: the capsule asks for %d, and of this host's %d only %d are not given to another capsule alone", g.Count, len(h.Devices), len(given))
	}
	given, err := h.choose(g)
	if err != nil {
		return nil, nil, err
	}
	for _, d := range given {
		if err := g.fits(d, rooms); err != nil {
			release()
			return nil, nil, err
		}
		got, err := take(d)
		if err == nil && !got {
			err = held1(d)
		}
		if err != nil {
			release()
			return nil, nil, err
		}
	}
	return given, release, nil
}

var errGPUHeld = errors.New("held by another capsule")

// grantOf works out what a capsule needs to use these processors.
func (h *gpuHost) grantOf(given []gpuDevice) (*gpuGrant, error) {
	out := &gpuGrant{Version: h.Version, Given: given, Root: h.Root, Links: map[string]string{}}
	isDevice := func(path string) bool {
		st, err := os.Stat(h.Root + path)
		return err == nil && st.Mode()&os.ModeDevice != 0
	}
	if !isDevice("/dev/nvidiactl") {
		return nil, errors.New("gpus: /dev/nvidiactl is not there; the driver makes it when it is first used (run nvidia-smi once on the host, or nvidia-modprobe -c 0)")
	}
	if !isDevice("/dev/nvidia-uvm") {
		return nil, errors.New("gpus: /dev/nvidia-uvm is not there, and without it no program can compute on a GPU (run nvidia-modprobe -u -c 0 on the host, as its start-up should)")
	}
	out.Devices = []string{"/dev/nvidiactl", "/dev/nvidia-uvm"}
	if isDevice("/dev/nvidia-uvm-tools") {
		out.Devices = append(out.Devices, "/dev/nvidia-uvm-tools")
	}
	for _, d := range given {
		path := "/dev/nvidia" + strconv.Itoa(d.Minor)
		if !isDevice(path) {
			return nil, fmt.Errorf("gpus: %s is not a device on this host", path)
		}
		out.Devices = append(out.Devices, path)
	}

	dirs := slices.Clone(gpuLibDirs)
	// Where this host's own programs are told to look, which is how some
	// hosts say where they keep the driver.
	for _, dir := range filepath.SplitList(os.Getenv("LD_LIBRARY_PATH")) {
		if strings.HasPrefix(dir, "/") && filepath.Clean(dir) == dir && !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	confs, _ := filepath.Glob(h.Root + "/etc/ld.so.conf.d/*.conf")
	for _, conf := range confs {
		data, err := os.ReadFile(conf)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			if line = strings.TrimSpace(line); strings.HasPrefix(line, "/") && filepath.Clean(line) == line && !slices.Contains(dirs, line) {
				dirs = append(dirs, line)
			}
		}
	}
	seen := map[string]bool{}
	for _, dir := range dirs {
		matches, _ := filepath.Glob(h.Root + dir + "/lib*.so." + h.Version)
		sort.Strings(matches)
		for _, file := range matches {
			name := filepath.Base(file)
			if seen[name] {
				continue
			}
			soname, ok := hostLibrary(file)
			if !ok {
				continue // of another kind of machine (the 32-bit ones live beside these), or not a library
			}
			seen[name] = true
			out.Libs = append(out.Libs, strings.TrimPrefix(file, h.Root))
			if soname != "" && soname != name && filepath.Base(soname) == soname {
				out.Links[soname] = name
			}
		}
	}
	if len(out.Libs) == 0 {
		return nil, fmt.Errorf("gpus: the driver in the kernel is %s, and no library of that version was found on this host (is the driver's user-space part installed?)", h.Version)
	}
	for _, tool := range gpuTools {
		for _, dir := range []string{"/usr/bin", "/usr/local/bin", "/usr/sbin", "/bin", "/opt/bin"} {
			if st, err := os.Stat(h.Root + dir + "/" + tool); err == nil && st.Mode().IsRegular() {
				out.Bins = append(out.Bins, dir+"/"+tool)
				break
			}
		}
	}
	return out, nil
}

// hostLibrary reports whether a file is a shared library for this kind of
// machine, and the name programs ask the loader for it by.
func hostLibrary(path string) (soname string, ok bool) {
	f, err := elf.Open(path)
	if err != nil {
		return "", false
	}
	defer f.Close()
	want := map[string]elf.Machine{"amd64": elf.EM_X86_64, "arm64": elf.EM_AARCH64}[runtime.GOARCH]
	if f.Type != elf.ET_DYN || (want != 0 && f.Machine != want) {
		return "", false
	}
	if names, err := f.DynString(elf.DT_SONAME); err == nil && len(names) > 0 {
		soname = names[0]
	}
	return soname, true
}

// gpuEnv adds to a capsule's environment where the driver's libraries and
// tools were put. What the manifest set itself stays first.
func gpuEnv(env map[string]string) {
	if v := env["LD_LIBRARY_PATH"]; v != "" {
		env["LD_LIBRARY_PATH"] = v + ":" + gpuLibDir
	} else {
		env["LD_LIBRARY_PATH"] = gpuLibDir
	}
	env["PATH"] = env["PATH"] + ":" + gpuBinDir
}

// describe is one line a person can read: what was given.
func (g *gpuGrant) describe() string {
	var parts []string
	for _, d := range g.Given {
		name := d.Model
		if name == "" {
			name = "GPU"
		}
		parts = append(parts, fmt.Sprintf("%d: %s (%s)", d.Index, name, d.UUID))
	}
	return fmt.Sprintf("driver %s, %s", g.Version, strings.Join(parts, "; "))
}

// printGPUs is `capsule host -gpus`: what this host has, and what a capsule
// that asked for every GPU would be given. Nothing is started.
func printGPUs(asJSON bool) error {
	host, err := findGPUs(gpuRoot())
	if err != nil {
		return err
	}
	grant, err := host.grant(&Gpus{All: true})
	if err != nil {
		return err
	}
	if asJSON {
		out, _ := json.MarshalIndent(grant, "", "  ")
		fmt.Println(string(out))
		return nil
	}
	fmt.Printf("driver     %s\n", host.Version)
	for _, d := range host.Devices {
		fmt.Printf("gpu %-6d %s  %s  /dev/nvidia%d  bus %s\n", d.Index, d.Model, d.UUID, d.Minor, d.Bus)
	}
	if rooms, ok := gpuRooms(dmemTop, host.Devices); !ok {
		fmt.Println("memory     cannot be limited for a capsule: this kernel has no dmem cgroup controller (Linux 6.14 or newer)")
	} else {
		for _, d := range host.Devices {
			if r := rooms[d.Index]; r.Region == "" {
				fmt.Printf("memory     gpu %d: cannot be limited for a capsule: the driver does not account it to the kernel\n", d.Index)
			} else {
				fmt.Printf("memory     gpu %d: %s, of which %s is promised; a capsule can be held to a part of it (gpus.memory)\n", d.Index, sizeText(r.Size), sizeText(min(r.Promised, r.Size)))
			}
		}
	}
	fmt.Printf("devices    %s\n", strings.Join(grant.Devices, " "))
	fmt.Printf("libraries  %d of the driver, from %s\n", len(grant.Libs), strings.Join(libraryDirs(grant.Libs), " "))
	if len(grant.Bins) > 0 {
		fmt.Printf("tools      %s\n", strings.Join(grant.Bins, " "))
	}
	return nil
}

func libraryDirs(files []string) []string {
	var dirs []string
	for _, f := range files {
		if d := filepath.Dir(f); !slices.Contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	return dirs
}

// smi is the host's nvidia-smi, if the driver came with it.
func (g *gpuGrant) smi() string {
	for _, bin := range g.Bins {
		if filepath.Base(bin) == "nvidia-smi" {
			return filepath.Join(g.Root, bin)
		}
	}
	return ""
}

// gpuUse is what the processes in pids are doing on the host's GPUs: the
// percent of a GPU's time they computed on it, added up over GPUs, and the
// bytes of GPU memory they hold. The driver keeps these per process and its
// own tool prints them; there is no file of the kernel's to read them from,
// as there is for memory and CPU. A host without the tool, or a tool that
// answers something else, gives zeros: a measurement never stops a capsule.
func gpuUse(smi string, pids map[int]bool) (percent float64, memory int64) {
	if smi == "" || len(pids) == 0 {
		return 0, 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, smi, "pmon", "-c", "1", "-s", "um").Output()
	if err != nil {
		return 0, 0
	}
	return parseGPUUse(string(out), pids)
}

// parseGPUUse reads `nvidia-smi pmon -c 1 -s um`. Its first line names the
// columns, which differ between driver versions, so they are found by name:
//
//	# gpu         pid   type     sm    mem    enc    dec    jpg    ofa     fb   ccpm    command
//	# Idx           #    C/G      %      %      %      %      %      %     MB     MB    name
//	    0      29183     C     14      8      -      -      -      -   4282      0    python3
//
// sm is the percent of the time the process had a kernel running on the GPU
// and fb the megabytes of its memory it holds. "-" is nothing to report.
func parseGPUUse(out string, pids map[int]bool) (percent float64, memory int64) {
	pidAt, smAt, fbAt := -1, -1, -1
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if fields[0] == "#" {
			if len(fields) > 1 && fields[1] == "gpu" {
				for i, name := range fields[1:] {
					switch name {
					case "pid":
						pidAt = i
					case "sm":
						smAt = i
					case "fb":
						fbAt = i
					}
				}
			}
			continue
		}
		if pidAt < 0 || pidAt >= len(fields) {
			continue
		}
		pid, err := strconv.Atoi(fields[pidAt])
		if err != nil || !pids[pid] {
			continue
		}
		if smAt >= 0 && smAt < len(fields) {
			if v, err := strconv.ParseFloat(fields[smAt], 64); err == nil && v >= 0 && v <= 100 {
				percent += v
			}
		}
		if fbAt >= 0 && fbAt < len(fields) {
			if v, err := strconv.ParseInt(fields[fbAt], 10, 64); err == nil && v >= 0 {
				memory += v << 20
			}
		}
	}
	return percent, memory
}

// gpuBusy is how busy each GPU of the host is: the percent of the last
// moments in which it was computing, for whoever, by the host's order. It is
// the driver's figure, asked of its own tool. Without the tool there is
// none, and no GPU counts as busy.
func gpuBusy(smi string) map[int]float64 {
	if smi == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, smi, "--query-gpu=index,utilization.gpu", "--format=csv,noheader,nounits").Output()
	if err != nil {
		return nil
	}
	return parseGPUBusy(string(out))
}

// parseGPUBusy reads lines such as "0, 37".
func parseGPUBusy(out string) map[int]float64 {
	busy := map[int]float64{}
	for _, line := range strings.Split(out, "\n") {
		index, percent, ok := strings.Cut(line, ",")
		i, err1 := strconv.Atoi(strings.TrimSpace(index))
		v, err2 := strconv.ParseFloat(strings.TrimSpace(percent), 64)
		if ok && err1 == nil && err2 == nil && v >= 0 && v <= 100 {
			busy[i] = v
		}
	}
	return busy
}

// placeReplica says where the next replica of a scaled capsule would go,
// and whether there is a place for it at all. A GPU is no place for it if it
// has too little memory left for the capsule's limit (rooms, when it has
// one), if it is already busier than busyAbove percent (when that is not 0:
// a replica more on a GPU that is busy computes nothing more), or if the
// capsule wants its GPUs to itself and a replica has it.
//
// For a capsule that asks for a number of GPUs it returns which: those with
// the fewest replicas of this capsule first (taken counts them), then those
// with the most memory left, so replicas spread over the host's GPUs. One
// that names its GPUs, or asks for all, has every replica on the same ones,
// and the answer is only whether they have room for another.
func (h *gpuHost) placeReplica(g *Gpus, rooms map[int]gpuRoom, busy map[int]float64, taken map[int]int, busyAbove float64) (at []int, ok bool) {
	can := func(d gpuDevice) bool {
		switch {
		case g.fits(d, rooms) != nil:
			return false
		case busyAbove > 0 && busy[d.Index] >= busyAbove:
			return false
		case g.Own && taken[d.Index] > 0:
			return false
		}
		return true
	}
	if g.Count == 0 {
		named, err := h.choose(g)
		if err != nil {
			return nil, false
		}
		for _, d := range named {
			if !can(d) {
				return nil, false
			}
		}
		return nil, true
	}
	var free []gpuDevice
	for _, d := range h.Devices {
		if can(d) {
			free = append(free, d)
		}
	}
	if len(free) < g.Count {
		return nil, false
	}
	sort.SliceStable(free, func(i, j int) bool {
		a, b := free[i], free[j]
		if taken[a.Index] != taken[b.Index] {
			return taken[a.Index] < taken[b.Index]
		}
		return rooms != nil && rooms[a.Index].free() > rooms[b.Index].free()
	})
	for _, d := range free[:g.Count] {
		at = append(at, d.Index)
	}
	sort.Ints(at)
	return at, true
}

// gpuTimeOf is, for each GPU, the percent of its time that the processes in
// pids computed on it, added up: what one capsule's replicas take of a GPU
// between them. It is read as gpuUse reads it.
func gpuTimeOf(smi string, pids map[int]bool) map[int]float64 {
	if smi == "" || len(pids) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, smi, "pmon", "-c", "1", "-s", "um").Output()
	if err != nil {
		return nil
	}
	return parseGPUTime(string(out), pids)
}

func parseGPUTime(out string, pids map[int]bool) map[int]float64 {
	took := map[int]float64{}
	gpuAt, pidAt, smAt := -1, -1, -1
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if fields[0] == "#" {
			if len(fields) > 1 && fields[1] == "gpu" {
				for i, name := range fields[1:] {
					switch name {
					case "gpu":
						gpuAt = i
					case "pid":
						pidAt = i
					case "sm":
						smAt = i
					}
				}
			}
			continue
		}
		if gpuAt < 0 || pidAt < 0 || smAt < 0 || max(gpuAt, pidAt, smAt) >= len(fields) {
			continue
		}
		gpu, err1 := strconv.Atoi(fields[gpuAt])
		pid, err2 := strconv.Atoi(fields[pidAt])
		v, err3 := strconv.ParseFloat(fields[smAt], 64)
		if err1 == nil && err2 == nil && err3 == nil && pids[pid] && v >= 0 && v <= 100 {
			took[gpu] = min(took[gpu]+v, 100)
		}
	}
	return took
}
