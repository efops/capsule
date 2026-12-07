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
    # A name for ::1 other than localhost, which the egress checks ask for.
    networking.hosts."::1" = [ "ip6-localhost" ];
    # The suites run a program into its capsule's memory limit, to see it
    # stopped there. A test machine is set to panic on any such kill.
    boot.kernel.sysctl."vm.panic_on_oom" = pkgs.lib.mkForce 0;
    virtualisation.memorySize = 3072;
    virtualisation.diskSize = 4096;
    virtualisation.cores = 2;
  };
  testScript = ''
    import datetime

    machine.wait_for_unit("multi-user.target")
    machine.wait_for_unit("sockets.target")
    machine.succeed("systemctl is-active capsule-helper.socket")
    machine.succeed("test -d /etc/capsule/trust.d && test -d /var/lib/capsule/apps")
    machine.succeed("capsule version && capsule-cipher version")
    capsule = machine.succeed("readlink -f $(command -v capsule)").strip()
    machine.wait_for_unit("user@1000.service")
    path = "PATH=/run/wrappers/bin:/run/current-system/sw/bin"
    # Each suite in a unit of its own: the suites end what they started by
    # process group, which must not be the one this script talks through.
    as_root = f"systemd-run --wait --collect --quiet --pipe -E {path} -E HOME=/root "
    as_alice = f"systemd-run --wait --collect --quiet --pipe --uid alice -E {path} -E HOME=/home/alice -E USER=alice -E XDG_RUNTIME_DIR=/run/user/1000 --working-directory /home/alice "

    def suite(name, command):
        status, _ = machine.execute(command + " > /tmp/suite.log 2>&1", timeout=datetime.timedelta(minutes=25))
        out = machine.succeed("cat /tmp/suite.log")
        # the end of what it printed, and all of it when the suite fails
        print(name + ":\n" + (out if status != 0 else "\n".join(out.splitlines()[-6:])))
        assert status == 0, name + " failed"

    suite("smoke, root", as_root + f"sh ${tests}/smoke.sh {capsule}")
    suite("guard, root", as_root + f"sh ${tests}/guard.sh {capsule}")
    suite("smoke, without root and without the helper", as_alice + f"-E CAPSULE_HELPER=off sh ${tests}/smoke.sh {capsule}")
    suite("helper", as_alice + f"sh ${tests}/helper.sh {capsule}")
    suite("guard, without root", as_alice + f"sh ${tests}/guard.sh {capsule}")
  '';
}
