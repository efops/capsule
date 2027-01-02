//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// `capsule doctor` says whether this host is ready to run capsules: each
// thing capsule needs of it on a line, and for one that is missing what to
// do and the page that says how. With a capsule it also goes through every
// check a start makes (as `inspect -explain` does) and through what the
// capsule asks for that the host does not have.
//
// It changes nothing: no host secret is made, no ledger id is recorded, no
// module is loaded and no file is written. Two things can only be found out
// by trying them, and are tried in a process that ends at once and leaves
// nothing: making a user namespace, and being given a cgroup to manage by
// the user's systemd session (a scope that is gone when the process is).
//
// Nothing here decides anything. A start goes by what it finds when it is
// made; these lines are made with the same parts, so that they say the same.

// Where the pages are that say how.
const (
	docsHostNeeds = "https://runcapsule.io/docs/install/#1-what-the-host-needs"
	docsFaults    = "https://runcapsule.io/docs/install/#8-if-installation-goes-wrong"
	docsTeam      = "https://runcapsule.io/docs/install/#5-set-up-for-your-team"
)

// hostState is what the checks of a host found that the checks of a capsule go by.
type hostState struct {
	root        bool
	helper      bool     // without root: the helper answers this user
	helperTurn  string   // without root and without it: how to have it
	controllers []string // of the cgroup this user's capsules are made in; nil if that could not be told
	mesh        check    // what a capsule on the mesh needs
	sized       check    // what a volume with a size needs
	encrypted   check    // what an encrypted volume needs
}

// kernelAtLeast reports whether a kernel release, as in 6.8.0-90-generic, is
// the given version or newer; told is false where it cannot be read.
func kernelAtLeast(release string, major, minor int) (ok, told bool) {
	parts := strings.SplitN(release, ".", 3)
	if len(parts) < 2 {
		return false, false
	}
	digits := func(s string) (int, bool) {
		end := 0
		for end < len(s) && s[end] >= '0' && s[end] <= '9' {
			end++
		}
		n, err := strconv.Atoi(s[:end])
		return n, err == nil
	}
	a, okA := digits(parts[0])
	b, okB := digits(parts[1])
	if !okA || !okB {
		return false, false
	}
	return a > major || (a == major && b >= minor), true
}

// probe runs this program again to try one thing, and returns what it said.
func probe(what string, attr *syscall.SysProcAttr, wrap ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	argv := append(slices.Clone(wrap), self, "__probe", what)
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.SysProcAttr = attr
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(errOut.String()); msg != "" {
			return "", fmt.Errorf("%s", msg)
		}
		return "", err
	}
	return strings.TrimSpace(out.String()), nil
}

// cmdProbe is the other end of probe. It prints one line and ends.
func cmdProbe(args []string) error {
	if len(args) != 1 {
		return errors.New("internal")
	}
	switch args[0] {
	case "userns":
		// What the first process of a capsule does first: keep its mounts to
		// itself. A host that restricts user namespaces lets one be made and
		// then refuses this in it.
		if err := unix.Mount("", "/", "", unix.MS_REC|unix.MS_PRIVATE, ""); err != nil {
			if errors.Is(err, unix.EACCES) || errors.Is(err, unix.EPERM) {
				fmt.Println("restricted")
				return nil
			}
			fmt.Println("error " + err.Error())
			return nil
		}
		fmt.Println("ok")
	case "cgroup":
		own, err := ownCgroup()
		if err != nil || unix.Access(own, unix.W_OK) != nil {
			fmt.Println("no")
			return nil
		}
		fmt.Println("ok " + firstLine(filepath.Join(own, "cgroup.controllers")))
	default:
		return errors.New("internal")
	}
	return nil
}

// wireguard says whether the kernel can make a WireGuard interface, without loading anything.
func wireguard() (bool, string) {
	if _, err := os.Stat("/sys/module/wireguard"); err == nil {
		return true, "the wireguard module is loaded"
	}
	release := firstLine("/proc/sys/kernel/osrelease")
	for _, dir := range []string{"/lib/modules/", "/usr/lib/modules/", "/run/booted-system/kernel-modules/lib/modules/"} {
		if found, _ := filepath.Glob(dir + release + "/kernel/drivers/net/wireguard/wireguard.ko*"); len(found) > 0 {
			return true, "the wireguard module is there, and the kernel loads it when a tunnel is first made"
		}
		if raw, err := os.ReadFile(dir + release + "/modules.builtin"); err == nil && strings.Contains(string(raw), "/wireguard.ko") {
			return true, "WireGuard is built into this kernel"
		}
	}
	return false, "this kernel has no wireguard module"
}

