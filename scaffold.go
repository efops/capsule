package main

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const version = "0.24.0"

// candidate is set by the release build of a release candidate ("rc.1") and
// is empty in every other build: a candidate of 0.22.0 reports 0.22.0-rc.1,
// and the release that follows it, built from the same source, 0.22.0.
var candidate string

// versionString is the version this program reports.
func versionString() string {
	if candidate != "" {
		return version + "-" + candidate
	}
	return version
}

var notNameChar = regexp.MustCompile(`[^a-z0-9-]+`)

// cmdInit creates a capsule directory: a starter manifest and a rootfs,
// empty or filled from a directory or a rootfs tarball.
func cmdInit(args []string) error {
	fl := flag.NewFlagSet("init", flag.ExitOnError)
	from := fl.String("rootfs", "", "fill the rootfs from this directory or .tar/.tar.gz archive")
	agent := fl.Bool("agent", false, "a capsule for the tools of an agent: it runs what it is given on its input, in a workspace, with no network and a limit on how long a run may last")
	fl.Parse(args)
	if fl.NArg() != 1 {
		return errors.New("usage: capsule init [-agent] [-rootfs <dir or tarball>] <dir>")
	}
	dir := fl.Arg(0)
	manifest := filepath.Join(dir, "capsule.json")
	if _, err := os.Stat(manifest); err == nil {
		return fmt.Errorf("%s already exists", manifest)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	name := strings.Trim(notNameChar.ReplaceAllString(strings.ToLower(filepath.Base(abs)), "-"), "-")
	if !nameRE.MatchString(name) {
		name = "app"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := fillRootfs(*from, filepath.Join(dir, "rootfs")); err != nil {
		return err
	}
	m := Manifest{
		Name:    name,
		Command: []string{"/bin/sh", "-c", "echo hello from " + name},
		Limits:  Limits{Memory: "256M", CPUs: 1, Pids: 256},
	}
	if *agent {
		// What an agent writes is given to this capsule as input and is
		// never something the host is asked to trust: the sealed command
		// is the shell that reads it. It may write to its workspace and
		// to /tmp, reach no network, and a run that is not over in ten
		// minutes is ended.
		m = Manifest{
			Name:    name,
			Command: []string{"/bin/sh", "-c", "cd /workspace && exec /bin/sh -s"},
			Volumes: []Volume{{Name: "workspace", Path: "/workspace"}},
			Limits:  Limits{Memory: "512M", CPUs: 1, Pids: 128, Time: "10m"},
		}
	}
	out, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(manifest, append(out, '\n'), 0o644); err != nil {
		return err
	}
	if *agent {
		fmt.Printf("created %s, a capsule for an agent's tools\n"+
			"  it runs the shell script it is given on its input, in /workspace, which is kept between runs\n"+
			"  no network, 512M of memory, one CPU, 128 processes, and a run is ended after 10m\n"+
			"next: put the programs it may use in %s (a shell at /bin/sh at the least), edit %s,\n"+
			"      then `capsule seal -key <key> %s` and `echo 'echo hello' | capsule run %s`\n", dir, filepath.Join(dir, "rootfs"), manifest, dir, dir)
		return nil
	}
	fmt.Printf("created %s\nnext: edit %s, then `capsule seal -key <key> %s` and `capsule run %s`\n", dir, manifest, dir, dir)
	return nil
}

// fillRootfs creates dst empty, or from a directory or a .tar/.tar.gz archive.
func fillRootfs(from, dst string) error {
	info, err := os.Stat(from)
	switch {
	case from == "":
		return os.Mkdir(dst, 0o755)
	case err != nil:
		return err
	case info.IsDir():
		return copyTree(from, dst)
	}
	f, err := os.Open(from)
	if err != nil {
		return err
	}
	defer f.Close()
	var in io.Reader = bufio.NewReader(f)
	if magic, _ := in.(*bufio.Reader).Peek(2); len(magic) == 2 && magic[0] == 0x1f && magic[1] == 0x8b {
		if in, err = gzip.NewReader(in); err != nil {
			return err
		}
	}
	skipped, err := unpackTar(tar.NewReader(in), dst, false)
	if skipped > 0 {
		fmt.Printf("skipped %d device nodes or fifos; a capsule gets its own /dev\n", skipped)
	}
	return err
}

// cmdInspect describes a capsule and says whether this host would run it now, and if not, why.
func cmdInspect(args []string) error {
	fl := flag.NewFlagSet("inspect", flag.ExitOnError)
	var trust trustFlag
	fl.Var(&trust, "trust", "extra trusted public key file")
	var fleet trustFlag
	fl.Var(&fleet, "fleet", "say for each of these hosts whether it would run the capsule, from what it said of itself in the ledger: `tissue` for the hosts of the tissue, or a host file (repeat for more)")
	against := fl.String("against", "", "an older release of the capsule: say what has changed in what a host decides by")
	maxAge := fl.Duration("max-age", 0, "with -fleet: how old what a host said of itself may be, as in 2m or 6h; for a host whose word is older the answer is `cannot tell`")
	explain := fl.Bool("explain", false, "every check a host makes, each on a line of its own, with what would turn a refusal: for this host, or with -fleet for each of those")
	asJSON := fl.Bool("json", false, "with -explain, -fleet or -against: as JSON")
	fl.Parse(args)
	if fl.NArg() != 1 || (*asJSON && len(fleet) == 0 && *against == "" && !*explain) {
		return errors.New("usage: capsule inspect [-trust <pub>] [-explain [-json]] <dir>\n       capsule inspect [-fleet tissue|<host file>]... [-explain] [-max-age <duration>] [-against <older dir>] [-json] <dir>")
	}
	if *maxAge != 0 && (len(fleet) == 0 || *maxAge < 0) {
		return errors.New("-max-age goes with -fleet, and is a length of time such as 2m or 6h")
	}
	dir := fl.Arg(0)
	if len(fleet) > 0 || *against != "" {
		return inspectFleet(dir, fleet, *against, *maxAge, *asJSON, *explain)
	}
	if *explain && *asJSON {
		return explainJSON(dir, trust)
	}
	m, _, err := loadManifest(dir)
	if err != nil {
		return err
	}
	row := func(label, format string, a ...any) { fmt.Printf("%-10s %s\n", label, fmt.Sprintf(format, a...)) }
	var noGPUs error // why this host cannot give the GPUs the capsule asks for, if it cannot
	row("name", "%s", m.Name)
	isData := m.Kind == "data"
	var noData error // why this host cannot give the data the capsule names, if it cannot
	if isData {
		row("kind", "data: it holds only files and is not run. A host is given it with `capsule data add`")
	} else {
		row("command", "%s", strings.Join(m.Command, " "))
		network := m.Network
		if network == "" {
			network = "none"
		}
		row("network", "%s", network)
	}
	if m.Mesh != nil {
		for _, p := range m.Mesh.Peers {
			row("  peer", "%s  out tcp %v udp %v  in tcp %v udp %v", p.Name, p.Out, p.OutUDP, p.In, p.InUDP)
		}
	}
	for _, o := range m.Offers {
		how := "socket /run/cell/offer/" + o.Name
		if o.Port != 0 {
			how = fmt.Sprintf("port %d", o.Port)
		}
		if o.Grant {
			how += ", needs a grant"
		}
		row("  offers", "%s  to %s  (%s; carried on mesh port %d)", o.Name, strings.Join(o.To, ", "), how, receptorPort(o.Name))
	}
	for _, n := range m.Needs {
		row("  needs", "%s  from %s  (socket /run/cell/need/%s)", n.Name, n.From, n.Name)
	}
	if len(m.Publish) > 0 {
		row("publish", "%v", m.Publish)
	}
	for _, e := range m.Egress {
		row("egress", "%s:%d", e.Host, e.Port)
	}
	if !isData {
		limits := fmt.Sprintf("memory %s  cpus %v  pids %d", orDash(m.Limits.Memory), m.Limits.CPUs, m.Limits.Pids)
		if m.Limits.Time != "" {
			limits += "  time " + m.Limits.Time
		}
		row("limits", "%s", limits)
		if missing := noLimits(m); missing != "" {
			row("", "no limit on %s: the capsule may use all the host has", missing)
		}
	}
	if len(m.Secrets) > 0 {
		row("secrets", "%s  (handed in for one run with run -secret, as files under /run/secrets)", strings.Join(m.Secrets, " "))
	}
	if m.Syscalls != nil {
		row("syscalls", "%d allowed", len(m.Syscalls))
	}
	if m.Gpus != nil {
		row("gpus", "%s", m.Gpus)
		// Whether this host could give them is a fact about the host, said
		// here so that it is known before the release is sent anywhere.
		if host, err := findGPUs(gpuRoot()); err != nil {
			row("  here", "%v", err)
			noGPUs = fmt.Errorf("gpus: %w", err)
		} else if grant, err := host.grant(m.Gpus); err != nil {
			row("  here", "%v", strings.TrimPrefix(err.Error(), "gpus: "))
			noGPUs = err
		} else {
			row("  here", "%s; %d libraries of the driver", grant.describe(), len(grant.Libs))
		}
	}
	if p := m.Policy; p != nil {
		if p.NotBefore != nil {
			row("policy", "not before %s", p.NotBefore.Format(time.RFC3339))
		}
		if p.Expires != nil {
			row("policy", "expires %s", p.Expires.Format(time.RFC3339))
		}
		if p.MaxRuns > 0 {
			row("policy", "at most %d runs per host", p.MaxRuns)
		}
		if len(p.Hosts) > 0 {
			row("policy", "%d authorised hosts, rootfs encrypted to them", len(p.Hosts))
		}
		if p.Timelock {
			row("policy", "cannot be decrypted before not_before (drand time lock)")
		}
		if p.Approvals != nil {
			row("policy", "%d of %d approvals", p.Approvals.Required, len(p.Approvals.Signers))
		}
	}

	seal, err := readSeal(dir)
	if err != nil {
		row("seal", "%v", err)
		return nil
	}
	row("seal", "%s", seal.id())
	// The key's id, as `capsule keygen` prints it and policies name it: the key itself is thousands of characters.
	if id := keyID(seal.PublicKey); id != "" {
		row("signer", "%s", id)
	} else {
		row("signer", "not a signing key")
	}
	var changed error
	if !seal.Encrypted {
		got, err := hashRootfs(filepath.Join(dir, "rootfs"))
		switch {
		case err != nil:
			row("rootfs", "%v", err)
			changed = err
		case got != seal.Rootfs:
			row("rootfs", "changed since sealing")
			changed = errors.New("rootfs was changed after sealing")
		default:
			row("rootfs", "matches the seal")
		}
	}
	if seal.Encrypted {
		enc := filepath.Join(dir, "rootfs.enc")
		switch f, err := os.Open(enc); {
		case err != nil:
			row("archive", "%v", err)
			changed = err
		case seal.Archive != "":
			got, err := archiveSum(f)
			f.Close()
			switch {
			case err != nil:
				row("archive", "%v", err)
				changed = err
			case got != seal.Archive:
				row("archive", "changed since sealing")
				changed = errArchiveChanged
			default:
				row("archive", "matches the seal")
			}
		default:
			f.Close()
			if underOwnCipher(archiveMark(enc)) {
				row("archive", "not named by its seal (sealed before 0.23.0): capsule's own cipher is the first to read it")
			}
		}
	}
	if a := m.Policy; a != nil && a.Approvals != nil {
		row("approvals", "%d of %d required", countApprovals(dir, seal.id(), a.Approvals, time.Now()), a.Approvals.Required)
	}

	keys, err := loadTrust(trust)
	if err != nil {
		return err
	}
	for _, d := range m.Data {
		which := d.Seal
		if which == "" {
			which = "the latest sealed by " + d.Signer
		} else if d.Signer != "" {
			which += ", sealed by " + d.Signer
		}
		row("data", "%s at %s, read-only  (%s)", d.Name, d.Path, which)
		// Whether this host holds it, and would let it be used, is known here and now.
		if h, _, err := findData(d, keys, time.Now()); err != nil {
			row("  here", "%v", strings.TrimPrefix(err.Error(), "data "+d.Name+": "))
			if noData == nil {
				noData = err
			}
		} else {
			row("  here", "%s  %s", h.Seal, sizeText(h.Info.Bytes))
		}
	}
	verdict := func() error {
		sc, err := openCapsule(dir, keys)
		if err != nil {
			return err
		}
		if err := checkPolicy(dir, sc, keys, time.Now()); err != nil {
			return err
		}
		if err := runsLeft(dir, sc, time.Now()); err != nil {
			return err // a run would count itself and find none left
		}
		if changed != nil {
			return changed // a run reads the rootfs against the seal as well
		}
		if noData != nil {
			return noData // and so is a start whose data is not here, or not allowed
		}
		return noGPUs // and a start that cannot be given its GPUs is refused
	}()
	if *explain {
		checks := explainHere(dir, keys, time.Now())
		fmt.Println("checks")
		printChecks("  ", checks)
		// The decision below is the host's own, made as a start makes it.
		// Should the lines above ever tell another story, that is said.
		if (verdict == nil) != (firstFail(checks) == nil) {
			fmt.Println("  (these lines and the decision below do not agree; the decision is the one a start would make)")
		}
	}
	if verdict != nil {
		what := "would refuse"
		if isData {
			what = "would not take it"
		}
		row("this host", "%s: %v", what, verdict)
		if *explain {
			return exitError(1) // asked for the whole account, a script gets the decision as the exit status too
		}
		return nil
	}
	if isData {
		held := "would take it (`capsule data add`)"
		for _, h := range listData() {
			if h.Seal == seal.id() {
				held = "holds it"
			}
		}
		row("this host", "%s, and gives it to a capsule that names it", held)
		return nil
	}
	row("this host", "would run it")
	// And when that ends, if it is known to: the first moment a window
	// closes, an approval it cannot do without lapses, or this host's last
	// permit does.
	host, _ := hostID()
	if when, what := holdsUntil(capsuleFacts{dir: dir, sealID: seal.id(), manifest: m}, host, time.Now()); !when.IsZero() {
		row("until", "%s, when %s", when.UTC().Format(time.RFC3339), what)
	}
	return nil
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
