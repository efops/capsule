#!/bin/sh
# Install capsule on a Linux host, in one line:
#
#   curl -fsSL https://runcapsule.io/install.sh | sudo sh
#
# Where the distribution has a package manager capsule publishes for (apt,
# dnf, yum, zypper, apk, pacman), it adds capsule's signed repository and installs
# the package, so the system's own updates keep capsule current. Elsewhere,
# or when asked to, it downloads the release's archive, checks it against the
# release's SHA-256 list and runs the installer in it (dist/install.sh).
# Run it again to upgrade.
#
#   ... | sudo sh -s -- remove            take capsule off, keep settings and data
#   ... | sudo sh -s -- remove --purge    take capsule off with settings and data
#   ... | sudo sh -s -- remove-archive    take off only a copy that came from an archive
#
#   CAPSULE_METHOD=archive   use the archive even where there is a package
#   CAPSULE_VERSION=0.17.0   a release other than the latest
#   CAPSULE_VERSION=0.22.0-rc.1   a release candidate; always from its archive,
#                            since the repositories carry releases only
#   CAPSULE_DEPS=no          with the archive: leave the distribution's packages alone
#   CAPSULE_SITE=https://... a copy of capsule's repositories kept elsewhere (a mirror)
#
# What the checks are worth. A package is checked by the package manager
# against capsule's repository key, which this script fetches from
# runcapsule.io over HTTPS the first time. An archive is checked against the
# list published with the release. Neither protects against the project's
# GitHub account being taken over.
set -eu

SITE=${CAPSULE_SITE:-https://runcapsule.io}
REPO=https://github.com/efops/capsule

say() { printf '%s\n' "$*"; }
die() { printf 'capsule install: %s\n' "$*" >&2; exit 1; }

fetch() { # fetch URL FILE
  if command -v curl >/dev/null 2>&1; then curl -fsSL --retry 3 -o "$2" "$1"
  elif command -v wget >/dev/null 2>&1; then wget -q -O "$2" "$1"
  else die "needs curl or wget"; fi
}

# Which package manager this host has that capsule publishes for, if any.
manager() {
  id=; like=
  if [ -r /etc/os-release ]; then
    id=$(. /etc/os-release; printf '%s' "${ID:-}")
    like=$(. /etc/os-release; printf '%s' "${ID_LIKE:-}")
  fi
  case " $id $like " in
    *" debian "*|*" ubuntu "*) command -v apt-get >/dev/null 2>&1 && echo apt ;;
    *" suse "*|*" opensuse "*) command -v zypper >/dev/null 2>&1 && echo zypper ;;
    *" fedora "*|*" rhel "*|*" centos "*)
      if command -v dnf >/dev/null 2>&1; then echo dnf; elif command -v yum >/dev/null 2>&1; then echo yum; fi ;;
    *" alpine "*) command -v apk >/dev/null 2>&1 && echo apk ;;
    *" arch "*|*" archarm "*) command -v pacman >/dev/null 2>&1 && echo pacman ;;
  esac
  return 0
}

# Is the package (not a copy from an archive) what is installed?
packaged() {
  case "$1" in
    apt) dpkg-query -W -f='${Status}' capsule 2>/dev/null | grep -q 'ok installed' ;;
    dnf|yum|zypper) rpm -q capsule >/dev/null 2>&1 ;;
    apk) apk info -e capsule >/dev/null 2>&1 ;;
    pacman) pacman -Q capsule >/dev/null 2>&1 || pacman -Q runcapsule-bin >/dev/null 2>&1 ;;
    *) return 1 ;;
  esac
}

# The files dist/install.sh puts in place, taken away. Settings and data stay.
# A package's own files are elsewhere (/usr/bin, /usr/lib/systemd) and are not touched.
remove_archive_copy() {
  [ -e /usr/local/bin/capsule ] || return 0
  say "removing the copy in /usr/local/bin that came from an archive"
  if [ "$(readlink /usr/bin/capsule 2>/dev/null || true)" = /usr/local/bin/capsule ]; then rm -f /usr/bin/capsule; fi
  # capsule@.service is at the same place in a package (systemd has a unit of that name of its own), so it stays then.
  packaged "$pm" || rm -f /etc/systemd/system/capsule@.service
  rm -f /usr/local/bin/capsule /usr/local/bin/capsule-cipher \
    /etc/systemd/system/capsule-orders.service /etc/systemd/system/capsule-orders.timer \
    /etc/systemd/system/capsule-helper.socket /etc/systemd/system/capsule-helper@.service \
    /etc/systemd/user/capsule-orders.service /etc/systemd/user/capsule-orders.timer \
    /etc/systemd/system/user@.service.d/10-capsule.conf /etc/systemd/system/user@.service.d/90-capsule.conf
  rmdir /etc/systemd/system/user@.service.d 2>/dev/null || true
  # Links that enabling the old units left behind would otherwise point at nothing.
  rm -f /etc/systemd/system/sockets.target.wants/capsule-helper.socket /etc/systemd/system/timers.target.wants/capsule-orders.timer
  if [ -d /run/systemd/system ]; then systemctl daemon-reload 2>/dev/null || true; fi
}