// helperState says whether the helper answers this user, and if not, why and what would have it.
func helperState() (answers bool, why, turn string) {
	if helperAnswers() {
		return true, "", ""
	}
	name := strconv.Itoa(os.Getuid())
	if u, err := user.Current(); err == nil {
		name = u.Username
	}
	start := "sudo systemctl enable --now capsule-helper.socket"
	if !hasSystemd() {
		start = "rc-update add capsule-helper default && rc-service capsule-helper start (as root)"
	}
	if helperSocket() == "off" {
		return false, "the helper is turned off for this command (CAPSULE_HELPER=off)", "take CAPSULE_HELPER out of the environment"
	}
	if _, err := os.Stat(helperSocket()); err != nil {
		return false, "the helper is not installed or not started (" + helperSocket() + " is not there)", "run the installer, or: " + start
	}
	g, err := user.LookupGroup("capsule")
	if err != nil {
		return false, "the helper answers members of the capsule group, and this host has no such group", "run the installer again: it makes the group"
	}
	gid, _ := strconv.Atoi(g.Gid)
	if groups, err := os.Getgroups(); err == nil && !slices.Contains(groups, gid) && os.Getgid() != gid {
		listed := false
		if raw, err := os.ReadFile("/etc/group"); err == nil {
			for _, line := range strings.Split(string(raw), "\n") {
				if f := strings.Split(line, ":"); len(f) == 4 && f[0] == "capsule" {
					listed = slices.Contains(strings.Split(f[3], ","), name)
				}
			}
		}
		if listed {
			return false, "this user is in the capsule group, but this login is from before that", "log in again"
		}
		return false, "the helper answers members of the capsule group, and this user is not one", "sudo usermod -aG capsule " + name + " (on Alpine: adduser " + name + " capsule), then log in again"
	}
	return false, "the helper does not answer", start
}

