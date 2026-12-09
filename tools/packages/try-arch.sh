#!/bin/sh
# Builds and installs capsule's Arch package inside an Arch container, checks
# what it put in place, writes .SRCINFO beside the PKGBUILD and removes the
# package again.
#
#   sh dist/aur/make.sh 0.20.0 SHA256SUMS aur
#   docker run --rm -v "$PWD/aur:/aur" -v "$PWD:/src:ro" archlinux:latest sh /src/tools/packages/try-arch.sh
#
# The Packages workflow runs it for every release and on pull requests that
# touch the packaging.
set -eu
pacman -Syu --noconfirm --needed base-devel >/dev/null
useradd -m builder
cp -r /aur /home/builder/aur && chown -R builder /home/builder/aur
cd /home/builder/aur
# Who made the package, as pacman -Qi shows it.
echo 'PACKAGER="capsule <efops@users.noreply.github.com>"' >> /etc/makepkg.conf
su builder -c 'makepkg --noconfirm --nocheck && makepkg --printsrcinfo > .SRCINFO'
pacman -U --noconfirm runcapsule-bin-*.pkg.tar.*
[ -x /usr/bin/capsule ] && [ -x /usr/bin/capsule-cipher ] || { echo "capsule is not in /usr/bin"; exit 1; }
/usr/bin/capsule version
/usr/bin/capsule-cipher version
want=$(sed -n 's/^pkgver=//p' PKGBUILD)
[ "$(/usr/bin/capsule version)" = "capsule $want" ] || { echo "the package holds another version than $want"; exit 1; }
[ -d /etc/capsule/trust.d ] && [ -d /var/lib/capsule/apps ] || { echo "the folders were not made"; exit 1; }
[ "$(stat -c %a /var/lib/capsule)" = 700 ] || { echo "/var/lib/capsule is open to others"; exit 1; }
grep -q '^capsule:' /etc/group || { echo "the group was not made"; exit 1; }
for f in /usr/lib/systemd/system/capsule-helper.socket /usr/lib/systemd/system/capsule-helper@.service /etc/systemd/system/capsule@.service \
         /usr/lib/systemd/system/capsule-orders.timer /usr/lib/systemd/user/capsule-orders.timer /usr/share/licenses/runcapsule-bin/LICENSE; do
  [ -f "$f" ] || { echo "$f is missing"; exit 1; }
done
if grep -rq '/usr/local/bin' /usr/lib/systemd/system/capsule-* /etc/systemd/system/capsule@.service /usr/lib/systemd/user/capsule-*; then echo "a unit still names /usr/local/bin"; exit 1; fi
systemd-analyze verify --man=no /usr/lib/systemd/system/capsule-helper.socket /etc/systemd/system/capsule@.service /usr/lib/systemd/system/capsule-orders.timer || { echo "systemd finds fault with a unit"; exit 1; }
# Sealing and checking need no kernel features, so they are tried here; running a capsule is the suites' work, on a real machine.
cd /tmp && capsule keygen t >/dev/null && mkdir -p app/rootfs && echo '{"name":"app","command":["/x"]}' > app/capsule.json && capsule seal -key t.key app >/dev/null && capsule verify -trust t.pub app >/dev/null || { echo "seal and verify failed"; exit 1; }
pacman -R --noconfirm runcapsule-bin >/dev/null
if [ -e /usr/bin/capsule ]; then echo "capsule is still there after removal"; exit 1; fi
cp /home/builder/aur/.SRCINFO /aur/.SRCINFO
# The package for arm64 as well: nothing is compiled, so it is made here,
# from the release's arm64 archive. Both go into capsule's own repository.
sed -e 's/^CARCH=.*/CARCH="aarch64"/' -e 's/^CHOST=.*/CHOST="aarch64-unknown-linux-gnu"/' /etc/makepkg.conf > /home/builder/aarch64.conf
su builder -c 'cd /home/builder/aur && makepkg --config /home/builder/aarch64.conf --noconfirm --nocheck --nodeps >/dev/null'
ls /home/builder/aur/runcapsule-bin-"$want"-1-x86_64.pkg.tar.zst /home/builder/aur/runcapsule-bin-"$want"-1-aarch64.pkg.tar.zst
bsdtar -xOf /home/builder/aur/runcapsule-bin-"$want"-1-aarch64.pkg.tar.zst usr/bin/capsule | head -c 20 | od -An -tx1 | grep -q 'b7 00' || { echo "the aarch64 package does not hold an arm64 program"; exit 1; }
cp /home/builder/aur/runcapsule-bin-"$want"-1-*.pkg.tar.zst /aur/
echo "ok: Arch Linux, runcapsule-bin $want"
