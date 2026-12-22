package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"
	"golang.zx2c4.com/wireguard/wgctrl"
	"golang.zx2c4.com/wireguard/wgctrl/wgtypes"
)

// A few things the kernel lets only root do: make a WireGuard device in the
// host's network, attach a file as a disk, and listen on a port below 1024.
// Without root, capsule works around the first two in slower ways and cannot
// do the others. The helper closes that gap without making anyone root.
//
// It is this same program, started as root by systemd each time an
// unprivileged capsule connects to a socket only members of the "capsule"
// group may open. There is no setuid program and nothing left running: one
// helper serves one request. It takes no paths and no commands, only the
// fixed requests below, and works out every path itself under directories
// only root can write, so the only disk images it ever mounts are ones it
// made. A volume or store stays mounted for as long as the capsule that asked
// keeps its connection open, and is put away when that connection closes,
// however the capsule ended.

const (
	helperHome   = "/var/lib/capsule/users" // disk images, by user id
	helperMounts = "/run/capsule-helper"    // where they are mounted, by user id
)

var errNoHelper = errors.New("the capsule helper is not available to this user")

func helperSocket() string {
	if s := os.Getenv("CAPSULE_HELPER"); s != "" && s != "cgroup" {
		return s // "off" turns it off
	}
	return "/run/capsule-helper.sock"
}

type helperRequest struct {
	Op      string `json:"op"` // ping, prune, cgroup, tunnel, listen, volume, store, cores, limit, hugepages, nic, gpumemory
	Unit    string `json:"unit,omitempty"`
	Name    string `json:"name,omitempty"`
	Size    string `json:"size,omitempty"`
	Encrypt bool   `json:"encrypt,omitempty"`
	Plain   bool   `json:"plain,omitempty"` // store: not encrypted, kept for fs-verity
	Hash    string `json:"hash,omitempty"`
	Bytes   int64  `json:"bytes,omitempty"`
	Addr    string `json:"addr,omitempty"`
	Port    int    `json:"port,omitempty"`
	Count   int    `json:"count,omitempty"`
	Gateway string `json:"gateway,omitempty"`
}

type helperReply struct {
	Error string `json:"error,omitempty"`
	Path  string `json:"path,omitempty"`
	Name  string `json:"name,omitempty"`
}

// ---- asking ----

// askHelper sends one request, with a file if the request carries one, and
// returns the answer, any file that came with it, and the connection, which
// the caller closes when it no longer needs what it asked for.
func askHelper(req helperRequest, send *os.File) (helperReply, *os.File, *net.UnixConn, error) {
	var reply helperReply
	// CAPSULE_HELPER=cgroup takes a cgroup from the helper and nothing else:
	// what "off" is on a host with systemd, where the session gives the cgroup.
	if os.Getenv("CAPSULE_HELPER") == "cgroup" && req.Op != "cgroup" {
		return reply, nil, nil, errNoHelper
	}
	conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: helperSocket(), Net: "unix"})
	if err != nil {
		return reply, nil, nil, errNoHelper
	}
	msg, _ := json.Marshal(req)
	var oob []byte
	if send != nil {
		oob = unix.UnixRights(int(send.Fd()))
	}
	conn.SetDeadline(time.Now().Add(2 * time.Minute)) // making a filesystem can take a while
	if _, _, err := conn.WriteMsgUnix(msg, oob, nil); err != nil {
		conn.Close()
		return reply, nil, nil, err
	}
	buf, in := make([]byte, 8192), make([]byte, unix.CmsgSpace(4))
	n, oobn, _, _, err := conn.ReadMsgUnix(buf, in)
	if err != nil || json.Unmarshal(buf[:n], &reply) != nil {
		conn.Close()
		return reply, nil, nil, fmt.Errorf("the capsule helper gave no answer (see `journalctl -u 'capsule-helper@*'`): %v", err)
	}
	conn.SetDeadline(time.Time{})
	got := receivedFile(in[:oobn])
	if reply.Error != "" {
		if got != nil {
			got.Close()
		}
		conn.Close()
		return reply, nil, nil, errors.New(reply.Error)
	}
	return reply, got, conn, nil
}

