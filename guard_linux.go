package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// A stored rootfs is checked against its seal when it is imported, and that
// is capsule's own doing: between one check and the next the files are
// ordinary files. fs-verity makes the kernel take the job over. Each file
// gets a Merkle tree over its contents, kept by the filesystem; from then on
// the kernel checks every block it reads from the file against the tree, and
// refuses to open the file for writing, to truncate it or to map it
// writable, whoever asks. A block changed underneath the filesystem is an
// I/O error to the program that reads it, never data.
//
// What it gives capsule:
//
//   - the bytes that were hashed against the seal are the bytes that run,
//     and that is the kernel's guarantee, not a habit of the store's;
//   - a start no longer trusts modification times: the kernel names each
//     file's digest (the root of its tree), and those are what is compared;
//   - nothing has to be read again once a day to catch a disk going bad,
//     because a bad block cannot be read at all.
//
// What it does not: fs-verity guards a file's contents, not the directory
// it is in. A file can still be taken away and another put in its place by
// whoever may write to the store, which is root, or the user whose store it
// is. That changes the digests, so the next start sees it and checks
// everything from the beginning; a capsule that is already running has the
// new file. Root on a host can do as it likes with what the host runs, with
// or without this.

const (
	fsIocEnableVerity  = 0x40806685 // FS_IOC_ENABLE_VERITY
	fsIocMeasureVerity = 0xc0046686 // FS_IOC_MEASURE_VERITY
	verityHashSHA256   = 1
)

// fsverityEnableArg is struct fsverity_enable_arg.
type fsverityEnableArg struct {
	Version       uint32
	HashAlgorithm uint32
	BlockSize     uint32
	SaltSize      uint32
	SaltPtr       uint64
	SigSize       uint32
	Reserved1     uint32
	SigPtr        uint64
	Reserved2     [11]uint64
}

// errNoVerity means the filesystem (or the kernel) does not do fs-verity.
var errNoVerity = errors.New("the filesystem does not do fs-verity")

func noVerity(e syscall.Errno) bool {
	return e == unix.ENOTTY || e == unix.EOPNOTSUPP || e == unix.ENOSYS || e == unix.ENOPKG
}

// enableVerity turns fs-verity on for one file. A file that already has it
// is left as it is.
func enableVerity(path string) error {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	// A tree of 4096-byte blocks where that can be had. Kernels before 6.3
	// want the tree's blocks to be the size of a page, which on some arm64
	// machines is larger, and no kernel takes blocks larger than the
	// filesystem's own, which on a small ext4 are 1024 bytes.
	sizes := []uint32{4096}
	if page := uint32(os.Getpagesize()); page != 4096 {
		sizes = append(sizes, page)
	}
	var st unix.Statfs_t
	if unix.Fstatfs(int(f.Fd()), &st) == nil && st.Bsize >= 1024 && st.Bsize < 4096 {
		sizes = append(sizes, uint32(st.Bsize))
	}
	var last syscall.Errno
	for _, size := range sizes {
		arg := fsverityEnableArg{Version: 1, HashAlgorithm: verityHashSHA256, BlockSize: size}
		var e syscall.Errno
		// EBUSY is another start doing the same to this file at this moment.
		for try := 0; try < 600; try++ {
			if _, _, e = unix.Syscall(unix.SYS_IOCTL, f.Fd(), fsIocEnableVerity, uintptr(unsafe.Pointer(&arg))); e != unix.EBUSY && e != unix.EINTR {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		switch {
		case e == 0 || e == unix.EEXIST:
			return nil
		case noVerity(e):
			return errNoVerity
		}
		last = e
		if e != unix.EINVAL {
			break
		}
	}
	return fmt.Errorf("fs-verity on %s: %w", filepath.Base(path), last)
}

// measureVerity asks the kernel for a file's fs-verity digest. A file
// without fs-verity has none, which is an error.
func measureVerity(path string) (string, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return "", err
	}
	defer f.Close()
	// struct fsverity_digest: two 16-bit numbers, then room for the digest.
	buf := make([]byte, 4+64)
	*(*uint16)(unsafe.Pointer(&buf[2])) = 64
	if _, _, e := unix.Syscall(unix.SYS_IOCTL, f.Fd(), fsIocMeasureVerity, uintptr(unsafe.Pointer(&buf[0]))); e != 0 {
		if noVerity(e) {
			return "", errNoVerity
		}
		return "", e
	}
	alg, size := *(*uint16)(unsafe.Pointer(&buf[0])), *(*uint16)(unsafe.Pointer(&buf[2]))
	if size > 64 {
		return "", errors.New("fs-verity gave a digest longer than any it has")
	}
	return fmt.Sprintf("%d:%x", alg, buf[4:4+size]), nil
}

// verityWorks reports whether files in dir can be given fs-verity, by doing
// it to one made for the purpose.
func verityWorks(dir string) bool {
	if os.MkdirAll(dir, 0o700) != nil {
		return false
	}
	f, err := os.CreateTemp(dir, ".verity-")
	if err != nil {
		return false
	}
	name := f.Name()
	f.WriteString("capsule\n")
	f.Close()
	defer os.Remove(name)
	if enableVerity(name) != nil {
		return false
	}
	_, err = measureVerity(name)
	return err == nil
}

// guardTree turns fs-verity on for every regular file in a tree. It reports
// false, without an error, where the filesystem cannot.
func guardTree(root string) (bool, error) {
	if !verityWorks(filepath.Dir(root)) {
		return false, nil
	}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		return enableVerity(p)
	})
	if errors.Is(err, errNoVerity) {
		return false, nil
	}
	return err == nil, err
}

