package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// A limit on the GPU memory a capsule may hold is kept by the kernel, the
// way its ordinary memory limit is. Linux 6.14 and newer have a cgroup
// controller for device memory, dmem: a GPU driver that takes part in it
// names each pool of memory it has (a "region"), and charges what a process
// takes from one to that process's cgroup. A cgroup's dmem.max holds it to a
// number of bytes of a region; an allocation over it fails, as it would on a
// GPU that was full. Nothing here is particular to one maker of GPUs: the
// region is found by the GPU's place on the bus.
//
// The files, all under the cgroup filesystem:
//
//	dmem.capacity   at the top only: every region and its size
//	dmem.max        in a cgroup: its limit for each region, "max" for none
//	dmem.current    in a cgroup: what it and those below it hold
//
// each a line per region, such as
//
//	nvidia/00000000:01:00.0/vidmem 24152899584

// parseDmem reads one of those files: region -> bytes, -1 where it says max.
func parseDmem(text string) map[string]int64 {
	out := map[string]int64{}
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		if fields[1] == "max" {
			out[fields[0]] = -1
		} else if n, err := strconv.ParseInt(fields[1], 10, 64); err == nil && n >= 0 {
			out[fields[0]] = n
		}
	}
	return out
}

// busKey is a place on the PCI bus written one way: drivers differ in how
// many digits they give the first part (0000:01:00.0, 00000000:01:00.0).
func busKey(s string) string {
	domain, rest, ok := strings.Cut(strings.ToLower(strings.TrimSpace(s)), ":")
	if n, err := strconv.ParseUint(domain, 16, 32); ok && err == nil {
		return fmt.Sprintf("%x:%s", n, rest)
	}
	return strings.ToLower(strings.TrimSpace(s))
}

// dmemRegion finds the region that is the memory of the GPU at bus, among
// those the kernel lists, and its size.
func dmemRegion(regions map[string]int64, bus string) (name string, size int64, found bool) {
	var names []string
	for n := range regions {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		for _, part := range strings.Split(n, "/") {
			if strings.Contains(part, ":") && busKey(part) == busKey(bus) {
				return n, regions[n], true
			}
		}
	}
	return "", 0, false
}

// dmemPromised is how much of a region the cgroups under dir may take
// between them: what is already spoken for when the next capsule is placed.
// A cgroup with a limit counts as its limit, used or not, because it may use
// it at any moment. One without counts as what the cgroups below it come
// to, or, at the bottom, as what it holds now.
func dmemPromised(dir, region string) int64 {
	below, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	var total int64
	for _, e := range below {
		if e.IsDir() {
			total += dmemOf(filepath.Join(dir, e.Name()), region)
		}
	}
	return total
}

func dmemOf(cg, region string) int64 {
	raw, err := os.ReadFile(filepath.Join(cg, "dmem.max"))
	if err != nil {
		return 0 // the controller does not reach this cgroup, and so none below it
	}
	if limit, ok := parseDmem(string(raw))[region]; ok && limit >= 0 {
		return limit
	}
	below, _ := os.ReadDir(cg)
	var total int64
	reaches := false
	for _, e := range below {
		if !e.IsDir() {
			continue
		}
		child := filepath.Join(cg, e.Name())
		if _, err := os.Stat(filepath.Join(child, "dmem.max")); err == nil {
			reaches = true
			total += dmemOf(child, region)
		}
	}
	if reaches {
		return total
	}
	raw, _ = os.ReadFile(filepath.Join(cg, "dmem.current"))
	return max(parseDmem(string(raw))[region], 0)
}

// gpuRoom is one GPU as the placing of a memory-limited capsule sees it.
type gpuRoom struct {
	Region   string // "" if the driver does not account this GPU's memory to the kernel
	Size     int64
	Promised int64
}

func (r gpuRoom) free() int64 { return r.Size - min(r.Promised, r.Size) }

// gpuRooms reads, for each GPU, its region and how much of it is spoken
// for. top is the cgroup filesystem. It reports false if the kernel has no
// controller for device memory.
func gpuRooms(top string, devices []gpuDevice) (map[int]gpuRoom, bool) {
	raw, err := os.ReadFile(filepath.Join(top, "dmem.capacity"))
	if err != nil {
		return nil, false
	}
	regions := parseDmem(string(raw))
	out := map[int]gpuRoom{}
	for _, d := range devices {
		name, size, ok := dmemRegion(regions, d.Bus)
		if !ok || size <= 0 {
			out[d.Index] = gpuRoom{}
			continue
		}
		out[d.Index] = gpuRoom{Region: name, Size: size, Promised: dmemPromised(top, name)}
	}
	return out, true
}

// byRoom puts the GPUs with the most memory not spoken for first, and
// leaves the host's order among equals.
func byRoom(devices []gpuDevice, rooms map[int]gpuRoom) []gpuDevice {
	out := append([]gpuDevice(nil), devices...)
	sort.SliceStable(out, func(i, j int) bool { return rooms[out[i].Index].free() > rooms[out[j].Index].free() })
	return out
}