# Add capsule's repository for this package manager. Fails if it cannot be reached.
add_repository() {
  case "$1" in
    apt)
      install -d -m 755 /usr/share/keyrings
      fetch "$SITE/apt/capsule.gpg" "$tmp/capsule.gpg" || return 1
      install -m 644 "$tmp/capsule.gpg" /usr/share/keyrings/capsule.gpg
      echo "deb [signed-by=/usr/share/keyrings/capsule.gpg] $SITE/apt stable main" > /etc/apt/sources.list.d/capsule.list
      ;;
    dnf|yum)
      fetch "$SITE/rpm/capsule.repo" "$tmp/capsule.repo" || return 1
      install -m 644 "$tmp/capsule.repo" /etc/yum.repos.d/capsule.repo
      ;;
    zypper)
      fetch "$SITE/rpm/capsule.repo" "$tmp/capsule.repo" || return 1
      install -m 644 "$tmp/capsule.repo" /etc/zypp/repos.d/capsule.repo
      ;;
    apk)
      fetch "$SITE/apk/capsule.rsa.pub" "$tmp/capsule.rsa.pub" || return 1
      install -m 644 "$tmp/capsule.rsa.pub" /etc/apk/keys/capsule.rsa.pub
      grep -qxF "$SITE/apk" /etc/apk/repositories 2>/dev/null || echo "$SITE/apk" >> /etc/apk/repositories
      ;;
    pacman)
      fetch "$SITE/arch/capsule.asc" "$tmp/capsule.asc" || return 1
      mkdir -m 700 "$tmp/gnupg"
      fpr=$(gpg --homedir "$tmp/gnupg" --batch --show-keys --with-colons "$tmp/capsule.asc" 2>/dev/null | awk -F: '$1 == "fpr" { print $10; exit }')
      [ -n "$fpr" ] || { say "capsule's key could not be read"; return 1; }
      # pacman trusts a key once this host's own key has signed it.
      # A host whose keyring was never set up (a container image) has no key of its own to sign with yet.
      [ -e /etc/pacman.d/gnupg/pubring.gpg ] || [ -e /etc/pacman.d/gnupg/pubring.kbx ] || pacman-key --init >/dev/null 2>&1
      pacman-key --add "$tmp/capsule.asc" >/dev/null 2>&1 || { say "pacman-key could not add capsule's key"; return 1; }
      if ! pacman-key --lsign-key "$fpr" >/dev/null 2>&1; then
        pacman-key --init >/dev/null 2>&1 || true
        pacman-key --lsign-key "$fpr" >/dev/null 2>&1 || { say "pacman-key could not sign capsule's key for this host"; return 1; }
      fi
      drop_pacman_section
      # The comment is how `remove` knows which key to take away again.
      printf '\n[capsule]\n# capsule-key %s\nServer = %s/arch/$arch\n' "$fpr" "$SITE" >> /etc/pacman.conf
      ;;
  esac
}

