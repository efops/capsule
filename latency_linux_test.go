package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLatencyRules(t *testing.T) {
	file := filepath.Join(t.TempDir(), "latency")
	rules, err := readLatencyRules(file)
	if err != nil || len(rules.cores) != 0 || rules.memoryLock || rules.hugepages || len(rules.nics) != 0 {
		t.Fatalf("a host with no file allows nothing and sets nothing aside: %+v %v", rules, err)
	}
	text := "# what this host keeps for fast capsules\ncores 2-3, 6   # with their siblings\nnic enp1s0f1 eth7\nmemory_lock\nrealtime\n\nhugepages # 2M pages\n"
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	rules, err = readLatencyRules(file)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(rules.cores, []int{2, 3, 6}) || !slices.Equal(rules.nics, []string{"enp1s0f1", "eth7"}) || !rules.memoryLock || !rules.realtime || !rules.hugepages {
		t.Fatalf("read wrongly: %+v", rules)
	}
	for _, bad := range []string{"cores", "cores two", "nic", "nic ../x", "memory_lock yes", "realtime 99", "hugepages 1G", "devices /dev/sda", "core 2"} {
		os.WriteFile(file, []byte("cores 1\n"+bad+"\n"), 0o644)
		if _, err := readLatencyRules(file); err == nil {
			t.Errorf("%q should be refused: a rule misread is a rule not applied", bad)
		}
	}
}
