package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const dataUsage = `usage: capsule data add [-trust <pub>] <dir>   give this host a sealed data capsule: check it and keep its files
       capsule data ls [-json]                  the data capsules this host holds
       capsule data rm <seal or name>           forget one; ` + "`capsule prune`" + ` then removes its files`

func cmdData(args []string) error {
	if len(args) == 0 {
		return errors.New(dataUsage)
	}
	switch args[0] {
	case "add":
		return dataAdd(args[1:])
	case "ls":
		return dataList(args[1:])
	case "rm":
		return dataRemove(args[1:])
	}
	return errors.New(dataUsage)
}

// dataStored is where the store keeps the files of a data capsule.
func dataStored(store, rootfs string) string {
	return filepath.Join(store, strings.Replace(rootfs, ":", "-", 1))
}

// dataAdd is `capsule data add`.
func dataAdd(args []string) error {
	fl := flag.NewFlagSet("data add", flag.ExitOnError)
	var trust trustFlag
	fl.Var(&trust, "trust", "extra trusted public key file")
	fl.Parse(args)
	if fl.NArg() != 1 {
		return errors.New(dataUsage)
	}
	keys, err := loadTrust(trust)
	if err != nil {
		return err
	}
	sc, bytes, files, err := takeData(fl.Arg(0), keys)
	if err != nil {
		return fmt.Errorf("refusing to add: %w", err)
	}
	fmt.Printf("added %s  %s\n", sc.Manifest.Name, sc.ID)
	fmt.Printf("  %s in %d files, sealed by %s\n", sizeText(bytes), files, keyID(sc.Seal.PublicKey))
	fmt.Println("  this host now has its own copy: the folder it was added from is no longer needed here")
	return nil
}

// takeData checks a sealed data capsule and takes it in: its files into the
// store, where every program that names it is given the same copy, and its
// manifest, seal and approvals into a record. The folder it came from is
// not needed afterwards. A refusal is put in the host's record.
func takeData(dir string, keys trustSet) (sc sealedCapsule, bytes, files int64, err error) {
	sc, err = openCapsule(dir, keys)
	if err != nil {
		appendLog(logEntry{Event: "refused", Detail: dir + ": " + err.Error()})
		return sc, 0, 0, err
	}
	entry := logEntry{Capsule: sc.Manifest.Name, Seal: sc.ID, Rootfs: sc.Seal.Rootfs}
	refuse := func(err error) (sealedCapsule, int64, int64, error) {
		e := entry
		e.Event, e.Detail = "refused", "data add: "+err.Error()
		appendLog(e)
		return sc, 0, 0, err
	}
	if sc.Manifest.Kind != "data" {
		return refuse(errNotData)
	}
	if sc.Seal.Encrypted {
		return refuse(errors.New("a data capsule is not encrypted"))
	}
	if isRevoked(sc.ID, keys) {
		return refuse(errors.New("this seal has been revoked"))
	}
	store, _ := hostPaths()
	lock, err := lockStore(store, syscall.LOCK_SH)
	if err != nil {
		return sc, 0, 0, err
	}
	defer lock.Close()
	needVerity, err := hostRequires("verity")
	if err != nil {
		return refuse(err)
	}
	if needVerity && !verityWorks(store) {
		_, how := guardState(store)
		return refuse(errors.New("this host runs only from files the kernel guards (require: verity), and its store cannot put data under fs-verity: " + how))
	}
	bytes, files = treeNeeds(filepath.Join(dir, "rootfs"))
	stored, err := importRootfs(dir, sc, store)
	if err != nil {
		return refuse(err)
	}
	if needVerity && !guarded(stored, sc.Seal.Rootfs) {
		return refuse(errors.New("this host runs only from files the kernel guards (require: verity), and these could not be put under fs-verity"))
	}
	// The record: what the host needs to check this capsule again at every
	// start, without the folder it came from.
	rec := dataRecordDir(sc.ID)
	tmp := rec + ".new"
	os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return sc, 0, 0, err
	}
	defer os.RemoveAll(tmp)
	for _, name := range []string{"capsule.json", "capsule.seal", "capsule.approvals"} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if errors.Is(err, os.ErrNotExist) && name == "capsule.approvals" {
			continue
		} else if err != nil {
			return sc, 0, 0, err
		}
		if err := os.WriteFile(filepath.Join(tmp, name), raw, 0o600); err != nil {
			return sc, 0, 0, err
		}
	}
	info := dataInfo{Added: time.Now().Unix(), Bytes: bytes, Files: files}
	if raw, err := os.ReadFile(filepath.Join(rec, "added.json")); err == nil {
		// Given again, as when approvals were added to it: it keeps its place among the others.
		var was dataInfo
		if json.Unmarshal(raw, &was) == nil && was.Added != 0 {
			info.Added = was.Added
		}
	}
	raw, _ := json.Marshal(info)
	if err := os.WriteFile(filepath.Join(tmp, "added.json"), raw, 0o600); err != nil {
		return sc, 0, 0, err
	}
	os.RemoveAll(rec)
	if err := os.Rename(tmp, rec); err != nil {
		return sc, 0, 0, err
	}
	syncDir(dataHome())
	return sc, bytes, files, nil
}