// guardPrint summarises a tree by what the kernel vouches for: every path,
// type and mode, and for each file the digest fs-verity holds for it. No
// file's contents are read. A file without fs-verity makes it an error.
func guardPrint(root string) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		mode := info.Mode()
		if mode&fs.ModeSymlink != 0 {
			mode = fs.ModeSymlink
		}
		fmt.Fprintf(h, "%q %o ", filepath.ToSlash(rel), uint32(mode&(fs.ModeType|permBits)))
		switch {
		case mode.IsDir():
		case mode&fs.ModeSymlink != 0:
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			fmt.Fprintf(h, "%q", target)
		case mode.IsRegular():
			sum, err := measureVerity(p)
			if err != nil {
				return err
			}
			h.Write([]byte(sum))
		default:
			return fmt.Errorf("%s: not a file, a link or a folder", rel)
		}
		h.Write([]byte{'\n'})
		return nil
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// The record of a guarded rootfs is the seal's hash and the tree's guard
// print, written once everything had been read through fs-verity and found
// to be what was sealed. It does not grow old: what it names cannot change
// without the print changing.

func guardRecord(dst string) string { return dst + ".guard" }

func rememberGuard(dst, want, print string) {
	tmp := guardRecord(dst) + ".new"
	if os.WriteFile(tmp, []byte(want+" "+print+"\n"), 0o600) == nil {
		os.Rename(tmp, guardRecord(dst))
	}
}

// guarded reports whether a stored rootfs is under fs-verity and still the
// tree that was checked against this seal.
func guarded(dst, want string) bool {
	raw, err := os.ReadFile(guardRecord(dst))
	if err != nil {
		return false
	}
	fields := strings.Fields(string(raw))
	if len(fields) != 2 || fields[0] != want {
		return false
	}
	print, err := guardPrint(dst)
	return err == nil && print == fields[1]
}

// tryGuard is guardTree for a start: a tree that could not be put under
// fs-verity, on a filesystem that does it, is said so and run as it would be
// on one that does not. A host that requires fs-verity refuses it later.
func tryGuard(root string) bool {
	held, err := guardTree(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "capsule: the stored files could not be put under fs-verity:", err)
		return false
	}
	return held
}

// guardAndCheck puts a tree under fs-verity and then reads all of it against
// the seal: in that order, so that what was read is what is held. It reports
// whether the tree is now guarded, and whether it is what was sealed.
func guardAndCheck(root, want string) (isGuarded, sound bool, err error) {
	isGuarded = tryGuard(root)
	got, err := hashRootfs(root)
	if err != nil {
		return isGuarded, false, err
	}
	return isGuarded, got == want, nil
}

// ---- where the filesystem cannot ----

// guardMode is what `capsule guard on` left for this host: "image" where a
// capsule's files are to be kept in a filesystem of their own, because the
// store's cannot do fs-verity. A user without a setting follows the host's.
func guardMode() string {
	for _, file := range []string{filepath.Join(configDir(), "guard"), "/etc/capsule/guard"} {
		if raw, err := os.ReadFile(file); err == nil {
			return strings.TrimSpace(string(raw))
		}
	}
	return ""
}

// treeNeeds is what a filesystem must hold to take a copy of a tree.
func treeNeeds(root string) (bytes, files int64) {
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		files++
		if info, err := d.Info(); err == nil && info.Mode().IsRegular() {
			bytes += (info.Size() + 4095) &^ 4095
		}
		return nil
	})
	return
}

