package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// A volume with a size is its own small ext4 filesystem in a file. That
// gives it a hard size limit, lets it be encrypted with the filesystem's own
// encryption, and lets it be frozen for a consistent snapshot. It needs root:
// attaching a file as a disk is not something an ordinary user may do.

const (
	loFlagsAutoclear = 4          // detach the loop device when its last user goes away
	fiFreeze         = 0xc0045877 // FIFREEZE
	fiThaw           = 0xc0045878 // FITHAW
)

// openImageVolume makes sure the volume's filesystem exists, mounts it at
// dir, and returns the directory inside it to give the capsule, plus a
// function that unmounts it. If encrypt is set, everything the capsule
// writes there is encrypted with a key derived from the host secret.
func openImageVolume(image, dir, size string, encrypt bool) (string, func(), error) {
	want, err := parseSizeText(size)
	if err != nil {
		return "", nil, err
	}
	if _, err := os.Stat(image); os.IsNotExist(err) {
		mkfs, err := findTool("mkfs.ext4")
		if err != nil {
			return "", nil, errors.New("a volume with a size needs mkfs.ext4 (package e2fsprogs) on this host")
		}
		f, err := os.OpenFile(image+".new", os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o600)
		if err != nil {
			return "", nil, err
		}
		err = f.Truncate(want) // sparse: it takes disk space only as it fills
		f.Close()
		if err != nil {
			return "", nil, err
		}
		var raw []byte
		if encrypt {
			if err := newVolumeKey(image + ".keys"); err != nil {
				os.Remove(image + ".new")
				return "", nil, err
			}
			if raw, err = volumeKey(image + ".keys"); err != nil {
				os.Remove(image + ".new")
				return "", nil, err
			}
		}
		if err := formatImage(mkfs, image+".new", raw, false, 0); err != nil {
			os.Remove(image + ".new")
			return "", nil, err
		}
		if err := os.Rename(image+".new", image); err != nil {
			return "", nil, err
		}
	} else if err != nil {
		return "", nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", nil, err
	}
	unix.Unmount(dir, unix.MNT_DETACH) // left mounted by a supervisor that was killed; we hold this volume's lock

	var raw []byte
	if encrypt {
		if raw, err = volumeKey(image + ".keys"); err != nil {
			return "", nil, fmt.Errorf("encrypting volume %s: %w", filepath.Base(dir), err)
		}
	}
	whole, closeVolume, err := mountImage(image, dir, raw)
	if err != nil {
		return "", nil, fmt.Errorf("mounting volume %s: %w", filepath.Base(dir), err)
	}
	data := filepath.Join(dir, "data")
	fresh := false
	if err := os.Mkdir(data, 0o755); err == nil {
		fresh = true
	} else if !os.IsExist(err) {
		closeVolume()
		return "", nil, err
	}
	if encrypt && !whole {
		if err := encryptDirectory(dir, data, fresh, raw); err != nil {
			closeVolume()
			return "", nil, fmt.Errorf("encrypting volume %s: %w", filepath.Base(dir), err)
		}
	}
	return data, closeVolume, nil
}

// An encrypted image is protected in one of two ways, chosen when it is
// made. Where the kernel's ext4 can encrypt (most distributions), the
// filesystem does it itself: file contents and names. Where it cannot (the
// RHEL family builds its kernels without that), the whole filesystem sits
// on a dm-crypt device instead, so nothing of it is readable on disk. Such
// an image starts with a header that says so; an ext4 image starts with
// zeros, so the two cannot be mistaken for each other.
const (
	wholeImageMagic  = "capsule image, encrypted whole (dm-crypt aes-xts-plain64) v1\n"
	wholeImageOffset = 4096 // the header's room, in bytes
)

// ext4Encrypts finds out whether this kernel's ext4 can encrypt directories,
// by trying it on a small filesystem made for the purpose. What the kernel
// advertises is not enough: RHEL kernels list the feature and then refuse
// the key.
func ext4Encrypts(mkfs string) bool {
	if _, err := os.Stat("/sys/fs/ext4"); err != nil {
		exec.Command("modprobe", "ext4").Run() // not loaded yet on a host whose own disks use another filesystem
	}
	if _, err := os.Stat("/sys/fs/ext4/features/encryption"); err != nil {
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
	err = f.Truncate(8 << 20)
	f.Close()
	if err != nil || os.Mkdir(mount, 0o700) != nil || exec.Command(mkfs, "-q", "-F", "-O", "encrypt", image).Run() != nil {
		return false
	}
	if _, unmount, err := mountImage(image, mount, nil); err == nil {
		defer unmount()
	} else {
		return false
	}
	key := make([]byte, 64)
	rand.Read(key)
	return addEncryptionKey(mount, key, nil) == nil
}

func encryptedWhole(image string) bool {
	f, err := os.Open(image)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, len(wholeImageMagic))
	_, err = io.ReadFull(f, head)
	return err == nil && string(head) == wholeImageMagic
}

