# capsule-cipher: capsule's own cipher as a separate program, in Rust, with
# no dependencies. capsule uses it when it lies beside the capsule binary.
{ lib, rustPlatform }:
rustPlatform.buildRustPackage {
  pname = "capsule-cipher";
  version = (lib.importTOML ../../cipher/Cargo.toml).package.version;
  src = lib.fileset.toSource {
    root = ../..;
    fileset = lib.fileset.unions [ ../../cipher/Cargo.toml ../../cipher/Cargo.lock ../../cipher/src ../../cipher/tests ../../cipher/README.md ../../docs/cipher/challenge ../../LICENSE ];
  };
  sourceRoot = "source/cipher";
  cargoLock.lockFile = ../../cipher/Cargo.lock;
  meta = {
    description = "capsule's own cipher: an unreviewed keystream generator with a tag, only ever a layer over AES-256-GCM";
    homepage = "https://runcapsule.io";
    license = import ./license.nix;
    mainProgram = "capsule-cipher";
    platforms = lib.platforms.linux;
  };
}
