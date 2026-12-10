#!/bin/sh
# Builds the package repositories of runcapsule.io into a site folder:
#
#   sh tools/packages/repos.sh site
#
#   site/apt   for apt:               deb [signed-by=...] https://runcapsule.io/apt stable main
#   site/rpm   for dnf, yum, zypper:  https://runcapsule.io/rpm/capsule.repo
#   site/apk   for apk:               https://runcapsule.io/apk
#   site/arch  for pacman:            Server = https://runcapsule.io/arch/$arch
#
# The packages are the ones attached to the latest releases (KEEP of them,
# two unless set); this only arranges them, writes the indexes and signs
# those. It needs gh, gpg, dpkg-dev, apt-utils, createrepo_c and docker (for
# Alpine's own index tools), and two keys in the environment:
#
#   GPG_PRIVATE_KEY   the OpenPGP private key, armoured, without a passphrase
#   APK_PRIVATE_KEY   the RSA private key the .apk files were signed with
#
# Two more, for trying it out (the Packages workflow does, on pull requests):
#
#   PACKAGES_DIR   a folder of packages to use in place of the releases'
#   REPO_URL       where the repositories will be served, if not https://runcapsule.io
#
# Without packages or without keys it builds nothing and says so: the rest of
# the page is published all the same. The Project page workflow runs this.
set -eu
SITE=$(realpath "$1"); KEEP=${KEEP:-2}; URL=${REPO_URL:-https://runcapsule.io}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

n=0
if [ -n "${PACKAGES_DIR:-}" ]; then
  mkdir -p "$work/dl/local"
  cp "$PACKAGES_DIR"/*.deb "$PACKAGES_DIR"/*.rpm "$PACKAGES_DIR"/*.apk "$work/dl/local/"
  cp "$PACKAGES_DIR"/*.pkg.tar.zst "$work/dl/local/" 2>/dev/null || true
  n=1
else
for tag in $(gh release list --limit 30 --exclude-drafts --exclude-pre-releases --json tagName --jq '.[].tagName'); do
  mkdir -p "$work/dl/$tag"
  gh release download "$tag" -D "$work/dl/$tag" -p '*.deb' -p '*.rpm' -p '*.apk' -p '*.pkg.tar.zst' 2>/dev/null || true
  if ls "$work/dl/$tag"/*.deb >/dev/null 2>&1; then n=$((n + 1)); echo "packages of $tag"; else rm -rf "$work/dl/$tag"; [ "$n" = 0 ] || break; fi
  [ "$n" -lt "$KEEP" ] || break
done
fi
if [ "$n" = 0 ]; then echo "no release has packages yet: no repositories are built"; exit 0; fi
if [ -z "${GPG_PRIVATE_KEY:-}" ] || [ -z "${APK_PRIVATE_KEY:-}" ]; then echo "the signing keys are not set: no repositories are built"; exit 0; fi

export GNUPGHOME="$work/gnupg"
mkdir -m 700 "$GNUPGHOME"
printf '%s\n' "$GPG_PRIVATE_KEY" | gpg --batch --quiet --import
KEY=$(gpg --batch --list-secret-keys --with-colons | awk -F: '$1 == "fpr" { print $10; exit }')
# The keys must be the ones whose public halves are in the source tree, where anyone can compare them.
HERE=$(dirname "$(realpath "$0")"); PUB="$HERE/../../dist/package/keys"
if [ -z "${PACKAGES_DIR:-}" ]; then
  want=$(gpg --batch --show-keys --with-colons "$PUB/capsule-packages.asc" | awk -F: '$1 == "fpr" { print $10; exit }')
  [ "$KEY" = "$want" ] || { echo "the OpenPGP key is not the one in dist/package/keys ($want)"; exit 1; }
fi
sign() { gpg --batch --yes --quiet --pinentry-mode loopback --digest-algo SHA512 -u "$KEY" "$@"; }

# ---- apt ----
apt="$SITE/apt"
mkdir -p "$apt/pool/main/c/capsule"
cp "$work"/dl/*/*.deb "$apt/pool/main/c/capsule/"
(
  cd "$apt"
  for a in amd64 arm64; do
    d="dists/stable/main/binary-$a"
    mkdir -p "$d"
    dpkg-scanpackages --multiversion --arch "$a" pool > "$d/Packages" 2>/dev/null
    gzip -9 -k -f "$d/Packages"
  done
  apt-ftparchive \
    -o APT::FTPArchive::Release::Origin=capsule -o APT::FTPArchive::Release::Label=capsule \
    -o APT::FTPArchive::Release::Suite=stable -o APT::FTPArchive::Release::Codename=stable \
    -o APT::FTPArchive::Release::Architectures="amd64 arm64" -o APT::FTPArchive::Release::Components=main \
    -o APT::FTPArchive::Release::Description="capsule, a runtime that runs nothing unless it is sealed, trusted and allowed" \
    release dists/stable > "$work/Release"
  mv "$work/Release" dists/stable/Release
  sign --clearsign -o dists/stable/InRelease dists/stable/Release
  sign --armor --detach-sign -o dists/stable/Release.gpg dists/stable/Release
  gpg --batch --export "$KEY" > capsule.gpg
  gpg --batch --armor --export "$KEY" > capsule.asc
)

# ---- rpm: dnf, yum and zypper ----
rpm="$SITE/rpm"
for a in x86_64 aarch64; do
  mkdir -p "$rpm/$a"
  cp "$work"/dl/*/*."$a".rpm "$rpm/$a/"
  createrepo_c --quiet "$rpm/$a"
  sign --armor --detach-sign -o "$rpm/$a/repodata/repomd.xml.asc" "$rpm/$a/repodata/repomd.xml"
done
cp "$apt/capsule.asc" "$rpm/capsule.asc"
cat > "$rpm/capsule.repo" <<REPO
[capsule]
name=capsule
baseurl=$URL/rpm/\$basearch
enabled=1
type=rpm-md
gpgcheck=1
repo_gpgcheck=1
gpgkey=$URL/rpm/capsule.asc
REPO

# ---- apk ----
apk="$SITE/apk"
mkdir -p "$work/apkkey"
( umask 077; printf '%s\n' "$APK_PRIVATE_KEY" > "$work/apkkey/capsule.rsa" )
openssl rsa -in "$work/apkkey/capsule.rsa" -pubout -out "$work/apkkey/capsule.rsa.pub" 2>/dev/null
if [ -z "${PACKAGES_DIR:-}" ] && ! cmp -s "$work/apkkey/capsule.rsa.pub" "$PUB/capsule.rsa.pub"; then
  echo "the apk key is not the one in dist/package/keys"; exit 1
fi
chmod 644 "$work/apkkey/capsule.rsa"   # read inside the container below, which is thrown away with it
for a in x86_64 aarch64; do
  mkdir -p "$apk/$a"
  # apk asks a repository for <name>-<version>.apk, so capsule_0.17.0-r1_x86_64.apk becomes capsule-0.17.0-r1.apk.
  for f in "$work"/dl/*/*_"$a".apk; do
    b=$(basename "$f" "_$a.apk")
    cp "$f" "$apk/$a/capsule-${b#capsule_}.apk"
  done
done
docker run --rm -v "$apk:/repo" -v "$work/apkkey:/keys:ro" alpine:3.23 sh -ec '
  apk add --no-cache --quiet abuild >/dev/null 2>&1
  cp /keys/capsule.rsa.pub /etc/apk/keys/
  for a in x86_64 aarch64; do
    cd /repo/$a
    apk index --quiet --rewrite-arch $a -o APKINDEX.tar.gz *.apk
    abuild-sign -q -k /keys/capsule.rsa -p capsule.rsa.pub APKINDEX.tar.gz
  done
  chown -R '"$(id -u):$(id -g)"' /repo'
cp "$work/apkkey/capsule.rsa.pub" "$apk/capsule.rsa.pub"

# ---- pacman ----
# The packages and the list are each signed, beside the file, as pacman looks
# for them. A release from before there was an Arch package has none.
arch="$SITE/arch"
if ls "$work"/dl/*/*.pkg.tar.zst >/dev/null 2>&1; then
  for a in x86_64 aarch64; do
    mkdir -p "$arch/$a"
    for f in "$work"/dl/*/*-"$a".pkg.tar.zst; do
      [ -f "$f" ] || continue
      cp "$f" "$arch/$a/"
      sign --detach-sign -o "$arch/$a/$(basename "$f").sig" "$arch/$a/$(basename "$f")"
    done
  done
  # Oldest first, so that the list ends up naming the newest. Only the
  # packages named capsule are listed: 0.19.0 and 0.20.0 were first served as
  # runcapsule-bin, and those files stay beside the list for whoever asks for
  # one by name.
  docker run --rm -v "$arch:/repo" archlinux:latest sh -ec '
    for a in x86_64 aarch64; do
      cd /repo/$a
      ls capsule-*.pkg.tar.zst >/dev/null 2>&1 || continue
      rm -f capsule.db* capsule.files*
      repo-add --quiet capsule.db.tar.gz $(ls capsule-*.pkg.tar.zst | sort -V)
      # A site of files has no links: the names pacman asks for are copies.
      for n in db files; do rm -f capsule.$n; cp capsule.$n.tar.gz capsule.$n; done
      rm -f *.old
    done
    chown -R '"$(id -u):$(id -g)"' /repo'
  for a in x86_64 aarch64; do
    for n in db files; do
      [ -f "$arch/$a/capsule.$n" ] || continue
      sign --detach-sign -o "$arch/$a/capsule.$n.sig" "$arch/$a/capsule.$n"
    done
  done
  cp "$apt/capsule.asc" "$arch/capsule.asc"
else
  echo "no release has an Arch package yet: no pacman repository is built"
fi

# A page at each repository's address, for whoever opens it in a browser:
# what it is and the lines that use it. Not for search engines (robots.txt
# keeps them from the data; the page itself asks not to be indexed).
page() { # page FOLDER TITLE WHAT, the commands on standard input
  [ -d "$1" ] || return 0
  {
    cat <<HTML
<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>$2 · capsule</title>
<meta name="robots" content="noindex">
<link rel="icon" href="/favicon.ico" sizes="32x32">
<link rel="icon" href="/icon.svg" type="image/svg+xml">
<link rel="stylesheet" href="/docs.css">
</head>
<body>
<div class="wrap">
  <header class="top">
    <a class="mark" href="/" aria-label="capsule, the project page">
      <svg viewBox="0 0 32 32" aria-hidden="true"><rect x="4" y="9" width="24" height="14" rx="7" fill="var(--seal)"/><rect x="15.25" y="9" width="1.5" height="14" fill="var(--paper)"/></svg>
      <span>capsule</span>
    </a>
    <nav aria-label="Site">
      <a href="/docs/">Docs</a>
      <a href="/docs/install/">Installing</a>
      <a href="https://github.com/efops/capsule">GitHub</a>
    </nav>
  </header>
  <main id="main" style="padding:56px 0 80px">
    <article class="doc">
      <h1>$2</h1>
      <p>$3 It is read by the package manager, not in a browser. The one-line installer sets it up by itself:</p>
      <pre><code>curl -fsSL $URL/install.sh | sudo sh</code></pre>
      <p>By hand:</p>
      <pre><code>$(sed -e 's/&/\&amp;/g' -e 's/</\&lt;/g' -e 's/>/\&gt;/g')</code></pre>
      <p>The packages are signed, and the package manager checks them. <a href="/docs/install/">Installing capsule</a> has the rest: what each distribution needs, how to check the installation, and how to upgrade or remove it.</p>
    </article>
  </main>
</div>
</body>
</html>
HTML
  } > "$1/index.html"
}
page "$apt" "capsule's apt repository" "This address is capsule's package repository for Debian and Ubuntu." <<LINES
sudo curl -fsSL -o /usr/share/keyrings/capsule.gpg $URL/apt/capsule.gpg
echo "deb [signed-by=/usr/share/keyrings/capsule.gpg] $URL/apt stable main" | sudo tee /etc/apt/sources.list.d/capsule.list
sudo apt update && sudo apt install capsule
LINES
page "$rpm" "capsule's rpm repository" "This address is capsule's package repository for Fedora, RHEL and its relatives, and openSUSE." <<LINES
sudo curl -fsSL -o /etc/yum.repos.d/capsule.repo $URL/rpm/capsule.repo
sudo dnf install capsule

# openSUSE
sudo zypper addrepo $URL/rpm/capsule.repo
sudo zypper install capsule
LINES
page "$apk" "capsule's apk repository" "This address is capsule's package repository for Alpine Linux." <<LINES
wget -qO /etc/apk/keys/capsule.rsa.pub $URL/apk/capsule.rsa.pub
echo $URL/apk >> /etc/apk/repositories
apk update && apk add capsule
LINES
page "$arch" "capsule's pacman repository" "This address is capsule's package repository for Arch Linux." <<LINES
# capsule's key ($URL/arch/capsule.asc) is added and signed for the host first:
# the installer does that, and the install guide has the lines.
printf '\n[capsule]\nServer = $URL/arch/\$arch\n' >> /etc/pacman.conf
pacman -Sy capsule
LINES

echo "repositories built from $n release(s):"
du -sh "$apt" "$rpm" "$apk"
[ ! -d "$arch" ] || du -sh "$arch"