// ext4Verifies finds out whether this kernel's ext4 does fs-verity, the way
// ext4Encrypts does for encryption: by trying it.
func ext4Verifies(mkfs string) bool {
	if _, err := os.Stat("/sys/fs/ext4"); err != nil {
		exec.Command("modprobe", "ext4").Run()
	}
	if _, err := os.Stat("/sys/fs/ext4/features/verity"); err != nil {
		return false
	}
	dir, err := os.MkdirTemp("", "capsule-probe-")
	if err != nil {
		return false
	}
	defer os.RemoveAll(dir)
	image, mount := filepath.Join(dir, "probe.img"), filepath.Join(dir, "mnt")
	f, err := os.OpenFile(image, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return false
	}
	err = f.Truncate(16 << 20)
	f.Close()
	if err != nil || os.Mkdir(mount, 0o700) != nil || exec.Command(mkfs, "-q", "-F", "-b", "4096", "-O", "verity", image).Run() != nil {
		return false
	}
	_, unmount, err := mountImage(image, mount, nil)
	if err != nil {
		return false
	}
	defer unmount()
	return verityWorks(mount)
}

// ---- capsule guard ----

// storeFilesystem names the filesystem a directory is on, and the device it is made on.
func storeFilesystem(dir string) (kind, device string) {
	for {
		if _, err := os.Stat(dir); err == nil || dir == "/" {
			break
		}
		dir = filepath.Dir(dir)
	}
	var st unix.Stat_t
	if unix.Stat(dir, &st) != nil {
		return "", ""
	}
	want := fmt.Sprintf("%d:%d", unix.Major(uint64(st.Dev)), unix.Minor(uint64(st.Dev)))
	raw, _ := os.ReadFile("/proc/self/mountinfo")
	best := -1
	for _, line := range strings.Split(string(raw), "\n") {
		// 36 35 98:0 /mnt1 /mnt2 rw,noatime master:1 - ext3 /dev/root rw,errors=continue
		before, after, ok := strings.Cut(line, " - ")
		head, tail := strings.Fields(before), strings.Fields(after)
		if !ok || len(head) < 5 || len(tail) < 2 {
			continue
		}
		point := head[4]
		within := dir == point || strings.HasPrefix(dir, strings.TrimSuffix(point, "/")+"/")
		// btrfs gives each subvolume a device number of its own, so the mount is found by path there.
		if (head[2] == want || within) && len(point) > best && within {
			best, kind, device = len(point), tail[0], tail[1]
		}
	}
	return kind, device
}

// guardState says, for the usage text and for refusals, how this host's store stands.
func guardState(store string) (isGuarded bool, how string) {
	kind, device := storeFilesystem(store)
	if kind == "" {
		kind = "its filesystem"
	}
	if verityWorks(store) {
		return true, "the kernel guards every stored file (fs-verity on " + kind + ")"
	}
	if guardMode() == "image" {
		return true, "the kernel guards every stored file, each capsule in an ext4 filesystem of its own, as the store's (" + kind + ") has no fs-verity"
	}
	switch kind {
	case "ext4":
		return false, "the store is on ext4 without the verity feature (" + device + "): `sudo capsule guard on` turns it on"
	case "tmpfs":
		return false, "the store is in memory, where there is no fs-verity"
	}
	return false, "the store is on " + kind + ", which has no fs-verity: `sudo capsule guard on` keeps each capsule in a filesystem of its own that has"
}

// cmdGuard reports whether the kernel guards what this host stores, and
// turns that on.
func cmdGuard(args []string) error {
	store, _ := hostPaths()
	switch {
	case len(args) == 0:
		return guardReport(store)
	case len(args) == 1 && args[0] == "on":
		return guardOn(store)
	case len(args) == 1 && args[0] == "off":
		if err := os.Remove(filepath.Join(configDir(), "guard")); err != nil && !os.IsNotExist(err) {
			return err
		}
		fmt.Println("capsules will be stored as plain folders again. Files already under fs-verity stay under it: it cannot be taken off a file, only the file removed (capsule prune).")
		return nil
	}
	return errors.New("usage: capsule guard [on|off]")
}

