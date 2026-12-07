# capsule, built from this source tree, with capsule-cipher beside it and
# the systemd units in the package, naming the package's own path.
{ lib, buildGoModule, capsule-cipher }:
let
  version = builtins.head (builtins.match ".*const version = \"([0-9.]+)\".*" (builtins.readFile ../../scaffold.go));
in
buildGoModule {
  pname = "capsule";
  inherit version;
  src = lib.fileset.toSource {
    root = ../..;
    fileset = lib.fileset.unions [
      ../../go.mod
      ../../go.sum
      (lib.fileset.fileFilter (f: f.hasExt "go") ../..)
      ../../dashboard.html
      ../../dist/systemd
      ../../dist/apparmor
      ../../LICENSE
      ../../README.md
      ../../CHANGELOG.md
      ../../docs
    ];
  };
  # The hash of the Go modules in go.sum. When go.sum changes, the Nix
  # workflow fails here and prints the hash to put in its place.
  vendorHash = "sha256-Z/rb6w4vHfc+Hv5RqIn8HgAC62D/4MNvXFHm7g61Xv0=";
  subPackages = [ "." ];
  env.CGO_ENABLED = 0;
  ldflags = [ "-s" "-w" ];
  # The unit tests start sandboxes and look at the host's kernel; a build
  # sandbox allows neither. The Tests workflow runs them on every change, and
  # the flake's check runs the suites on a NixOS machine.
  doCheck = false;

  postInstall = ''
    # capsule takes its cipher program only from beside itself, and only as a regular file.
    install -m 0555 ${capsule-cipher}/bin/capsule-cipher $out/bin/capsule-cipher
    for unit in capsule@.service capsule-orders.service capsule-orders.timer capsule-helper.socket capsule-helper@.service; do
      install -Dm644 dist/systemd/$unit $out/lib/systemd/system/$unit
    done
    install -Dm644 dist/systemd/capsule-orders.service $out/lib/systemd/user/capsule-orders.service
    install -Dm644 dist/systemd/capsule-orders.timer $out/lib/systemd/user/capsule-orders.timer
    substituteInPlace $out/lib/systemd/system/*.service $out/lib/systemd/user/*.service \
      --replace-fail /usr/local/bin/capsule $out/bin/capsule
    install -Dm644 LICENSE $out/share/licenses/capsule/LICENSE
    install -Dm644 README.md CHANGELOG.md -t $out/share/doc/capsule
    cp -r docs $out/share/doc/capsule/docs
  '';

  doInstallCheck = true;
  installCheckPhase = ''
    test "$($out/bin/capsule version)" = "capsule ${version}"
    $out/bin/capsule-cipher selftest
    ! grep -r /usr/local/bin $out/lib/systemd
  '';

  meta = {
    description = "A runtime that runs nothing unless it is sealed, trusted and allowed";
    longDescription = ''
      A capsule is a signed directory: a manifest, a root filesystem and a
      signature over both. There is no daemon, no image format and no registry.
    '';
    homepage = "https://runcapsule.io";
    changelog = "https://github.com/efops/capsule/blob/main/CHANGELOG.md";
    license = import ./license.nix;
    mainProgram = "capsule";
    platforms = lib.platforms.linux;
  };
}