// hostChecks is what this host is to capsule: what every capsule needs of
// it, and what only some ask for.
func hostChecks(keys trustSet, keysErr error) (need, some []check, st hostState) {
	add := func(to *[]check, c check) check { *to = append(*to, c); return c }
	pass := func(name, detail string) check { return check{Name: name, Result: "pass", Detail: detail} }
	fail := func(name, detail, turn, see string) check {
		return check{Name: name, Result: "fail", Detail: detail, Turn: turn, See: see}
	}
	absent := func(name, detail, turn, see string) check {
		return check{Name: name, Result: "absent", Detail: detail, Turn: turn, See: see}
	}
	st.root = realRoot()

	// ---- what every capsule needs ----
	release := firstLine("/proc/sys/kernel/osrelease")
	switch ok, told := kernelAtLeast(release, 5, 11); {
	case !told:
		add(&need, check{Name: "kernel", Result: "unknown", Detail: fmt.Sprintf("cannot read its version (%q); capsule needs Linux 5.11 or newer", release), See: docsHostNeeds})
	case !ok:
		add(&need, fail("kernel", release+": capsule needs Linux 5.11 or newer", "a newer kernel, or a newer release of the distribution", docsHostNeeds))
	default:
		add(&need, pass("kernel", release))
	}

	cgroups := false
	if raw, err := os.ReadFile(cgroupFS + "/cgroup.controllers"); err != nil {
		turn := "boot with systemd.unified_cgroup_hierarchy=1, or use a newer distribution"
		if !hasSystemd() {
			turn = `set rc_cgroup_mode="unified" in /etc/rc.conf, then: rc-update add cgroups boot && rc-service cgroups start`
		}
		add(&need, fail("cgroup v2", "cgroup v2 is not mounted at "+cgroupFS, turn, docsFaults))
	} else {
		cgroups = true
		have := strings.Fields(string(raw))
		var missing []string
		for _, c := range []string{"cpu", "memory", "pids"} {
			if !slices.Contains(have, c) {
				missing = append(missing, c)
			}
		}
		if len(missing) > 0 {
			add(&need, fail("cgroup v2", "mounted, but without the "+strings.Join(missing, " and ")+" controller: limits that go by it cannot be set",
				"a kernel with that controller, and nothing on its command line that turns it off (cgroup_disable=)", docsHostNeeds))
		} else {
			add(&need, pass("cgroup v2", "mounted at "+cgroupFS+", with cpu, memory and pids"))
		}
		if st.root {
			st.controllers = have
		}
	}

	if _, err := unix.PrctlRetInt(unix.PR_GET_SECCOMP, 0, 0, 0, 0); err != nil {
		add(&need, fail("seccomp", "this kernel cannot filter system calls", "a kernel built with CONFIG_SECCOMP_FILTER", docsHostNeeds))
	} else if actions := firstLine("/proc/sys/kernel/seccomp/actions_avail"); !slices.Contains(strings.Fields(actions), "kill_process") {
		add(&need, fail("seccomp", "this kernel's filter cannot end a process that makes a call it may not (kill_process)", "a newer kernel", docsHostNeeds))
	} else {
		add(&need, pass("seccomp", "the kernel filters system calls"))
	}

	switch {
	case hasSystemd():
		add(&need, pass("services", "systemd"))
	case fileExists("/sbin/openrc-run") || fileExists("/usr/sbin/openrc-run"):
		add(&need, pass("services", "OpenRC, with capsule's own stand-ins for what systemd does elsewhere"))
	default:
		add(&need, absent("services", "neither systemd nor OpenRC: a capsule runs, but nothing here keeps one as a service", "", docsHostNeeds))
	}

	if st.root {
		add(&need, pass("as", "root: capsule makes the cgroups and the namespaces itself"))
		// Whether the host's other users could is told from its settings, since root cannot try it as them.
		switch {
		case firstLine("/proc/sys/user/max_user_namespaces") == "0":
			add(&some, absent("without root", "user namespaces are turned off (user.max_user_namespaces is 0): only root runs capsules here", "sudo sysctl user.max_user_namespaces=15000, and the same line in /etc/sysctl.d/", docsFaults))
		case firstLine("/proc/sys/kernel/unprivileged_userns_clone") == "0":
			add(&some, absent("without root", "ordinary users may not make user namespaces (kernel.unprivileged_userns_clone is 0): only root runs capsules here", "sudo sysctl kernel.unprivileged_userns_clone=1, and the same line in /etc/sysctl.d/", docsFaults))
		case firstLine("/proc/sys/kernel/apparmor_restrict_unprivileged_userns") == "1" && !fileExists("/etc/apparmor.d/capsule"):
			add(&some, absent("without root", "the host restricts user namespaces, and capsule's AppArmor profile is missing: only root runs capsules here", "run the installer again", docsFaults))
		default:
			add(&some, pass("without root", "nothing in this host's settings stops its other users; `capsule doctor` as one of them tries it"))
		}
	} else {
		add(&need, pass("as", "an ordinary user, without root: in a user namespace"))
		out, err := probe("userns", &syscall.SysProcAttr{
			Cloneflags:  syscall.CLONE_NEWUSER | syscall.CLONE_NEWNS,
			UidMappings: []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getuid(), Size: 1}},
			GidMappings: []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getgid(), Size: 1}},
			Pdeathsig:   syscall.SIGKILL,
		})
		switch {
		case err != nil:
			turn := "the host's administrator has to allow them, or capsules are run with root here"
			if firstLine("/proc/sys/user/max_user_namespaces") == "0" {
				turn = "sudo sysctl user.max_user_namespaces=15000, and the same line in /etc/sysctl.d/"
			} else if firstLine("/proc/sys/kernel/unprivileged_userns_clone") == "0" {
				turn = "sudo sysctl kernel.unprivileged_userns_clone=1, and the same line in /etc/sysctl.d/"
			}
			add(&need, fail("user namespaces", fmt.Sprintf("this user may not make one (%v)", err), turn, docsFaults))
		case out == "restricted":
			self, _ := os.Executable()
			turn := "the AppArmor profile is missing: run the installer again"
			if self != "/usr/local/bin/capsule" && self != "/usr/bin/capsule" {
				turn = "the AppArmor profile is for the installed capsule, and this one is " + self + ": install it, or run the installer again"
			}
			add(&need, fail("user namespaces", "the host restricts user namespaces", turn, docsFaults))
		case out != "ok":
			add(&need, check{Name: "user namespaces", Result: "unknown", Detail: "trying one gave: " + strings.TrimPrefix(out, "error ")})
		default:
			add(&need, pass("user namespaces", "this user may make one, and mount in it"))
		}

		if cgroups {
			var out string
			var err error
			how := "from the capsule helper"
			if systemdRun, lookErr := exec.LookPath("systemd-run"); lookErr == nil && hasSystemd() {
				how = "from this user's systemd session"
				out, err = probe("cgroup", nil, systemdRun, "--user", "--scope", "--quiet", "--collect", "-p", "Delegate=yes", "--")
			} else if out, err = probe("cgroup", nil); err == nil && !strings.HasPrefix(out, "ok") && helperAnswers() {
				// Without systemd the helper gives each run a cgroup of its
				// own, which stays, empty, until the helper's next request.
				// So it is not asked for one here: that it answers this user
				// is what a run goes by, and what it hands on is the host's.
				out = "ok " + firstLine(cgroupFS+"/cgroup.controllers")
			} else if err == nil && strings.HasPrefix(out, "ok") {
				how = "one this user was already given"
			}
			name := strconv.Itoa(os.Getuid())
			if u, uerr := user.Current(); uerr == nil {
				name = u.Username
			}
			switch {
			case err == nil && strings.HasPrefix(out, "ok"):
				st.controllers = strings.Fields(strings.TrimPrefix(out, "ok"))
				var used []string // of them, the ones capsule sets limits by
				for _, c := range st.controllers {
					if slices.Contains([]string{"cpu", "cpuset", "io", "memory", "pids"}, c) {
						used = append(used, c)
					}
				}
				add(&need, pass("own cgroup", how+", with "+strings.Join(used, ", ")))
			case hasSystemd():
				add(&need, fail("own cgroup", "no cgroup this user may manage: this is not a login session that systemd gave one",
					"log in properly (not through `su`, and not as a bare command over SSH), or: sudo loginctl enable-linger "+name, docsFaults))
			default:
				add(&need, fail("own cgroup", "no cgroup this user may manage: the capsule helper is not available to this user, and this host has no systemd to give them one",
					"be in the capsule group (adduser "+name+" capsule, then log in again) with the capsule-helper service started", docsHostNeeds))
			}
		}
	}

	switch {
	case keysErr != nil:
		add(&need, fail("trusted keys", keysErr.Error(), "take that file out of the folder, or put a key made by `capsule keygen` in its place", docsTeam))
	case len(keys) == 0:
		where := trustDir
		if own := filepath.Join(configDir(), "trust.d"); own != trustDir {
			where += " (or, for this user alone, in " + own + ")"
		}
		add(&need, fail("trusted keys", "no trusted keys: this host runs nothing until it trusts the key of whoever seals for it",
			"put their .pub file in "+where+", or pass -trust <file>", docsTeam))
	default:
		ids := make([]string, 0, len(keys))
		for id := range keys {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		shown := strings.Join(ids[:min(len(ids), 3)], ", ")
		if len(ids) > 3 {
			shown += fmt.Sprintf(" and %d more", len(ids)-3)
		}
		add(&need, pass("trusted keys", fmt.Sprintf("%d: %s", len(ids), shown)))
	}

	switch id, err := hostID(); {
	case err == nil:
		add(&need, pass("host secret", "in "+filepath.Join(configDir(), "host.key")+"; this host's id is "+id))
	case errors.Is(err, errNoHostSecret):
		add(&need, pass("host secret", "none yet: it is made the first time it is needed"))
	default:
		add(&need, fail("host secret", err.Error(), "", ""))
	}

	var requires []string
	var requireErr error
	for _, word := range []string{"outer", "verity"} {
		on, err := hostRequires(word)
		if err != nil {
			requireErr = err
		} else if on {
			requires = append(requires, word)
		}
	}
	rules, _ := filepath.Glob(filepath.Join(configDir(), "policy.d", "*.cue"))
	switch {
	case requireErr != nil:
		add(&need, fail("own rules", requireErr.Error(), "mend that line", ""))
	case len(requires) == 0 && len(rules) == 0:
		add(&need, pass("own rules", "none: it runs whatever a trusted key sealed"))
	default:
		var parts []string
		if len(requires) > 0 {
			parts = append(parts, "requires "+strings.Join(requires, " and "))
		}
		if len(rules) > 0 {
			parts = append(parts, fmt.Sprintf("%d in %s", len(rules), filepath.Join(configDir(), "policy.d")))
		}
		add(&need, pass("own rules", strings.Join(parts, "; ")))
	}

	// ---- what only some capsules ask for ----
	if !st.root {
		var why string
		st.helper, why, st.helperTurn = helperState()
		if st.helper {
			add(&some, pass("helper", "answers this user: volumes with a size, and what "+hostLatency+" allows"))
		} else {
			add(&some, absent("helper", why+": without root, a volume with a size and anything under latency are refused", st.helperTurn, docsTeam))
		}
	}

	hasWireguard, wireguardHow := wireguard()
	switch {
	case st.root && hasWireguard, st.helper && hasWireguard:
		st.mesh = pass("mesh", wireguardHow)
	case st.root:
		st.mesh = absent("mesh", wireguardHow+": a capsule on the mesh, or a cell, is refused", "install your distribution's WireGuard kernel module (`sudo modprobe wireguard` tries it)", docsFaults)
	case fileExists("/dev/net/tun"):
		st.mesh = pass("mesh", "the tunnel runs inside capsule itself (/dev/net/tun)")
	default:
		st.mesh = absent("mesh", "/dev/net/tun is not there, and without root and the helper the tunnel goes through it: a capsule on the mesh, or a cell, is refused", "sudo modprobe tun", docsFaults)
	}
	add(&some, st.mesh)

	mkfs, mkfsErr := findTool("mkfs.ext4")
	switch {
	case mkfsErr != nil:
		st.sized = absent("sized volumes", "mkfs.ext4 is not installed: a volume with a size is refused", "install the package e2fsprogs", docsFaults)
	case !st.root && !st.helper:
		st.sized = absent("sized volumes", "a volume with a size needs root or the capsule helper", st.helperTurn, docsTeam)
	default:
		st.sized = pass("sized volumes", "mkfs.ext4 is installed ("+mkfs+")")
	}
	add(&some, st.sized)

	switch cryptsetup, err := findTool("cryptsetup"); {
	case st.sized.Result != "pass":
		st.encrypted = absent("encrypted volumes", "an encrypted volume is a volume with a size, which this host cannot make", st.sized.Turn, st.sized.See)
	case err == nil:
		st.encrypted = pass("encrypted volumes", "cryptsetup is installed ("+cryptsetup+")")
	case fileExists("/sys/fs/ext4/features/encryption"):
		st.encrypted = check{Name: "encrypted volumes", Result: "unknown", Detail: "cryptsetup is not installed. This kernel's ext4 says it can encrypt, which capsule finds out for certain when it makes such a volume",
			Turn: "install the package cryptsetup", See: docsHostNeeds}
	default:
		st.encrypted = absent("encrypted volumes", "cryptsetup is not installed: an encrypted volume is refused", "install the package cryptsetup", docsHostNeeds)
	}
	add(&some, st.encrypted)

	if host, err := findGPUs(gpuRoot()); err != nil {
		add(&some, absent("gpus", err.Error()+": a capsule that asks for gpus is refused", "", ""))
	} else if _, err := host.grant(&Gpus{All: true}); err != nil {
		add(&some, fail("gpus", strings.TrimPrefix(err.Error(), "gpus: "), "", ""))
	} else {
		models := map[string]int{}
		for _, d := range host.Devices {
			models[d.Model]++
		}
		var parts []string
		for model, n := range models {
			parts = append(parts, fmt.Sprintf("%d × %s", n, model))
		}
		sort.Strings(parts)
		detail := fmt.Sprintf("%s, driver %s", strings.Join(parts, ", "), host.Version)
		if _, ok := gpuRooms(dmemTop, host.Devices); !ok {
			detail += "; their memory cannot be shared out between capsules (that takes Linux 6.14 or newer)"
		}
		add(&some, pass("gpus", detail))
	}

	if raw, err := os.ReadFile(filepath.Join(configDir(), "ledger")); os.IsNotExist(err) {
		add(&some, absent("fleet", "this host is in no fleet: no ledger is named in "+filepath.Join(configDir(), "ledger")+". A capsule whose policy says fleet is refused", "", ""))
	} else if err != nil {
		add(&some, fail("fleet", err.Error(), "", ""))
	} else {
		where := strings.TrimSpace(string(raw))
		if u, err := url.Parse(where); err == nil {
			where = u.Scheme + "://" + u.Host + u.Path // what follows a ? is left out
		}
		if l, err := openLedger(); err != nil {
			add(&some, fail("fleet", fmt.Sprintf("the ledger at %s: %v", where, strings.TrimPrefix(err.Error(), "ledger: ")), "the ledger must be reachable from this host, and be the fleet's", ""))
		} else if l == nil {
			add(&some, absent("fleet", "this host is in no fleet", "", ""))
		} else {
			add(&some, pass("fleet", "the ledger at "+where+" answers, and is the fleet's"))
		}
	}

	store := filepath.Join(dataDir(), "store")
	kind, _ := storeFilesystem(store)
	if kind == "" {
		kind = "a filesystem that cannot be named"
	}
	if guardMode() == "image" {
		add(&some, pass("stored files", "each capsule is kept in an ext4 filesystem of its own, under fs-verity, as the store's ("+kind+") has none"))
	} else {
		add(&some, check{Name: "stored files", Result: "unknown", Detail: "the store is on " + kind + ". Whether the kernel guards what is kept there (fs-verity) is found by writing a file, which this command does not do: `capsule guard` says"})
	}
	return need, some, st
}