func guardReport(store string) error {
	isGuarded, how := guardState(store)
	if isGuarded {
		fmt.Println("guarded:", how)
	} else {
		fmt.Println("not guarded:", how)
	}
	if required, err := hostRequires("verity"); err != nil {
		return err
	} else if required {
		fmt.Println("required: this host refuses to run a capsule the kernel does not guard")
	}
	lock, err := lockStore(store, syscall.LOCK_SH)
	if err != nil {
		return err
	}
	defer lock.Close()
	total, held := 0, 0
	entries, _ := os.ReadDir(store)
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "sha256-") {
			continue
		}
		total++
		if guarded(filepath.Join(store, e.Name()), strings.Replace(e.Name(), "-", ":", 1)) {
			held++
		}
	}
	images := 0
	for _, home := range []string{"guarded", "sealed"} {
		found, _ := filepath.Glob(filepath.Join(dataDir(), home, "*.img"))
		images += len(found)
	}
	fmt.Printf("stored: %d of %d capsules in the store are under fs-verity", held, total)
	if images > 0 {
		fmt.Printf("; %d more are kept in filesystems of their own, which are looked at when they are next run", images)
	}
	fmt.Println()
	return nil
}

func guardOn(store string) error {
	if err := os.MkdirAll(store, 0o700); err != nil {
		return err
	}
	kind, device := storeFilesystem(store)
	tried := false
	if !verityWorks(store) && kind == "ext4" && os.Geteuid() == 0 && realRoot() {
		tried = true
		tune2fs, err := findTool("tune2fs")
		if err != nil {
			return errors.New("turning the verity feature on needs tune2fs (package e2fsprogs)")
		}
		fmt.Printf("turning on the verity feature of the ext4 filesystem on %s (tune2fs -O verity)\n", device)
		if out, err := exec.Command(tune2fs, "-O", "verity", device).CombinedOutput(); err != nil {
			fmt.Printf("that did not work (%v: %s)\n", err, strings.TrimSpace(string(out)))
		}
	}
	if verityWorks(store) {
		os.Remove(filepath.Join(configDir(), "guard")) // no filesystems of their own are needed here
		lock, err := lockStore(store, syscall.LOCK_EX)
		if err != nil {
			return err
		}
		defer lock.Close()
		done, bad := 0, 0
		entries, _ := os.ReadDir(store)
		for _, e := range entries {
			if !e.IsDir() || !strings.HasPrefix(e.Name(), "sha256-") {
				continue
			}
			dst, want := filepath.Join(store, e.Name()), strings.Replace(e.Name(), "-", ":", 1)
			if guarded(dst, want) {
				done++
				continue
			}
			isGuarded, sound, err := guardAndCheck(dst, want)
			switch {
			case err == nil && isGuarded && sound:
				if print, err := guardPrint(dst); err == nil {
					rememberGuard(dst, want, print)
					done++
				}
			case err == nil && !sound:
				bad++ // the next run of it imports it again
			}
		}
		fmt.Printf("guarded: the kernel guards every stored file (fs-verity on %s); %d stored capsules are under it now", kind, done)
		if bad > 0 {
			fmt.Printf(", and %d were not what was sealed and will be imported again", bad)
		}
		fmt.Println()
		return nil
	}
	// A filesystem that cannot: each capsule gets one of its own that can.
	mkfs, err := findTool("mkfs.ext4")
	if err != nil {
		return fmt.Errorf("the store is on %s, which has no fs-verity, and keeping each capsule in a filesystem of its own needs mkfs.ext4 (package e2fsprogs)", kind)
	}
	if os.Geteuid() == 0 && realRoot() {
		if !ext4Verifies(mkfs) {
			return fmt.Errorf("the store is on %s, which has no fs-verity, and this kernel's ext4 does not do it either", kind)
		}
	} else if !helperAnswers() {
		if kind == "ext4" {
			return fmt.Errorf("your store is on ext4 without the verity feature (%s): `sudo capsule guard on` turns it on for the whole filesystem", device)
		}
		return fmt.Errorf("your store is on %s, which has no fs-verity. As a member of the capsule group, capsule keeps each of your capsules in a filesystem of its own that has (see `capsule host`)", kind)
	}
	if err := os.MkdirAll(configDir(), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(configDir(), "guard"), []byte("image\n"), 0o644); err != nil {
		return err
	}
	why := "which has no fs-verity"
	if kind == "ext4" && tried {
		why = "where turning the verity feature on did not give fs-verity"
	} else if kind == "ext4" {
		why = "without the verity feature (`sudo capsule guard on` turns it on for the whole filesystem, which is better: the files of all capsules are then stored once)"
	}
	fmt.Printf("guarded: the store is on %s, %s, so from now on each capsule's files are kept in an ext4 filesystem of their own, under fs-verity. A capsule that is running goes on as it is until it is started again.\n", kind, why)
	return nil
}
