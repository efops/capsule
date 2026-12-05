# Installing capsule

This covers what a host needs, how to build and install, how to check the
installation, and how to upgrade or remove it. For what to do next, see
[GUIDE.md](GUIDE.md).

## At a glance

On the Linux host, one line installs the latest release:

```sh
curl -fsSL https://efops.github.io/capsule/install.sh | sudo sh
```

It picks the build for the machine (x86-64 or arm64), downloads it from the
project's releases, checks it against the release's SHA-256 list, installs
the packages of section 1 for the distribution, and runs the installer that
is in the archive, which section 3 describes. Run it again to upgrade.

| To | Run |
|---|---|
| Install a release other than the latest | `curl -fsSL https://efops.github.io/capsule/install.sh \| sudo CAPSULE_VERSION=0.16.0 sh` |
| Leave the distribution's packages alone | `curl -fsSL https://efops.github.io/capsule/install.sh \| sudo CAPSULE_DEPS=no sh` |
| Remove capsule, keeping settings and data | `curl -fsSL https://efops.github.io/capsule/install.sh \| sudo sh -s -- remove` |
| Remove it with settings and data | `curl -fsSL https://efops.github.io/capsule/install.sh \| sudo sh -s -- remove --purge` |

On a host without `curl` (Alpine), `wget -qO- https://efops.github.io/capsule/install.sh | sh` as root does the same.

The check shows that the archive is the one the release lists and that it
arrived whole. Both come from GitHub over HTTPS, so it is no protection if
GitHub or the project's account were taken over. To look before running,
[read the script](../site/install.sh): it is short. Or download the archive
from the [latest release](https://github.com/efops/capsule/releases/latest),
check it against `SHA256SUMS`, unpack it and run `sudo sh dist/install.sh capsule`.

To build it yourself instead:

```sh
# on a machine with Go 1.26
make linux
make cipher-linux      # optional, needs Rust: capsule's own cipher at twice the speed

# on the Linux host
sudo sh dist/install.sh bin/capsule-linux-amd64     # or bin/capsule-linux-arm64
capsule version
```

## 1. What the host needs

Capsule runs programs on Linux. Every test suite is run on each of these:

| Distribution | Kernel | Notes |
|---|---|---|
| Ubuntu 22.04, 24.04, 25.04, 26.04 | 5.15 to 7.0 | x86-64 and arm64 |
| Debian 12 | 6.1 | For orders without root, also install `dbus-user-session` |
| Rocky Linux 9 (and so the RHEL 9 family) | 5.14 | SELinux enforcing. Encryption uses dm-crypt and needs the `cryptsetup` package |
| Fedora 43 | 6.17 | SELinux enforcing |
| openSUSE Leap 15.6 | 6.4 | |
| Alpine 3.23 | 6.18 | No systemd, so as root only and with fewer features: see below |

Other distributions with the same kernel features should work but have not
been tested.

**Required**

| Need | Check | Expect |
|---|---|---|
| Linux kernel 5.11 or newer | `uname -r` | `5.11` or higher |
| cgroup v2 | `stat -fc %T /sys/fs/cgroup` | `cgroup2fs` |
| systemd, for everything; or OpenRC, for running capsules as root | `systemctl --version` | any recent version |

**The packages, by distribution.** These cover every feature and the test
scripts:

| Distribution | Install |
|---|---|
| Ubuntu, Debian | `sudo apt-get install -y uidmap wireguard-tools cryptsetup-bin e2fsprogs nftables curl busybox-static` |
| Rocky, Alma, RHEL | `sudo dnf install -y epel-release && sudo dnf install -y shadow-utils wireguard-tools cryptsetup e2fsprogs nftables curl` |
| Fedora | `sudo dnf install -y shadow-utils wireguard-tools cryptsetup e2fsprogs nftables curl` |
| openSUSE | `sudo zypper install -y shadow wireguard-tools cryptsetup e2fsprogs nftables curl` |
| Alpine | `doas apk add shadow-uidmap wireguard-tools cryptsetup e2fsprogs nftables util-linux curl` |

**Without systemd (Alpine and other OpenRC hosts).** Mount cgroup v2 first:
set `rc_cgroup_mode="unified"` in `/etc/rc.conf`, then `rc-update add cgroups
boot && rc-service cgroups start`. As root, capsules run with every sandbox,
policy, volume, mesh, cell, scaling and latency feature, and as a service
through the installed OpenRC script:

```sh
ln -s capsule /etc/init.d/capsule.notes
rc-update add capsule.notes default && rc-service capsule.notes start
```

Not available there, because each relies on systemd: running without root,
the helper, `run` orders, and the tissue.

If `stat` prints `tmpfs`, the host is on the older cgroup v1 layout and
capsule will not run there.

**Needed only for some features**

| Feature | Needs | Check or install |
|---|---|---|
| Mesh networking | WireGuard and nftables in the kernel; root | `sudo modprobe wireguard && sudo modprobe nf_tables` |
| Volumes with a `size` or `encrypt` | `mkfs.ext4`; root or the helper | The `e2fsprogs` package (usually present) |
| Encryption on a kernel whose ext4 cannot encrypt (the RHEL family) | `cryptsetup` | The `cryptsetup` package. Capsule finds out by trying, and chooses by itself |
| `timelock`, `fetch` from a bucket, URL bases in a build | Outbound HTTPS | |
| Running without root on Ubuntu 24.04 or newer | The AppArmor profile | Installed by `install.sh` |
| The examples and the test scripts | `curl`, and a static `busybox` | `sudo apt-get install -y curl busybox-static`. The tests are written against Debian's build of busybox; other distributions' builds differ in which commands they include and in how they look up names, so copy Debian's `/usr/bin/busybox` to the host for them |

**Open ports.** Capsule itself listens on nothing. If you use the mesh
between hosts, allow the UDP port you pass to `run -listen` through your
firewall. Published ports are whatever you choose with `run -publish`.

**Clock.** Keep the host's clock synchronised (`timedatectl` should show
`System clock synchronized: yes`). Time-limited capsules, approvals that
expire, and fleet scaling all compare times.

