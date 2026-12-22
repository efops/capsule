package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeDriver builds, in a folder, what a host with an NVIDIA driver shows of
// it: the driver's version, a file for each GPU, and (where this machine has
// a library to copy) libraries named as the driver names its own. Device
// files cannot be made without root; a test that needs them asks for them.
func fakeDriver(t *testing.T, version string, gpus ...string) string {
	t.Helper()
	root := t.TempDir()
	write := func(rel, data string) {
		t.Helper()
		must(t, os.MkdirAll(filepath.Dir(filepath.Join(root, rel)), 0o755))
		must(t, os.WriteFile(filepath.Join(root, rel), []byte(data), 0o644))
	}
	write("sys/module/nvidia/version", version+"\n")
	for minor, bus := range gpus {
		write("proc/driver/nvidia/gpus/"+bus+"/information", fmt.Sprintf(
			"Model: \t\t Tesla T4\nIRQ:   \t\t 11\nGPU UUID: \t GPU-0000000%d-5936-4e8c-b7b8-859f344d1c79\nBus Type: \t PCI\nBus Location: \t %s\nDevice Minor: \t %d\nGPU Excluded:\t No\n",
			minor, bus, minor))
	}
	return root
}

func TestGpusInTheManifest(t *testing.T) {
	for manifest, want := range map[string]string{
		`{"name":"a","command":["/x"],"gpus":{"count":1}}`:                       "",
		`{"name":"a","command":["/x"],"gpus":{"all":true}}`:                      "",
		`{"name":"a","command":["/x"],"gpus":{"ids":["0","GPU-951802d6-5936"]}}`: "",
		`{"name":"a","command":["/x"],"gpus":{"count":1,"kind":"nvidia"}}`:       "",
		`{"name":"a","command":["/x"],"gpus":{}}`:                                "only one of the three",
		`{"name":"a","command":["/x"],"gpus":{"count":1,"all":true}}`:            "only one of the three",
		`{"name":"a","command":["/x"],"gpus":{"count":-1}}`:                      "out of range",
		`{"name":"a","command":["/x"],"gpus":{"count":65}}`:                      "out of range",
		`{"name":"a","command":["/x"],"gpus":{"ids":["../dev/sda"]}}`:            "is not an index",
		`{"name":"a","command":["/x"],"gpus":{"ids":["0","0"]}}`:                 "named twice",
		`{"name":"a","command":["/x"],"gpus":{"count":1,"kind":"other"}}`:        "is not one capsule knows",
		`{"name":"a","command":["/x"],"gpus":{"count":1,"driver":"580"}}`:        "",
		`{"name":"a","command":["/x"],"gpus":{"count":1,"driver":"580.65.06"}}`:  "",
		`{"name":"a","command":["/x"],"gpus":{"count":1,"driver":"newest"}}`:     "is not a version",
		`{"name":"a","command":["/x"],"gpus":{"count":1,"driver":"580."}}`:       "is not a version",
		`{"name":"a","command":["/x"],"gpus":{"count":1,"own":true}}`:            "",
		`{"name":"a","command":["/x"],"gpus":{"all":true,"own":true}}`:           "",
		`{"name":"a","command":["/x"],"gpus":{"own":true}}`:                      "only one of the three",
		`{"name":"a","command":["/x"],"gpus":{"count":1,"maker":"x"}}`:           "unknown field",
	} {
		_, err := parseManifest([]byte(manifest))
		if want == "" {
			if err != nil {
				t.Errorf("%s: %v", manifest, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want an error with %q", manifest, err, want)
		}
	}
}

func TestFindGPUs(t *testing.T) {
	if _, err := findGPUs(t.TempDir()); err != errNoGPU {
		t.Fatalf("a host with no driver: %v", err)
	}
	// Given out of order on purpose: the order is the order on the bus.
	root := fakeDriver(t, "580.82.07", "0000:81:00.0", "0000:01:00.0", "0000:41:00.0")
	host, err := findGPUs(root)
	must(t, err)
	if host.Version != "580.82.07" || len(host.Devices) != 3 {
		t.Fatalf("found %+v", host)
	}
	var minors []int
	for i, d := range host.Devices {
		if d.Index != i || d.Model != "Tesla T4" || !strings.HasPrefix(d.UUID, "GPU-") {
			t.Fatalf("device %d reads %+v", i, d)
		}
		minors = append(minors, d.Minor)
	}
	if !slices.Equal(minors, []int{1, 2, 0}) {
		t.Fatalf("the order on the bus gives minors %v", minors)
	}

	// The older place for the version, as the driver's own line has it.
	must(t, os.Remove(filepath.Join(root, "sys/module/nvidia/version")))
	must(t, os.WriteFile(filepath.Join(root, "proc/driver/nvidia/version"),
		[]byte("NVRM version: NVIDIA UNIX Open Kernel Module for x86_64  580.82.07  Release Build  (builder@x)  Thu Oct 22 03:48:14 UTC 2026\nGCC version:  x\n"), 0o644))
	host, err = findGPUs(root)
	must(t, err)
	if host.Version != "580.82.07" {
		t.Fatalf("version from the driver's line: %q", host.Version)
	}
	// A version that is not one is no driver: it would become part of a file name.
	must(t, os.WriteFile(filepath.Join(root, "proc/driver/nvidia/version"), []byte("Kernel Module  ../../etc\n"), 0o644))
	if _, err := findGPUs(root); err != errNoGPU {
		t.Fatalf("a version that is not a version: %v", err)
	}
}

func TestChooseGPUs(t *testing.T) {
	host, err := findGPUs(fakeDriver(t, "580.82.07", "0000:01:00.0", "0000:41:00.0", "0000:81:00.0"))
	must(t, err)
	indexes := func(g Gpus) string {
		got, err := host.choose(&g)
		if err != nil {
			return err.Error()
		}
		var out []string
		for _, d := range got {
			out = append(out, fmt.Sprint(d.Index))
		}
		return strings.Join(out, ",")
	}
	second := host.Devices[1].UUID
	for want, g := range map[string]Gpus{
		"0":     {Count: 1},
		"0,1":   {Count: 2},
		"0,1,2": {All: true},
		"2,0":   {IDs: []string{"2", "0"}},
		"1":     {IDs: []string{strings.ToLower(second)}},
		"gpus: the capsule asks for 4 and this host has 3":       {Count: 4},
		"gpus: this host has no GPU 7 (it has 3)":                {IDs: []string{"7"}},
		"gpus: " + second + " names a GPU that is already named": {IDs: []string{"1", second}},
	} {
		if got := indexes(g); got != want {
			t.Errorf("%+v: got %q, want %q", g, got, want)
		}
	}
	empty, err := findGPUs(fakeDriver(t, "580.82.07"))
	must(t, err)
	if _, err := empty.choose(&Gpus{Count: 1}); err == nil || !strings.Contains(err.Error(), "reports no GPU") {
		t.Fatalf("a driver with no GPU: %v", err)
	}
}

func TestGpuEnv(t *testing.T) {
	env := map[string]string{"PATH": "/bin"}
	gpuEnv(env)
	if env["LD_LIBRARY_PATH"] != gpuLibDir || env["PATH"] != "/bin:"+gpuBinDir {
		t.Fatalf("env is %v", env)
	}
	// What the manifest set is looked in first.
	env = map[string]string{"PATH": "/bin", "LD_LIBRARY_PATH": "/app/lib"}
	gpuEnv(env)
	if env["LD_LIBRARY_PATH"] != "/app/lib:"+gpuLibDir {
		t.Fatalf("env is %v", env)
	}
}

func TestGpuDriverRequirement(t *testing.T) {
	for _, c := range []struct {
		have, want string
		older      bool
	}{
		{"575.51.03", "580", true}, {"580.65.06", "580", false}, {"580.65.06", "580.65", false},
		{"580.65.06", "580.82", true}, {"580.65.06", "580.65.06", false}, {"580.65.06", "580.65.7", true},
		{"620.70.10", "580", false}, {"99.1", "580", true}, {"580", "580.0.1", true},
	} {
		if got := driverOlder(c.have, c.want); got != c.older {
			t.Errorf("driverOlder(%s, %s) = %v", c.have, c.want, got)
		}
	}
	host, err := findGPUs(fakeDriver(t, "575.51.03", "0000:01:00.0"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := host.grant(&Gpus{Count: 1, Driver: "580"}); err == nil || err.Error() != "gpus: the capsule needs driver 580 or newer and this host has 575.51.03" {
		t.Errorf("an older driver: %v", err)
	}
	if _, err := host.grant(&Gpus{Count: 1, Driver: "570"}); err != nil && strings.Contains(err.Error(), "needs driver") {
		t.Errorf("a driver that is new enough: %v", err)
	}
	if got := (&Gpus{Count: 1, Driver: "580"}).String(); got != "1, with driver 580 or newer" {
		t.Errorf("String: %q", got)
	}
}

func TestGPUUseOfProcesses(t *testing.T) {
	out := `# gpu         pid   type     sm    mem    enc    dec    jpg    ofa     fb   ccpm    command 
# Idx           #    C/G      %      %      %      %      %      %     MB     MB    name 
    0      29183     C     14      8      -      -      -      -   4282      0    python3        
    0      29189     C      -      -      -      -      -      -   4192      0    python3        
    1      29183     C     40      2      -      -      -      -    100      0    python3        
    1          -     -      -      -      -      -      -      -      -      -    -              
`
	for _, c := range []struct {
		pids    []int
		percent float64
		memory  int64
	}{
		{[]int{29183}, 54, 4382 << 20}, // on two GPUs: added up
		{[]int{29189}, 0, 4192 << 20},  // holds memory, computes nothing
		{[]int{29183, 29189, 7}, 54, 8574 << 20},
		{[]int{7}, 0, 0}, // none of its processes is on a GPU
	} {
		pids := map[int]bool{}
		for _, p := range c.pids {
			pids[p] = true
		}
		if percent, memory := parseGPUUse(out, pids); percent != c.percent || memory != c.memory {
			t.Errorf("%v: %v%% and %d bytes, want %v%% and %d", c.pids, percent, memory, c.percent, c.memory)
		}
	}
	// An older driver's columns, in another order and fewer: found by name.
	older := "# gpu   pid  type    fb    sm   mem   command\n# Idx     #   C/G    MB     %     %   name\n    0    42     C   512    90    10   x\n"
	if percent, memory := parseGPUUse(older, map[int]bool{42: true}); percent != 90 || memory != 512<<20 {
		t.Errorf("another order of columns: %v%% and %d", percent, memory)
	}
	// A tool that says something else measures nothing and breaks nothing.
	for _, junk := range []string{"", "stand-in smi\n", "# gpu pid\n 0 x\n", "NVIDIA-SMI has failed because it couldn't communicate with the NVIDIA driver.\n"} {
		if percent, memory := parseGPUUse(junk, map[int]bool{42: true}); percent != 0 || memory != 0 {
			t.Errorf("%q: %v%% and %d", junk, percent, memory)
		}
	}
}