// capsuleNeeds is what the capsule in dir asks of a host, beyond what a
// start checks of the capsule itself, and whether this host has it. It goes
// by the manifest as it lies there: whether that is the sealed one is said
// by the checks before these.
func capsuleNeeds(dir string, st hostState) []check {
	raw, err := os.ReadFile(filepath.Join(dir, "capsule.json"))
	if err != nil {
		return nil
	}
	m, err := parseManifest(raw)
	if err != nil {
		return nil
	}
	var out []check
	pass := func(name, detail string) { out = append(out, check{Name: name, Result: "pass", Detail: detail}) }
	fail := func(name, detail, turn, see string) {
		out = append(out, check{Name: name, Result: "fail", Detail: detail, Turn: turn, See: see})
	}
	// from is one of the host's own lines, said of this capsule: what the
	// host lacks is now what stands in this capsule's way.
	from := func(name, has string, c check) {
		c.Name = name
		switch c.Result {
		case "absent":
			c.Result = "fail"
		case "pass":
			c.Detail = has
		}
		out = append(out, c)
	}
	if m.Kind == "data" {
		pass("kind", "data: it holds only files and is not run. A host is given it with `capsule data add`")
		return out
	}
	if seal, err := readSeal(dir); err == nil && seal.Encrypted {
		if outer, err := hostRequires("outer"); err == nil && outer {
			if !underOwnCipher(archiveMark(filepath.Join(dir, "rootfs.enc"))) {
				fail("own cipher", "this host requires capsule's own cipher over an encrypted capsule, and this one was sealed without -outer", "seal it again with -outer", "")
			} else {
				pass("own cipher", "sealed with -outer, as this host requires")
			}
		}
	}
	if m.meshed() {
		from("network "+m.Network, st.mesh.Detail, st.mesh)
	}
	for _, v := range m.Volumes {
		switch {
		case v.Encrypt:
			from("volume "+v.Name, v.Size+", encrypted: this host can make it", st.encrypted)
		case v.Size != "":
			from("volume "+v.Name, v.Size+": this host can make it", st.sized)
		}
	}
	var wants []string
	if m.Limits.Memory != "" {
		wants = append(wants, "memory")
	}
	if m.Limits.CPUs > 0 {
		wants = append(wants, "cpu")
	}
	if m.Limits.Pids > 0 {
		wants = append(wants, "pids")
	}
	if len(wants) > 0 && st.controllers != nil {
		var missing []string
		for _, c := range wants {
			if !slices.Contains(st.controllers, c) {
				missing = append(missing, c)
			}
		}
		if len(missing) > 0 {
			fail("limits", "it sets a limit that goes by the "+strings.Join(missing, " and ")+" controller, which is not available to this user",
				"have systemd hand it to users: `Delegate=cpu cpuset io memory pids` under [Service] in /etc/systemd/system/user@.service.d/delegate.conf, then log in again", docsHostNeeds)
		} else {
			pass("limits", "on "+strings.Join(wants, ", ")+", which this host can set")
		}
	}
	if l := m.Latency; l != nil {
		rules, err := readLatencyRules(latencyFile())
		switch {
		case err != nil:
			fail("latency", err.Error(), "mend that line", "")
		case !st.root && !st.helper:
			fail("latency", "what it asks for under latency needs root, or the capsule helper", st.helperTurn, docsTeam)
		default:
			var lacks []string
			if l.Cores > len(rules.cores) {
				lacks = append(lacks, fmt.Sprintf("%d dedicated core(s), and this host has set %d aside (a line like `cores 2-7`)", l.Cores, len(rules.cores)))
			}
			if !st.root {
				if l.MemoryLock && !rules.memoryLock {
					lacks = append(lacks, "to lock its memory (a `memory_lock` line)")
				}
				if l.Realtime && !rules.realtime {
					lacks = append(lacks, "real-time priority (a `realtime` line)")
				}
				if l.Hugepages && !rules.hugepages {
					lacks = append(lacks, "huge pages (a `hugepages` line)")
				}
				if l.Nic != nil && !slices.Contains(rules.nics, l.Nic.Name) {
					lacks = append(lacks, "the interface "+l.Nic.Name+" (a line `nic "+l.Nic.Name+"`)")
				}
			}
			if len(lacks) > 0 {
				fail("latency", "it asks for "+strings.Join(lacks, "; "), "those lines go in "+latencyFile(), "")
			} else {
				pass("latency", "what it asks for, "+latencyFile()+" allows")
			}
		}
	}
	return out
}