// formatImage makes the filesystem in a new image file. With a key the
// image is prepared for encryption, in whichever way this kernel offers.
func formatImage(mkfs, image string, key []byte, verity bool, inodes int64) error {
	args := []string{"-q", "-F", "-m", "0"}
	target := image
	// fs-verity where this kernel's ext4 has it, so that what is stored in
	// the image can be put under it. Its blocks are then 4096 bytes, which
	// kernels before 6.3 insist on and mkfs would not choose for a small image.
	features := []string{}
	if verity && ext4Verifies(mkfs) {
		features = append(features, "verity")
		args = append(args, "-b", "4096")
	}
	if inodes > 0 {
		args = append(args, "-N", strconv.FormatInt(inodes, 10))
	}
	if key != nil && ext4Encrypts(mkfs) {
		features = append(features, "encrypt")
	}
	if len(features) > 0 {
		args = append(args, "-O", strings.Join(features, ","))
	}
	if key != nil && !ext4Encrypts(mkfs) {
		f, err := os.OpenFile(image, os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		_, err = f.WriteString(wholeImageMagic)
		f.Close()
		if err != nil {
			return err
		}
		device, closeDevice, err := openWhole(image, key)
		if err != nil {
			return err
		}
		defer closeDevice()
		target = device
	}
	if out, err := exec.Command(mkfs, append(args, target)...).CombinedOutput(); err != nil {
		return fmt.Errorf("mkfs.ext4: %v: %s", err, out)
	}
	return nil
}

// mountImage mounts an image at dir. whole reports that the image is
// encrypted as a whole, so there is no directory left to encrypt.
func mountImage(image, dir string, key []byte) (whole bool, unmount func(), err error) {
	device, closeDevice := "", func() {}
	if encryptedWhole(image) {
		if key == nil {
			return false, nil, errors.New("the image is encrypted and no key was given")
		}
		if device, closeDevice, err = openWhole(image, key); err != nil {
			return false, nil, err
		}
		whole = true
	} else {
		var held *os.File
		if device, held, err = attachLoop(image); err != nil {
			return false, nil, err
		}
		// The device detaches itself when its last user lets go. Until the
		// mount is holding it, that user is this open handle.
		defer held.Close()
	}
	// On a busy or slow host the new device can briefly refuse reads while
	// the system finishes examining it; give it a few moments.
	for attempt := 0; ; attempt++ {
		err = unix.Mount(device, dir, "ext4", unix.MS_NOSUID|unix.MS_NODEV, "")
		if err == nil || attempt == 20 || !(errors.Is(err, unix.EIO) || errors.Is(err, unix.EBUSY)) {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if err != nil {
		closeDevice()
		return false, nil, err
	}
	return whole, func() {
		if unix.Unmount(dir, 0) != nil {
			unix.Unmount(dir, unix.MNT_DETACH)
		}
		closeDevice()
	}, nil
}

// findTool looks beyond PATH too: on some distributions an ordinary user's
// PATH, and root's after `su`, has no sbin.
func findTool(name string) (string, error) {
	if path, err := exec.LookPath(name); err == nil {
		return path, nil
	}
	for _, dir := range []string{"/usr/sbin", "/sbin", "/usr/local/sbin"} {
		if st, err := os.Stat(filepath.Join(dir, name)); err == nil && st.Mode()&0o111 != 0 {
			return filepath.Join(dir, name), nil
		}
	}
	return "", exec.ErrNotFound
}

func findCryptsetup() (string, error) {
	path, err := findTool("cryptsetup")
	if err != nil {
		return "", errors.New("this kernel's ext4 cannot encrypt, so encryption here needs cryptsetup (package cryptsetup) on this host")
	}
	return path, nil
}

// wholeName is the device-mapper name of an image's readable form.
func wholeName(image string) string {
	full, err := filepath.Abs(image)
	if err != nil {
		full = image
	}
	sum := sha256.Sum256([]byte(full))
	return "capsule-" + hex.EncodeToString(sum[:10])
}

// closeWhole takes the readable form of an image away, and the key with it.
func closeWhole(image string) {
	cryptsetup, err := findCryptsetup()
	if err != nil {
		return
	}
	name := wholeName(image)
	if _, err := os.Stat("/dev/mapper/" + name); err != nil {
		return
	}
	for attempt := 0; attempt < 30; attempt++ {
		if exec.Command(cryptsetup, "close", name).Run() == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	exec.Command(cryptsetup, "close", "--deferred", name).Run() // goes as soon as its last user does
}

// openWhole presents an image encrypted as a whole as a readable block
// device, and returns a function that takes it away again, key and all.
func openWhole(image string, key []byte) (string, func(), error) {
	cryptsetup, err := findCryptsetup()
	if err != nil {
		return "", nil, err
	}
	name := wholeName(image)
	closeWhole(image) // left by a supervisor that was killed; the caller holds this image's lock
	loop, held, err := attachLoop(image)
	if err != nil {
		return "", nil, err
	}
	defer held.Close() // from here the mapping keeps the loop device alive
	keyOut, keyIn, err := os.Pipe()
	if err != nil {
		return "", nil, err
	}
	// The key goes over a pipe: never on a command line, never in a file.
	cmd := exec.Command(cryptsetup, "open", "--batch-mode", "--type", "plain", "--cipher", "aes-xts-plain64", "--key-size", "512",
		"--offset", strconv.Itoa(wholeImageOffset/512), "--key-file", "/dev/fd/3", loop, name)
	cmd.ExtraFiles = []*os.File{keyOut}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err = cmd.Start()
	keyOut.Close()
	if err == nil {
		keyIn.Write(key)
		keyIn.Close()
		err = cmd.Wait()
	} else {
		keyIn.Close()
	}
	if err != nil {
		return "", nil, fmt.Errorf("cryptsetup: %v: %s", err, strings.TrimSpace(out.String()))
	}
	closeDevice := func() { closeWhole(image) }
	return "/dev/mapper/" + name, closeDevice, nil
}

// attachLoop presents a file as a block device. It returns the device's
// path and an open handle to it, which the caller must keep until something
// else (a mount) is using the device.
func attachLoop(image string) (string, *os.File, error) {
	control, err := os.OpenFile("/dev/loop-control", os.O_RDWR, 0)
	if err != nil {
		return "", nil, fmt.Errorf("loop devices are not available: %w", err)
	}
	defer control.Close()
	file, err := os.OpenFile(image, os.O_RDWR, 0)
	if err != nil {
		return "", nil, err
	}
	defer file.Close()
	for attempt := 0; attempt < 20; attempt++ {
		n, err := unix.IoctlRetInt(int(control.Fd()), unix.LOOP_CTL_GET_FREE)
		if err != nil {
			return "", nil, err
		}
		path := fmt.Sprintf("/dev/loop%d", n)
		device, err := os.OpenFile(path, os.O_RDWR, 0)
		if err != nil {
			return "", nil, err
		}
		// One call that attaches the file and sets its options together, so
		// the device is never visible half set up.
		err = unix.IoctlLoopConfigure(int(device.Fd()), &unix.LoopConfig{Fd: uint32(file.Fd()), Info: unix.LoopInfo64{Flags: loFlagsAutoclear}})
		if err == nil {
			return path, device, nil
		}
		device.Close()
		if !errors.Is(err, unix.EBUSY) { // EBUSY: another process took that device first; ask again
			return "", nil, err
		}
	}
	return "", nil, errors.New("no free loop device")
}

// A volume's key is random and kept beside the volume, wrapped for each host
// allowed to open it: this one, any recovery hosts named in
// <config>/recovery.d when the volume was made, and any granted later. The
// wrap is the same hybrid one used for encrypted capsules. So losing a host
// does not lose the data, as long as one host that holds the key remains.

func newVolumeKey(path string) error {
	raw := make([]byte, 64)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	self, err := hostBoxKey()
	if err != nil {
		return err
	}
	hosts := [][]byte{self.public()}
	files, _ := filepath.Glob(filepath.Join(configDir(), "recovery.d", "*.host"))
	others, err := loadHostKeys(files)
	if err != nil {
		return err
	}
	for _, pub := range others {
		hosts = append(hosts, pub)
	}
	var recipients []recipient
	for _, pub := range hosts {
		r, err := wrapKey(raw, pub)
		if err != nil {
			return err
		}
		recipients = append(recipients, r)
	}
	out, _ := json.MarshalIndent(recipients, "", "  ")
	return os.WriteFile(path, append(out, '\n'), 0o600)
}

// volumeKey unwraps the volume's key for this host.
func volumeKey(path string) ([]byte, error) {
	var recipients []recipient
	raw, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(raw, &recipients) != nil {
		return nil, errors.New("the volume's key file is missing or unreadable")
	}
	self, err := hostBoxKey()
	if err != nil {
		return nil, err
	}
	for _, r := range recipients {
		if r.Host == self.id() {
			return unwrapKey(r, self)
		}
	}
	return nil, errors.New("this host holds no key for it; grant one from a host that does, with capsule volumes -grant")
}

// grantVolumes lets another host open every encrypted volume of a capsule.
func grantVolumes(unit, hostFile string) (int, error) {
	hosts, err := loadHostKeys([]string{hostFile})
	if err != nil {
		return 0, err
	}
	files, _ := filepath.Glob(filepath.Join(dataDir(), "volumes", unit, "*.img.keys"))
	granted := 0
	for _, file := range files {
		key, err := volumeKey(file)
		if err != nil {
			return granted, fmt.Errorf("%s: %w", filepath.Base(file), err)
		}
		var recipients []recipient
		raw, _ := os.ReadFile(file)
		json.Unmarshal(raw, &recipients)
		for id, pub := range hosts {
			if slices.ContainsFunc(recipients, func(r recipient) bool { return r.Host == id }) {
				continue
			}
			r, err := wrapKey(key, pub)
			if err != nil {
				return granted, err
			}
			recipients = append(recipients, r)
		}
		out, _ := json.MarshalIndent(recipients, "", "  ")
		if err := os.WriteFile(file, append(out, '\n'), 0o600); err != nil {
			return granted, err
		}
		granted++
	}
	return granted, nil
}

// encryptDirectory turns on ext4's own encryption for data. The key is
// handed to the mounted filesystem and is gone when it is unmounted; on disk
// there is only ciphertext.
func encryptDirectory(mount, data string, fresh bool, raw []byte) error {
	var identifier [16]byte
	if err := addEncryptionKey(mount, raw, &identifier); err != nil {
		return err
	}
	if !fresh {
		return nil // the directory already carries its policy; with the key added it is readable
	}
	policy := unix.FscryptPolicyV2{Version: 2, Contents_encryption_mode: unix.FSCRYPT_MODE_AES_256_XTS,
		Filenames_encryption_mode: unix.FSCRYPT_MODE_AES_256_CTS, Flags: unix.FSCRYPT_POLICY_FLAGS_PAD_32}
	policy.Master_key_identifier = identifier
	dir, err := os.Open(data)
	if err != nil {
		return err
	}
	defer dir.Close()
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, dir.Fd(), unix.FS_IOC_SET_ENCRYPTION_POLICY, uintptr(unsafe.Pointer(&policy))); errno != 0 {
		return fmt.Errorf("setting the policy: %w", errno)
	}
	return nil
}

// copySparse copies a file without filling in its holes, so a mostly empty
// volume image stays small on disk.
func copySparse(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	if err := out.Truncate(info.Size()); err != nil {
		return err
	}
	for offset := int64(0); offset < info.Size(); {
		data, err := unix.Seek(int(in.Fd()), offset, unix.SEEK_DATA)
		if errors.Is(err, unix.ENXIO) { // nothing but a hole from here to the end
			break
		} else if err != nil {
			return err
		}
		hole, err := unix.Seek(int(in.Fd()), data, unix.SEEK_HOLE)
		if err != nil {
			return err
		}
		if _, err := in.Seek(data, io.SeekStart); err != nil {
			return err
		}
		if _, err := out.Seek(data, io.SeekStart); err != nil {
			return err
		}
		if _, err := io.CopyN(out, in, hole-data); err != nil {
			return err
		}
		offset = hole
	}
	return out.Sync()
}

// snapshotVolumes copies a capsule's volume data to a dated directory. A
// sized volume that is in use is frozen for the moment of the copy, so the
// snapshot is consistent even while the capsule runs; a plain directory
// volume can only be copied while the capsule is stopped.
func snapshotVolumes(unit string, running bool) (string, error) {
	home := filepath.Join(dataDir(), "volumes", unit)
	entries, err := os.ReadDir(home)
	if err != nil {
		return "", fmt.Errorf("no volume data for %s", unit)
	}
	dest := filepath.Join(dataDir(), "snapshots", unit, time.Now().UTC().Format("20060102T150405Z"))
	if err := os.MkdirAll(dest, 0o700); err != nil {
		return "", err
	}
	images := map[string]bool{}
	for _, e := range entries {
		if name, ok := trimSuffix(e.Name(), ".img"); ok {
			images[name] = true
		}
	}
	for _, e := range entries {
		name := e.Name()
		switch {
		case filepath.Ext(name) == ".img":
			volume := filepath.Join(home, name[:len(name)-len(".img")])
			// Freeze it only if it is mounted now: a capsule's earlier
			// versions may have left volumes its current one does not use.
			var here, parent unix.Stat_t
			mounted := unix.Stat(volume, &here) == nil && unix.Stat(home, &parent) == nil && here.Dev != parent.Dev
			if running && mounted {
				dir, err := os.Open(volume)
				if err != nil {
					return "", err
				}
				if err := unix.IoctlSetInt(int(dir.Fd()), fiFreeze, 0); err != nil {
					dir.Close()
					return "", fmt.Errorf("freezing volume %s: %w", filepath.Base(volume), err)
				}
				err = copySparse(filepath.Join(home, name), filepath.Join(dest, name))
				unix.IoctlSetInt(int(dir.Fd()), fiThaw, 0)
				dir.Close()
				if err != nil {
					return "", err
				}
			} else if err := copySparse(filepath.Join(home, name), filepath.Join(dest, name)); err != nil {
				return "", err
			}
		case filepath.Ext(name) == ".keys":
			data, err := os.ReadFile(filepath.Join(home, name))
			if err != nil {
				return "", err
			}
			if err := os.WriteFile(filepath.Join(dest, name), data, 0o600); err != nil {
				return "", err
			}
		case e.IsDir() && !images[name]:
			if running {
				return "", fmt.Errorf("%s is running and its volume %s is a plain directory; stop it first, or give the volume a size so it can be frozen", unit, name)
			}
			if err := copyTree(filepath.Join(home, name), filepath.Join(dest, name)); err != nil {
				return "", err
			}
		}
	}
	syncDir(dest)
	return dest, nil
}

func trimSuffix(s, suffix string) (string, bool) {
	if len(s) > len(suffix) && s[len(s)-len(suffix):] == suffix {
		return s[:len(s)-len(suffix)], true
	}
	return s, false
}

// restoreVolumes replaces a stopped capsule's volume data with a snapshot.
func restoreVolumes(unit, snapshot string) error {
	source := filepath.Join(dataDir(), "snapshots", unit, snapshot)
	entries, err := os.ReadDir(source)
	if err != nil {
		return fmt.Errorf("no snapshot %s of %s", snapshot, unit)
	}
	home := filepath.Join(dataDir(), "volumes", unit)
	for _, e := range entries {
		target := filepath.Join(home, e.Name())
		if e.IsDir() {
			removeTree(target)
			if err := copyTree(filepath.Join(source, e.Name()), target); err != nil {
				return err
			}
			continue
		}
		os.Remove(target)
		if err := copySparse(filepath.Join(source, e.Name()), target); err != nil {
			return err
		}
	}
	return nil
}

// addEncryptionKey hands a key to a mounted ext4 filesystem, and reports the
// identifier the kernel gives it.
func addEncryptionKey(mount string, raw []byte, identifier *[16]byte) error {
	root, err := os.Open(mount)
	if err != nil {
		return err
	}
	defer root.Close()
	// struct fscrypt_add_key_arg, immediately followed by the raw key
	buf := make([]byte, int(unsafe.Sizeof(unix.FscryptAddKeyArg{}))+len(raw))
	arg := (*unix.FscryptAddKeyArg)(unsafe.Pointer(&buf[0]))
	arg.Key_spec.Type = unix.FSCRYPT_KEY_SPEC_TYPE_IDENTIFIER
	arg.Raw_size = uint32(len(raw))
	copy(buf[unsafe.Sizeof(*arg):], raw)
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, root.Fd(), unix.FS_IOC_ADD_ENCRYPTION_KEY, uintptr(unsafe.Pointer(arg))); errno != 0 {
		return fmt.Errorf("adding the key (does this kernel have filesystem encryption?): %w", errno)
	}
	if identifier != nil {
		copy(identifier[:], arg.Key_spec.U[:16]) // the kernel filled it in
	}
	return nil
}
