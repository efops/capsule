//go:build linux

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A GPU that one capsule asked to have to itself is given to no other, and
// is free again when that capsule lets go.
func TestGpuOfItsOwn(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "dev"), 0o755)
	h := &gpuHost{Root: root, Version: "580.1"}
	for i := 0; i < 2; i++ {
		h.Devices = append(h.Devices, gpuDevice{Index: i, Minor: i, UUID: "GPU-0000000" + string(rune('0'+i))})
		os.WriteFile(filepath.Join(root, "dev", "nvidia"+string(rune('0'+i))), nil, 0o666)
	}
	take := func(g Gpus) (int, func(), string) {
		given, release, err := h.claim(&g, nil)
		if err != nil {
			return -1, func() {}, err.Error()
		}
		return given[0].Index, release, ""
	}
	refused := func(what string, g Gpus, want string) {
		t.Helper()
		if i, release, msg := take(g); !strings.Contains(msg, want) {
			release()
			t.Errorf("%s: got GPU %d and %q, want a refusal with %q", what, i, msg, want)
		}
	}
	a, letA, msg := take(Gpus{Count: 1, Own: true})
	if a != 0 {
		t.Fatalf("the first capsule: GPU %d, %s", a, msg)
	}
	b, letB, msg := take(Gpus{Count: 1, Own: true})
	if b != 1 {
		t.Fatalf("the second capsule is given the GPU that is left: GPU %d, %s", b, msg)
	}
	refused("a third of its own", Gpus{Count: 1, Own: true}, "only 0 are not in use")
	refused("an ordinary one, by count", Gpus{Count: 1}, "only 0 are not given to another capsule alone")
	refused("an ordinary one, by name", Gpus{IDs: []string{"0"}}, "GPU 0 is given to another capsule alone")
	refused("an ordinary one, all", Gpus{All: true}, "is given to another capsule alone")

	letA()
	c, letC, msg := take(Gpus{Count: 1})
	if c != 0 {
		t.Fatalf("a GPU that was let go is free: GPU %d, %s", c, msg)
	}
	d, letD, msg := take(Gpus{IDs: []string{"0"}})
	if d != 0 {
		t.Fatalf("two ordinary capsules share a GPU: GPU %d, %s", d, msg)
	}
	refused("its own, of one in use", Gpus{IDs: []string{"0"}, Own: true}, "another capsule is using it")
	refused("its own, with none free", Gpus{Count: 1, Own: true}, "only 0 are not in use")
	letB()
	e, letE, msg := take(Gpus{Count: 1, Own: true})
	if e != 1 {
		t.Fatalf("its own passes over a GPU in use: GPU %d, %s", e, msg)
	}
	f, letF, msg := take(Gpus{Count: 1})
	if f != 0 {
		t.Fatalf("an ordinary one passes over another's own: GPU %d, %s", f, msg)
	}
	refused("more than the host has", Gpus{Count: 3, Own: true}, "asks for 3 and this host has 2")
	for _, let := range []func(){letC, letD, letE, letF} {
		let()
	}
	if _, release, msg := take(Gpus{All: true, Own: true}); msg != "" {
		t.Errorf("all of them, with nothing running: %s", msg)
	} else {
		release()
	}
}