// cmdDoctor is `capsule doctor` and `capsule doctor <dir>`.
func cmdDoctor(args []string) error {
	fl := flag.NewFlagSet("doctor", flag.ExitOnError)
	var trust trustFlag
	fl.Var(&trust, "trust", "extra trusted public key file")
	asJSON := fl.Bool("json", false, "as JSON")
	fl.Parse(args)
	if fl.NArg() > 1 {
		return errors.New("usage: capsule doctor [-json]\n       capsule doctor [-trust <pub>] [-json] <dir>")
	}
	lookOnly = true
	dir := fl.Arg(0)
	keys, keysErr := loadTrust(trust)
	need, some, st := hostChecks(keys, keysErr)
	var ofCapsule []check
	if dir != "" {
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			return fmt.Errorf("%s is not a capsule: a capsule is a folder", dir)
		}
		ofCapsule = append(explainHere(dir, keys, time.Now()), capsuleNeeds(dir, st)...)
	}
	var wrong []check
	for _, c := range slices.Concat(need, some, ofCapsule) {
		if c.Result == "fail" {
			wrong = append(wrong, c)
		}
	}
	if *asJSON {
		out := map[string]any{"version": versionString(), "ready": len(wrong) == 0, "host": need}
		if dir == "" {
			out["some"] = some
		} else {
			out["capsule"] = ofCapsule
			if m, _, err := loadManifest(dir); err == nil {
				out["name"] = m.Name
			}
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		enc.Encode(out)
		if len(wrong) > 0 {
			return exitError(1)
		}
		return nil
	}
	fmt.Println("this host, for any capsule")
	printChecks("  ", need)
	if dir == "" {
		fmt.Println("\nwhat only some capsules ask for")
		printChecks("  ", some)
	} else {
		fmt.Println("\nthis capsule (" + dir + ")")
		printChecks("  ", ofCapsule)
	}
	fmt.Println()
	things := fmt.Sprintf("%d things stand", len(wrong))
	if len(wrong) == 1 {
		things = "one thing stands"
	}
	switch {
	case len(wrong) == 0 && dir == "":
		fmt.Println("ready: this host can run capsules")
	case len(wrong) == 0:
		fmt.Println("ready: this host would run it")
	case dir == "":
		fmt.Printf("not ready: %s in the way, marked NO above\n", things)
	default:
		fmt.Printf("would refuse: %s in the way, marked NO above\n", things)
	}
	if len(wrong) > 0 {
		return exitError(1)
	}
	return nil
}
