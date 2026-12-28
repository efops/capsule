package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// A data capsule holds only files: a model, a dictionary, a set of
// certificates. It is sealed like any capsule and is given to a host once
// (`capsule data add`): the host checks the seal, puts the files in its
// store, and keeps the manifest and the seal beside them. A program names
// the data it needs in its manifest, and at every start the host checks the
// data capsule as it checks the program, and mounts its files read-only.
// The files are on the host once, however many programs use them.

// dataHome is where the host keeps what it was given: for each data capsule
// a folder named by its seal, with capsule.json, capsule.seal, its approvals
// and when it was added. The files themselves are in the store.
func dataHome() string { return filepath.Join(dataDir(), "data") }

func dataRecordDir(sealID string) string {
	return filepath.Join(dataHome(), strings.Replace(sealID, ":", "-", 1))
}

// dataInfo is what the host notes when it is given a data capsule.
type dataInfo struct {
	Added int64 `json:"added"` // unix seconds
	Bytes int64 `json:"bytes"`
	Files int64 `json:"files"`
}

// heldData is one data capsule the host was given, as its record says. The
// record is not trusted for what it says: the seal in it is checked when it
// is used.
type heldData struct {
	Dir    string
	Name   string
	Seal   string // the seal's id
	Signer string // id of the key that sealed it
	Rootfs string
	Info   dataInfo
}

// listData reads the records, newest first.
func listData() []heldData {
	entries, _ := os.ReadDir(dataHome())
	var out []heldData
	for _, e := range entries {
		dir := filepath.Join(dataHome(), e.Name())
		s, err := readSeal(dir)
		if err != nil {
			continue
		}
		m, _, err := loadManifest(dir)
		if err != nil || m.Kind != "data" {
			continue
		}
		h := heldData{Dir: dir, Name: m.Name, Seal: s.id(), Signer: keyID(s.PublicKey), Rootfs: s.Rootfs}
		if raw, err := os.ReadFile(filepath.Join(dir, "added.json")); err == nil {
			json.Unmarshal(raw, &h.Info)
		}
		out = append(out, h)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Info.Added != out[j].Info.Added {
			return out[i].Info.Added > out[j].Info.Added
		}
		return out[i].Seal < out[j].Seal
	})
	return out
}

// findData picks the data capsule a manifest's entry means among those the
// host holds, and checks it as a program is checked: sealed by a key the
// host trusts, not revoked, within its conditions. With a seal it is that
// one; with a signer alone, the one of that name this key sealed that the
// host was given last.
func findData(ref DataRef, trusted trustSet, now time.Time) (heldData, sealedCapsule, error) {
	var found *heldData
	others := 0
	for _, h := range listData() {
		if h.Name != ref.Name {
			continue
		}
		if (ref.Seal != "" && h.Seal != ref.Seal) || (ref.Signer != "" && h.Signer != ref.Signer) {
			others++
			continue
		}
		found = &h
		break
	}
	if found == nil {
		which := ref.Seal
		if which == "" {
			which = "sealed by " + ref.Signer
		} else if ref.Signer != "" {
			which += " sealed by " + ref.Signer
		}
		if others > 0 {
			return heldData{}, sealedCapsule{}, fmt.Errorf("data %s: this host holds data of that name, but not the one asked for (%s); see `capsule data ls`", ref.Name, which)
		}
		return heldData{}, sealedCapsule{}, fmt.Errorf("data %s: not on this host (%s); give it to the host with `capsule data add`", ref.Name, which)
	}
	sc, err := openCapsule(found.Dir, trusted)
	if err != nil {
		return *found, sc, fmt.Errorf("data %s: %w", ref.Name, err)
	}
	if sc.Manifest.Kind != "data" || sc.Seal.Encrypted {
		return *found, sc, fmt.Errorf("data %s: what this host holds under that seal is not a data capsule", ref.Name)
	}
	if err := checkPolicy(found.Dir, sc, trusted, now); err != nil {
		return *found, sc, fmt.Errorf("data %s: %w", ref.Name, err)
	}
	return *found, sc, nil
}

// dataLine is how a run's record names one data capsule it ran with.
func dataLine(h heldData) string { return h.Name + " " + h.Seal }

var errNotData = errors.New(`this capsule is not of kind "data": a program is run from its folder, not added to the host`)
