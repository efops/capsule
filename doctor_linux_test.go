//go:build linux

package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestKernelAtLeast(t *testing.T) {
	for _, c := range []struct {
		release  string
		ok, told bool
	}{
		{"6.8.0-90-generic", true, true},
		{"5.11.0", true, true},
		{"5.14.0-570.el9.x86_64", true, true},
		{"5.10.0-28-amd64", false, true},
		{"4.18.0-553.el8", false, true},
		{"7.0", true, true},
		{"6.18.22-0-virt", true, true},
		{"5.11-rc3", true, true},
		{"", false, false},
		{"linux", false, false},
	} {
		ok, told := kernelAtLeast(c.release, 5, 11)
		if ok != c.ok || told != c.told {
			t.Errorf("%q: got %v %v, want %v %v", c.release, ok, told, c.ok, c.told)
		}
	}
}

// What a capsule asks for is held against what the host was found to have:
// a thing the host lacks, which for the host alone is only absent, stands in
// the way of a capsule that asks for it.
func TestDoctorSaysWhatACapsuleAsksFor(t *testing.T) {
	t.Setenv("CAPSULE_CONFIG", t.TempDir())
	ok := func(name string) check { return check{Name: name, Result: "pass", Detail: "there"} }
	no := func(name string) check {
		return check{Name: name, Result: "absent", Detail: "not there", Turn: "get it"}
	}
	ready := hostState{root: true, controllers: []string{"cpu", "memory", "pids"}, mesh: ok("mesh"), sized: ok("sized volumes"), encrypted: ok("encrypted volumes")}
	bare := hostState{controllers: []string{"memory", "pids"}, helperTurn: "join the group", mesh: no("mesh"), sized: no("sized volumes"), encrypted: no("encrypted volumes")}
	for _, c := range []struct {
		name, manifest string
		host           hostState
		fails          []string
		passes         []string
	}{
		{"asks for nothing", `{"name":"a","command":["/bin/true"]}`, bare, nil, nil},
		{"all there", `{"name":"a","command":["/bin/true"],"network":"mesh","mesh":{"peers":[{"name":"db","out":[5432]}]},
			"volumes":[{"name":"d","path":"/d","size":"64M"},{"name":"e","path":"/e","size":"64M","encrypt":true},{"name":"plain","path":"/p"}],
			"limits":{"memory":"64M","cpus":1,"pids":8}}`, ready, nil, []string{"network mesh", "volume d", "volume e", "limits"}},
		{"none there", `{"name":"a","command":["/bin/true"],"network":"mesh","mesh":{"peers":[{"name":"db","out":[5432]}]},
			"volumes":[{"name":"d","path":"/d","size":"64M"},{"name":"e","path":"/e","size":"64M","encrypt":true}],
			"limits":{"memory":"64M","cpus":1},"latency":{"hugepages":true}}`, bare, []string{"network mesh", "volume d", "volume e", "limits", "latency"}, nil},
		{"cores the host has not set aside", `{"name":"a","command":["/bin/true"],"latency":{"cores":2}}`, ready, []string{"latency"}, nil},
		{"data", `{"name":"a","kind":"data"}`, bare, nil, []string{"kind"}},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "capsule.json"), []byte(c.manifest), 0o644); err != nil {
			t.Fatal(err)
		}
		var fails, passes []string
		for _, ch := range capsuleNeeds(dir, c.host) {
			switch ch.Result {
			case "fail":
				fails = append(fails, ch.Name)
				if ch.Turn == "" {
					t.Errorf("%s: %s fails without saying what would turn it", c.name, ch.Name)
				}
			case "pass":
				passes = append(passes, ch.Name)
			default:
				t.Errorf("%s: %s is %q: of a capsule a thing is there or it is not", c.name, ch.Name, ch.Result)
			}
		}
		if !equalStrings(fails, c.fails) || !equalStrings(passes, c.passes) {
			t.Errorf("%s: fails %v passes %v, want %v and %v", c.name, fails, passes, c.fails, c.passes)
		}
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// doctor changes nothing: with lookOnly, a host that has no secret is not given one.
func TestDoctorMakesNoHostSecret(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CAPSULE_CONFIG", dir)
	lookOnly = true
	defer func() { lookOnly = false }()
	if _, err := hostID(); !errors.Is(err, errNoHostSecret) {
		t.Fatalf("got %v", err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Fatalf("something was written: %v", left)
	}
	lookOnly = false
	if _, err := hostID(); err != nil {
		t.Fatal(err)
	}
	lookOnly = true
	if _, err := hostID(); err != nil {
		t.Fatalf("a host that has its secret: %v", err)
	}
}
