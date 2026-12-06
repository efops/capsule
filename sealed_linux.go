package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// An encrypted capsule has to be decrypted somewhere before it can run.
// Doing that into memory on every start keeps the plaintext off the disk,
// but costs the capsule's full size in RAM for as long as it runs, and the
// work of decrypting each time. With root there is a better place: a small
// filesystem of its own, encrypted with a key derived from the host secret.
// The capsule is decrypted into it once; on disk there is only ciphertext;
// and later starts, and every replica, share the one copy.

// openSealedStore mounts the encrypted store for one sealed rootfs, creating
// it if needed, and returns the directory to import into and a function to
// call when this run is over. encSize is the size of the capsule's
// rootfs.enc, from which the store's capacity is chosen.
func openSealedStore(rootfsHash string, encSize int64) (string, func(), error) {
	home := filepath.Join(dataDir(), "sealed")
	return openSealedStoreAt(home, home, rootfsHash, encSize)
}

// openSealedStoreAt keeps the store's image in home and mounts it under mounts.
func openSealedStoreAt(home, mounts, rootfsHash string, encSize int64) (string, func(), error) {
	return openStoreImage(home, mounts, rootfsHash, max(encSize*3+128<<20, 256<<20), 0, false)
}

// A capsule that is not encrypted needs no such store, except on a host
// whose filesystem cannot do fs-verity and whose operator wants the kernel
// to guard what runs (capsule guard on). There its files go into a
// filesystem of their own as well: ext4, which can, and not encrypted.

// openGuardedStore mounts the fs-verity store for one rootfs, creating it if
// needed, with room for a tree of the given size and number of files.
func openGuardedStore(rootfsHash string, bytes, files int64) (string, func(), error) {
	home := filepath.Join(dataDir(), "guarded")
	return openGuardedStoreAt(home, home, rootfsHash, bytes, files)
}

func openGuardedStoreAt(home, mounts, rootfsHash string, bytes, files int64) (string, func(), error) {
	// Room for the files, each one's Merkle tree, the folders and the journal.
	return openStoreImage(home, mounts, rootfsHash, max(bytes+bytes/4+int64(files)*4096+96<<20, 160<<20), files+files/4+1024, true)
}

// openStoreImage is both of them: plain says the store is for fs-verity and
// holds nothing secret; otherwise it is encrypted with a key of this host's.
func openStoreImage(home, mounts, rootfsHash string, size, inodes int64, plain bool) (string, func(), error) {
	mkfs, err := findTool("mkfs.ext4")
	if err != nil {
		return "", nil, errors.New("mkfs.ext4 (package e2fsprogs) is not installed")
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return "", nil, err
	}
	name := strings.TrimPrefix(rootfsHash, "sha256:")
	image, mount := filepath.Join(home, name+".img"), filepath.Join(mounts, name)
	lock, err := os.OpenFile(filepath.Join(home, name+".lock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return "", nil, err
	}
	fail := func(err error) (string, func(), error) {
		lock.Close()
		return "", nil, err
	}
	// One run at a time sets the store up; every run then holds it shared.
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return fail(err)
	}
	if !isMountpoint(mount) {
		var key []byte
		if !plain {
			seed, err := hostDerive("capsule-sealed-store-v1\x00" + name)
			if err != nil {
				return fail(err)
			}
			key = derive(seed, "capsule-sealed-store-key-v1", 64)
		}
		if _, err := os.Stat(image); os.IsNotExist(err) {
			f, err := os.OpenFile(image+".new", os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o600)
			if err != nil {
				return fail(err)
			}
			err = f.Truncate(size) // sparse: it takes disk space only as it fills
			f.Close()
			if err != nil {
				return fail(err)
			}
			if err := formatImage(mkfs, image+".new", key, true, inodes); err != nil {
				os.Remove(image + ".new")
				return fail(err)
			}
			if err := os.Rename(image+".new", image); err != nil {
				return fail(err)
			}
		}
		if err := os.MkdirAll(mount, 0o700); err != nil {
			return fail(err)
		}
		whole, unmount, err := mountImage(image, mount, key)
		if err != nil {
			return fail(fmt.Errorf("mounting the capsule's store: %w", err))
		}
		data := filepath.Join(mount, "data")
		fresh := os.Mkdir(data, 0o755) == nil
		if plain {
			if !verityWorks(mount) {
				unmount()
				os.Remove(image) // made by a kernel or an mkfs that could not; the next try starts over
				return fail(errors.New("this kernel's ext4 does not do fs-verity"))
			}
		} else if !whole {
			if err := encryptDirectory(mount, data, fresh, key); err != nil {
				unmount()
				return fail(fmt.Errorf("encrypting the store: %w", err))
			}
		}
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_SH); err != nil {
		return fail(err)
	}
	release := func() {
		// If no other run is using it, take the key away again by unmounting.
		if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
			if unix.Unmount(mount, 0) != nil {
				unix.Unmount(mount, unix.MNT_DETACH)
			}
			closeWhole(image)
		}
		lock.Close()
	}
	return filepath.Join(mount, "data"), release, nil
}

func isMountpoint(dir string) bool {
	var here, parent unix.Stat_t
	return unix.Stat(dir, &here) == nil && unix.Stat(filepath.Dir(dir), &parent) == nil && here.Dev != parent.Dev
}

// pruneSealed removes the stores of single capsules that no run is using,
// the encrypted ones and the ones kept for fs-verity. They are made again
// from the capsule when it is next run.
func pruneSealed() int {
	removed := 0
	for _, kind := range []string{"sealed", "guarded"} {
		home := filepath.Join(dataDir(), kind)
		removed += pruneImages(home, home)
	}
	// And what the helper keeps for users without root.
	users, _ := os.ReadDir(helperHome)
	for _, u := range users {
		removed += pruneUserImages(u.Name())
	}
	return removed
}

// pruneUserImages removes the stores the helper keeps for one user that no run of theirs is using.
func pruneUserImages(uid string) int {
	removed := 0
	for _, kind := range []string{"sealed", "guarded"} {
		removed += pruneImages(filepath.Join(helperHome, uid, kind), filepath.Join(helperMounts, uid, kind))
	}
	return removed
}

// pruneImages removes the stores in home, mounted under mounts, that nothing holds.
func pruneImages(home, mounts string) int {
	locks, _ := filepath.Glob(filepath.Join(home, "*.lock"))
	removed := 0
	for _, path := range locks {
		lock, err := os.OpenFile(path, os.O_RDWR, 0)
		if err != nil {
			continue
		}
		if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
			base := strings.TrimSuffix(path, ".lock")
			mount := filepath.Join(mounts, filepath.Base(base))
			unix.Unmount(mount, unix.MNT_DETACH)
			closeWhole(base + ".img")
			os.Remove(mount)
			os.Remove(base + ".img")
			os.Remove(path)
			removed++
		}
		lock.Close()
	}
	os.Remove(home) // only if empty
	return removed
}