// fetchData gives the host the data a capsule names, from the fleet's
// ledger, where the host does not hold it yet. It is for a capsule the host
// starts by itself, for an order or a tissue: nobody is there to run
// `capsule data add`. Named by seal, data is fetched once. Named by signer
// alone, the release that is current in the ledger is taken when the host
// does not hold it, so that a newer model reaches a host at its next start.
// Without a ledger it does nothing, and the start says what is missing.
func fetchData(dir string, trusted trustSet) error {
	m, _, err := loadManifest(dir)
	if err != nil || len(m.Data) == 0 {
		return nil
	}
	l, _, err := blobs()
	if err != nil {
		return nil
	}
	held := listData()
	for _, ref := range m.Data {
		want := ref.Seal
		if want == "" {
			r, err := pickRelease(l, ref.Name, trusted, "")
			if err != nil || keyID(r.Signer) != ref.Signer {
				continue // nothing newer on offer from that signer: what the host holds, if anything, stands
			}
			want = r.Seal
		}
		have := false
		for _, h := range held {
			have = have || (h.Name == ref.Name && h.Seal == want)
		}
		if have {
			continue
		}
		tmp := filepath.Join(dataDir(), "data-fetch", ref.Name)
		removeTree(tmp)
		if _, err := fetchRelease(ref.Name, tmp, trusted, want); err != nil {
			removeTree(tmp)
			return fmt.Errorf("data %s: %w", ref.Name, err)
		}
		_, _, _, err := takeData(tmp, trusted)
		removeTree(tmp)
		if err != nil {
			return fmt.Errorf("data %s: %w", ref.Name, err)
		}
		appendLog(logEntry{Event: "data", Capsule: ref.Name, Seal: want, Detail: "fetched for " + m.Name})
	}
	return nil
}

func dataList(args []string) error {
	fl := flag.NewFlagSet("data ls", flag.ExitOnError)
	asJSON := fl.Bool("json", false, "as JSON")
	fl.Parse(args)
	held := listData()
	if *asJSON {
		type row struct {
			Name   string `json:"name"`
			Seal   string `json:"seal"`
			Signer string `json:"signer"`
			Rootfs string `json:"rootfs"`
			Bytes  int64  `json:"bytes"`
			Files  int64  `json:"files"`
			Added  string `json:"added"`
		}
		rows := []row{}
		for _, h := range held {
			rows = append(rows, row{h.Name, h.Seal, h.Signer, h.Rootfs, h.Info.Bytes, h.Info.Files, time.Unix(h.Info.Added, 0).UTC().Format(time.RFC3339)})
		}
		raw, _ := json.MarshalIndent(rows, "", "  ")
		fmt.Println(string(raw))
		return nil
	}
	if len(held) == 0 {
		fmt.Println("this host holds no data capsules")
		return nil
	}
	for _, h := range held {
		fmt.Printf("%-20s %8s  added %s  %s  signer %s\n", h.Name, sizeText(h.Info.Bytes), time.Unix(h.Info.Added, 0).UTC().Format("2006-01-02 15:04"), h.Seal, h.Signer)
	}
	return nil
}