## 2. Build

You need Go 1.26 or newer. The build machine does not have to be the host:
the result is one static file with no dependencies.

```sh
cd capsule
make linux
```

This writes `bin/capsule-linux-amd64` and `bin/capsule-linux-arm64`. Pick the
one matching the host (`uname -m`: `x86_64` is amd64, `aarch64` is arm64).

On a Mac, `make build` writes `bin/capsule` for your own machine. With it you
can make keys and build, seal, approve and inspect capsules. Running them
needs a Linux host.

To check the build before installing:

```sh
go test .
```

## 3. Install

Copy the binary and the `dist/` folder to the host, then:

```sh
sudo sh dist/install.sh bin/capsule-linux-amd64
```

What it does:

| Step | Result |
|---|---|
| Installs the program | `/usr/local/bin/capsule` |
| If `capsule-cipher` (or `capsule-cipher-linux-amd64`, by the name of the binary given) lies beside the binary, installs it too | `/usr/local/bin/capsule-cipher`. Optional: it is capsule's own cipher in Rust, about twice as fast as the Go code in capsule, which does the same work without it |
| Creates the settings folders | `/etc/capsule/` with `trust.d`, `peers.d`, `grants.d`, `revoked.d`, `policy.d`, `recovery.d`, `apps` |
| Creates the data folder | `/var/lib/capsule/` (readable by root only) |
| Installs the service template | `/etc/systemd/system/capsule@.service` |
| Installs the orders timer, not enabled | `capsule-orders.timer` and `.service`, for the system and for users |
| Creates the `capsule` group and turns on the helper's socket | `/run/capsule-helper.sock`, open to that group only |
| Hands users the `cpu` and `cpuset` controllers, from their next login | `/etc/systemd/system/user@.service.d/90-capsule.conf` |
| On hosts with AppArmor 4 (Ubuntu 24.04 and later), installs and loads the profile | `/etc/apparmor.d/capsule` |
| Where `sudo` does not look in `/usr/local/bin` (RHEL family, openSUSE), adds a link so `sudo capsule` works | `/usr/bin/capsule` |
| On hosts with OpenRC, installs the service script in place of the systemd units | `/etc/init.d/capsule` |

It changes nothing else and is safe to run again. The only thing it turns on
is the helper's socket, which does nothing until a member of the `capsule`
group uses it, and the group starts empty.

If you prefer `make`: `sudo make install BIN=bin/capsule-linux-amd64` runs the
same script.

## 4. Check it works

```sh
capsule version                    # capsule 0.12.0
sudo capsule host                  # prints this host's id and signing key id
```

The first `capsule host` creates the host's secret, `/etc/capsule/host.key`.
**Back that file up somewhere safe.** The host's identity, its log signatures
and its ability to open anything encrypted for it all come from it.

Then run something. This makes a key, trusts it, and runs a 3 MB Alpine
Linux capsule:

```sh
capsule keygen dev
sudo install -m 644 dev.pub /etc/capsule/trust.d/dev.pub
curl -fsSLO https://dl-cdn.alpinelinux.org/alpine/v3.20/releases/x86_64/alpine-minirootfs-3.20.3-x86_64.tar.gz
capsule init -rootfs alpine-minirootfs-3.20.3-x86_64.tar.gz hello
capsule seal -key dev.key hello
sudo capsule run hello             # hello from hello
```

(On arm64, use `aarch64` in both places in the URL.)

For a fuller check, the project's own tests run against the installed
program. They need `busybox-static`, `nftables` and internet access, and
should be run on a test machine, not a production host:

```sh
sudo sh test/smoke.sh /usr/local/bin/capsule     # the sandbox, policy, volumes, and more
sudo sh test/guide.sh /usr/local/bin/capsule     # every step of the beginner's guide
```

## 5. Set up for your team

**Trust.** A host runs only what a key it trusts has sealed. Put each
trusted public key in `/etc/capsule/trust.d/` as a `.pub` file. Keep the
matching `.key` files off the hosts: a host never needs them.

