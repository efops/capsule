# Installing capsule

This covers what a host needs, how to build and install, how to check the
installation, and how to upgrade or remove it. For what to do next, see
[the guide](GUIDE.md).

## At a glance

On the Linux host, one line installs the latest release:

```sh
curl -fsSL https://runcapsule.io/install.sh | sudo sh
```

On Debian, Ubuntu, Fedora, the RHEL family, openSUSE, Alpine and Arch Linux
it adds capsule's signed package repository and installs the package with
the distribution's own package manager, so capsule is upgraded with the rest
of the system (`apt upgrade`, `dnf upgrade`, `zypper update`, `apk upgrade`,
`pacman -Syu`).
On any other distribution it downloads the release's archive for the machine
(x86-64 or arm64), checks it against the release's SHA-256 list, and runs the
installer that is in the archive, which section 3 describes. Run it again to
upgrade.

| To | Run |
|---|---|
| Install a release other than the latest | `curl -fsSL https://runcapsule.io/install.sh \| sudo CAPSULE_VERSION=0.24.0 sh` |
| Try a release candidate ([what that is](RELEASING.md#release-candidates)) | `curl -fsSL https://runcapsule.io/install.sh \| sudo CAPSULE_VERSION=0.22.0-rc.1 sh` |
| Use the archive even where there is a package | `curl -fsSL https://runcapsule.io/install.sh \| sudo CAPSULE_METHOD=archive sh` |
| With the archive, leave the distribution's packages alone | `curl -fsSL https://runcapsule.io/install.sh \| sudo CAPSULE_METHOD=archive CAPSULE_DEPS=no sh` |
| Remove capsule, keeping settings and data | `curl -fsSL https://runcapsule.io/install.sh \| sudo sh -s -- remove` |
| Remove it with settings and data | `curl -fsSL https://runcapsule.io/install.sh \| sudo sh -s -- remove --purge` |

On a host without `curl` (Alpine), `wget -qO- https://runcapsule.io/install.sh | sh` as root does the same.

A host that had capsule from an archive is moved to the package: the copy in
`/usr/local/bin` and its units are taken away once the package is in, and
settings and data are the same folders either way.

### With your package manager, by hand

The one line does no more than this, which you can do yourself.

Debian and Ubuntu:

```sh
sudo curl -fsSL -o /usr/share/keyrings/capsule.gpg https://runcapsule.io/apt/capsule.gpg
echo "deb [signed-by=/usr/share/keyrings/capsule.gpg] https://runcapsule.io/apt stable main" | sudo tee /etc/apt/sources.list.d/capsule.list
sudo apt update && sudo apt install capsule
```

Fedora, Rocky Linux, AlmaLinux and RHEL (`yum` where there is no `dnf`):

```sh
sudo curl -fsSL -o /etc/yum.repos.d/capsule.repo https://runcapsule.io/rpm/capsule.repo
sudo dnf install capsule
```

openSUSE:

```sh
sudo zypper addrepo https://runcapsule.io/rpm/capsule.repo
sudo zypper --gpg-auto-import-keys refresh capsule && sudo zypper install capsule
```

Alpine, as root:

```sh
wget -qO /etc/apk/keys/capsule.rsa.pub https://runcapsule.io/apk/capsule.rsa.pub
echo https://runcapsule.io/apk >> /etc/apk/repositories
apk add capsule
```

What a package differs in from section 3's installer:

| | Package | Archive |
|---|---|---|
| The program | `/usr/bin/capsule`, `/usr/bin/capsule-cipher` | `/usr/local/bin` |
| The units | `/usr/lib/systemd`, except `capsule@.service` | `/etc/systemd/system` |
| What features need (`newuidmap`, WireGuard tools, cryptsetup, nftables) | Recommended by the package, so installed with it unless you say otherwise; required on Alpine | Installed by the one line, not by `dist/install.sh` |
| Upgrades | With the system's | Run the installer again |

`capsule@.service` is in `/etc/systemd/system` in both. systemd 256 and
later ships a unit of that name for a feature of its own, and capsule's takes
its place on a host where capsule is installed: see Known issues in the
[changelog](../CHANGELOG.md).

Each release also has the `.deb`, `.rpm`, `.apk` and `.pkg.tar.zst` files attached, for a
host that cannot reach runcapsule.io: `sudo apt install ./capsule_0.24.0-1_amd64.deb`,
`sudo dnf install ./capsule-0.24.0-1.x86_64.rpm`.

### Arch Linux

The one line above adds capsule's repository for pacman and installs the
package `capsule` from it. By hand, as root:

```sh
curl -fsSLO https://runcapsule.io/arch/capsule.asc
gpg --show-keys capsule.asc      # 3A80DB57513DFD65CC9B0B9D0BFDEB3CB2E742C6, the key in dist/package/keys
pacman-key --add capsule.asc
pacman-key --lsign-key 3A80DB57513DFD65CC9B0B9D0BFDEB3CB2E742C6
printf '\n[capsule]\nServer = https://runcapsule.io/arch/$arch\n' >> /etc/pacman.conf
pacman -Sy capsule
```

pacman checks each package against that key before it installs it, and
`pacman -Syu` then keeps capsule current. The repository has the package for
x86_64 and for aarch64 (Arch Linux ARM); the suites are run on x86_64 only.

For its first two days the repository named the package `runcapsule-bin`.
A host that has that one is moved to `capsule` by `pacman -Syu`, which asks
first, or by the one line above. Removing the old package turns the helper
off: the one line turns it on again, and after `pacman -Syu` it is
`sudo systemctl enable --now capsule-helper.socket`.

Or build it yourself, as Arch does from a recipe. Each release has capsule's
attached as `runcapsule-bin-aur.tar.gz`, named as it would be in the AUR,
where `capsule-bin` is another program: a `PKGBUILD` that takes the release's
own binaries and checks them against the release's SHA-256 list, the install
script and `.SRCINFO`. They are made by `dist/aur/make.sh`, and built,
installed and removed in an Arch container before they are attached.

```sh
curl -fsSLO https://github.com/efops/capsule/releases/latest/download/runcapsule-bin-aur.tar.gz
mkdir runcapsule-bin && tar -xzf runcapsule-bin-aur.tar.gz -C runcapsule-bin && cd runcapsule-bin
less PKGBUILD        # read a recipe before you build it
makepkg -si
```

It installs what the other packages install, to the same places. Arch does
not start services for a package, so the helper is turned on by hand:
`sudo systemctl enable --now capsule-helper.socket`. `sudo pacman -R capsule`
(`runcapsule-bin` if built from the recipe) removes it and keeps settings
and data.

The same three files are what goes into the AUR as `runcapsule-bin`. It is
not there yet: the AUR is not taking new accounts at the time of writing.

### Nix and NixOS

The repository is a flake. It builds capsule and `capsule-cipher` from
source, and what it builds is in capsule's binary cache
(`capsule.cachix.org`), which the flake names, so with the cache accepted
nothing is compiled.

```sh
nix run github:efops/capsule -- version          # try it
nix profile install github:efops/capsule         # keep it, for one user
```

Nix asks before it trusts a cache a flake names; answer yes, or pass
`--accept-flake-config`. The cache's key is
`capsule.cachix.org-1:xKvpV9eNEN33nssojPj0ja4OpTxzonqvxXP0+0GRnHY=`.
Refused, Nix builds from source instead, which takes a few minutes.

On NixOS, the flake's module does what the installer does elsewhere: the
units, the helper's socket, the `capsule` group and the folders.

```nix
{
  inputs.capsule.url = "github:efops/capsule";

  outputs = { nixpkgs, capsule, ... }: {
    nixosConfigurations.myhost = nixpkgs.lib.nixosSystem {
      modules = [
        capsule.nixosModules.default
        {
          services.capsule.enable = true;
          services.capsule.users = [ "alice" ];        # may use the helper
          services.capsule.trustedKeys = [ ./dev.pub ]; # whose seals this host accepts
          # services.capsule.require = [ "verity" ];   # the lines of /etc/capsule/require
          # services.capsule.orders = true;            # the timer for orders and the tissue
        }
      ];
    };
  };
}
```

A capsule in `/var/lib/capsule/apps/<name>` is then started with
`systemctl start capsule@<name>`, as everywhere else. systemd's own unit of
that name is left out on such a host: see Known issues in the
[changelog](../CHANGELOG.md).

capsule's licence is not a free-software licence, and the flake says so in
the package's description. Nix would normally make you allow such a package
first; the flake allows its own two packages, so you are not asked. capsule
is not in nixpkgs.

### What the checks are worth

A package is checked by the package manager against capsule's repository
key: apt and apk check the signed index, which lists each package's hash;
dnf, yum and zypper check the index and the signature in each `.rpm`. The key
itself is fetched from runcapsule.io over HTTPS the first time, so the first
install trusts that connection; every later upgrade is checked against the
key the host already has. An archive is checked against the SHA-256 list
published with the release, which shows it is the one listed and arrived
whole.

The OpenPGP key that signs the apt and rpm repositories is RSA-4096, named
"capsule packages", with the fingerprint

```
3A80 DB57 513D FD65 CC9B  0B9D 0BFD EB3C B2E7 42C6
```

Its public half and the apk key's are in the source tree too, in
[`dist/package/keys`](../dist/package/keys), so what runcapsule.io serves can
be compared with what the repository holds: `gpg --show-keys
/usr/share/keyrings/capsule.gpg` prints the fingerprint of the one a host
fetched.

The packages are signed in the project's release workflow on GitHub, with
keys kept as that repository's secrets. So neither check protects against
the project's GitHub account being taken over. To look before running,
[read the script](../site/install.sh). Or download the archive from the
[latest release](https://github.com/efops/capsule/releases/latest), check it
against `SHA256SUMS`, unpack it and run `sudo sh dist/install.sh capsule`.

**Where a file was built.** From 0.21.0 on, a release's archives are built
by the project's Release workflow on GitHub, from a commit on main, and not
on anybody's own machine. For each archive and each package GitHub holds a
signed statement of which workflow built it, from which commit. With the
[GitHub CLI](https://cli.github.com):

```sh
gh attestation verify capsule-0.24.0-linux-amd64.tar.gz --repo efops/capsule
```

It says the file is the one that workflow made from that commit. It does
not say the commit is good: that is what reading the source is for. And
like the signatures, it comes from the project's GitHub account.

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
| Debian 12 | 6.1 | |
| Rocky Linux 9 (and so the RHEL 9 family) | 5.14 | SELinux enforcing. Encryption uses dm-crypt and needs the `cryptsetup` package |
| Fedora 43 | 6.17 | SELinux enforcing |
| openSUSE Leap 15.6 | 6.4 | |
| Arch Linux (rolling) | 7.3 | Installed from the recipe above. `sg` is not part of Arch: log in again after joining the `capsule` group |
| Alpine 3.23 | 6.18 | No systemd: OpenRC and capsule's own stand-ins do its part, see below |

Other distributions with the same kernel features should work but have not
been tested.

**Required**

| Need | Check | Expect |
|---|---|---|
| Linux kernel 5.11 or newer | `uname -r` | `5.11` or higher |
| cgroup v2 | `stat -fc %T /sys/fs/cgroup` | `cgroup2fs` |
| systemd; or, without it, OpenRC (see "Without systemd" below) | `systemctl --version` or `rc-status --version` | any recent version |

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
boot && rc-service cgroups start`. Everything then works as it does with
systemd, as root and without root. A capsule runs as a service through the
installed OpenRC script:

```sh
ln -s capsule /etc/init.d/capsule.notes
rc-update add capsule.notes default && rc-service capsule.notes start
```

What systemd does for capsule elsewhere, these do here:

| systemd gives | Without it |
|---|---|
| A user's session, with a cgroup they may manage | The helper gives each run of a member of the `capsule` group a cgroup of its own under `/sys/fs/cgroup/capsule-users/<uid>/` |
| `capsule-helper.socket`, which starts the helper for one request | The service `capsule-helper`: one small root process that listens on the socket and starts the helper for each request. The installer turns it on |
| A transient unit for a capsule an order or the tissue starts | A keeper: one process of capsule's per such capsule, which starts it again two seconds after it fails |
| `capsule-orders.timer` | The service `capsule-orders`, which looks every 5 seconds. Not turned on until you do: `rc-update add capsule-orders default && rc-service capsule-orders start` |

So to run capsules without root there, be in the `capsule` group
(`adduser <you> capsule`, then log in again) and have entries in
`/etc/subuid` and `/etc/subgid`, which `adduser` does not make on Alpine:
`echo "<you>:100000:65536" | tee -a /etc/subuid /etc/subgid`.

What differs from a host with systemd:

- Something has to wait where systemd waited. `capsule-helper` is a root
  process that stays, as does `capsule-orders` once you turn it on. Neither
  keeps any state, and the helper itself still runs only for a request.
- For orders to the capsules a user runs without root, where a host with
  systemd has that user's own timer, there is one link per user, made by
  root: `ln -s capsule-orders /etc/init.d/capsule-orders.<user>`, then
  `rc-update add capsule-orders.<user> default && rc-service
  capsule-orders.<user> start`. It looks every 5 seconds as that user, with
  the settings in their `~/.config/capsule`.
- The installer has the `tun` module loaded at boot
  (`/etc/modules-load.d/capsule.conf`): a capsule without root makes its
  mesh tunnel through `/dev/net/tun`.
- With no login session to give a user a folder in `/run/user`, run state is
  kept in `/tmp/capsule-run-<uid>`, which capsule makes for that user alone
  and refuses to use if anyone else made it or can write to it.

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
| Orders and the tissue without root | The user's own systemd | The installed timer runs `capsule orders` there. Run from a login shell instead, an `exec` order is refused: a login shell is outside the cgroups the user's systemd manages, and a process cannot be put into a capsule's cgroup from there |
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
| On hosts with OpenRC, installs the service scripts in place of the systemd units and turns on the helper's | `/etc/init.d/capsule`, `capsule-helper`, `capsule-orders`; `/etc/modules-load.d/capsule.conf` |

It changes nothing else and is safe to run again. The only thing it turns on
is the helper's socket, which does nothing until a member of the `capsule`
group uses it, and the group starts empty.

If you prefer `make`: `sudo make install BIN=bin/capsule-linux-amd64` runs the
same script.

## 4. Check it works

```sh
capsule version                    # capsule 0.12.0
capsule doctor                     # from 0.25.0: what this host is ready for, and what is still to do
sudo capsule host                  # prints this host's id and signing key id
```

From 0.25.0: [`capsule doctor`](CLI.md#doctor) goes through what capsule needs of a host
and says, for anything that is missing, what to do about it. It changes
nothing, and the installer ends by running it. Until the host trusts a key it
says `not ready`, which the step below mends.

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

On a host with OpenRC: `rc-update add capsule-orders default && rc-service
capsule-orders start`.

For capsules a user runs without root, that user enables their own:
`systemctl --user enable --now capsule-orders.timer` (with OpenRC, root
makes the link `capsule-orders.<user>` described under "Without systemd"). Once orders work you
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

Installed as a package, capsule is upgraded with the system (`sudo apt
upgrade`, `sudo dnf upgrade`, `sudo zypper update`, `apk upgrade`), or by
itself: `sudo apt install capsule`, `sudo dnf upgrade capsule`. Installed
from an archive, run the one line of "At a glance" again, or build the new
version and run the installer again:

```sh
sudo sh dist/install.sh bin/capsule-linux-amd64
```

Running capsules are not interrupted: each keeps running under the program
that started it. Restart a service to move it to the new version
(`sudo systemctl restart capsule@<name>`).

Settings, keys, volumes and the log are untouched by an upgrade.

## 7. Remove

```sh
curl -fsSL https://runcapsule.io/install.sh | sudo sh -s -- remove
# or, from an unpacked release or the source tree:
sudo sh dist/uninstall.sh
```

This removes the program, the systemd units and the AppArmor profile, and
keeps your settings and data. It refuses while capsules are running. For a
package it asks the package manager and takes capsule's repository off the
host too; `sudo apt remove capsule`, `sudo dnf remove capsule`, `sudo zypper
remove capsule` or `apk del capsule` do the same and leave the repository.

To delete everything, including the host's secret, trusted keys, all volume
data, snapshots and the log:

```sh
curl -fsSL https://runcapsule.io/install.sh | sudo sh -s -- remove --purge
# or, from an unpacked release or the source tree:
sudo sh dist/uninstall.sh --purge
```

No package manager deletes them, `apt purge` included: settings and data are
made after installation and belong to the host.

That cannot be undone. Copy `/etc/capsule/host.key` and anything you need
from `/var/lib/capsule/volumes` and `/var/lib/capsule/snapshots` first.

A user's own files are in `~/.config/capsule` and `~/.local/share/capsule`;
delete those by hand if you want them gone.

## 8. If installation goes wrong

From 0.25.0: `capsule doctor` names the ones below that are about the host, on a host that
has them, with what to do.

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