func receivedFile(oob []byte) *os.File {
	msgs, err := unix.ParseSocketControlMessage(oob)
	if err != nil {
		return nil
	}
	var file *os.File
	for _, m := range msgs {
		fds, _ := unix.ParseUnixRights(&m)
		for _, fd := range fds {
			unix.CloseOnExec(fd)
			if file == nil {
				file = os.NewFile(uintptr(fd), "passed")
			} else {
				unix.Close(fd)
			}
		}
	}
	return file
}

// helperTunnel has a kernel WireGuard device made in the host's network and
// moved into the given network namespace, and returns its name there. The
// kernel lets a tunnel's port be chosen only from the host's side, so the
// helper sets that too; the tunnel's key it never sees.
func helperTunnel(ns *os.File, listen int) (string, error) {
	reply, _, conn, err := askHelper(helperRequest{Op: "tunnel", Port: listen}, ns)
	if err != nil {
		return "", err
	}
	conn.Close()
	return reply.Name, nil
}

// helperListen returns a listener on a port below 1024.
func helperListen(addr string) (net.Listener, error) {
	_, file, conn, err := askHelper(helperRequest{Op: "listen", Addr: addr}, nil)
	if err != nil {
		return nil, err
	}
	conn.Close()
	if file == nil {
		return nil, errors.New("the capsule helper sent no listener")
	}
	defer file.Close()
	return net.FileListener(file)
}

// helperVolume opens a sized volume and returns its data directory and a function that lets go of it.
func helperVolume(unit, name, size string, encrypt bool) (string, func(), error) {
	reply, _, conn, err := askHelper(helperRequest{Op: "volume", Unit: unit, Name: name, Size: size, Encrypt: encrypt}, nil)
	if err != nil {
		return "", nil, err
	}
	return reply.Path, func() { conn.Close() }, nil
}

// helperStore opens the encrypted on-disk store for one sealed rootfs.
func helperStore(rootfsHash string, encSize int64) (string, func(), error) {
	reply, _, conn, err := askHelper(helperRequest{Op: "store", Hash: rootfsHash, Bytes: encSize}, nil)
	if err != nil {
		return "", nil, err
	}
	return reply.Path, func() { conn.Close() }, nil
}

// helperGuardedStore opens the fs-verity store for one rootfs that is not encrypted.
func helperGuardedStore(rootfsHash string, bytes, files int64) (string, func(), error) {
	reply, _, conn, err := askHelper(helperRequest{Op: "store", Plain: true, Hash: rootfsHash, Bytes: bytes, Count: int(files)}, nil)
	if err != nil {
		return "", nil, err
	}
	return reply.Path, func() { conn.Close() }, nil
}

// helperPrune has the helper remove the stores it keeps for this user that
// nothing of theirs is using, and says how many there were.
func helperPrune() int {
	reply, _, conn, err := askHelper(helperRequest{Op: "prune"}, nil)
	if err != nil {
		return 0
	}
	conn.Close()
	n, _ := strconv.Atoi(reply.Name)
	return n
}

// helperAnswers reports whether this user may ask the helper for anything.
func helperAnswers() bool {
	_, _, conn, err := askHelper(helperRequest{Op: "ping"}, nil)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// The four requests below are the latency profile without root. Each is
// granted only as far as the operator's /etc/capsule/latency allows, and each
// is held for as long as the capsule keeps its connection open.

// helperCores takes dedicated cores from the host's reserved set.
func helperCores(count int) (string, func(), error) {
	reply, _, conn, err := askHelper(helperRequest{Op: "cores", Count: count}, nil)
	if err != nil {
		return "", nil, err
	}
	return reply.Name, func() { conn.Close() }, nil
}

// helperLimit lifts one limit for one process of the caller's: "memory_lock"
// for how much memory it may lock, "realtime" for real-time priority.
func helperLimit(pid int, which string) error {
	fd, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		return err
	}
	process := os.NewFile(uintptr(fd), "process")
	defer process.Close()
	_, _, conn, err := askHelper(helperRequest{Op: "limit", Name: which}, process)
	if err != nil {
		return err
	}
	return conn.Close()
}