**Without root.** Any user can run capsules without `sudo`; nothing extra
needs installing. To also give a user sized and encrypted volumes, the
kernel's WireGuard for the mesh, the encrypted on-disk store and ports below
1024, add them to the `capsule` group (`sudo usermod -aG capsule <user>`,
effective at their next login). That lets them reach the helper described in
the guide, section 11. Their settings and data go under `~/.config/capsule` and
`~/.local/share/capsule`. They need a normal login session. For capsules that
must keep running after the user logs out, enable lingering once:

```sh
sudo loginctl enable-linger <user>
```

**Services.** To run a capsule at boot and restart it if it fails:

```sh
sudo cp -a <capsule folder> /var/lib/capsule/apps/<name>
echo 'CAPSULE_ARGS=-publish 8080:8080' | sudo tee /etc/capsule/apps/<name>.env
sudo systemctl enable --now capsule@<name>
```

**Orders instead of SSH.** To operate a host through signed orders (guide,
section 9), put the operators' public keys in `/etc/capsule/operators.d/`,
set `/etc/capsule/ledger`, and enable the timer:

```sh
sudo systemctl enable --now capsule-orders.timer
```

For capsules a user runs without root, that user enables their own:
`systemctl --user enable --now capsule-orders.timer`. Once orders work you
can close the host's SSH port; keep console access for emergencies.

**A fleet that looks after itself.** The same timer makes a host follow a
tissue (guide, section 9): a signed list of what must be alive, which the
hosts keep true between them. Nothing more needs installing.

**A fleet on the mesh.** Capsules a tissue starts are run without flags, so
tell each host once where its tunnels can be reached, and share one folder of
cards between the hosts:

```sh
echo 10.0.0.5 | sudo tee /etc/capsule/advertise     # this host's address
# /etc/capsule/peers.d: a folder every host can read and write, such as a shared mount
```

**Latency-critical capsules.** To let capsules have cores of their own, name
the cores this host keeps for them in `/etc/capsule/latency`:

```
cores 2-7
```

Ideally these are cores the kernel was told to leave alone at boot
(`isolcpus=2-7 nohz_full=2-7 rcu_nocbs=2-7`). Every other capsule is then
kept off them. Reserve both threads of a core, or neither.

The same file says what capsules run without root may have besides, through
the helper. Nothing is allowed until it is listed:

```
cores 2-7
nic enp1s0f1      # interfaces that may be handed to such a capsule
memory_lock
realtime
hugepages
```

Dedicated cores without root also need the `cpuset` controller in the
user's session. The installer arranges that, and it applies from the user's
next login (or after `sudo systemctl restart user@<uid>.service`, which ends
what that user is running). The guide, section 13, has the measurements and
the remaining host settings.

**More than one host.** Install the same way on each. Then give every host
the same line in `/etc/capsule/ledger` (see the guide, section 9) and, for
the mesh, a delegation for the capsule names it may run (section 7).

## 6. Upgrade

Run the one line of "At a glance" again, or build the new version and run
the installer again:

```sh
sudo sh dist/install.sh bin/capsule-linux-amd64
```

Running capsules are not interrupted: each keeps running under the program
that started it. Restart a service to move it to the new version
(`sudo systemctl restart capsule@<name>`).

Settings, keys, volumes and the log are untouched by an upgrade.

## 7. Remove

```sh
curl -fsSL https://efops.github.io/capsule/install.sh | sudo sh -s -- remove
# or, from an unpacked release or the source tree:
sudo sh dist/uninstall.sh
```

This removes the program, the systemd units and the AppArmor profile, and
keeps your settings and data. It refuses while capsules are running.

To delete everything, including the host's secret, trusted keys, all volume
data, snapshots and the log:

```sh
sudo sh dist/uninstall.sh --purge
```

That cannot be undone. Copy `/etc/capsule/host.key` and anything you need
from `/var/lib/capsule/volumes` and `/var/lib/capsule/snapshots` first.

A user's own files are in `~/.config/capsule` and `~/.local/share/capsule`;
delete those by hand if you want them gone.

## 8. If installation goes wrong

| Symptom | Cause and fix |
|---|---|
| `capsule: command not found` | `/usr/local/bin` is not on your `PATH`, or the installer was not run as root |
| `cannot execute binary file: Exec format error` | Wrong architecture: install the other `bin/capsule-linux-*` |
| `cgroup v2 is not mounted at /sys/fs/cgroup` | The host uses cgroup v1. Boot with `systemd.unified_cgroup_hierarchy=1`, or use a newer distribution |
| Without root: `no cgroup this user may manage` | You are not in a normal login session (for example inside `su` or a bare SSH command). Log in properly, or enable lingering |
| Without root: `the host restricts user namespaces` | The AppArmor profile is missing: run the installer again |
| `creating WireGuard interface (is the wireguard module available?)` | `sudo modprobe wireguard`; install your distribution's WireGuard kernel module if that fails |
| `a volume with a size needs mkfs.ext4` | `sudo apt-get install -y e2fsprogs` |
| `no trusted keys` | Put a `.pub` in `/etc/capsule/trust.d/`, or pass `-trust <file>` |