# Takes the [capsule] section out of pacman.conf, and the blank line before it.
# The section ends at the next blank line or the next section.
drop_pacman_section() {
  [ -f /etc/pacman.conf ] && grep -q '^\[capsule\]' /etc/pacman.conf || return 0
  awk '/^\[capsule\]/ { skip = 1; held = ""; next }
       skip && (/^$/ || /^\[/) { skip = 0 }
       skip { next }
       { if (held != "") print substr(held, 2); held = "" }
       /^$/ { held = "x" $0; next }
       { print }
       END { if (held != "") print substr(held, 2) }' /etc/pacman.conf > "$tmp/pacman.conf"
  cat "$tmp/pacman.conf" > /etc/pacman.conf
}

drop_repository() {
  if [ -f /etc/pacman.conf ] && grep -q '^\[capsule\]' /etc/pacman.conf; then
    fpr=$(sed -n 's/^# capsule-key \([0-9A-F]*\)$/\1/p' /etc/pacman.conf | head -n 1)
    [ -z "$fpr" ] || pacman-key --delete "$fpr" >/dev/null 2>&1 || true
    drop_pacman_section
  fi
  rm -f /etc/apt/sources.list.d/capsule.list /usr/share/keyrings/capsule.gpg /etc/yum.repos.d/capsule.repo /etc/zypp/repos.d/capsule.repo /etc/apk/keys/capsule.rsa.pub
  if [ -f /etc/apk/repositories ] && grep -qxF "$SITE/apk" /etc/apk/repositories; then
    grep -vxF "$SITE/apk" /etc/apk/repositories > "$tmp/repositories" || true
    cat "$tmp/repositories" > /etc/apk/repositories
  fi
}

install_package() { # install_package MANAGER [VERSION]
  v=${2:-}
  export CAPSULE_INSTALLER=1   # tells the package that an earlier copy in /usr/local is being seen to
  case "$1" in
    apt)
      export DEBIAN_FRONTEND=noninteractive
      # Just after a boot the unattended upgrade often holds apt's lock: wait for it, up to three minutes.
      apt-get -o DPkg::Lock::Timeout=180 update -qq -o Dir::Etc::sourcelist=sources.list.d/capsule.list -o Dir::Etc::sourceparts=- -o APT::Get::List-Cleanup=0
      apt-get -o DPkg::Lock::Timeout=180 update -qq || true
      # Without dpkg's progress lines, and without needrestart's report on the whole system after it.
      NEEDRESTART_SUSPEND=1 apt-get -o DPkg::Lock::Timeout=180 -o Dpkg::Use-Pty=0 install -y -qq "capsule${v:+=$v-1}" > "$tmp/apt.out" 2>&1 || { cat "$tmp/apt.out" >&2; return 1; }
      grep -e '^Setting up' -e '^capsule:' "$tmp/apt.out" || true
      ;;
    dnf|yum)
      # wireguard-tools, which the package recommends, is in EPEL on the RHEL family.
      if [ -r /etc/os-release ] && (. /etc/os-release; case " ${ID:-} ${ID_LIKE:-} " in *" rhel "*|*" centos "*) exit 0 ;; *) exit 1 ;; esac); then
        "$1" install -y -q epel-release || true
      fi
      "$1" install -y -q "capsule${v:+-$v}"
      ;;
    zypper)
      zypper --non-interactive --quiet --gpg-auto-import-keys refresh capsule
      zypper --non-interactive --quiet install "capsule${v:+=$v}"
      ;;
    apk)
      apk update --quiet
      apk add --quiet --upgrade "capsule${v:+=$v-r1}"
      ;;
    pacman)
      # 0.19.0 and 0.20.0 were first served as runcapsule-bin. The package
      # named capsule takes its place, which pacman does only when told yes;
      # and removing the old one turns the helper off, so it is turned on again.
      old=""; helper=""
      if pacman -Q runcapsule-bin >/dev/null 2>&1; then
        old=1
        if systemctl is-enabled --quiet capsule-helper.socket 2>/dev/null; then helper=1; fi
      fi
      if [ -n "$v" ]; then
        # The repository's list names the latest; an earlier one is asked for by its file.
        at="$SITE/arch/$(uname -m)"; m=$(uname -m)
        if [ -n "$old" ]; then yes | pacman -U "$at/capsule-$v-1-$m.pkg.tar.zst"
        else pacman -U --noconfirm "$at/capsule-$v-1-$m.pkg.tar.zst" || pacman -U --noconfirm "$at/runcapsule-bin-$v-1-$m.pkg.tar.zst"
        fi
      elif [ -n "$old" ]; then
        pacman -Sy --noconfirm
        yes | pacman -S capsule
      else
        pacman -Sy --noconfirm --needed capsule
      fi
      if [ -n "$helper" ]; then systemctl enable --now capsule-helper.socket >/dev/null 2>&1 || true; fi
      ;;
  esac
}

remove_package() {
  case "$1" in
    apt) apt-get -o DPkg::Lock::Timeout=180 remove -y -qq capsule ;;
    dnf|yum) "$1" remove -y -q capsule ;;
    zypper) zypper --non-interactive --quiet remove capsule ;;
    apk) apk del --quiet capsule ;;
    pacman) if pacman -Q capsule >/dev/null 2>&1; then pacman -R --noconfirm capsule; else pacman -R --noconfirm runcapsule-bin; fi ;;
  esac
}

