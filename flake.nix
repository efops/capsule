{
  description = "capsule: a runtime that runs nothing unless it is sealed, trusted and allowed";

  # capsule's own cache, filled by its release workflow, so that nothing has
  # to be compiled. Nix asks before it trusts a cache a flake names.
  nixConfig = {
    extra-substituters = [ "https://capsule.cachix.org" ];
    extra-trusted-public-keys = [ "capsule.cachix.org-1:xKvpV9eNEN33nssojPj0ja4OpTxzonqvxXP0+0GRnHY=" ];
  };

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      lib = nixpkgs.lib;
      systems = [ "x86_64-linux" "aarch64-linux" ];
      # nixpkgs, allowing the two packages of this flake, whose licence is not a free one.
      pkgsFor = system: import nixpkgs {
        inherit system;
        config.allowUnfreePredicate = pkg: builtins.elem (lib.getName pkg) [ "capsule" "capsule-cipher" ];
      };
      forAll = f: lib.genAttrs systems (system: f (pkgsFor system));
    in
    {
      packages = forAll (pkgs: rec {
        capsule-cipher = pkgs.callPackage ./dist/nixos/cipher.nix { };
        capsule = pkgs.callPackage ./dist/nixos/package.nix { inherit capsule-cipher; };
        default = capsule;
      });

      apps = forAll (pkgs: {
        default = {
          type = "app";
          program = "${self.packages.${pkgs.stdenv.hostPlatform.system}.capsule}/bin/capsule";
        };
      });

      # services.capsule.enable = true; on a NixOS host
      nixosModules.default = { pkgs, lib, ... }: {
        imports = [ ./dist/nixos/module.nix ];
        services.capsule.package = lib.mkDefault self.packages.${pkgs.stdenv.hostPlatform.system}.capsule;
      };
      nixosModules.capsule = self.nixosModules.default;

      # A NixOS machine with the module on, and capsule's own suites run on it.
      checks = lib.genAttrs [ "x86_64-linux" ] (system: {
        nixos = import ./dist/nixos/test.nix {
          pkgs = pkgsFor system;
          module = self.nixosModules.default;
          tests = ./test;
        };
      });

      formatter = forAll (pkgs: pkgs.nixfmt-rfc-style);
    };
}