// helperHugepages mounts the host's huge pages for this user and returns where.
func helperHugepages(unit string) (string, func(), error) {
	reply, _, conn, err := askHelper(helperRequest{Op: "hugepages", Unit: unit}, nil)
	if err != nil {
		return "", nil, err
	}
	return reply.Path, func() { conn.Close() }, nil
}

// helperNic has one of the host's network interfaces moved into the given
// network namespace and set up there, until the returned function is called.
func helperNic(ns *os.File, nic Nic) (func(), error) {
	_, _, conn, err := askHelper(helperRequest{Op: "nic", Name: nic.Name, Addr: nic.Address, Gateway: nic.Gateway}, ns)
	if err != nil {
		return nil, err
	}
	return func() {
		// The helper moves the interface back when it sees the connection
		// close; wait for it to say so, so the next capsule finds it there.
		conn.CloseWrite()
		conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		conn.Read(make([]byte, 1))
		conn.Close()
	}, nil
}

// ---- answering ----

var (
	helperUnitRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,90}$`)
	helperHashRE = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

// cmdHelper serves the one connection systemd started it for.
func cmdHelper() error {
	if !realRoot() || os.Getenv("LISTEN_FDS") != "1" {
		return errors.New("this command is internal: systemd starts it for capsule-helper.socket, and capsule's own listener on a host without systemd")
	}
	c, err := net.FileConn(os.NewFile(3, "connection"))
	if err != nil {
		return err
	}
	conn := c.(*net.UnixConn)
	defer conn.Close()
	var cred *unix.Ucred
	raw, err := conn.SyscallConn()
	if err == nil {
		var cerr error
		err = raw.Control(func(fd uintptr) { cred, cerr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED) })
		if err == nil {
			err = cerr
		}
	}
	if err != nil {
		return err
	}
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	buf, oob := make([]byte, 8192), make([]byte, unix.CmsgSpace(4))
	n, oobn, _, _, err := conn.ReadMsgUnix(buf, oob)
	if err != nil {
		return err
	}
	passed := receivedFile(oob[:oobn])
	if passed != nil {
		defer passed.Close()
	}
	conn.SetDeadline(time.Time{})
	var req helperRequest
	answer := func(reply helperReply, file *os.File) error {
		msg, _ := json.Marshal(reply)
		var rights []byte
		if file != nil {
			rights = unix.UnixRights(int(file.Fd()))
		}
		_, _, err := conn.WriteMsgUnix(msg, rights, nil)
		return err
	}
	if json.Unmarshal(buf[:n], &req) != nil {
		return answer(helperReply{Error: "not a request"}, nil)
	}
	fmt.Fprintf(os.Stderr, "uid %d: %q %q\n", cred.Uid, req.Op, req.Unit+req.Name+req.Hash+req.Addr)
	path, name, file, release, err := helperServe(req, cred, passed)
	if err != nil {
		fmt.Fprintf(os.Stderr, "uid %d: %q refused: %v\n", cred.Uid, req.Op, err)
		return answer(helperReply{Error: err.Error()}, nil)
	}
	if file != nil {
		defer file.Close()
	}
	err = answer(helperReply{Path: path, Name: name}, file)
	if release != nil {
		if err == nil {
			conn.Read(buf) // returns when the capsule lets go, or is gone
		}
		release()
		conn.Write([]byte{0}) // for a caller that waits to know it has been put away
	}
	return err
}

func helperServe(req helperRequest, cred *unix.Ucred, passed *os.File) (path, name string, file *os.File, release func(), err error) {
	if cred.Uid == 0 {
		return "", "", nil, nil, errors.New("root has no use for the helper")
	}
	switch req.Op {
	case "ping":
	case "cgroup":
		err = helperGiveCgroup(cred)
	case "prune":
		// Only stores no run of this user holds, and all of them can be made again.
		name = strconv.Itoa(pruneUserImages(strconv.Itoa(int(cred.Uid))))
	case "tunnel":
		name, err = helperMakeTunnel(cred, passed, req.Port)
	case "listen":
		file, err = helperBind(req.Addr)
	case "volume":
		path, release, err = helperOpenVolume(req, cred)
	case "store":
		path, release, err = helperOpenStore(req, cred)
	case "cores":
		name, release, err = helperTakeCores(req.Count)
	case "limit":
		err = helperLiftLimit(req.Name, cred, passed)
	case "hugepages":
		path, release, err = helperMountHugepages(req, cred)
	case "nic":
		release, err = helperGiveNic(req, cred, passed)
	case "gpumemory":
		err = helperHandDownDmem(cred.Pid)
	default:
		err = fmt.Errorf("%q is not something the helper does", req.Op)
	}
	return
}

// helperMakeTunnel only puts a device into a network namespace that belongs
// to the caller: one owned by a user namespace that user created.
func helperMakeTunnel(cred *unix.Ucred, ns *os.File, listen int) (string, error) {
	if listen != 0 && (listen < 1024 || listen > 65535) {
		return "", errors.New("a tunnel's port must be 1024 or above")
	}
	if err := helperOwnsNetwork(cred, ns); err != nil {
		return "", err
	}
	suffix := make([]byte, 4)
	rand.Read(suffix)
	attrs := netlink.NewLinkAttrs()
	attrs.Name = "cps" + hex.EncodeToString(suffix)
	if err := netlink.LinkAdd(&netlink.Wireguard{LinkAttrs: attrs}); err != nil {
		return "", fmt.Errorf("creating WireGuard interface (is the wireguard module available?): %w", err)
	}
	link, err := netlink.LinkByName(attrs.Name)
	if err == nil && listen != 0 {
		var wg *wgctrl.Client
		if wg, err = wgctrl.New(); err == nil {
			// A tunnel just torn down can hold its port a moment longer.
			for attempt := 0; ; attempt++ {
				err = wg.ConfigureDevice(attrs.Name, wgtypes.Config{ListenPort: &listen})
				if err == nil || attempt == 40 || !errors.Is(err, unix.EADDRINUSE) {
					break
				}
				time.Sleep(250 * time.Millisecond)
			}
			wg.Close()
		}
	}
	if err == nil {
		err = netlink.LinkSetNsFd(link, int(ns.Fd()))
	}
	if err != nil {
		if link != nil {
			netlink.LinkDel(link)
		}
		return "", err
	}
	return attrs.Name, nil
}

// helperOwnsNetwork says whether what was passed is a network namespace of
// the caller's: one owned by a user namespace that user created.
func helperOwnsNetwork(cred *unix.Ucred, ns *os.File) error {
	if ns == nil {
		return errors.New("no network namespace was passed")
	}
	if kind, err := unix.IoctlRetInt(int(ns.Fd()), unix.NS_GET_NSTYPE); err != nil || kind != unix.CLONE_NEWNET {
		return errors.New("what was passed is not a network namespace")
	}
	owner, err := unix.IoctlRetInt(int(ns.Fd()), unix.NS_GET_USERNS)
	if err != nil {
		return err
	}
	defer unix.Close(owner)
	return helperOwnsUserns(cred, owner, "that network namespace does not belong to you")
}

// helperOwnsUserns checks that a user namespace was created by the caller and is not the host's own.
func helperOwnsUserns(cred *unix.Ucred, userns int, refusal string) error {
	uid, err := unix.IoctlGetUint32(userns, unix.NS_GET_OWNER_UID)
	if err != nil {
		return errors.New(refusal) // the host's own user namespace has no owner to ask for
	}
	var self, theirs unix.Stat_t
	if unix.Stat("/proc/self/ns/user", &self) != nil || unix.Fstat(userns, &theirs) != nil || self.Ino == theirs.Ino || uid != cred.Uid {
		return errors.New(refusal)
	}
	return nil
}

// helperLatency reads what the operator allows capsules run without root.
func helperLatency() (*latencyRules, error) {
	return readLatencyRules(hostLatency)
}

func helperTakeCores(count int) (string, func(), error) {
	if count < 1 || count > 4096 {
		return "", nil, errors.New("latency: cores is out of range")
	}
	rules, err := helperLatency()
	if err != nil {
		return "", nil, err
	}
	lock, err := lockCores()
	if err != nil {
		return "", nil, err
	}
	defer lock.Close()
	mine, err := pickCores(rules.cores, count)
	if err != nil {
		return "", nil, err
	}
	suffix := make([]byte, 8)
	rand.Read(suffix)
	record, err := os.OpenFile(filepath.Join(helperCoresDir, hex.EncodeToString(suffix)), os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", nil, err
	}
	list := formatCPUList(mine)
	// Locked for as long as this helper lives: if it is killed, the record is seen to be stale.
	if err := syscall.Flock(int(record.Fd()), syscall.LOCK_EX); err == nil {
		_, err = record.WriteString(list + "\n")
	}
	if err != nil {
		os.Remove(record.Name())
		record.Close()
		return "", nil, err
	}
	return list, func() { os.Remove(record.Name()); record.Close() }, nil
}

// helperLiftLimit lets one process lock as much memory as it likes, or give
// its threads real-time priority. The process is named by a handle the
// caller passes, so it cannot be swapped for another, and must be running as
// the caller: a capsule of theirs, not a program of anyone else's.
func helperLiftLimit(which string, cred *unix.Ucred, process *os.File) error {
	rules, err := helperLatency()
	if err != nil {
		return err
	}
	var resource int
	var limit unix.Rlimit
	switch {
	case which == "memory_lock" && rules.memoryLock:
		resource, limit = unix.RLIMIT_MEMLOCK, unix.Rlimit{Cur: unix.RLIM_INFINITY, Max: unix.RLIM_INFINITY}
	case which == "realtime" && rules.realtime:
		resource, limit = unix.RLIMIT_RTPRIO, unix.Rlimit{Cur: 99, Max: 99}
	case which == "memory_lock":
		return errors.New("latency: this host does not let capsules run without root lock their memory; that takes a `memory_lock` line in " + hostLatency)
	case which == "realtime":
		return errors.New("latency: this host does not let capsules run without root use real-time priority; that takes a `realtime` line in " + hostLatency)
	default:
		return errors.New("not a limit the helper lifts")
	}
	refusal := errors.New("what was passed is not a process of yours")
	if process == nil {
		return refusal
	}
	info, err := os.ReadFile(fmt.Sprintf("/proc/self/fdinfo/%d", process.Fd()))
	if err != nil {
		return refusal
	}
	pid := 0
	for _, line := range strings.Split(string(info), "\n") {
		if rest, ok := strings.CutPrefix(line, "Pid:"); ok {
			pid, _ = strconv.Atoi(strings.TrimSpace(rest))
		}
	}
	if pid <= 0 {
		return refusal
	}
	// Every identity the process has must be the caller's: a capsule run
	// without root is that user and nobody else, whatever it calls itself inside.
	status, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return refusal
	}
	theirs := false
	for _, line := range strings.Split(string(status), "\n") {
		if rest, ok := strings.CutPrefix(line, "Uid:"); ok {
			ids := strings.Fields(rest)
			theirs = len(ids) == 4
			for _, id := range ids {
				theirs = theirs && id == strconv.Itoa(int(cred.Uid))
			}
		}
	}
	if !theirs {
		return refusal
	}
	if err := unix.Prlimit(pid, resource, &limit, nil); err != nil {
		return err
	}
	// Still the same process, so the number was not reused while we looked:
	// a handle to a process that has ended reads as ready.
	state := []unix.PollFd{{Fd: int32(process.Fd()), Events: unix.POLLIN}}
	if n, err := unix.Poll(state, 0); err != nil || n != 0 {
		return refusal
	}
	return nil
}

// helperMountHugepages gives one capsule a mount of the host's huge pages
// that belongs to its user. The pages still come from the host's one pool.
func helperMountHugepages(req helperRequest, cred *unix.Ucred) (string, func(), error) {
	rules, err := helperLatency()
	if err != nil {
		return "", nil, err
	}
	if !rules.hugepages {
		return "", nil, errors.New("latency: this host does not let capsules run without root use huge pages; that takes a `hugepages` line in " + hostLatency)
	}
	if !helperUnitRE.MatchString(req.Unit) {
		return "", nil, errors.New("not a capsule's name")
	}
	_, dir, err := helperDirs(cred, "hugepages", req.Unit)
	if err != nil {
		return "", nil, err
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		return "", nil, err
	}
	options := fmt.Sprintf("uid=%d,gid=%d,mode=0700", cred.Uid, cred.Gid)
	if err := unix.Mount("hugetlbfs", dir, "hugetlbfs", unix.MS_NOSUID|unix.MS_NODEV|unix.MS_NOEXEC, options); err != nil {
		os.Remove(dir)
		return "", nil, fmt.Errorf("latency: hugepages (are huge pages set aside on the host?): %w", err)
	}
	return dir, func() {
		if err := unix.Unmount(dir, 0); err != nil {
			unix.Unmount(dir, unix.MNT_DETACH)
		}
		os.Remove(dir)
	}, nil
}

// helperGiveNic hands over an interface the operator has listed, into a
// network namespace of the caller's, and takes it back afterwards.
func helperGiveNic(req helperRequest, cred *unix.Ucred, ns *os.File) (func(), error) {
	if err := helperOwnsNetwork(cred, ns); err != nil {
		return nil, err
	}
	rules, err := helperLatency()
	if err != nil {
		return nil, err
	}
	nic := Nic{Name: req.Name, Address: req.Addr, Gateway: req.Gateway}
	if !nicRE.MatchString(nic.Name) || !slices.Contains(rules.nics, nic.Name) {
		return nil, fmt.Errorf("latency: this host does not hand %s to capsules run without root; that takes a `nic %s` line in %s", strconv.Quote(nic.Name), nic.Name, hostLatency)
	}
	if nic.Address != "" {
		if _, err := netlink.ParseAddr(nic.Address); err != nil {
			return nil, errors.New("latency: nic.address must look like 10.0.0.5/24")
		}
	}
	if nic.Gateway != "" && (net.ParseIP(nic.Gateway) == nil || nic.Address == "") {
		return nil, errors.New("latency: nic.gateway must be an IP address, and needs nic.address")
	}
	return handOverNic(ns, nic)
}

func helperBind(addr string) (*os.File, error) {
	_, portText, err := net.SplitHostPort(addr)
	port, perr := strconv.Atoi(portText)
	if err != nil || perr != nil || port < 1 || port > 1023 {
		return nil, errors.New("the helper only opens ports below 1024; any user can open the others")
	}
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	defer l.Close()
	return l.(*net.TCPListener).File()
}

// helperDirs makes the two directories one user's images and mounts live in.
// Both chains are root's; the mounts are only visible to that user.
func helperDirs(cred *unix.Ucred, kind, name string) (images, mount string, err error) {
	uid := strconv.Itoa(int(cred.Uid))
	images = filepath.Join(helperHome, uid, kind)
	if err = os.MkdirAll(images, 0o700); err != nil {
		return
	}
	userMounts := filepath.Join(helperMounts, uid)
	if err = os.MkdirAll(userMounts, 0o750); err != nil {
		return
	}
	if err = os.Chown(userMounts, 0, int(cred.Gid)); err != nil {
		return
	}
	if err = os.Chmod(helperMounts, 0o755); err != nil {
		return
	}
	mount = filepath.Join(userMounts, kind, name)
	err = os.MkdirAll(filepath.Dir(mount), 0o755)
	return
}

func helperOpenVolume(req helperRequest, cred *unix.Ucred) (string, func(), error) {
	if !helperUnitRE.MatchString(req.Unit) || !nameRE.MatchString(req.Name) {
		return "", nil, errors.New("not a volume name")
	}
	if _, err := parseSizeText(req.Size); err != nil {
		return "", nil, err
	}
	images, mount, err := helperDirs(cred, "volumes", req.Unit+"/"+req.Name)
	if err != nil {
		return "", nil, err
	}
	images = filepath.Join(images, req.Unit)
	if err := os.MkdirAll(images, 0o700); err != nil {
		return "", nil, err
	}
	image := filepath.Join(images, req.Name+".img")
	// One capsule at a time: the same filesystem is never mounted twice. A
	// capsule restarting may find the last one's helper still letting go.
	lock, err := os.OpenFile(image+".lock", os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return "", nil, err
	}
	for attempt := 0; ; attempt++ {
		if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err == nil {
			break
		}
		if attempt == 50 {
			lock.Close()
			return "", nil, errors.New("the volume is in use by another running capsule")
		}
		time.Sleep(100 * time.Millisecond)
	}
	data, closeVolume, err := openImageVolume(image, mount, req.Size, req.Encrypt)
	if err != nil {
		lock.Close()
		return "", nil, err
	}
	release := func() { closeVolume(); lock.Close() }
	if err := helperHandOver(data, cred); err != nil {
		release()
		return "", nil, err
	}
	return data, release, nil
}

func helperOpenStore(req helperRequest, cred *unix.Ucred) (string, func(), error) {
	if !helperHashRE.MatchString(req.Hash) || req.Bytes < 0 || req.Bytes > 1<<40 {
		return "", nil, errors.New("not a sealed rootfs")
	}
	kind := "sealed"
	if req.Plain {
		if req.Count < 0 || req.Count > 1<<26 {
			return "", nil, errors.New("not a rootfs")
		}
		kind = "guarded"
	}
	images, mount, err := helperDirs(cred, kind, "x")
	if err != nil {
		return "", nil, err
	}
	var data string
	var release func()
	if req.Plain {
		data, release, err = openGuardedStoreAt(images, filepath.Dir(mount), req.Hash, req.Bytes, int64(req.Count))
	} else {
		data, release, err = openSealedStoreAt(images, filepath.Dir(mount), req.Hash, req.Bytes)
	}
	if err != nil {
		return "", nil, err
	}
	if err := helperHandOver(data, cred); err != nil {
		release()
		return "", nil, err
	}
	return data, release, nil
}

// helperHandOver gives the top directory of a volume or store to the user
// whose capsule will use it, and closes it to everyone else. The capsule's
// root is that user. Nothing beneath the directory is touched.
func helperHandOver(data string, cred *unix.Ucred) error {
	var st unix.Stat_t
	if err := unix.Lstat(data, &st); err != nil {
		return err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFDIR {
		return errors.New("the volume's data directory is not a directory")
	}
	if st.Uid == cred.Uid {
		return nil // handed over on an earlier run; how open it is has been the user's to decide since
	}
	if err := os.Lchown(data, int(cred.Uid), int(cred.Gid)); err != nil {
		return err
	}
	return os.Chmod(data, 0o700)
}