archive_packages() {
  [ "${CAPSULE_DEPS:-yes}" = no ] && return 0
  case "$1" in
    apt)
      say "installing packages: uidmap wireguard-tools cryptsetup-bin e2fsprogs nftables curl"
      export DEBIAN_FRONTEND=noninteractive
      apt-get -o DPkg::Lock::Timeout=180 update -qq || true
      apt-get -o DPkg::Lock::Timeout=180 install -y -qq uidmap wireguard-tools cryptsetup-bin e2fsprogs nftables curl ;;
    dnf|yum)
      say "installing packages: shadow-utils wireguard-tools cryptsetup e2fsprogs nftables tar"
      "$1" install -y -q epel-release 2>/dev/null || true
      "$1" install -y -q shadow-utils wireguard-tools cryptsetup e2fsprogs nftables tar ;;
    zypper)
      say "installing packages: shadow wireguard-tools cryptsetup e2fsprogs nftables tar gzip"
      zypper --non-interactive --quiet install shadow wireguard-tools cryptsetup e2fsprogs nftables tar gzip ;;
    apk)
      say "installing packages: shadow-uidmap wireguard-tools cryptsetup e2fsprogs nftables util-linux"
      apk add --quiet shadow-uidmap wireguard-tools cryptsetup e2fsprogs nftables util-linux ;;
    pacman)
      say "installing packages: shadow wireguard-tools cryptsetup e2fsprogs nftables"
      pacman -Sy --noconfirm --needed shadow wireguard-tools cryptsetup e2fsprogs nftables ;;
    *)
      say "this distribution is not one capsule knows the packages of; see docs/INSTALL.md for what its features need" ;;
  esac
}

