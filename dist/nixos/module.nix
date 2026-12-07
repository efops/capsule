# capsule on NixOS: what dist/install.sh and the packages do elsewhere.
#
#   services.capsule.enable = true;
#   services.capsule.users = [ "alice" ];        # may use the helper
#   services.capsule.trustedKeys = [ ./dev.pub ]; # whose seals this host accepts
#
# A capsule in /var/lib/capsule/apps/<name> is then a service:
#   systemctl start capsule@<name>
{ config, lib, pkgs, ... }:
let
  cfg = config.services.capsule;
  # What capsule calls by name, when a feature needs it.
  tools = with pkgs; [ e2fsprogs cryptsetup wireguard-tools nftables kmod util-linux iproute2 systemd shadow ];
  units = pkgs.runCommand "capsule-units" { } ''
    mkdir -p $out/lib
    cp -r ${cfg.package}/lib/systemd $out/lib/systemd
    chmod -R u+w $out
    for unit in $out/lib/systemd/system/*.service $out/lib/systemd/user/*.service; do
      sed -i 's|^\[Service\]$|[Service]\nEnvironment=PATH=${lib.makeBinPath tools}:/run/wrappers/bin:/run/current-system/sw/bin|' $unit
      grep -q '^Environment=PATH=' $unit
    done
  '';
in
{
  options.services.capsule = {
    enable = lib.mkEnableOption "capsule, a runtime that runs nothing unless it is sealed, trusted and allowed";
    package = lib.mkOption {
      type = lib.types.package;
      description = "The capsule package. The flake's module sets it to the flake's own.";
    };
    users = lib.mkOption {
      type = lib.types.listOf lib.types.str;
      default = [ ];
      example = [ "alice" ];
      description = "Users put in the group `capsule`, who may ask the helper for what only root can do: fast tunnels, sized and encrypted volumes, ports below 1024.";
    };
    trustedKeys = lib.mkOption {
      type = lib.types.listOf lib.types.path;
      default = [ ];
      description = "Public key files (`capsule keygen` writes them) whose seals this host accepts. They are linked into /etc/capsule/trust.d; keys put there by hand are left alone.";
    };
    require = lib.mkOption {
      type = lib.types.listOf (lib.types.enum [ "outer" "verity" ]);
      default = [ ];
      description = "What this host asks of what it runs, beyond a capsule's own policy: the lines of /etc/capsule/require.";
    };
    orders = lib.mkOption {
      type = lib.types.bool;
      default = false;
      description = "Start the timer that carries out signed orders and tends the tissue.";
    };
  };

  config = lib.mkIf cfg.enable {
    environment.systemPackages = [ cfg.package ];
    users.groups.capsule.members = cfg.users;

    # The units come from the package, with the tools above on their PATH.
    # capsule@.service has the name of a unit systemd 256 ships for a feature
    # of its own (capsules of a service manager): that one is left out on a
    # host with capsule, as it is hidden by capsule's on other distributions.
    systemd.suppressedSystemUnits = [ "capsule@.service" ];
    systemd.packages = [ units ];
    systemd.sockets.capsule-helper.wantedBy = [ "sockets.target" ];
    systemd.timers.capsule-orders.wantedBy = lib.mkIf cfg.orders [ "timers.target" ];
    # Hands users the cpu and cpuset controllers, so a capsule run without root can pin itself to cores.
    systemd.services."user@".serviceConfig.Delegate = "cpu cpuset io memory pids";

    systemd.tmpfiles.rules =
      [ "d /etc/capsule 0755 root root -" ]
      ++ map (d: "d /etc/capsule/${d} 0755 root root -") [ "trust.d" "peers.d" "grants.d" "revoked.d" "policy.d" "recovery.d" "apps" "operators.d" ]
      ++ [
        "d /var/lib/capsule 0700 root root -"
        "d /var/lib/capsule/apps 0755 root root -"
      ]
      ++ map (key: "L+ /etc/capsule/trust.d/nixos-${builtins.baseNameOf key} - - - - ${key}") cfg.trustedKeys
      ++ lib.optional (cfg.require != [ ]) "L+ /etc/capsule/require - - - - ${pkgs.writeText "capsule-require" (lib.concatLines cfg.require)}";

    # Capsules without root map a range of ids, as on any other distribution.
    users.users = lib.genAttrs cfg.users (_: { autoSubUidGidRange = lib.mkDefault true; });
    boot.kernelModules = [ "wireguard" "loop" ];
  };
}
