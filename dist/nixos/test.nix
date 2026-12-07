# A NixOS machine with capsule's module on, and capsule's own suites run on
# it, as root and as a user in the capsule group: `nix flake check` runs it.
{ pkgs, module, tests }:
pkgs.testers.runNixOSTest {
  name = "capsule";
  nodes.machine = { pkgs, ... }: {
    imports = [ module ];
    services.capsule.enable = true;
    services.capsule.users = [ "alice" ];
    users.users.alice = { isNormalUser = true; linger = true; };
    security.sudo.wheelNeedsPassword = false;
    users.users.alice.extraGroups = [ "wheel" ];
    environment.systemPackages = with pkgs; [ pkgsStatic.busybox python3 nftables e2fsprogs wireguard-tools cryptsetup procps ];
    virtualisation.memorySize = 3072;
    virtualisation.diskSize = 4096;
    virtualisation.cores = 2;
  };
  testScript = ''
    machine.wait_for_unit("multi-user.target")
    machine.wait_for_unit("sockets.target")
    machine.succeed("systemctl is-active capsule-helper.socket")
    machine.succeed("test -d /etc/capsule/trust.d && test -d /var/lib/capsule/apps")
    machine.succeed("capsule version && capsule-cipher version")
    capsule = machine.succeed("readlink -f $(command -v capsule)").strip()
    as_alice = "sudo -u alice --login env XDG_RUNTIME_DIR=/run/user/$(id -u alice) "
    machine.wait_for_unit("user@1000.service")

    def suite(name, command):
        # the whole output is kept; its end is shown, and all of it when the suite fails
        status, out = machine.execute(command + " 2>&1")
        print(name + ":\n" + (out if status != 0 else "\n".join(out.splitlines()[-6:])))
        assert status == 0, name + " failed"

    suite("smoke, root", f"sh ${tests}/smoke.sh {capsule}")
    suite("guard, root", f"sh ${tests}/guard.sh {capsule}")
    suite("smoke, without root and without the helper", as_alice + f"CAPSULE_HELPER=off sh ${tests}/smoke.sh {capsule}")
    suite("helper", as_alice + f"sh ${tests}/helper.sh {capsule}")
    suite("guard, without root", as_alice + f"sh ${tests}/guard.sh {capsule}")
  '';
}