# Download the release's archive, check it and unpack it; sets $dir.
get_archive() { # get_archive VERSION-or-empty
  if [ -n "$1" ]; then base=$REPO/releases/download/v$1; else base=$REPO/releases/latest/download; fi
  command -v tar >/dev/null 2>&1 || die "needs tar"
  command -v sha256sum >/dev/null 2>&1 || die "needs sha256sum"
  fetch "$base/SHA256SUMS" SHA256SUMS || die "could not download the release list from $base"
  line=$(grep "  capsule-[0-9][0-9a-z.-]*-linux-$arch\.tar\.gz\$" SHA256SUMS | head -n 1) || true
  [ -n "$line" ] || die "the release has no archive for linux-$arch"
  file=${line##*  }
  dir=${file%.tar.gz}
  say "downloading $file"
  fetch "$base/$file" "$file" || die "could not download $file"
  printf '%s\n' "$line" | sha256sum -c - >/dev/null 2>&1 || die "$file does not match the release's SHA-256; nothing was installed"
  say "checked against the release's SHA-256"
  # An archive made on macOS carries notes GNU tar warns about; only a real failure is shown.
  tar -xzf "$file" 2>tar.err || { cat tar.err >&2; die "could not unpack $file"; }
  [ -f "$dir/capsule" ] && [ -f "$dir/dist/install.sh" ] || die "the archive is not laid out as expected"
}

next_steps() {
  # What this host is ready for, and what is still to do: `capsule doctor`,
  # which changes nothing. A release from before 0.25.0 has no such command
  # and ends with 2; a host that trusts no key yet ends with 1.
  ready=0
  report=$(capsule doctor 2>/dev/null) || ready=$?
  if [ "$ready" -le 1 ] && [ -n "$report" ]; then
    say ""
    printf '%s\n' "$report"
  fi
  say ""
  say "Next:"
  say "  capsule keygen dev && sudo cp dev.pub /etc/capsule/trust.d/    a signing key this host trusts"
  say "  https://runcapsule.io/docs/guide/    the guide, from the first run on"
  who=${SUDO_USER:-}
  if [ -n "$who" ] && [ "$who" != root ] && grep -q '^capsule:' /etc/group 2>/dev/null; then
    say "  sudo usermod -aG capsule $who    to use fast tunnels, sized volumes and low ports without root"
  fi
}

main() {
  action=install; purge=
  for a in "$@"; do
    case "$a" in
      install) action=install ;;
      remove|uninstall) action=remove ;;
      remove-archive) action=remove-archive ;;
      --purge) purge=--purge ;;
      *) die "unknown argument: $a (use: install, remove, remove --purge, remove-archive)" ;;
    esac
  done

  [ "$(uname -s)" = Linux ] || die "capsule runs on Linux; this is $(uname -s)"
  [ "$(id -u)" = 0 ] || die "run it as root:  curl -fsSL $SITE/install.sh | sudo sh"
  case "$(uname -m)" in
    x86_64|amd64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    *) die "no release for this machine ($(uname -m)); capsule is built for x86-64 and arm64" ;;
  esac
  version=${CAPSULE_VERSION:-}; version=${version#v}
  method=${CAPSULE_METHOD:-package}
  case "$method" in package|archive) ;; *) die "CAPSULE_METHOD is package or archive, not $method" ;; esac
  case "$version" in
    "") ;;
    *[!0-9a-z.-]*|[!0-9]*) die "CAPSULE_VERSION=$version is not a version (0.21.0) or a release candidate (0.22.0-rc.1)" ;;
    *-*)
      # A candidate is in no repository.
      if [ "$action" = install ]; then
        say "$version is a release candidate: it is installed from its archive, and updates do not replace it; run the installer again without CAPSULE_VERSION to move to the release"
        method=archive
      fi ;;
  esac
  pm=$(manager)

  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT INT TERM
  cd "$tmp"

  if [ "$action" = remove-archive ]; then
    if [ -n "$(/usr/local/bin/capsule ps 2>/dev/null | tail -n +2)" ] && ! packaged "$pm"; then
      die "capsules are still running; stop them first (capsule ps, capsule kill, systemctl stop 'capsule@*')"
    fi
    remove_archive_copy
    if [ -d /run/systemd/system ] && packaged "$pm"; then systemctl enable --now capsule-helper.socket 2>/dev/null || true; fi
    exit 0
  fi

  if [ "$action" = remove ]; then
    if [ -n "$pm" ] && packaged "$pm"; then
      remove_package "$pm"
      drop_repository
      say "removed capsule's package and its repository"
    fi
    if [ -e /usr/local/bin/capsule ]; then
      if [ -z "$version" ]; then version=$(/usr/local/bin/capsule version 2>/dev/null | sed -n 's/^capsule \([0-9][0-9a-z.-]*\).*/\1/p' | head -n 1); fi
      get_archive "$version"
      sh "$dir/dist/uninstall.sh"
    fi
    if [ -n "$purge" ]; then
      rm -rf /etc/capsule /var/lib/capsule /run/capsule /run/capsule-helper
      say "removed capsule's settings and data"
    else
      say "settings in /etc/capsule and data in /var/lib/capsule were kept"
    fi
    exit 0
  fi

  case "$(stat -fc %T /sys/fs/cgroup 2>/dev/null || true)" in
    cgroup2fs) ;;
    *) say "warning: this host does not have cgroup v2 at /sys/fs/cgroup; capsule will not run programs until it does (see docs/INSTALL.md)" ;;
  esac

  if [ "$method" = package ] && [ -n "$pm" ]; then
    if add_repository "$pm"; then
      say "installing capsule's package with $pm, from $SITE"
      install_package "$pm" "$version"
      # Only once the package is in: a failed install leaves the earlier copy working.
      if [ -e /usr/local/bin/capsule ]; then
        remove_archive_copy
        if [ -d /run/systemd/system ]; then systemctl enable --now capsule-helper.socket 2>/dev/null || true; fi
      fi
      # apk keeps the service script an archive install left in /etc and puts the package's
      # beside it. The one it kept starts the copy in /usr/local, so the package's takes its place.
      # The helper and the orders listener are started again from the new script, where they
      # were running or are set to start with the host: the program the old one names is gone.
      for script in capsule capsule-helper capsule-orders; do
        if [ -f "/etc/init.d/$script.apk-new" ] && grep -q /usr/local/bin/capsule "/etc/init.d/$script" 2>/dev/null; then
          mv -f "/etc/init.d/$script.apk-new" "/etc/init.d/$script"
          [ "$script" = capsule ] && continue
          if rc-service "$script" status >/dev/null 2>&1 || rc-update show default 2>/dev/null | grep -q "^ *$script "; then
            rc-service "$script" restart >/dev/null 2>&1 || say "warning: the service $script did not start again; see /var/log/$script.log"
          fi
        fi
      done
      hash -r 2>/dev/null || true
      say "installed $(/usr/bin/capsule version)"
      next_steps
      exit 0
    fi
    say "capsule's repository for $pm could not be reached; using the release's archive instead"
    drop_repository
  fi

  if [ -n "$pm" ] && packaged "$pm"; then
    die "capsule is installed here as a package; remove it first (... | sudo sh -s -- remove) before installing from an archive"
  fi
  archive_packages "$pm" || say "warning: some packages could not be installed; capsule itself is installed all the same, and docs/INSTALL.md says which feature needs which"
  get_archive "$version"
  CAPSULE_INSTALLER=1 sh "$dir/dist/install.sh" "$dir/capsule"
  next_steps
}

# Everything is inside main, called on the last line, so that a download cut
# short runs nothing.
main "$@"