// dataRemove forgets a data capsule. Its files stay in the store until
// `capsule prune`, which leaves them while anything runs with them.
func dataRemove(args []string) error {
	if len(args) != 1 {
		return errors.New(dataUsage)
	}
	var match []heldData
	for _, h := range listData() {
		if h.Seal == args[0] || h.Name == args[0] {
			match = append(match, h)
		}
	}
	switch {
	case len(match) == 0:
		return fmt.Errorf("this host holds no data capsule with the seal or name %s", args[0])
	case len(match) > 1:
		var seals []string
		for _, h := range match {
			seals = append(seals, h.Seal)
		}
		return fmt.Errorf("this host holds %d data capsules named %s; say which by its seal:\n  %s", len(match), args[0], strings.Join(seals, "\n  "))
	}
	if err := os.RemoveAll(match[0].Dir); err != nil {
		return err
	}
	syncDir(dataHome())
	fmt.Printf("forgot %s  %s; `capsule prune` removes its files once nothing runs with them\n", match[0].Name, match[0].Seal)
	return nil
}

// mountData turns the data a manifest names into mounts. Each data capsule
// is checked as a program is, its files in the store are checked against its
// seal, and a mark is held on them for as long as the run lasts, so that
// `capsule prune` leaves them alone. The marks are closed by the caller.
func mountData(m Manifest, store string, trusted trustSet, now time.Time, needVerity bool) (mounts []volumeMount, lines []string, marks []*os.File, err error) {
	fail := func(err error) ([]volumeMount, []string, []*os.File, error) {
		for _, f := range marks {
			f.Close()
		}
		return nil, nil, nil, err
	}
	for _, ref := range m.Data {
		h, _, err := findData(ref, trusted, now)
		if err != nil {
			return fail(err)
		}
		dst := dataStored(store, h.Rootfs)
		mark, err := os.OpenFile(dst+".use", os.O_RDWR|os.O_CREATE, 0o600)
		if err != nil {
			return fail(err)
		}
		marks = append(marks, mark)
		if err := syscall.Flock(int(mark.Fd()), syscall.LOCK_SH); err != nil {
			return fail(err)
		}
		if _, err := os.Stat(dst); err != nil {
			return fail(fmt.Errorf("data %s: its files are no longer in this host's store; give it to the host again with `capsule data add`", ref.Name))
		}
		if !storedSound(store, dst, h.Rootfs) {
			return fail(fmt.Errorf("data %s: its files on this host are not what was sealed; give it to the host again with `capsule data add`", ref.Name))
		}
		if needVerity && !guarded(dst, h.Rootfs) {
			return fail(fmt.Errorf("data %s: this host runs only from files the kernel guards (require: verity), and these are not", ref.Name))
		}
		mounts = append(mounts, volumeMount{Source: dst, Path: ref.Path, ReadOnly: true})
		lines = append(lines, dataLine(h))
	}
	return mounts, lines, marks, nil
}

// dataKept is what `capsule prune` must leave in the store: the files of
// every data capsule the host holds, and of any that a run still has mounted.
func dataKept(store string) map[string]bool {
	kept := map[string]bool{}
	for _, h := range listData() {
		kept[dataStored(store, h.Rootfs)] = true
	}
	marks, _ := filepath.Glob(filepath.Join(store, "*.use"))
	for _, mark := range marks {
		f, err := os.OpenFile(mark, os.O_RDWR, 0)
		if err != nil {
			continue
		}
		if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
			kept[strings.TrimSuffix(mark, ".use")] = true // a run holds it
		} else if !kept[strings.TrimSuffix(mark, ".use")] {
			os.Remove(mark)
		}
		f.Close()
	}
	return kept
}
